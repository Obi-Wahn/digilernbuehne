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
	pinSettingKey = "teacher_pin_hash"
	tokenLifetime = 12 * time.Hour
	maxFails      = 5
	lockDuration  = time.Minute
)

// Auth prüft die PIN der Lehrkraft und verwaltet Sitzungstokens.
// Tokens liegen nur im Arbeitsspeicher; nach einem Neustart meldet man
// sich neu an.
//
// Der PIN-Hash wird bei jeder Prüfung aus der Datenbank gelesen. So wirkt
// eine PIN, die ein zweiter Prozess (z. B. "digilernbuehne -neue-pin")
// setzt, sofort, ohne Neustart. Jedes Token merkt sich den Hash, unter dem
// es ausgestellt wurde, und wird ungültig, sobald sich die PIN ändert.
type Auth struct {
	st *store.Store

	mu     sync.Mutex
	tokens map[string]session
	fails  map[string]*failState // nach IP
}

type session struct {
	exp     time.Time
	pinHash string
}

type failState struct {
	count int
	until time.Time
}

// NewAuth legt die Anmeldung an.
func NewAuth(st *store.Store) *Auth {
	return &Auth{st: st, tokens: map[string]session{}, fails: map[string]*failState{}}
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

// Login prüft die PIN und gibt bei Erfolg ein Token zurück.
func (a *Auth) Login(ip, pin string) (string, error) {
	a.mu.Lock()
	f := a.fails[ip]
	if f != nil && time.Now().Before(f.until) {
		a.mu.Unlock()
		return "", ErrLocked
	}
	a.mu.Unlock()

	hash, err := a.st.Setting(pinSettingKey)
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pin)) != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		f := a.fails[ip]
		if f == nil {
			f = &failState{}
			a.fails[ip] = f
		}
		f.count++
		if f.count >= maxFails {
			f.count = 0
			f.until = time.Now().Add(lockDuration)
		}
		return "", ErrWrongPIN
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.fails, ip)
	a.tokens[tok] = session{exp: time.Now().Add(tokenLifetime), pinHash: hash}
	return tok, nil
}

// Valid meldet, ob tok ein gültiges Token ist.
func (a *Auth) Valid(tok string) bool {
	if tok == "" {
		return false
	}
	// Ohne lesbaren PIN-Hash gilt kein Token (lieber abmelden als
	// eine geänderte PIN übersehen).
	hash, err := a.st.Setting(pinSettingKey)
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.tokens[tok]
	if !ok {
		return false
	}
	if err != nil || s.pinHash != hash || time.Now().After(s.exp) {
		delete(a.tokens, tok)
		return false
	}
	return true
}

// Logout macht tok ungültig.
func (a *Auth) Logout(tok string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.tokens, tok)
}

// cleanup entfernt abgelaufene Tokens und Sperren.
func (a *Auth) cleanup() {
	hash, err := a.st.Setting(pinSettingKey)
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for t, s := range a.tokens {
		if now.After(s.exp) || (err == nil && s.pinHash != hash) {
			delete(a.tokens, t)
		}
	}
	for ip, f := range a.fails {
		if now.After(f.until) && f.count == 0 {
			delete(a.fails, ip)
		}
	}
}
