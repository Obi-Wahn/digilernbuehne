package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/mitgeliefert"
	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// deviceHeader nennt bei Anfragen das Gerät (Client-ID der WebSocket-Verbindung),
// damit es keinen Hinweis auf seine eigene Aktion bekommt.
const deviceHeader = "X-Geraet"

// Unterrichtsvorlagen (Aufbau einer Tafel) und Unterrichtsverläufe (mehrere
// Vorlagen als Phasen): Die Lehrkraft speichert sie unter einem Namen und lädt
// sie später in eine Tafel. Sie liegen in der Datenbank des Servers. Mit Konten
// gehören sie einer Lehrkraft, die sie für alle freigeben kann; ohne Konten
// gelten sie für alle mit der PIN. Als Datei lassen sie sich auf einen anderen
// Server mitnehmen. Dazu kommen mitgelieferte, die im Programm stecken; ihre
// IDs sind negativ, ändern und löschen lassen sie sich nicht.

// shelf beschreibt, worin sich Vorlagen und Verläufe unterscheiden.
type shelf struct {
	path     string // unter /api/
	fileKind string // Kennzeichen "art" in der Datei
	fileKey  string // Name des Inhalts in der Datei, auch Endung
	fallback string // Dateiname, wenn vom Namen nichts bleibt
	missing  string
	exists   string
	tooBig   string
	badFile  string

	col     func(st *store.Store, owner int64) store.Collection
	builtin []mitgeliefert.Entry
	// check prüft und bereinigt einen Inhalt und liefert die Liste für die Übersicht.
	check func(data []byte) (clean []byte, list []string, err error)
	// names macht aus der Liste, was die Übersicht zeigt.
	names func(h *room.Hub, list []string) []string
	// take holt den Inhalt aus einer laufenden Tafel.
	take func(rm *room.Room) (content any, list []string, err error)
	// saved wird nach dem Speichern aus einer Tafel aufgerufen (kann nil sein).
	saved func(rm *room.Room, name string)
}

var templates = &shelf{
	path: "vorlagen", fileKind: "digilernbuehne-vorlage", fileKey: "vorlage", fallback: "Vorlage",
	missing: "diese Vorlage gibt es nicht (mehr)",
	exists:  "es gibt schon eine Vorlage mit diesem Namen",
	tooBig:  "die Vorlage ist zu groß (z. B. sehr viel auf dem Whiteboard)",
	badFile: "das ist keine Vorlagendatei der DigiLernbühne",
	col:     (*store.Store).Templates,
	builtin: mitgeliefert.Templates(),
	check: func(data []byte) ([]byte, []string, error) {
		var t room.Template
		if json.Unmarshal(data, &t) != nil {
			return nil, nil, errBadContent
		}
		if err := t.Check(); err != nil {
			return nil, nil, err
		}
		clean, err := json.Marshal(t)
		return clean, t.Shown, err
	},
	names: (*room.Hub).ToolNames,
	take: func(rm *room.Room) (any, []string, error) {
		t, err := rm.Template()
		return t, t.Shown, err
	},
}

var flows = &shelf{
	path: "verlaeufe", fileKind: "digilernbuehne-verlauf", fileKey: "verlauf", fallback: "Verlauf",
	missing: "diesen Verlauf gibt es nicht (mehr)",
	exists:  "es gibt schon einen Verlauf mit diesem Namen",
	tooBig:  "der Verlauf ist zu groß (z. B. sehr viel auf den Whiteboards)",
	badFile: "das ist keine Verlaufsdatei der DigiLernbühne",
	col:     (*store.Store).Flows,
	builtin: mitgeliefert.Flows(),
	check: func(data []byte) ([]byte, []string, error) {
		var f room.Flow
		if json.Unmarshal(data, &f) != nil {
			return nil, nil, errBadContent
		}
		if err := f.Check(); err != nil {
			return nil, nil, err
		}
		clean, err := json.Marshal(f)
		return clean, f.Names(), err
	},
	names: func(_ *room.Hub, list []string) []string { return list },
	take: func(rm *room.Room) (any, []string, error) {
		_, f, err := rm.Flow()
		return f, f.Names(), err
	},
	saved: (*room.Room).SetFlowName,
}

var errBadContent = errors.New("ungültiger Inhalt")

// collectionRoutes meldet die Adressen für Vorlagen und Verläufe an.
func (s *Server) collectionRoutes() {
	for _, sh := range []*shelf{templates, flows} {
		handle := func(pattern string, fn func(Teacher, *shelf, http.ResponseWriter, *http.Request)) {
			method, rest, _ := strings.Cut(pattern, " ")
			s.mux.HandleFunc(method+" /api/"+sh.path+rest, func(w http.ResponseWriter, r *http.Request) {
				if t, ok := s.teacher(w, r); ok {
					fn(t, sh, w, r)
				}
			})
		}
		handle("GET ", s.handleEntries)
		handle("POST ", s.handleSaveEntry)
		handle("POST /import", s.handleImportEntry)
		handle("PUT /{id}/name", s.handleRenameEntry)
		handle("PUT /{id}/geteilt", s.handleShareEntry)
		handle("DELETE /{id}", s.handleDeleteEntry)
		handle("GET /{id}/datei", s.handleExportEntry)
		handle("POST /{id}/laden", s.handleApplyEntry)
	}
	s.mux.HandleFunc("POST /api/vorlagen/{id}/phase", func(w http.ResponseWriter, r *http.Request) {
		if t, ok := s.teacher(w, r); ok {
			s.handleAddPhase(t, w, r)
		}
	})
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decode liest eine kleine JSON-Anfrage nach p und meldet sonst 400.
func decode(w http.ResponseWriter, r *http.Request, p any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(p); err != nil {
		writeError(w, http.StatusBadRequest, "ungültige Anfrage")
		return false
	}
	return true
}

func (sh *shelf) id(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		writeError(w, http.StatusNotFound, sh.missing)
		return 0, false
	}
	return id, true
}

// fail meldet einen Fehler der Datenbank.
func (sh *shelf) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, sh.missing)
	case errors.Is(err, store.ErrExists):
		writeError(w, http.StatusConflict, sh.exists)
	default:
		log.Printf("%s: %v", sh.path, err)
		writeError(w, http.StatusInternalServerError, "interner Fehler")
	}
}

// entryView ist ein Eintrag in der Übersicht.
type entryView struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Content sind die Namen der Werkzeuge bzw. der Phasen.
	Content []string `json:"inhalt"`
	Updated int64    `json:"updated,omitempty"`
	Builtin bool     `json:"mitgeliefert,omitempty"`
	// Area und Group ordnen mitgelieferte Vorlagen in der Übersicht ein.
	Area   string `json:"bereich,omitempty"`
	Group  string `json:"gruppe,omitempty"`
	Shared bool   `json:"geteilt,omitempty"`
	// Von ist die Lehrkraft, der ein fremder, freigegebener Eintrag gehört.
	Von string `json:"von,omitempty"`
}

func (s *Server) view(sh *shelf, e store.Entry) entryView {
	v := entryView{ID: e.ID, Name: e.Name, Content: sh.names(s.hub, e.List), Updated: e.Updated, Shared: e.Shared}
	if !e.Own {
		v.Von = e.Owner
	}
	return v
}

func (s *Server) handleEntries(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	list, err := sh.col(s.auth.st, t.ID).All()
	if err != nil {
		sh.fail(w, err)
		return
	}
	out := make([]entryView, 0, len(list)+len(sh.builtin))
	for _, e := range list {
		out = append(out, s.view(sh, e))
	}
	for _, e := range sh.builtin {
		out = append(out, entryView{ID: e.ID, Name: e.Name, Content: sh.names(s.hub, e.List), Builtin: true, Area: e.Area, Group: e.Group})
	}
	writeJSON(w, http.StatusOK, map[string]any{sh.path: out})
}

// load liest einen gespeicherten oder mitgelieferten Eintrag nach v.
func (sh *shelf) load(st *store.Store, owner, id int64, v any) (name string, err error) {
	var data []byte
	if id < 0 {
		err = store.ErrNotFound
		for _, e := range sh.builtin {
			if e.ID == id {
				name, data, err = e.Name, e.Data, nil
			}
		}
	} else {
		name, data, err = sh.col(st, owner).Get(id)
	}
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return "", fmt.Errorf("Eintrag %d beschädigt: %w", id, err)
	}
	return name, nil
}

// handleSaveEntry speichert eine laufende Tafel als Vorlage bzw. ihren Verlauf.
func (s *Server) handleSaveEntry(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	var p struct {
		Room    string `json:"room"`
		Name    string `json:"name"`
		Replace bool   `json:"replace"`
	}
	if !decode(w, r, &p) {
		return
	}
	if _, err := store.CleanName(p.Name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rm, ok := s.teamRoom(w, t, p.Room)
	if !ok {
		return
	}
	content, list, err := sh.take(rm)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	data, err := json.Marshal(content)
	if err != nil {
		sh.fail(w, err)
		return
	}
	if e, ok := s.saveEntry(t, sh, w, p.Name, list, data, p.Replace, http.StatusOK); ok && sh.saved != nil {
		sh.saved(rm, e.Name)
	}
}

func (s *Server) saveEntry(t Teacher, sh *shelf, w http.ResponseWriter, name string, list []string, data []byte, replace bool, status int) (store.Entry, bool) {
	col := sh.col(s.auth.st, t.ID)
	if len(data) > col.MaxSize() {
		writeError(w, http.StatusRequestEntityTooLarge, sh.tooBig)
		return store.Entry{}, false
	}
	e, err := col.Save(name, list, data, replace)
	if err != nil {
		if errors.Is(err, store.ErrExists) || errors.Is(err, store.ErrNotFound) {
			sh.fail(w, err)
		} else {
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return store.Entry{}, false
	}
	writeJSON(w, status, s.view(sh, e))
	return e, true
}

// target liest ID und Tafel einer Anfrage, die etwas in eine Tafel lädt.
func (s *Server) target(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) (int64, *room.Room, bool) {
	id, ok := sh.id(w, r)
	if !ok {
		return 0, nil, false
	}
	var p struct {
		Room string `json:"room"`
	}
	if !decode(w, r, &p) {
		return 0, nil, false
	}
	rm, ok := s.teamRoom(w, t, p.Room)
	return id, rm, ok
}

// apply lädt den Eintrag id in die Tafel rm. Auf einer neuen Tafel (fresh) gilt
// das gespeicherte Aussehen. Eine laufende behält ihres; nur ein eigener
// Verlauf bringt auch dort das Aussehen seiner Phasen mit.
func (s *Server) apply(u Teacher, sh *shelf, id int64, rm *room.Room, fresh bool) (hints []string, loadErr, roomErr error) {
	if sh == flows {
		var f room.Flow
		name, err := sh.load(s.auth.st, u.ID, id, &f)
		if err != nil {
			return nil, err, nil
		}
		if id < 0 {
			name = "" // gespeichert wird ein mitgelieferter unter eigenem Namen
		}
		hints, err = rm.StartFlow(name, f, !fresh && id < 0)
		return hints, nil, err
	}
	var t room.Template
	if _, err := sh.load(s.auth.st, u.ID, id, &t); err != nil {
		return nil, err, nil
	}
	hints, err := rm.ApplyTemplate(t, !fresh)
	return hints, nil, err
}

func writeHints(w http.ResponseWriter, hints []string, err error) {
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if hints == nil {
		hints = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"hinweise": hints})
}

// handleApplyEntry lädt eine Vorlage oder startet einen Verlauf in einer
// laufenden Tafel.
func (s *Server) handleApplyEntry(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	id, rm, ok := s.target(t, sh, w, r)
	if !ok {
		return
	}
	hints, loadErr, err := s.apply(t, sh, id, rm, false)
	if loadErr != nil {
		sh.fail(w, loadErr)
		return
	}
	if err == nil {
		what := "hat eine Vorlage geladen"
		if sh == flows {
			what = "hat einen Verlauf geladen"
		}
		rm.Notice(tools.Actor{Name: t.Name, Account: t.ID, ClientID: r.Header.Get(deviceHeader)}, what)
	}
	writeHints(w, hints, err)
}

// handleAddPhase hängt eine Vorlage als Phase an den Verlauf einer Tafel an.
func (s *Server) handleAddPhase(u Teacher, w http.ResponseWriter, r *http.Request) {
	id, rm, ok := s.target(u, templates, w, r)
	if !ok {
		return
	}
	var t room.Template
	name, err := templates.load(s.auth.st, u.ID, id, &t)
	if err != nil {
		templates.fail(w, err)
		return
	}
	hints, err := rm.AddPhase(name, t)
	writeHints(w, hints, err)
}

// handlePhasePreview zeigt der Lehrkraft eine Phase des laufenden Verlaufs,
// ohne die Tafel umzuschalten.
func (s *Server) handlePhasePreview(w http.ResponseWriter, r *http.Request) {
	t, ok := s.teacher(w, r)
	if !ok {
		return
	}
	rm, ok := s.teamRoom(w, t, r.PathValue("code"))
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	p, err := rm.PreviewPhase(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleRenameEntry(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	id, ok := sh.id(w, r)
	if !ok {
		return
	}
	var p struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &p) {
		return
	}
	if _, err := store.CleanName(p.Name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := sh.col(s.auth.st, t.ID).Rename(id, p.Name); err != nil {
		sh.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleShareEntry gibt einen Eintrag für alle Konten frei oder nimmt das zurück.
func (s *Server) handleShareEntry(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	id, ok := sh.id(w, r)
	if !ok {
		return
	}
	var p struct {
		On bool `json:"an"`
	}
	if !decode(w, r, &p) {
		return
	}
	if t.ID == 0 {
		writeError(w, http.StatusConflict, "ohne Lehrer-Konten gehört alles allen")
		return
	}
	if err := sh.col(s.auth.st, t.ID).Share(id, p.On); err != nil {
		sh.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteEntry(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	id, ok := sh.id(w, r)
	if !ok {
		return
	}
	if err := sh.col(s.auth.st, t.ID).Delete(id); err != nil {
		sh.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleExportEntry liefert einen Eintrag als Datei zum Mitnehmen.
func (s *Server) handleExportEntry(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	id, ok := sh.id(w, r)
	if !ok {
		return
	}
	var content json.RawMessage
	name, err := sh.load(s.auth.st, t.ID, id, &content)
	if err != nil {
		sh.fail(w, err)
		return
	}
	b, err := json.MarshalIndent(map[string]any{
		"art": sh.fileKind, "name": name, "gespeichert": time.Now().Format("2006-01-02"), sh.fileKey: content,
	}, "", "  ")
	if err != nil {
		sh.fail(w, err)
		return
	}
	file := fileName(name, sh.fallback) + ".dlb-" + sh.fileKey + ".json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(file))
	w.Write(b)
}

// fileName macht aus einem Namen einen harmlosen Dateinamen.
func fileName(name, fallback string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return fallback
	}
	return name
}

// handleImportEntry nimmt eine Datei entgegen und speichert sie. Gibt es den
// Namen schon, bekommt sie einen freien Namen wie „Name (2)“.
func (s *Server) handleImportEntry(t Teacher, sh *shelf, w http.ResponseWriter, r *http.Request) {
	col := sh.col(s.auth.st, t.ID)
	// Dateien sind zum Lesen eingerückt und dadurch größer als der Inhalt.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(col.MaxSize())*4))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "die Datei ist zu groß")
		return
	}
	var file map[string]json.RawMessage
	var kind, name string
	if json.Unmarshal(body, &file) != nil || json.Unmarshal(file["art"], &kind) != nil || kind != sh.fileKind ||
		json.Unmarshal(file["name"], &name) != nil {
		writeError(w, http.StatusBadRequest, sh.badFile)
		return
	}
	// Die Einstellungen der Werkzeuge werden beim Laden in eine Tafel geprüft.
	data, list, err := sh.check(file[sh.fileKey])
	if errors.Is(err, errBadContent) {
		writeError(w, http.StatusBadRequest, sh.badFile)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name, err = col.FreeName(name)
	if err != nil {
		if errors.Is(err, store.ErrExists) {
			sh.fail(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.saveEntry(t, sh, w, name, list, data, false, http.StatusCreated)
}
