package server

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"sync"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
)

// Konten der Lehrkräfte. Solange keine eingerichtet sind, melden sich alle mit
// der gemeinsamen PIN an und dürfen alles. Danach sieht jede Lehrkraft nur ihre
// Tafeln; ein Verwaltungskonto legt Konten an und vergibt Start-PINs. Die PIN
// der Verwaltung selbst setzt nur die Kommandozeile zurück.

// mayManage meldet, ob t die Einstellungen der Schule ändern darf.
func (t Teacher) mayManage() bool { return t.ID == 0 || t.Admin }

// teacher prüft die Anmeldung. Sonst antwortet es mit 401, bei einer noch
// nicht ersetzten Start-PIN mit 403.
func (s *Server) teacher(w http.ResponseWriter, r *http.Request) (Teacher, bool) {
	t, ok := s.auth.Teacher(bearer(r))
	if !ok {
		writeError(w, http.StatusUnauthorized, "bitte anmelden")
		return t, false
	}
	if t.StartPIN {
		writeError(w, http.StatusForbidden, "bitte zuerst eine eigene PIN festlegen")
		return t, false
	}
	return t, true
}

// admin ist teacher für Aufgaben des Verwaltungskontos.
func (s *Server) admin(w http.ResponseWriter, r *http.Request) (Teacher, bool) {
	t, ok := s.teacher(w, r)
	if ok && !t.Admin {
		writeError(w, http.StatusForbidden, "das darf nur die Verwaltung")
		return t, false
	}
	return t, ok
}

// teamRoom sucht eine Tafel, die t bedienen darf, also eine eigene oder eine
// mit Einladung. Fremde Tafeln meldet es wie unbekannte.
func (s *Server) teamRoom(w http.ResponseWriter, t Teacher, code string) (*room.Room, bool) {
	rm, ok := s.hub.Get(code)
	if !ok || !rm.MaySteer(t.ID) {
		writeError(w, http.StatusNotFound, "diese Tafel gibt es nicht (mehr)")
		return nil, false
	}
	return rm, true
}

// liveTeachers sind die gerade verbundenen Lehrkraft-Ansichten.
type liveTeachers struct {
	mu sync.Mutex
	m  map[*wsClient]*session
}

func (l *liveTeachers) add(c *wsClient, s *session) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[*wsClient]*session{}
	}
	l.m[c] = s
}

func (l *liveTeachers) remove(c *wsClient) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, c)
}

// dropRevoked trennt Lehrkraft-Ansichten, deren PIN geändert oder deren Konto
// gelöscht wurde. Eine nur abgelaufene Anmeldung läuft bis zum Neuladen weiter,
// damit niemand mitten im Unterricht abgemeldet wird.
func (s *Server) dropRevoked() {
	s.live.mu.Lock()
	all := make(map[*wsClient]*session, len(s.live.m))
	for c, sess := range s.live.m {
		all[c] = sess
	}
	s.live.mu.Unlock()
	for c, sess := range all {
		if _, ok := s.auth.check(sess); !ok {
			c.End(mustMarshal(map[string]any{"type": "error", "fatal": true, "message": errLoginExpired}))
		}
	}
}

// rejoin trennt die Ansichten, die vor dem Einrichten der Konten ohne Konto
// verbunden waren und jetzt zu account gehören. Der Browser verbindet sich von
// selbst neu, dann mit Konto.
func (s *Server) rejoin(account int64) {
	s.live.mu.Lock()
	var old []*wsClient
	for c, sess := range s.live.m {
		if t, ok := s.auth.check(sess); ok && t.ID == account && c.actor.Account != account {
			old = append(old, c)
		}
	}
	s.live.mu.Unlock()
	for _, c := range old {
		c.End([]byte(`{"type":"rejoin"}`))
	}
}

const errLoginExpired = "Anmeldung abgelaufen, bitte PIN erneut eingeben"

// accountView ist ein Konto in den Antworten des Servers.
type accountView struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Admin    bool   `json:"verwaltung"`
	StartPIN bool   `json:"startPin"`
	// Zentrale: Das Konto kommt nur über die Schulapp-Zentrale (ohne PIN).
	Zentrale bool `json:"zentrale,omitempty"`
}

func (s *Server) accountRoutes() {
	s.mux.HandleFunc("GET /api/anmeldung", s.handleLoginInfo)
	s.mux.HandleFunc("GET /api/konto", s.handleAccount)
	s.mux.HandleFunc("POST /api/konto/pin", s.handleChangePIN)
	s.mux.HandleFunc("GET /api/konten", s.handleAccounts)
	s.mux.HandleFunc("POST /api/konten", s.handleAddAccount)
	s.mux.HandleFunc("POST /api/konten/einrichten", s.handleSetupAccounts)
	s.mux.HandleFunc("PUT /api/konten/{id}/name", s.handleRenameAccount)
	s.mux.HandleFunc("POST /api/konten/{id}/pin", s.handleResetPIN)
	s.mux.HandleFunc("DELETE /api/konten/{id}", s.handleDeleteAccount)
}

// accountError beantwortet einen Fehler der Kontenverwaltung.
func accountError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "dieses Konto gibt es nicht (mehr)")
	case errors.Is(err, store.ErrAccountExists), errors.Is(err, store.ErrAccountsActive), errors.Is(err, store.ErrTooManyAccounts):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrLocked):
		writeError(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, errAccountPIN), errors.Is(err, errSamePIN), errors.Is(err, errOldPIN):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		log.Printf("Konten: %v", err)
		writeError(w, http.StatusInternalServerError, "interner Fehler")
	}
}

// handleLoginInfo sagt der Anmeldeseite, ob sie nach einem Namen fragen muss.
// Welche Konten es gibt, verrät es nicht.
func (s *Server) handleLoginInfo(w http.ResponseWriter, r *http.Request) {
	on, err := s.auth.st.HasAccounts()
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"konten": on})
}

// handleAccount beschreibt die angemeldete Lehrkraft; konto fehlt, solange
// die gemeinsame PIN gilt.
func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	t, ok := s.auth.Teacher(bearer(r))
	if !ok {
		writeError(w, http.StatusUnauthorized, "bitte anmelden")
		return
	}
	out := map[string]any{}
	if t.ID != 0 {
		out["konto"] = accountView{t.ID, t.Name, t.Admin, t.StartPIN, t.NurZentrale}
	}
	if t.Zentrale {
		out["zentrale"] = true
		out["klassen"] = s.auth.Klassen(bearer(r))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleChangePIN(w http.ResponseWriter, r *http.Request) {
	if t, ok := s.auth.Teacher(bearer(r)); !ok || t.ID == 0 {
		writeError(w, http.StatusUnauthorized, "bitte anmelden")
		return
	}
	var p struct {
		Old string `json:"alt"`
		New string `json:"neu"`
	}
	if !decode(w, r, &p) {
		return
	}
	if err := s.auth.ChangePIN(clientIP(r), bearer(r), p.Old, p.New); err != nil {
		accountError(w, err)
		return
	}
	s.dropRevoked()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetupAccounts(w http.ResponseWriter, r *http.Request) {
	t, ok := s.teacher(w, r)
	if !ok {
		return
	}
	var p struct {
		Name string `json:"name"`
		PIN  string `json:"pin"`
	}
	if !decode(w, r, &p) {
		return
	}
	if t.ID != 0 {
		accountError(w, store.ErrAccountsActive)
		return
	}
	if _, err := store.CleanAccountName(p.Name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	acc, err := s.auth.Setup(bearer(r), p.Name, p.PIN)
	if err != nil {
		accountError(w, err)
		return
	}
	// Laufende Tafeln gehörten bisher allen, jetzt der Verwaltung.
	s.hub.AssignOwner(0, acc.ID)
	s.dropRevoked()
	s.rejoin(acc.ID)
	writeJSON(w, http.StatusCreated, viewAccount(acc))
}

func viewAccount(a store.Account) accountView {
	return accountView{a.ID, a.Name, a.Admin, a.StartPIN, a.NurZentrale()}
}

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	list, err := s.auth.st.Accounts()
	if err != nil {
		accountError(w, err)
		return
	}
	out := make([]accountView, 0, len(list))
	for _, a := range list {
		out = append(out, viewAccount(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"konten": out})
}

// accountName liest und prüft den Namen aus einer Anfrage.
func accountName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var p struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &p) {
		return "", false
	}
	name, err := store.CleanAccountName(p.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	return name, true
}

func (s *Server) handleAddAccount(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	name, ok := accountName(w, r)
	if !ok {
		return
	}
	acc, pin, err := s.auth.AddAccount(name)
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"konto": viewAccount(acc), "pin": pin})
}

// accountID prüft die Verwaltung und liest das Konto aus dem Pfad. Mit
// others ist das eigene Konto ausgenommen.
func (s *Server) accountID(w http.ResponseWriter, r *http.Request, others bool) (int64, bool) {
	t, ok := s.admin(w, r)
	if !ok {
		return 0, false
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if others && id == t.ID {
		writeError(w, http.StatusConflict, "das geht nicht mit dem Verwaltungskonto")
		return 0, false
	}
	if acc, err := s.auth.st.Account(id); err == nil && acc.NurZentrale() {
		writeError(w, http.StatusConflict, "dieses Konto kommt aus der Schulapp-Zentrale und wird dort verwaltet")
		return 0, false
	}
	return id, true
}

func (s *Server) handleRenameAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := s.accountID(w, r, false)
	if !ok {
		return
	}
	name, ok := accountName(w, r)
	if !ok {
		return
	}
	if err := s.auth.st.RenameAccount(id, name); err != nil {
		accountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleResetPIN(w http.ResponseWriter, r *http.Request) {
	id, ok := s.accountID(w, r, true)
	if !ok {
		return
	}
	pin, err := s.auth.ResetPIN(id)
	if err != nil {
		accountError(w, err)
		return
	}
	s.dropRevoked()
	writeJSON(w, http.StatusOK, map[string]string{"pin": pin})
}

// handleDeleteAccount löscht ein Konto, beendet seine Tafeln und trennt seine
// Geräte.
func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := s.accountID(w, r, true)
	if !ok {
		return
	}
	if err := s.auth.st.DeleteAccount(id); err != nil {
		accountError(w, err)
		return
	}
	s.dropRevoked()
	s.hub.EndOwned(id)
	w.WriteHeader(http.StatusNoContent)
}
