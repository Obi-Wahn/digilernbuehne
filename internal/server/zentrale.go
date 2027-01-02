package server

// Anmeldung über die Schulapp-Zentrale.
//
// Startet die Schulapp-Zentrale die DigiLernbühne, gibt sie ihr ein Geheimnis
// mit (Umgebungsvariable ZENTRALE_SCHLUESSEL). Öffnet eine
// Lehrkraft dort „Admin-Bereich“ oder ein Kind die Kachel, hängt die Zentrale
// einen Einmal-Schlüssel hinter das # der Adresse:
//
//	/lehrkraft#zentrale=<base64url(JSON)>.<base64url(HMAC-SHA256)>
//	/schueler#zentrale=…
//
// Die Seite schickt ihn per POST zurück. Gilt er (richtige Unterschrift,
// höchstens 60 Sekunden alt, nur einmal), ist die Lehrkraft mit ihrem Konto
// angemeldet bzw. das Kind kommt mit seinem Namen in die Tafel seiner Klasse.
//
// Ohne Geheimnis gibt es das alles nicht: PIN, Lehrer-Konten, Raumcode und
// frei gewählte Namen funktionieren immer wie bisher. Von den Kindern wird auch
// mit der Zentrale nichts gespeichert, alles liegt nur im Arbeitsspeicher.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/store"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	// Die Umgebungsvariable mit dem Geheimnis: zentraleUmgebung gilt für alle Apps
	// der Zentrale, eine ältere Zentrale kennt nur den früheren Namen.
	zentraleUmgebung        = "ZENTRALE_SCHLUESSEL"
	zentraleUmgebungFrueher = "DIGILERNBUEHNE_ZENTRALE_SCHLUESSEL"
	zentraleApp             = "digilernbuehne"
	zentraleVersion         = 1
	minGeheimnis            = 32
	// maxSchluessel reicht für die Liste einer Klasse mit 60 Kindern.
	maxSchluessel = 16000
	// kindDauer: so lange gilt die Anmeldung eines Kindes (ein Schultag).
	kindDauer = 12 * time.Hour
	// maxKinder begrenzt die Anmeldungen von Kindern im Speicher.
	maxKinder = 5000
	// maxListe begrenzt die Klassenliste in einem Schlüssel.
	maxListe = 100
	// zentralePrefix kennzeichnet Gerätekennungen von Kindern aus der Zentrale.
	zentralePrefix = "z-"
)

// Klasse ist eine Klasse aus der Schulapp-Zentrale.
type Klasse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// schluessel ist der Inhalt eines Einmal-Schlüssels.
type schluessel struct {
	V       int      `json:"v"`
	App     string   `json:"app"`
	Rolle   string   `json:"rolle"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Klassen []Klasse `json:"klassen"`
	// Kinder ist die Klassenliste. Die Zentrale legt sie dem Schlüssel eines
	// Kindes bei („namensliste“ in /api/info) und schickt sie vorab, wenn eine
	// Lehrkraft die DigiLernbühne öffnet („namenslisteVorab“).
	Kinder []listenKind `json:"kinder"`
	An     string       `json:"an"`
	Exp    float64      `json:"exp"`
	N      string       `json:"n"`
}

// listenKind ist ein Kind aus der Klassenliste der Zentrale.
type listenKind struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// klassenliste ist die zuletzt bekommene Liste einer Klasse (nur im Arbeitsspeicher).
type klassenliste struct {
	kinder []listenKind
	exp    time.Time
}

// kind ist ein über die Zentrale angemeldetes Kind (nur im Arbeitsspeicher).
type kind struct {
	id      string // Kennung in der Zentrale, leer bei Klassen ohne Kinderliste
	name    string // leer: Klasse ohne Kinderliste, das Kind tippt seinen Namen
	klasse  Klasse
	exp     time.Time
	clients map[*wsClient]struct{}
}

// zentrale prüft Einmal-Schlüssel und hält die angemeldeten Kinder.
type zentrale struct {
	geheimnis string

	mu      sync.Mutex
	benutzt map[string]time.Time    // Zufallsnummern bis zu ihrem Ablauf
	kinder  map[string]*kind        // Token -> Kind
	listen  map[string]klassenliste // Kennung der Klasse -> Liste
}

func newZentrale(geheimnis string) *zentrale {
	geheimnis = strings.TrimSpace(geheimnis)
	if len(geheimnis) < minGeheimnis {
		geheimnis = ""
	}
	return &zentrale{geheimnis: geheimnis, benutzt: map[string]time.Time{}, kinder: map[string]*kind{}, listen: map[string]klassenliste{}}
}

func (z *zentrale) aktiv() bool { return z != nil && z.geheimnis != "" }

func b64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// pruefen liefert den Inhalt eines gültigen Schlüssels. Jeder gilt nur einmal.
func (z *zentrale) pruefen(text string, jetzt time.Time) (schluessel, bool) {
	var k schluessel
	if !z.aktiv() || len(text) > maxSchluessel {
		return k, false
	}
	teil, sig, ok := strings.Cut(strings.TrimSpace(text), ".")
	if !ok || teil == "" {
		return k, false
	}
	mac := hmac.New(sha256.New, []byte(z.geheimnis))
	mac.Write([]byte(teil))
	got, err := b64(sig)
	if err != nil || !hmac.Equal(mac.Sum(nil), got) {
		return k, false
	}
	roh, err := b64(teil)
	if err != nil || json.Unmarshal(roh, &k) != nil {
		return k, false
	}
	ablauf := time.Unix(int64(k.Exp), 0)
	if k.V != zentraleVersion || k.App != zentraleApp || k.N == "" || ablauf.Before(jetzt) {
		return k, false
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	for n, bis := range z.benutzt {
		if bis.Before(jetzt) {
			delete(z.benutzt, n)
		}
	}
	if _, schon := z.benutzt[k.N]; schon {
		return k, false
	}
	z.benutzt[k.N] = ablauf
	return k, true
}

func neuesToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func sauberKlasse(k Klasse) Klasse {
	return Klasse{ID: strings.TrimSpace(k.ID), Name: cleanName(k.Name)}
}

// kindAnmelden legt die Anmeldung eines Kindes an und liefert ihr Token.
func (z *zentrale) kindAnmelden(id, name string, klasse Klasse, jetzt time.Time) (string, bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	for t, k := range z.kinder {
		if k.exp.Before(jetzt) && len(k.clients) == 0 {
			delete(z.kinder, t)
		}
	}
	z.altesLoeschen(jetzt)
	if len(z.kinder) >= maxKinder {
		return "", false
	}
	tok := neuesToken()
	z.kinder[tok] = &kind{id: id, name: name, klasse: klasse, exp: jetzt.Add(kindDauer), clients: map[*wsClient]struct{}{}}
	return tok, true
}

// kind liefert Name und Klasse zu einem Token.
func (z *zentrale) kind(tok string, jetzt time.Time) (name string, klasse Klasse, ok bool) {
	if z == nil || tok == "" {
		return "", Klasse{}, false
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	k := z.kinder[tok]
	if k == nil || k.exp.Before(jetzt) {
		return "", Klasse{}, false
	}
	return k.name, k.klasse, true
}

// clientID liefert die Gerätekennung, unter der ein Kind in der Tafel raum
// läuft, oder "" ohne Kennung aus der Zentrale. Sie ist je Tafel anders und
// verrät die Kennung der Zentrale nicht.
func (z *zentrale) clientID(tok, raum string) string {
	z.mu.Lock()
	defer z.mu.Unlock()
	k := z.kinder[tok]
	if k == nil || k.id == "" {
		return ""
	}
	return z.geraet(raum, k.klasse.ID, k.id)
}

func (z *zentrale) geraet(raum, klasse, id string) string {
	mac := hmac.New(sha256.New, []byte(z.geheimnis))
	mac.Write([]byte("geraet\x00" + raum + "\x00" + klasse + "\x00" + id))
	return zentralePrefix + hex.EncodeToString(mac.Sum(nil))[:32]
}

func (z *zentrale) altesLoeschen(jetzt time.Time) {
	for id, l := range z.listen {
		if l.exp.Before(jetzt) {
			delete(z.listen, id)
		}
	}
}

// listeMerken hebt eine Klassenliste auf. Sie kommt meist an, bevor die
// Lehrkraft die Tafel öffnet.
func (z *zentrale) listeMerken(klasse string, kinder []listenKind, jetzt time.Time) {
	var l []listenKind
	for _, k := range kinder {
		k.ID, k.Name = strings.TrimSpace(k.ID), cleanName(k.Name)
		if k.ID != "" && k.Name != "" && len(l) < maxListe {
			l = append(l, k)
		}
	}
	if len(l) == 0 {
		return
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	z.listen[klasse] = klassenliste{l, jetzt.Add(kindDauer)}
}

// liste liefert die Kinder einer Klasse mit den Gerätekennungen, unter denen
// sie in der Tafel raum laufen würden.
func (z *zentrale) liste(raum, klasse string, jetzt time.Time) []tools.Student {
	z.mu.Lock()
	defer z.mu.Unlock()
	l := z.listen[klasse]
	if l.exp.Before(jetzt) {
		return nil
	}
	out := make([]tools.Student, len(l.kinder))
	for i, k := range l.kinder {
		out[i] = tools.Student{ClientID: z.geraet(raum, klasse, k.ID), Name: k.Name}
	}
	return out
}

// verbunden merkt sich das Gerät eines Kindes, damit „Alle abmelden“ es trennt.
func (z *zentrale) verbunden(tok string, c *wsClient, an bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if k := z.kinder[tok]; k != nil {
		if an {
			k.clients[c] = struct{}{}
		} else {
			delete(k.clients, c)
		}
	}
}

// abmelden beendet die Anmeldungen aller Kinder der Klassen und liefert ihre
// verbundenen Geräte.
func (z *zentrale) abmelden(klassen []Klasse) []*wsClient {
	ids := map[string]bool{}
	for _, k := range klassen {
		ids[strings.TrimSpace(k.ID)] = true
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	for id := range ids {
		delete(z.listen, id)
	}
	var out []*wsClient
	for t, k := range z.kinder {
		if ids[k.klasse.ID] {
			for c := range k.clients {
				out = append(out, c)
			}
			delete(z.kinder, t)
		}
	}
	return out
}

// ---- HTTP ----

func (s *Server) zentraleRoutes() {
	s.mux.HandleFunc("GET /api/info", s.handleInfo)
	s.mux.HandleFunc("POST /api/zentrale/anmelden", s.handleZentraleLehrkraft)
	s.mux.HandleFunc("POST /api/zentrale/schueler", s.handleZentraleKind)
	s.mux.HandleFunc("POST /api/zentrale/klassenliste", s.handleZentraleListe)
	s.mux.HandleFunc("GET /api/zentrale/tafeln", s.handleZentraleTafeln)
	s.mux.HandleFunc("POST /api/zentrale/abmelden", s.handleZentraleAbmelden)
	s.mux.HandleFunc("POST /api/zentrale/konto", s.handleZentraleKonto)
}

// ZentraleGeheimnis liest das Geheimnis der Zentrale aus der Umgebung ("" ohne Zentrale).
func ZentraleGeheimnis() string {
	if geheim := strings.TrimSpace(os.Getenv(zentraleUmgebung)); geheim != "" {
		return geheim
	}
	return strings.TrimSpace(os.Getenv(zentraleUmgebungFrueher))
}

// handleInfo sagt der Zentrale, ob und wohin sie Einmal-Schlüssel schicken kann.
func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"app": zentraleApp, "zentrale": zentraleVersion,
		"zentraleAktiv": s.zentrale.aktiv(), "version": s.cfg.Version,
		"anmeldung": map[string]any{"lehrkraft": "/lehrkraft", "schueler": "/schueler", "namensliste": true,
			"namenslisteVorab": true}})
}

// zentraleSchluessel liest den Schlüssel aus der Anfrage. Ohne gültigen
// Schlüssel antwortet es selbst (410).
func (s *Server) zentraleSchluessel(w http.ResponseWriter, r *http.Request) (schluessel, bool) {
	var p struct {
		Key string `json:"key"`
	}
	// Mit Klassenliste ist ein Schlüssel größer als andere Anfragen.
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSchluessel+200)).Decode(&p) != nil {
		writeError(w, http.StatusBadRequest, "ungültige Anfrage")
		return schluessel{}, false
	}
	k, ok := s.zentrale.pruefen(p.Key, time.Now())
	if !ok {
		writeJSON(w, http.StatusGone, map[string]string{"error": "Der Schlüssel der Zentrale gilt nicht (mehr). Bitte in der Zentrale noch einmal öffnen."})
	}
	return k, ok
}

func (s *Server) handleZentraleLehrkraft(w http.ResponseWriter, r *http.Request) {
	k, ok := s.zentraleSchluessel(w, r)
	if !ok {
		return
	}
	if k.Rolle != "admin" && k.Rolle != "lehrkraft" {
		writeError(w, http.StatusBadRequest, "dieser Schlüssel ist nicht für Lehrkräfte")
		return
	}
	acc, err := s.auth.st.ZentraleAccount(k.ID, k.Name, k.Rolle == "admin")
	if err != nil {
		accountError(w, err)
		return
	}
	klassen := make([]Klasse, 0, len(k.Klassen))
	for _, kl := range k.Klassen {
		if kl = sauberKlasse(kl); kl.ID != "" && len(klassen) < 200 {
			klassen = append(klassen, kl)
		}
	}
	log.Printf("Anmeldung über die Zentrale: %s", acc.Name)
	writeJSON(w, http.StatusOK, map[string]string{"token": s.auth.IssueZentrale(acc.ID, klassen)})
}

// tafelnDerKlasse beschreibt die laufenden Tafeln einer Klasse für ein Kind.
func (s *Server) tafelnDerKlasse(id string) []map[string]any {
	out := []map[string]any{}
	for _, rm := range s.hub.ForKlasse(id) {
		lehrkraft := ""
		if owner := rm.Owner(); owner != 0 {
			if acc, err := s.auth.st.Account(owner); err == nil {
				lehrkraft = acc.Name
			}
		}
		out = append(out, map[string]any{"code": rm.Code, "lehrkraft": lehrkraft, "created": rm.Created().UnixMilli()})
	}
	return out
}

func (s *Server) handleZentraleKind(w http.ResponseWriter, r *http.Request) {
	k, ok := s.zentraleSchluessel(w, r)
	if !ok {
		return
	}
	if (k.Rolle != "kind" && k.Rolle != "klasse") || len(k.Klassen) != 1 {
		writeError(w, http.StatusBadRequest, "dieser Schlüssel ist nicht für Schüler")
		return
	}
	klasse := sauberKlasse(k.Klassen[0])
	id, name := "", ""
	if k.Rolle == "kind" {
		id, name = strings.TrimSpace(k.ID), cleanName(k.Name)
	}
	if klasse.ID == "" || (k.Rolle == "kind" && name == "") {
		writeError(w, http.StatusBadRequest, "im Schlüssel fehlt die Klasse oder der Name")
		return
	}
	tok, ok := s.zentrale.kindAnmelden(id, name, klasse, time.Now())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, errBusy)
		return
	}
	if k.Rolle == "kind" {
		s.listeUebernehmen(klasse.ID, k.Kinder)
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "name": name, "klasse": klasse,
		"tafeln": s.tafelnDerKlasse(klasse.ID)})
}

// listeUebernehmen merkt sich eine Klassenliste und gibt sie an die laufenden
// Tafeln der Klasse weiter.
func (s *Server) listeUebernehmen(klasse string, kinder []listenKind) {
	s.zentrale.listeMerken(klasse, kinder, time.Now())
	for _, rm := range s.hub.ForKlasse(klasse) {
		rm.SetRoster(s.zentrale.liste(rm.Code, klasse, time.Now()))
	}
}

// handleZentraleListe: Öffnet eine Lehrkraft die DigiLernbühne, schickt die
// Zentrale kurz vorher die Listen ihrer Klassen, je Klasse eine Anfrage. So
// lassen sich Sitzplan und Gruppen vorbereiten, bevor ein Kind da ist.
func (s *Server) handleZentraleListe(w http.ResponseWriter, r *http.Request) {
	k, ok := s.zentraleSchluessel(w, r)
	if !ok {
		return
	}
	if k.Rolle != "klassenliste" || len(k.Klassen) != 1 || strings.TrimSpace(k.Klassen[0].ID) == "" {
		writeError(w, http.StatusBadRequest, "falscher Schlüssel")
		return
	}
	s.listeUebernehmen(strings.TrimSpace(k.Klassen[0].ID), k.Kinder)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleZentraleTafeln: Die Seite eines wartenden Kindes fragt hier nach, ob
// eine Tafel seiner Klasse läuft.
func (s *Server) handleZentraleTafeln(w http.ResponseWriter, r *http.Request) {
	name, klasse, ok := s.zentrale.kind(bearer(r), time.Now())
	if !ok {
		writeError(w, http.StatusUnauthorized, "bitte in der Zentrale neu öffnen")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "klasse": klasse, "tafeln": s.tafelnDerKlasse(klasse.ID)})
}

// handleZentraleAbmelden: „Alle abmelden“ in der Zentrale trennt die Kinder
// dieser Klassen. Lehrkräfte und Tafeln laufen weiter.
func (s *Server) handleZentraleAbmelden(w http.ResponseWriter, r *http.Request) {
	k, ok := s.zentraleSchluessel(w, r)
	if !ok {
		return
	}
	if k.Rolle != "abmelden" {
		writeError(w, http.StatusBadRequest, "falscher Schlüssel")
		return
	}
	msg := mustMarshal(map[string]any{"type": "error", "fatal": true, "message": "Du wurdest abgemeldet."})
	for _, c := range s.zentrale.abmelden(k.Klassen) {
		c.left.Store(true)
		c.End(msg)
	}
	// Auch wer gerade keine Verbindung hat, soll nicht in der Liste bleiben.
	for _, kl := range k.Klassen {
		for _, rm := range s.hub.ForKlasse(strings.TrimSpace(kl.ID)) {
			rm.SetRoster(nil)
			rm.ForgetAway(zentralePrefix)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleZentraleKonto: Ein Konto wurde in der Zentrale gelöscht. Seine
// Vorlagen und Verläufe gehen an das Konto „an“ (den Admin), seine Tafeln enden.
func (s *Server) handleZentraleKonto(w http.ResponseWriter, r *http.Request) {
	k, ok := s.zentraleSchluessel(w, r)
	if !ok {
		return
	}
	alt, neu := strings.TrimSpace(k.ID), strings.TrimSpace(k.An)
	if k.Rolle != "konto-uebergeben" || alt == "" || neu == "" || alt == neu {
		writeJSON(w, http.StatusBadRequest, map[string]string{"fehler": "Falsche Angaben."})
		return
	}
	from, vorlagen, verlaeufe, err := s.auth.st.HandOverZentrale(alt, neu, "")
	if err != nil {
		if errors.Is(err, store.ErrZentraleID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"fehler": err.Error()})
			return
		}
		accountError(w, err)
		return
	}
	if from.ID != 0 && !from.Admin {
		s.hub.EndOwned(from.ID)
	}
	s.dropRevoked()
	if from.ID != 0 {
		log.Printf("Konto %s in der Zentrale gelöscht: %d Vorlagen, %d Verläufe übergeben", from.Name, vorlagen, verlaeufe)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "vorlagen": vorlagen, "verlaeufe": verlaeufe})
}

// klasseFuerTafel prüft eine gewählte Klasse gegen die Klassen der Anmeldung.
func (s *Server) klasseFuerTafel(tok, id string) (Klasse, bool) {
	for _, k := range s.auth.Klassen(tok) {
		if k.ID == id {
			return k, true
		}
	}
	return Klasse{}, false
}
