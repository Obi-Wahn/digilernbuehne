package room

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Eine Unterrichtsvorlage ist der vorbereitete Aufbau einer Tafel: welche
// Werkzeuge wo liegen, Raster, Hintergrund, Kachelfarben und die
// Einstellungen der Werkzeuge (siehe tools.Templater). Sie enthält nichts
// von Schülern, keine hochgeladenen Dateien und kein eigenes Hintergrundbild.

// TemplateVersion ist die Version des Vorlagenformats.
const TemplateVersion = 1

// Template ist eine Unterrichtsvorlage.
type Template struct {
	Version     int                        `json:"version"`
	Shown       []string                   `json:"shown"`
	ForStudents []string                   `json:"forStudents,omitempty"`
	Grid        Grid                       `json:"grid"`
	Rects       map[string]Rect            `json:"rects"`
	Colors      map[string]string          `json:"colors,omitempty"`
	Background  TemplateBackground         `json:"background"`
	Tools       map[string]json.RawMessage `json:"tools,omitempty"`
}

// TemplateBackground ist der Hintergrund in einer Vorlage.
type TemplateBackground struct {
	Color   string `json:"color"`
	Pattern string `json:"pattern,omitempty"`
	Motif   string `json:"motif,omitempty"`
	Scheme  string `json:"scheme"`
}

// Template liefert den aktuellen Aufbau der Tafel als Vorlage.
func (r *Room) Template() (Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return Template{}, errors.New("diese Tafel ist beendet")
	}
	t := Template{
		Version:     TemplateVersion,
		Shown:       slices.Clone(r.shown),
		ForStudents: slices.Clone(r.forStudents),
		Grid:        r.layout.grid,
		Rects:       map[string]Rect{},
		Colors:      maps.Clone(r.layout.colors),
		Background: TemplateBackground{
			Color: r.bg.color, Pattern: r.bg.pattern, Motif: r.bg.motif, Scheme: r.bg.scheme,
		},
		Tools: map[string]json.RawMessage{},
	}
	if t.Shown == nil {
		t.Shown = []string{}
	}
	for _, id := range r.shown {
		if rc, ok := r.layout.rects[id]; ok {
			t.Rects[id] = rc
		}
	}
	for id, in := range r.tools {
		tp, ok := in.(tools.Templater)
		if !ok {
			continue
		}
		v := tp.Template()
		if v == nil {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return Template{}, fmt.Errorf("Werkzeug %s: %w", id, err)
		}
		t.Tools[id] = b
	}
	return t, nil
}

// ApplyTemplate ersetzt den Aufbau der Tafel durch die Vorlage t.
//
// Alle Werkzeuge, die Vorlagen kennen, beginnen danach frisch mit den
// Einstellungen aus t (oder ihrem Standard). Werkzeuge ohne Vorlage (z. B.
// Bilder, Mitteilungen, Meldungen, Gruppen) behalten ihren Stand, damit nichts
// verloren geht, was die Lehrkraft gerade erst hochgeladen hat. Die
// verbundenen Geräte bleiben verbunden.
//
// Was nicht passt (unbekanntes Werkzeug, ungültige Angabe aus einer
// fremden Datei), wird übersprungen und in hints gemeldet.
func (r *Room) ApplyTemplate(t Template) (hints []string, err error) {
	if t.Version < 1 || t.Version > TemplateVersion {
		return nil, errors.New("diese Vorlage stammt aus einer neueren Version der DigiLernbühne")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return nil, errors.New("diese Tafel ist beendet")
	}
	r.lastActive = time.Now()
	t = renameTools(t)

	// Werkzeuge
	for _, info := range r.reg.Infos() {
		tool, _ := r.reg.Get(info.ID)
		in := tool.New()
		tp, ok := in.(tools.Templater)
		if !ok {
			continue
		}
		if sa, ok := in.(tools.StudentAware); ok {
			sa.SetStudents(r.studentsLocked())
		}
		if data, ok := t.Tools[info.ID]; ok {
			if err := tp.ApplyTemplate(data); err != nil {
				hints = append(hints, fmt.Sprintf("%s: %v", info.Name, err))
				in = tool.New()
				if sa, ok := in.(tools.StudentAware); ok {
					sa.SetStudents(r.studentsLocked())
				}
			}
		}
		r.tools[info.ID] = in
	}
	for id := range t.Tools {
		if _, ok := r.reg.Get(id); !ok {
			hints = append(hints, fmt.Sprintf("Unbekanntes Werkzeug „%s“ übersprungen", id))
		}
	}

	// Hintergrund; ein eigenes Bild gehört nicht zur Vorlage.
	bg := newBackground()
	if err := bg.set(t.Background.Color, t.Background.Pattern, t.Background.Motif); err != nil {
		hints = append(hints, "Hintergrund: "+err.Error())
	}
	if err := bg.setScheme(t.Background.Scheme); err != nil {
		hints = append(hints, "Farbschema: "+err.Error())
	}
	bg.version = r.bg.version + 1
	r.bg = bg

	// Anordnung. Seitenverhältnis und Größe der Tafel bleiben.
	l := newLayout()
	l.aspect, l.screen = r.layout.aspect, r.layout.screen
	if err := l.setGrid(t.Grid); err != nil {
		hints = append(hints, "Raster: "+err.Error())
	}
	for id, c := range t.Colors {
		if _, ok := r.reg.Get(id); ok && l.setColor(id, c) != nil {
			hints = append(hints, "Kachelfarbe: unbekannte Farbe")
		}
	}
	var shown []string
	for _, id := range t.Shown {
		tool, ok := r.reg.Get(id)
		if !ok || slices.Contains(shown, id) {
			continue
		}
		if rc, ok := t.Rects[id]; ok && l.set(id, rc) == nil {
			shown = append(shown, id)
			continue
		}
		if err := l.place(id, shown, tool.Info().SizeOf(), nil); err == nil {
			shown = append(shown, id)
		}
	}
	var forStudents []string
	for _, id := range t.ForStudents {
		if tool, ok := r.reg.Get(id); ok && tool.Info().StudentView && !slices.Contains(forStudents, id) {
			forStudents = append(forStudents, id)
		}
	}
	r.layout, r.shown, r.forStudents = l, shown, forStudents

	r.broadcastLocked()
	return hints, nil
}

// renamedTools führt alte Werkzeug-IDs auf ihre Nachfolger, damit ältere
// Vorlagen weiter passen. „Dateien“ ist in der Mitteilung aufgegangen.
var renamedTools = map[string]string{"dateien": "nachricht"}

// renameTools ersetzt alte Werkzeug-IDs in t. Gibt es den Nachfolger schon,
// gewinnt er.
func renameTools(t Template) Template {
	ids := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, id := range list {
			if n, ok := renamedTools[id]; ok {
				id = n
			}
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
		return out
	}
	t.Shown, t.ForStudents = ids(t.Shown), ids(t.ForStudents)
	rects := make(map[string]Rect, len(t.Rects))
	colors := make(map[string]string, len(t.Colors))
	for old, n := range renamedTools {
		if rc, ok := t.Rects[old]; ok {
			rects[n] = rc
		}
		if c, ok := t.Colors[old]; ok {
			colors[n] = c
		}
	}
	for id, rc := range t.Rects {
		if _, old := renamedTools[id]; !old {
			rects[id] = rc
		}
	}
	for id, c := range t.Colors {
		if _, old := renamedTools[id]; !old {
			colors[id] = c
		}
	}
	t.Rects, t.Colors = rects, colors
	return t
}

// ToolNames liefert die Namen der Werkzeuge zu den IDs ids (unbekannte
// fallen weg), z. B. für die Übersicht der Vorlagen.
func (h *Hub) ToolNames(ids []string) []string {
	out := []string{}
	for _, id := range ids {
		if t, ok := h.reg.Get(id); ok {
			out = append(out, t.Info().Name)
		}
	}
	return out
}
