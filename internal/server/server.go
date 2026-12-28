// Package server stellt HTTP-Seiten, die kleine JSON-API und die
// WebSocket-Verbindung bereit.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/obi-wahn/digilernbuehne/internal/demo"
	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/schulapps"
)

// Config enthält die Einstellungen des Servers.
type Config struct {
	// PublicURL überschreibt die Adresse, die in QR-Code und Beitrittslink
	// verwendet wird, z. B. "http://tafel.local:8080".
	PublicURL string
	// MaxConns ist die Höchstzahl gleichzeitiger Verbindungen (0 = Standard).
	MaxConns int
	// Version ist die Programmversion für die Statusanzeige.
	Version string
	// Apps ist die Verbindung zur Zentrale (nil = keine).
	Apps *schulapps.Quelle
}

// Server ist der HTTP-Server der DigiLernbühne.
type Server struct {
	cfg      Config
	hub      *room.Hub
	displays *displays
	auth     *Auth
	static   fs.FS
	mux      *http.ServeMux
	// roomFails bremst das Ausprobieren von Raumcodes (nach IP).
	roomFails *limiter
	conns     *connLimiter
	started   time.Time
}

// Fehlversuchs-Bremse für Raumcodes: Nach roomMaxFails falschen Codes
// innerhalb von roomFailWindow ist eine Adresse für roomLock gesperrt.
// Großzügig genug für Tippfehler einer ganzen Klasse hinter einer Adresse.
const (
	roomMaxFails   = 20
	roomFailWindow = 10 * time.Minute
	roomLock       = time.Minute
)

// errTooManyCodes ist die Meldung bei gesperrter Adresse.
const errTooManyCodes = "Zu viele falsche Raumcodes von diesem Gerät. Bitte eine Minute warten."

// lookupRoom sucht den Raum zu code und zählt unbekannte Codes als
// Fehlversuch der Adresse von r. blocked meldet eine gesperrte Adresse;
// dann wird gar nicht erst gesucht.
func (s *Server) lookupRoom(r *http.Request, code string) (rm *room.Room, ok, blocked bool) {
	ip := clientIP(r)
	if s.roomFails.Blocked(ip) {
		return nil, false, true
	}
	if rm, ok = s.hub.Get(code); !ok {
		s.roomFails.Fail(ip)
	}
	return rm, ok, false
}

// roomFromPath ist lookupRoom für Abrufe mit dem Raumcode im Pfad. Bei
// unbekanntem Raum oder gesperrter Adresse antwortet es selbst.
func (s *Server) roomFromPath(w http.ResponseWriter, r *http.Request, code string) (*room.Room, bool) {
	rm, ok, blocked := s.lookupRoom(r, code)
	if blocked {
		http.Error(w, errTooManyCodes, http.StatusTooManyRequests)
		return nil, false
	}
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	return rm, true
}

// New legt den Server an. static enthält die Dateien aus web/static.
func New(cfg Config, hub *room.Hub, auth *Auth, static fs.FS) *Server {
	s := &Server{cfg: cfg, hub: hub, displays: newDisplays(), auth: auth, static: static, mux: http.NewServeMux(),
		roomFails: newLimiter(roomMaxFails, roomFailWindow, roomLock, maxTrackedIPs),
		conns:     newConnLimiter(cfg.MaxConns),
		started:   time.Now()}
	s.routes()
	return s
}

// Housekeeping räumt regelmäßig verwaiste Räume und Tokens auf.
func (s *Server) Housekeeping(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.hub.Cleanup(2 * time.Hour)
			s.auth.cleanup()
			s.roomFails.Cleanup()
			s.conns.Cleanup()
		}
	}
}

func (s *Server) routes() {
	files := http.FileServerFS(s.static)
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, s.static, name)
		}
	}
	s.mux.HandleFunc("GET /{$}", page("index.html"))
	s.mux.HandleFunc("GET /tafel", page("tafel.html"))
	s.mux.HandleFunc("GET /lehrkraft", page("lehrkraft.html"))
	s.mux.HandleFunc("GET /schueler", page("schueler.html"))
	s.mux.Handle("GET /css/", files)
	s.mux.Handle("GET /js/", files)
	s.mux.Handle("GET /hintergruende/", files)
	s.mux.Handle("GET /tools/", files)
	s.mux.Handle("GET /vendor/", files) // PDF.js (beim Bauen geholt)

	s.mux.HandleFunc("POST /api/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/rooms", s.handleRooms)
	s.mux.HandleFunc("POST /api/rooms", s.handleCreateRoom)
	s.mux.HandleFunc("DELETE /api/rooms/{code}", s.handleEndRoom)
	s.mux.HandleFunc("POST /api/rooms/{code}/hintergrund", s.handleUploadBackground)
	s.mux.HandleFunc("GET /api/rooms/{code}/hintergrund", s.handleBackground)
	s.mux.HandleFunc("GET /api/rooms/{code}/phasen/{id}", s.handlePhasePreview)
	s.mux.HandleFunc("POST /api/rooms/{code}/werkzeuge/{tool}", s.handleToolUpload)
	s.mux.HandleFunc("GET /api/rooms/{code}/werkzeuge/{tool}/{name}", s.handleToolFile)
	s.collectionRoutes()
	s.mux.HandleFunc("GET /api/displays", s.handleDisplays)
	s.mux.HandleFunc("POST /api/displays/{code}", s.handleAssignDisplay)
	s.mux.HandleFunc("GET /api/status", s.handleStatus)
	s.mux.HandleFunc("GET /qr.png", s.handleQR)
	s.mux.HandleFunc("GET /ws", s.handleWS)
}

// ServeHTTP setzt Sicherheits-Header und leitet an die Routen weiter.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	// Nur eigene Ressourcen: keine CDNs, keine externen Schriften, kein Tracking.
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; "+
		"connect-src "+connectSrc(r.Host)+"; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	s.mux.ServeHTTP(w, r)
}

// connectSrc erlaubt Verbindungen nur zum eigenen Server. 'self' deckt
// ws:// und wss:// zum selben Host erst ab Safari 15.5 ab, deshalb steht der
// Host zusätzlich ausdrücklich da. Er kommt aus dem Host-Header der Anfrage
// und wird nur übernommen, wenn er wie ein Hostname oder eine IP-Adresse mit
// optionalem Port aussieht. So kann ein gefälschter Header keine weiteren
// Quellen oder Direktiven in die CSP schreiben.
func connectSrc(host string) string {
	if !cspHostOK(host) {
		return "'self'"
	}
	return "'self' ws://" + host + " wss://" + host
}

func cspHostOK(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	name, port := host, ""
	if h, p, err := net.SplitHostPort(host); err == nil {
		name, port = h, p
		if port == "" {
			return false
		}
		for _, c := range port {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	if port == "" && strings.HasPrefix(name, "[") && strings.HasSuffix(name, "]") {
		name = name[1 : len(name)-1]
	}
	if strings.HasPrefix(host, "[") || strings.Contains(name, ":") {
		// IPv6-Adresse, im Host-Header immer in eckigen Klammern.
		return strings.HasPrefix(host, "[") && strings.Contains(name, ":") && net.ParseIP(name) != nil
	}
	if name == "" {
		return false
	}
	for _, c := range name {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var p struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	tok, err := s.auth.Login(clientIP(r), p.PIN)
	switch err {
	case nil:
		writeJSON(w, http.StatusOK, map[string]string{"token": tok})
	case ErrWrongPIN:
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
	case ErrLocked:
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": err.Error()})
	default:
		log.Printf("Anmeldung: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "interner Fehler"})
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.Logout(bearer(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRooms(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": s.hub.List()})
}

// handleCreateRoom legt für die Lehrkraft eine neue Tafel (einen Raum) an.
// Die Tafel-Ansicht öffnet sie anschließend per Link oder Raumcode. Mit
// {"vorlage": id} startet die Tafel mit einer Unterrichtsvorlage, mit
// {"verlauf": id} mit einem Unterrichtsverlauf, mit {"demo": true} wird es
// eine Demo-Tafel mit erfundener Klasse.
func (s *Server) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	var p struct {
		Vorlage int64 `json:"vorlage"`
		Verlauf int64 `json:"verlauf"`
		Demo    bool  `json:"demo"`
	}
	if body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024)); err != nil || (len(body) > 0 && json.Unmarshal(body, &p) != nil) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	var sh *shelf
	var id int64
	switch {
	case p.Verlauf != 0:
		sh, id = flows, p.Verlauf
	case p.Vorlage != 0:
		sh, id = templates, p.Vorlage
	}
	var rm *room.Room
	var demoHints []string
	if p.Demo {
		sh = nil
		rm, demoHints = demo.Start(s.hub)
	} else {
		rm = s.hub.Create()
	}
	if rm == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Es laufen schon zu viele Tafeln. Bitte zuerst eine beenden, die nicht mehr gebraucht wird."})
		return
	}
	out := map[string]any{
		"code":     rm.Code,
		"boardUrl": s.boardURL(r, rm.Code),
		"joinUrl":  s.joinURL(r, rm.Code),
	}
	if len(demoHints) > 0 {
		out["hinweise"] = demoHints
	}
	if sh != nil {
		hints, loadErr, err := s.apply(sh, id, rm)
		if loadErr != nil {
			s.hub.End(rm.Code)
			sh.fail(w, loadErr)
			return
		}
		if err != nil {
			hints = []string{err.Error()}
		}
		if hints == nil {
			hints = []string{}
		}
		out["hinweise"] = hints
	}
	writeJSON(w, http.StatusCreated, out)
}

// handleEndRoom beendet eine Tafel. Die Anzeige zeigt danach wieder Datum
// und Uhrzeit.
func (s *Server) handleEndRoom(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	if !s.hub.End(r.PathValue("code")) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diese Tafel gibt es nicht (mehr)"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUploadBackground nimmt ein Hintergrundbild für die Bühne entgegen
// (nur Lehrkraft). Es bleibt im Arbeitsspeicher, solange die Tafel läuft.
func (s *Server) handleUploadBackground(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	rm, ok := s.hub.Get(r.PathValue("code"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diese Tafel gibt es nicht (mehr)"})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, room.MaxBackgroundImage+1))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "das Bild ist zu groß (höchstens 3 MB)"})
		return
	}
	if err := s.hub.SetBackgroundImage(rm, data); err != nil {
		writeJSON(w, uploadStatus(err), map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBackground liefert das Hintergrundbild eines Raums an Tafel und
// Lehrkraft (beide kennen den Raumcode).
func (s *Server) handleBackground(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.roomFromPath(w, r, r.PathValue("code"))
	if !ok {
		return
	}
	version, _ := strconv.ParseInt(r.URL.Query().Get("v"), 10, 64)
	data, mime, ok := rm.BackgroundImage(version)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Content-Disposition", "inline")
	w.Write(data)
}

// handleToolUpload nimmt eine Datei für ein Werkzeug entgegen, z. B. ein
// Bild (nur Lehrkraft). Sie bleibt im Arbeitsspeicher, solange die Tafel läuft.
func (s *Server) handleToolUpload(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	rm, ok := s.hub.Get(r.PathValue("code"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diese Tafel gibt es nicht (mehr)"})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, tools.MaxUpload+1))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": fmt.Sprintf("die Datei ist zu groß (höchstens %d MB)", tools.MaxUpload>>20)})
		return
	}
	q := r.URL.Query()
	up := tools.Upload{Data: data, Name: q.Get("name"), Kind: q.Get("art")}
	if up.Kind != tools.KindDefault && up.Kind != tools.KindDownload && up.Kind != tools.KindElement {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unbekannte Art der Datei"})
		return
	}
	stand, _ := strconv.ParseInt(q.Get("stand"), 10, 64)
	if err := s.hub.Upload(rm, r.PathValue("tool"), stand, up); err != nil {
		writeJSON(w, uploadStatus(err), map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// uploadStatus liefert den HTTP-Status für einen abgelehnten Upload.
func uploadStatus(err error) int {
	if errors.Is(err, room.ErrStorageFull) {
		return http.StatusInsufficientStorage
	}
	return http.StatusBadRequest
}

// handleToolFile liefert eine Datei eines Werkzeugs an Tafel, Lehrkraft und
// Schüler. Der Name ist zufällig und steht nur in den Ansichten, die die
// Datei zeigen dürfen.
func (s *Server) handleToolFile(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.roomFromPath(w, r, r.PathValue("code"))
	if !ok {
		return
	}
	f, ok := rm.ToolFile(r.PathValue("tool"), r.PathValue("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", f.Mime)
	if f.Name != "" {
		// Dateien zum Herunterladen: nie im Browser öffnen, sondern speichern.
		// Der Name kann sich ändern (Umbenennen), daher nicht lange cachen.
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	} else {
		// Der Inhalt unter einem Namen ändert sich nie.
		w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
		w.Header().Set("Content-Disposition", "inline")
	}
	w.Write(f.Data)
}

func (s *Server) handleDisplays(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"displays": s.displays.list()})
}

// handleAssignDisplay schickt eine Tafel (einen Raum) auf eine wartende
// Anzeige.
func (s *Server) handleAssignDisplay(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return
	}
	var p struct {
		Room string `json:"room"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	rm, ok := s.hub.Get(p.Room)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diese Tafel gibt es nicht (mehr)"})
		return
	}
	if err := s.displays.assign(r.PathValue("code"), rm.Code); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// baseURL liefert die Adresse, unter der andere Geräte den Server erreichen.
func (s *Server) baseURL(r *http.Request) string {
	base := s.cfg.PublicURL
	if base == "" {
		base = "http://" + publicHost(r.Host)
	}
	return strings.TrimRight(base, "/")
}

// joinURL liefert den Link, mit dem Schüler einem Raum beitreten.
func (s *Server) joinURL(r *http.Request, code string) string {
	return s.baseURL(r) + "/schueler?raum=" + url.QueryEscape(code)
}

// boardURL liefert den Link, mit dem ein Anzeigegerät die Tafel eines
// Raums öffnet.
func (s *Server) boardURL(r *http.Request, code string) string {
	return s.baseURL(r) + "/tafel?raum=" + url.QueryEscape(code)
}

// publicHost ersetzt "localhost" durch eine Adresse im lokalen Netz, damit
// der QR-Code auch dann funktioniert, wenn die Tafel direkt auf dem Server
// läuft.
func publicHost(host string) string {
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		h, port = host, ""
	}
	ip := net.ParseIP(h)
	if h == "localhost" || (ip != nil && ip.IsLoopback()) {
		if lan := LANAddresses(); len(lan) > 0 {
			h = lan[0]
		}
	}
	if port == "" {
		return h
	}
	return net.JoinHostPort(h, port)
}

// LANAddresses liefert die IPv4-Adressen der Netzwerkkarten (ohne Loopback).
func LANAddresses() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
			out = append(out, n.IP.String())
		}
	}
	return out
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	rm, ok := s.roomFromPath(w, r, r.URL.Query().Get("raum"))
	if !ok {
		return
	}
	png, err := qrcode.Encode(s.joinURL(r, rm.Code), qrcode.Medium, 512)
	if err != nil {
		http.Error(w, "QR-Code konnte nicht erzeugt werden", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}
