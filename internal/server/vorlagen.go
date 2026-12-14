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

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
)

// Unterrichtsvorlagen: Die Lehrkraft speichert den Aufbau einer Tafel unter
// einem Namen und lädt ihn später in eine Tafel. Vorlagen liegen in der
// Datenbank des Servers und gelten für alle Lehrkräfte mit der PIN. Als
// Datei lassen sie sich auf einen anderen Server mitnehmen.

// templateFileKind kennzeichnet eine Vorlagendatei.
const templateFileKind = "digilernbuehne-vorlage"

// templateFile ist der Inhalt einer heruntergeladenen Vorlagendatei.
type templateFile struct {
	Kind    string        `json:"art"`
	Name    string        `json:"name"`
	Saved   string        `json:"gespeichert,omitempty"`
	Vorlage room.Template `json:"vorlage"`
}

// teacherOnly prüft die Anmeldung und meldet sonst 401.
func (s *Server) teacherOnly(w http.ResponseWriter, r *http.Request) bool {
	if !s.auth.Valid(bearer(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bitte anmelden"})
		return false
	}
	return true
}

func templateID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diese Vorlage gibt es nicht (mehr)"})
		return 0, false
	}
	return id, true
}

func templateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diese Vorlage gibt es nicht (mehr)"})
	case errors.Is(err, store.ErrTemplateExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		log.Printf("Vorlagen: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "interner Fehler"})
	}
}

// templateList ist eine Vorlage in der Übersicht, mit Werkzeugnamen.
type templateList struct {
	store.TemplateInfo
	ToolNames []string `json:"toolNames"`
}

func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	if !s.teacherOnly(w, r) {
		return
	}
	list, err := s.auth.st.Templates()
	if err != nil {
		templateError(w, err)
		return
	}
	out := make([]templateList, 0, len(list))
	for _, t := range list {
		out = append(out, templateList{t, s.hub.ToolNames(t.Tools)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"vorlagen": out})
}

// handleSaveTemplate speichert den Aufbau einer laufenden Tafel als Vorlage.
func (s *Server) handleSaveTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.teacherOnly(w, r) {
		return
	}
	var p struct {
		Room    string `json:"room"`
		Name    string `json:"name"`
		Replace bool   `json:"replace"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	if _, err := store.CleanTemplateName(p.Name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rm, ok := s.hub.Get(p.Room)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diesen Raum gibt es nicht (mehr)"})
		return
	}
	t, err := rm.Template()
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	s.saveTemplate(w, p.Name, t, p.Replace, http.StatusOK)
}

func (s *Server) saveTemplate(w http.ResponseWriter, name string, t room.Template, replace bool, status int) {
	data, err := json.Marshal(t)
	if err != nil {
		templateError(w, err)
		return
	}
	if len(data) > store.MaxTemplateSize {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "die Vorlage ist zu groß (z. B. sehr viel auf dem Whiteboard)"})
		return
	}
	info, err := s.auth.st.SaveTemplate(name, t.Shown, data, replace)
	if err != nil {
		if errors.Is(err, store.ErrTemplateExists) || errors.Is(err, store.ErrNotFound) {
			templateError(w, err)
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, status, templateList{info, s.hub.ToolNames(info.Tools)})
}

// loadTemplate liest eine gespeicherte Vorlage.
func (s *Server) loadTemplate(id int64) (string, room.Template, error) {
	name, data, err := s.auth.st.Template(id)
	if err != nil {
		return "", room.Template{}, err
	}
	var t room.Template
	if err := json.Unmarshal(data, &t); err != nil {
		return "", room.Template{}, fmt.Errorf("Vorlage %d beschädigt: %w", id, err)
	}
	return name, t, nil
}

// handleApplyTemplate lädt eine Vorlage in eine laufende Tafel.
func (s *Server) handleApplyTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.teacherOnly(w, r) {
		return
	}
	id, ok := templateID(w, r)
	if !ok {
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
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "diesen Raum gibt es nicht (mehr)"})
		return
	}
	_, t, err := s.loadTemplate(id)
	if err != nil {
		templateError(w, err)
		return
	}
	hints, err := rm.ApplyTemplate(t)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if hints == nil {
		hints = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"hinweise": hints})
}

func (s *Server) handleRenameTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.teacherOnly(w, r) {
		return
	}
	id, ok := templateID(w, r)
	if !ok {
		return
	}
	var p struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ungültige Anfrage"})
		return
	}
	if _, err := store.CleanTemplateName(p.Name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.auth.st.RenameTemplate(id, p.Name); err != nil {
		templateError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.teacherOnly(w, r) {
		return
	}
	id, ok := templateID(w, r)
	if !ok {
		return
	}
	if err := s.auth.st.DeleteTemplate(id); err != nil {
		templateError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleExportTemplate liefert eine Vorlage als Datei zum Mitnehmen.
func (s *Server) handleExportTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.teacherOnly(w, r) {
		return
	}
	id, ok := templateID(w, r)
	if !ok {
		return
	}
	name, t, err := s.loadTemplate(id)
	if err != nil {
		templateError(w, err)
		return
	}
	b, err := json.MarshalIndent(templateFile{Kind: templateFileKind, Name: name, Saved: time.Now().Format("2006-01-02"), Vorlage: t}, "", "  ")
	if err != nil {
		templateError(w, err)
		return
	}
	file := fileName(name) + ".dlb-vorlage.json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(file))
	w.Write(b)
}

// fileName macht aus dem Namen einer Vorlage einen harmlosen Dateinamen.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return "Vorlage"
	}
	return name
}

// handleImportTemplate nimmt eine Vorlagendatei entgegen und speichert sie.
// Gibt es den Namen schon, bekommt sie einen freien Namen wie „Name (2)“.
func (s *Server) handleImportTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.teacherOnly(w, r) {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, store.MaxTemplateSize+64<<10))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "die Datei ist zu groß"})
		return
	}
	var f templateFile
	if err := json.Unmarshal(body, &f); err != nil || f.Kind != templateFileKind {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "das ist keine Vorlagendatei der DigiLernbühne"})
		return
	}
	if f.Vorlage.Version < 1 || f.Vorlage.Version > room.TemplateVersion {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "diese Vorlage stammt aus einer neueren Version der DigiLernbühne"})
		return
	}
	name, err := s.auth.st.FreeTemplateName(f.Name)
	if err != nil {
		if errors.Is(err, store.ErrTemplateExists) {
			templateError(w, err)
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	// Die Einstellungen der Werkzeuge werden beim Laden in eine Tafel geprüft.
	s.saveTemplate(w, name, f.Vorlage, false, http.StatusCreated)
}
