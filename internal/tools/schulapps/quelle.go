// Package schulapps zeigt die Schul-Apps der Zentrale (der Schulapp-Zentrale
// im Schulnetz) als Kacheln mit Symbol und Namen. Ein Klick auf eine Kachel
// öffnet die App in einem neuen Tab, eingebettet wird nichts.
//
// Die App-Liste holt der Server der DigiLernbühne selbst von der
// öffentlichen Startseiten-Schnittstelle der Zentrale (GET /api/startseite),
// dieselbe, die auch die Startseite der Zentrale für die Klasse nutzt. Dabei
// wird nichts an die Zentrale geschickt außer der Anfrage selbst. Es werden
// nur die Apps gezeigt, die die Zentrale für Schüler freigegeben hat und die
// gerade laufen.
package schulapps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// SettingKey ist der Schlüssel der Zentrale-Adresse in der Datenbank.
const SettingKey = "zentrale_adresse"

// StandardPort ist der Port der Zentrale, wenn keiner angegeben ist.
const StandardPort = "8000"

const (
	apiPath      = "/api/startseite"
	maxBody      = 1 << 20
	maxApps      = 60
	maxNameLen   = 60
	maxSymbolLen = 8
	maxDescLen   = 160
	maxURLLen    = 2000
	// Intervall ist der Abstand, in dem der Server die Liste neu holt.
	Intervall = 20 * time.Second
	timeout   = 5 * time.Second
)

// Settings speichert die Adresse der Zentrale dauerhaft (store.Store).
type Settings interface {
	Setting(key string) (string, error)
	SetSetting(key, value string) error
}

// App ist eine Schul-App, wie sie die Kacheln zeigen.
type App struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Symbol      string `json:"symbol"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Ready       bool   `json:"ready"`
}

// Status beschreibt den letzten Abruf für die Lehrkraft.
type Status struct {
	Address string `json:"address"`
	// OK ist wahr, wenn der letzte Abruf geklappt hat.
	OK bool `json:"ok"`
	// Error ist eine verständliche Fehlermeldung, sonst leer.
	Error string `json:"error"`
	// Name ist der Name der Zentrale (z. B. „Schulapp-Zentrale“).
	Name string `json:"name"`
	// Checked ist der Zeitpunkt des letzten Abrufs (Unix-Millisekunden).
	Checked int64 `json:"checked"`
	// Loading ist wahr, solange ein Abruf läuft.
	Loading bool `json:"loading"`
}

// Quelle holt die App-Liste von der Zentrale und hält sie für alle Räume
// bereit. Sie ist für alle Räume dieselbe und eigenständig synchronisiert,
// weil sie außerhalb der Raumsperren im Hintergrund läuft.
type Quelle struct {
	settings Settings
	client   *http.Client

	mu       sync.Mutex
	address  string
	apps     []App
	status   Status
	onChange func()
	wake     chan struct{}
	// checked und asked: letzter Abruf und letzte Nachfrage von Check.
	checked, asked time.Time
}

// NewQuelle legt eine Quelle an und liest die gespeicherte Adresse.
// settings darf nil sein (dann wird nichts gespeichert, z. B. in Tests).
func NewQuelle(settings Settings) *Quelle {
	q := &Quelle{
		settings: settings,
		client: &http.Client{
			Timeout: timeout,
			// Die Zentrale leitet die Startseiten-Schnittstelle nicht um;
			// Umleitungen werden daher nicht verfolgt.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			// Kein Proxy: Die Zentrale steht im Schulnetz.
			Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: timeout}).DialContext},
		},
		wake: make(chan struct{}, 1),
	}
	if settings != nil {
		if a, err := settings.Setting(SettingKey); err == nil {
			q.address = a
		}
	}
	q.status.Address = q.address
	return q
}

// OnChange legt fest, was nach jeder Änderung der Liste oder des Status
// passiert (z. B. alle Räume mit dem Werkzeug neu verschicken). Die Funktion
// wird ohne Sperre der Quelle aufgerufen.
func (q *Quelle) OnChange(f func()) {
	q.mu.Lock()
	q.onChange = f
	q.mu.Unlock()
}

// NormalizeAddress prüft eine eingegebene Adresse der Zentrale. Ohne
// Protokoll wird http:// ergänzt (die Zentrale läuft im Schulnetz ohne
// Verschlüsselung), ohne Port der Standardport 8000. Ein Pfad wird
// ignoriert. Eine leere Eingabe ist erlaubt und schaltet den Abruf ab.
func NormalizeAddress(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 300 || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return "", errors.New("Das ist keine gültige Adresse.")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("Das ist keine gültige Adresse.")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("Nur Adressen mit http:// oder https:// sind möglich.")
	}
	if u.User != nil {
		return "", errors.New("Benutzername oder Passwort gehören nicht in die Adresse.")
	}
	host := u.Hostname()
	if host == "" {
		return "", errors.New("In der Adresse fehlt der Rechner, z. B. zentrale.local:8000.")
	}
	host = strings.ToLower(host)
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := u.Port()
	if port == "" && scheme == "http" {
		port = StandardPort
	}
	out := scheme + "://" + host
	if port != "" {
		out += ":" + port
	}
	return out, nil
}

// SetAddress speichert eine neue Adresse und holt die Liste sofort neu.
func (q *Quelle) SetAddress(raw string) error {
	addr, err := NormalizeAddress(raw)
	if err != nil {
		return err
	}
	if q.settings != nil {
		if err := q.settings.SetSetting(SettingKey, addr); err != nil {
			return errors.New("Die Adresse konnte nicht gespeichert werden.")
		}
	}
	q.mu.Lock()
	q.address = addr
	q.apps = nil
	q.checked, q.asked = time.Time{}, time.Now()
	q.status = Status{Address: addr, Loading: addr != ""}
	q.mu.Unlock()
	q.Refresh()
	return nil
}

// Refresh stößt einen Abruf an, ohne darauf zu warten.
func (q *Quelle) Refresh() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Snapshot liefert die aktuelle Liste und den Status.
func (q *Quelle) Snapshot() ([]App, Status) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.apps, q.status
}

// Check liefert den Status und die Zahl der Apps für die Statusanzeige. Ist
// der letzte Abruf älter als Intervall (weil keine Tafel das Werkzeug
// benutzt), stößt es einen neuen an. Ein deutlich älteres Ergebnis gilt als
// überholt; dann ist Loading wahr, bis das neue da ist.
func (q *Quelle) Check() (Status, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	st, now := q.status, time.Now()
	if q.address == "" {
		return st, 0
	}
	if now.Sub(q.checked) >= Intervall && now.Sub(q.asked) >= Intervall {
		q.asked = now
		q.Refresh()
	}
	if now.Sub(q.checked) >= 2*Intervall {
		st = Status{Address: q.address, Loading: true}
	}
	return st, len(q.apps)
}

// Run holt die Liste regelmäßig, bis ctx endet. Ohne eingetragene Adresse
// wird nichts abgerufen. used meldet, ob gerade irgendein Raum das Werkzeug
// benutzt; nur dann wird regelmäßig gefragt (nil heißt: immer).
func (q *Quelle) Run(ctx context.Context, used func() bool) {
	t := time.NewTicker(Intervall)
	defer t.Stop()
	q.fetch(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		case <-t.C:
			if used != nil && !used() {
				continue
			}
		}
		q.fetch(ctx)
	}
}

func (q *Quelle) fetch(ctx context.Context) {
	q.mu.Lock()
	addr := q.address
	q.mu.Unlock()
	if addr == "" {
		q.set(addr, nil, Status{})
		return
	}
	apps, name, err := q.load(ctx, addr)
	st := Status{Address: addr, OK: err == nil, Name: name, Checked: time.Now().UnixMilli()}
	if err != nil {
		st.Error = err.Error()
	}
	q.set(addr, apps, st)
}

// set übernimmt ein Ergebnis, wenn die Adresse inzwischen nicht geändert
// wurde, und meldet Änderungen weiter.
func (q *Quelle) set(addr string, apps []App, st Status) {
	q.mu.Lock()
	if q.address != addr {
		q.mu.Unlock()
		return
	}
	st.Address = addr
	changed := !sameApps(q.apps, apps) || q.status.OK != st.OK || q.status.Error != st.Error ||
		q.status.Name != st.Name || q.status.Loading != st.Loading
	q.apps, q.status = apps, st
	q.checked = time.Now()
	f := q.onChange
	q.mu.Unlock()
	if changed && f != nil {
		f()
	}
}

func sameApps(a, b []App) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// antwort ist der Teil der Startseiten-Antwort der Zentrale, den die
// DigiLernbühne braucht.
type antwort struct {
	Name    string  `json:"name"`
	Adresse *string `json:"adresse"`
	Apps    []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Symbol       string `json:"symbol"`
		Beschreibung string `json:"beschreibung"`
		URL          string `json:"url"`
		Bereit       bool   `json:"bereit"`
	} `json:"apps"`
}

func (q *Quelle) load(ctx context.Context, addr string) ([]App, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr+apiPath, nil)
	if err != nil {
		return nil, "", errors.New("Das ist keine gültige Adresse.")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "DigiLernbuehne")
	res, err := q.client.Do(req)
	if err != nil {
		return nil, "", errors.New("Die Zentrale ist unter dieser Adresse nicht erreichbar. Läuft sie, und stimmen Rechner und Port?")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("Unter dieser Adresse antwortet keine Zentrale (Fehler %d).", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return nil, "", errors.New("Die Antwort der Zentrale war unvollständig oder zu groß.")
	}
	var a antwort
	if err := json.Unmarshal(body, &a); err != nil || a.Apps == nil {
		return nil, "", errors.New("Unter dieser Adresse antwortet keine Zentrale.")
	}
	base, _ := url.Parse(addr)
	// Läuft die Zentrale auf demselben Rechner und ist als localhost
	// eingetragen, wären die App-Adressen auf jedem Schülergerät falsch.
	// Dann gilt die Adresse, die die Zentrale selbst fürs Schulnetz meldet.
	var lan *url.URL
	if isLoopback(base.Hostname()) && a.Adresse != nil && *a.Adresse != "" {
		if u, err := url.Parse(*a.Adresse); err == nil && u.Hostname() != "" && !isLoopback(u.Hostname()) {
			lan = u
		}
	}
	apps := make([]App, 0, len(a.Apps))
	seen := map[string]bool{}
	for _, in := range a.Apps {
		if len(apps) >= maxApps {
			break
		}
		name := clean(in.Name, maxNameLen)
		addr := appURL(base, lan, in.URL)
		if name == "" || addr == "" {
			continue
		}
		id := clean(in.ID, 40)
		if id == "" || seen[id] {
			id = fmt.Sprintf("app-%d", len(apps)+1)
		}
		seen[id] = true
		apps = append(apps, App{
			ID:          id,
			Name:        name,
			Symbol:      symbol(in.Symbol),
			Description: clean(in.Beschreibung, maxDescLen),
			URL:         addr,
			Ready:       in.Bereit,
		})
	}
	return apps, clean(a.Name, maxNameLen), nil
}

// appURL macht aus der Adresse einer App eine vollständige http(s)-Adresse.
// Relative Adressen (Apps, die die Zentrale selbst ausliefert) gelten
// relativ zur Zentrale. Andere Protokolle werden verworfen.
func appURL(base, lan *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLen {
		return ""
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u := base.ResolveReference(ref)
	if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ""
	}
	if lan != nil && isLoopback(u.Hostname()) {
		if p := u.Port(); p != "" {
			u.Host = net.JoinHostPort(lan.Hostname(), p)
		} else {
			u.Host = lan.Hostname()
		}
	}
	return u.String()
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

// clean entfernt Steuerzeichen, fasst Leerraum zusammen und kürzt auf max
// Zeichen.
func clean(s string, max int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}

// symbol übernimmt das Symbol der App (meist ein Emoji) nur, wenn es kurz
// ist; sonst zeigt die Kachel den Anfangsbuchstaben.
func symbol(s string) string {
	s = clean(s, 1000)
	if utf8.RuneCountInString(s) > maxSymbolLen {
		return ""
	}
	return s
}
