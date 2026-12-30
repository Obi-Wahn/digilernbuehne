package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/obi-wahn/digilernbuehne/internal/store"
)

const (
	pinSettingKey = store.AdminPINKey
	tokenLifetime = 12 * time.Hour
	maxFails      = 5
	// maxAddressFails gilt mit Konten zusätzlich je Adresse über alle Namen
	// hinweg. Höher als maxFails, falls mehrere Lehrkräfte eine Adresse teilen.
	maxAddressFails = 30
	// minAccountPIN ist die Mindestlänge der PIN eines Kontos.
	minAccountPIN = 6
	lockDuration  = time.Minute
	// failWindow: Fehlversuche, die länger zurückliegen, verfallen.
	failWindow = 15 * time.Minute
	// maxTrackedIPs begrenzt die Liste der Adressen mit Fehlversuchen.
	maxTrackedIPs = 4096
)

// Auth prüft die Anmeldung der Lehrkräfte und verwaltet Sitzungstokens.
// Tokens liegen nur im Arbeitsspeicher; nach einem Neustart meldet man
// sich neu an.
//
// Ohne Konten gilt eine gemeinsame PIN, mit Konten meldet sich jede Lehrkraft
// mit Name oder Kürzel und eigener PIN an.
//
// Der PIN-Hash wird bei jeder Prüfung aus der Datenbank gelesen. So wirkt
// eine PIN, die ein zweiter Prozess (z. B. "digilernbuehne -neue-pin")
// setzt, sofort, ohne Neustart. Jedes Token merkt sich den Hash, unter dem
// es ausgestellt wurde, und wird ungültig, sobald sich die PIN ändert oder
// das Konto gelöscht wird.
type Auth struct {
	st *store.Store

	mu     sync.Mutex
	tokens map[string]*session
	fails  *limiter // Fehlversuche nach IP, mit Konten nach IP und Name
	// addressFails zählt mit Konten alle Fehlversuche einer IP.
	addressFails *limiter
}

type session struct {
	exp     time.Time
	account int64 // 0 = gemeinsame PIN
	pinHash string
	// zentrale: angemeldet mit einem Einmal-Schlüssel der Schulapp-Zentrale.
	// Dann zählt nicht die PIN, sondern nur, dass es das Konto noch gibt.
	zentrale bool
	// klassen sind die Klassen der Lehrkraft in der Zentrale.
	klassen []Klasse
}

// Teacher ist eine angemeldete Lehrkraft. Ohne Konten sind alle Felder leer.
type Teacher struct {
	ID       int64
	Name     string
	Admin    bool
	StartPIN bool // muss zuerst eine eigene PIN festlegen
	// NurZentrale: Das Konto kommt nur über die Schulapp-Zentrale, ohne PIN.
	NurZentrale bool
	// Zentrale: Diese Anmeldung kam über die Schulapp-Zentrale.
	Zentrale bool
}

// NewAuth legt die Anmeldung an.
func NewAuth(st *store.Store) *Auth {
	return &Auth{st: st, tokens: map[string]*session{},
		fails:        newLimiter(maxFails, failWindow, lockDuration, maxTrackedIPs),
		addressFails: newLimiter(maxAddressFails, failWindow, lockDuration, maxTrackedIPs)}
}

// HasPIN meldet, ob bereits eine PIN gesetzt ist.
func (a *Auth) HasPIN() (bool, error) {
	_, err := a.st.Setting(pinSettingKey)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// ErrInvalidPIN bedeutet, dass eine neue PIN die Regeln nicht erfüllt.
var ErrInvalidPIN = errors.New("die PIN muss 4 bis 64 Zeichen lang sein")

// SetPIN speichert eine neue PIN (nur als Hash). Bestehende Anmeldungen
// werden dadurch ungültig, auch in einem anderen, laufenden Prozess.
func (a *Auth) SetPIN(pin string) error {
	if len(pin) < 4 || len(pin) > 64 {
		return ErrInvalidPIN
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return a.st.SetSetting(pinSettingKey, string(h))
}

// RandomPIN erzeugt eine sechsstellige Zufalls-PIN.
func RandomPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// ErrLocked bedeutet, dass zu viele Fehlversuche vorliegen.
var ErrLocked = errors.New("zu viele Fehlversuche, bitte eine Minute warten")

// ErrWrongPIN bedeutet eine falsche PIN.
var ErrWrongPIN = errors.New("PIN ist falsch")

// ErrWrongLogin bedeutet, dass Name oder PIN nicht stimmt. Was von beidem,
// bleibt offen.
var ErrWrongLogin = errors.New("Name oder PIN ist falsch")

// dummyHash wird bei unbekannten Namen geprüft, damit die Antwort genauso
// lange dauert wie bei einem vorhandenen Konto.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte(RandomPIN()), bcrypt.DefaultCost)
	return h
})

// Login prüft die PIN und gibt bei Erfolg ein Token zurück. name zählt nur,
// wenn Konten eingerichtet sind.
func (a *Auth) Login(ip, name, pin string) (string, error) {
	accounts, err := a.st.HasAccounts()
	if err != nil {
		return "", err
	}
	if !accounts {
		if a.fails.Blocked(ip) {
			return "", ErrLocked
		}
		hash, err := a.st.Setting(pinSettingKey)
		if err != nil {
			return "", err
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pin)) != nil {
			a.fails.Fail(ip)
			return "", ErrWrongPIN
		}
		a.fails.Reset(ip)
		return a.issue(0, hash), nil
	}

	acc, err := a.st.AccountByName(name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	known := err == nil
	key := failKey(ip, name)
	if a.addressFails.Blocked(ip) || a.fails.Blocked(key) {
		return "", ErrLocked
	}
	hash := []byte(acc.PINHash)
	if !known {
		hash = dummyHash()
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(pin)) != nil || !known {
		a.fail(ip, key)
		return "", ErrWrongLogin
	}
	a.fails.Reset(key)
	return a.issue(acc.ID, acc.PINHash), nil
}

// failKey zählt Fehlversuche je Adresse und eingegebenem Namen, ob es das
// Konto gibt oder nicht. So verrät die Sperre nicht, welche Namen vorkommen.
func failKey(ip, name string) string { return ip + "#" + store.AccountKey(name) }

func (a *Auth) fail(ip, key string) {
	a.fails.Fail(key)
	a.addressFails.Fail(ip)
}

func (a *Auth) issue(account int64, hash string) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	tok := hex.EncodeToString(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tokens[tok] = &session{exp: time.Now().Add(tokenLifetime), account: account, pinHash: hash}
	return tok
}

// current liefert die Lehrkraft und den PIN-Hash, der für ein Konto gerade
// gilt. Für die gemeinsame PIN ist das ein Fehler, sobald es Konten gibt.
func (a *Auth) current(account int64) (Teacher, string, error) {
	if account != 0 {
		acc, err := a.st.Account(account)
		return Teacher{ID: acc.ID, Name: acc.Name, Admin: acc.Admin || acc.ZentraleAdmin, StartPIN: acc.StartPIN,
			NurZentrale: acc.NurZentrale()}, acc.PINHash, err
	}
	hash, err := a.st.Setting(pinSettingKey)
	if err != nil {
		return Teacher{}, "", err
	}
	if on, err := a.st.HasAccounts(); err != nil || on {
		return Teacher{}, "", errors.Join(err, store.ErrNotFound)
	}
	return Teacher{}, hash, nil
}

// Teacher liefert die Lehrkraft zu einem gültigen Token.
func (a *Auth) Teacher(tok string) (Teacher, bool) {
	t, _, ok := a.session(tok)
	return t, ok
}

func (a *Auth) session(tok string) (Teacher, *session, bool) {
	a.mu.Lock()
	s := a.tokens[tok]
	a.mu.Unlock()
	if s == nil {
		return Teacher{}, nil, false
	}
	t, ok := a.check(s)
	if !ok || time.Now().After(s.exp) {
		a.Logout(tok)
		return Teacher{}, nil, false
	}
	return t, s, true
}

// check meldet, ob die PIN, mit der s angemeldet wurde, noch gilt. Ist das
// nicht feststellbar, gilt s nicht (lieber abmelden als eine geänderte PIN
// übersehen). Die Laufzeit prüft es nicht.
func (a *Auth) check(s *session) (Teacher, bool) {
	a.mu.Lock()
	was := *s
	a.mu.Unlock()
	t, hash, err := a.current(was.account)
	if was.zentrale {
		// Gilt, solange das Konto noch mit der Zentrale verbunden ist.
		t.Zentrale, t.StartPIN = true, false
		acc, aerr := a.st.Account(was.account)
		return t, err == nil && aerr == nil && acc.Zentrale != ""
	}
	return t, err == nil && was.pinHash == hash && !t.NurZentrale
}

// IssueZentrale meldet ein Konto an, das mit einem Einmal-Schlüssel der
// Schulapp-Zentrale gekommen ist.
func (a *Auth) IssueZentrale(account int64, klassen []Klasse) string {
	tok := a.issue(account, "")
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tokens[tok].zentrale = true
	a.tokens[tok].klassen = klassen
	return tok
}

// Klassen liefert die Klassen aus der Zentrale zu einer Anmeldung.
func (a *Auth) Klassen(tok string) []Klasse {
	_, s, ok := a.session(tok)
	if !ok {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Klasse(nil), s.klassen...)
}

// Valid meldet, ob tok ein gültiges Token ist.
func (a *Auth) Valid(tok string) bool {
	_, ok := a.Teacher(tok)
	return ok
}

// Logout macht tok ungültig.
func (a *Auth) Logout(tok string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.tokens, tok)
}

// cleanup entfernt abgelaufene Tokens und Sperren.
func (a *Auth) cleanup() {
	a.mu.Lock()
	toks := make([]string, 0, len(a.tokens))
	for t := range a.tokens {
		toks = append(toks, t)
	}
	a.mu.Unlock()
	for _, t := range toks {
		a.session(t) // entfernt ungültige
	}
	a.fails.Cleanup()
	a.addressFails.Cleanup()
}

// ---- Konten ----

var (
	errAccountPIN = fmt.Errorf("die PIN muss %d bis 64 Zeichen lang sein", minAccountPIN)
	errSamePIN    = errors.New("bitte eine andere PIN als bisher wählen")
	errOldPIN     = errors.New("die bisherige PIN ist falsch")
)

func hashPIN(pin string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	return string(h), err
}

// newAccountPIN prüft eine selbst gewählte PIN und liefert ihren Hash.
func newAccountPIN(pin, oldHash string) (string, error) {
	if len(pin) < minAccountPIN || len(pin) > 64 {
		return "", errAccountPIN
	}
	if bcrypt.CompareHashAndPassword([]byte(oldHash), []byte(pin)) == nil {
		return "", errSamePIN
	}
	return hashPIN(pin)
}

// Setup richtet Konten ein: Es legt das Verwaltungskonto mit neuer PIN an. Die
// gemeinsame PIN kennen viele, deshalb darf sie nicht weitergelten. tok
// bleibt angemeldet, alle anderen Anmeldungen verfallen.
func (a *Auth) Setup(tok, name, pin string) (store.Account, error) {
	old, err := a.st.Setting(pinSettingKey)
	if err != nil {
		return store.Account{}, err
	}
	hash, err := newAccountPIN(pin, old)
	if err != nil {
		return store.Account{}, err
	}
	acc, err := a.st.SetupAccounts(name, hash)
	if err != nil {
		return acc, err
	}
	a.keep(tok, acc.ID, hash)
	return acc, nil
}

// keep lässt eine Sitzung nach einem PIN-Wechsel weiterlaufen.
func (a *Auth) keep(tok string, account int64, hash string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := a.tokens[tok]; s != nil {
		s.account, s.pinHash = account, hash
	}
}

// ChangePIN ersetzt die eigene PIN. Die bisherige ist nötig, außer es ist noch
// die Start-PIN, mit der man sich gerade erst angemeldet hat.
func (a *Auth) ChangePIN(ip, tok, oldPIN, pin string) error {
	t, ok := a.Teacher(tok)
	if !ok || t.ID == 0 || t.NurZentrale {
		return store.ErrNotFound
	}
	_, old, err := a.current(t.ID)
	if err != nil {
		return err
	}
	if !t.StartPIN {
		key := failKey(ip, t.Name)
		if a.fails.Blocked(key) {
			return ErrLocked
		}
		if bcrypt.CompareHashAndPassword([]byte(old), []byte(oldPIN)) != nil {
			a.fail(ip, key)
			return errOldPIN
		}
		a.fails.Reset(key)
	}
	hash, err := newAccountPIN(pin, old)
	if err != nil {
		return err
	}
	if err := a.st.SetAccountPIN(t.ID, hash, false, old); err != nil {
		return err
	}
	a.keep(tok, t.ID, hash)
	return nil
}

// AddAccount legt ein Konto an und liefert seine zufällige Start-PIN.
func (a *Auth) AddAccount(name string) (store.Account, string, error) {
	pin := RandomPIN()
	hash, err := hashPIN(pin)
	if err != nil {
		return store.Account{}, "", err
	}
	acc, err := a.st.AddAccount(name, hash)
	return acc, pin, err
}

// ResetPIN gibt einem Konto eine neue Start-PIN.
func (a *Auth) ResetPIN(id int64) (string, error) {
	pin := RandomPIN()
	hash, err := hashPIN(pin)
	if err != nil {
		return "", err
	}
	return pin, a.st.SetAccountPIN(id, hash, true, "")
}
