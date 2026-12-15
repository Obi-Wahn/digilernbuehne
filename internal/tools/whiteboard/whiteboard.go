// Package whiteboard ist eine Zeichenfläche: Die Lehrkraft schreibt und
// zeichnet mit Stift, Finger oder Maus, Tafel und Schülergeräte zeigen die
// Striche live.
//
// Damit das Zeichnen flüssig bleibt, laufen Striche nicht über den normalen
// Zustand, der bei jeder Änderung an alle Geräte geht, sondern als kleine
// Live-Nachrichten (tools.Streamer): Ein Strich beginnt mit "begin", bekommt
// mit "points" weitere Punkte und endet mit "end". Wer neu dazukommt, holt
// sich mit "sync" einmal alle Striche.
//
// Koordinaten sind ganze Zahlen; die Breite der Fläche ist Width Einheiten,
// die Höhe ergibt sich aus der Form der Kachel. Ein Punkt sind drei Zahlen:
// x, y und Druckstärke (0 bis 100).
//
// Alles liegt nur im Arbeitsspeicher. Schüler zeichnen nicht mit und
// hinterlassen keine Daten.
package whiteboard

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	// Width ist die Breite der Zeichenfläche in Einheiten.
	Width = 10000
	// maxCoord begrenzt Koordinaten (Inhalte dürfen über eine schmal
	// gewordene Kachel hinausragen, werden dann verkleinert gezeigt).
	maxCoord = 4 * Width

	maxStrokes      = 3000
	maxPoints       = 150000 // Punkte aller Striche zusammen
	maxStrokePoints = 10000
	maxHistory      = 100
)

// Erlaubte Farben: Namen der Farbvariablen im CSS, damit sie zum Farbschema
// der Tafel passen.
var colors = map[string]bool{
	"fg": true, "rot": true, "blau": true, "gruen": true,
	"gelb": true, "orange": true, "lila": true, "pink": true,
}

// Arten von Strichen.
var kinds = map[string]bool{"stift": true, "marker": true}

// Papier: Muster der Fläche.
var papers = map[string]bool{"": true, "karo": true, "linien": true, "punkte": true}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// Tool ist das Werkzeug „Whiteboard“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "whiteboard",
		Name:        "Whiteboard",
		Description: "Mit Stift, Finger oder Maus schreiben und zeichnen. Die Tafel zeigt die Striche live.",
		StudentView: true,
		Size:        [2]float64{12.0 / 24, 8.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{aspect: 1.6, save: true} }

// Stroke ist ein Strich.
type Stroke struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Color string `json:"color"`
	// Size ist die Strichbreite in Einheiten (bei voller Druckstärke etwas mehr).
	Size int `json:"size"`
	// Pts sind die Punkte als x, y, Druck, x, y, Druck, …
	Pts []int `json:"pts"`
}

func (s *Stroke) count() int { return len(s.Pts) / 3 }

// placed ist ein Strich mit seiner Stelle in der Reihenfolge (für Rückgängig).
type placed struct {
	Index  int     `json:"index"`
	Stroke *Stroke `json:"stroke"`
}

// Einträge im Verlauf.
const (
	opAdd   = "add"   // Strich gezeichnet
	opErase = "erase" // Striche wegradiert
	opClear = "clear" // alles gelöscht
)

type entry struct {
	op      string
	strokes []placed
}

type instance struct {
	strokes []*Stroke
	points  int
	paper   string
	aspect  float64 // Breite/Höhe der Kachel, damit schmale Schülergeräte die Form kennen
	big     bool    // auf Schülergeräten bildschirmfüllend zeigen
	save    bool    // Schüler dürfen das Whiteboard als Bild speichern

	undo, redo []entry
}

type payload struct {
	ID    string   `json:"id"`
	IDs   []string `json:"ids"`
	Kind  string   `json:"kind"`
	Color string   `json:"color"`
	Size  int      `json:"size"`
	From  int      `json:"from"`
	Pts   []int    `json:"pts"`
	Paper string   `json:"paper"`
	Value float64  `json:"value"`
	On    bool     `json:"on"`
}

func parse(data json.RawMessage) (payload, error) {
	var p payload
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return p, errors.New("ungültige Angabe")
		}
	}
	return p, nil
}

// Stream verarbeitet die Live-Aktionen beim Zeichnen.
func (in *instance) Stream(a tools.Actor, action string, data json.RawMessage) (tools.Live, bool, error) {
	switch action {
	case "sync":
		// Alle dürfen den aktuellen Stand holen, die das Werkzeug sehen.
		return tools.Live{Sender: in.all()}, true, nil
	case "begin", "points", "end", "erase", "undo", "redo", "clear":
	default:
		return tools.Live{}, false, nil
	}
	if a.Role != tools.RoleTeacher {
		return tools.Live{}, true, tools.ErrForbidden
	}
	p, err := parse(data)
	if err != nil {
		return tools.Live{}, true, err
	}
	var out any
	switch action {
	case "begin":
		out, err = in.begin(p)
	case "points":
		out, err = in.addPoints(p)
	case "end":
		if idPattern.MatchString(p.ID) {
			out = map[string]any{"op": "end", "id": p.ID}
		}
	case "erase":
		out = in.erase(p.IDs)
	case "undo":
		out = in.step(&in.undo, &in.redo, true)
	case "redo":
		out = in.step(&in.redo, &in.undo, false)
	case "clear":
		out = in.clear()
	}
	if err != nil {
		return tools.Live{}, true, err
	}
	if out == nil {
		return tools.Live{}, true, nil
	}
	return tools.Live{All: out}, true, nil
}

// all ist der vollständige Stand für ein Gerät, das neu dazukommt.
func (in *instance) all() map[string]any {
	strokes := in.strokes
	if strokes == nil {
		strokes = []*Stroke{}
	}
	return map[string]any{"op": "all", "strokes": strokes}
}

func (in *instance) find(id string) int {
	return slices.IndexFunc(in.strokes, func(s *Stroke) bool { return s.ID == id })
}

// checkPoints prüft Punkte und begrenzt sie auf die Fläche.
func checkPoints(pts []int) error {
	if len(pts)%3 != 0 {
		return errors.New("ungültige Punkte")
	}
	for i := 0; i < len(pts); i += 3 {
		pts[i] = min(max(pts[i], 0), maxCoord)
		pts[i+1] = min(max(pts[i+1], 0), maxCoord)
		pts[i+2] = min(max(pts[i+2], 0), 100)
	}
	return nil
}

var errFull = errors.New("Das Whiteboard ist voll. Bitte etwas löschen.")

func (in *instance) begin(p payload) (any, error) {
	if !idPattern.MatchString(p.ID) || !kinds[p.Kind] || !colors[p.Color] || p.Size < 5 || p.Size > 1000 {
		return nil, errors.New("ungültiger Strich")
	}
	if in.find(p.ID) >= 0 {
		return nil, nil // schon bekannt, z. B. doppelt geschickt
	}
	if err := checkPoints(p.Pts); err != nil {
		return nil, err
	}
	if len(in.strokes) >= maxStrokes || in.points+len(p.Pts)/3 > maxPoints || len(p.Pts)/3 > maxStrokePoints {
		return nil, errFull
	}
	s := &Stroke{ID: p.ID, Kind: p.Kind, Color: p.Color, Size: p.Size, Pts: p.Pts}
	if s.Pts == nil {
		s.Pts = []int{}
	}
	in.strokes = append(in.strokes, s)
	in.points += s.count()
	in.remember(entry{op: opAdd, strokes: []placed{{len(in.strokes) - 1, s}}})
	return map[string]any{"op": "begin", "stroke": s}, nil
}

// addPoints hängt Punkte an einen Strich. from ist die Nummer des ersten
// neuen Punkts; schon bekannte Punkte werden übersprungen, damit doppelt
// geschickte Nachrichten nichts verdoppeln.
func (in *instance) addPoints(p payload) (any, error) {
	i := in.find(p.ID)
	if i < 0 {
		return nil, nil // z. B. inzwischen wegradiert oder gelöscht
	}
	if err := checkPoints(p.Pts); err != nil {
		return nil, err
	}
	s := in.strokes[i]
	have := s.count()
	if p.From < 0 || p.From > have {
		return nil, errors.New("ungültige Punkte")
	}
	pts := p.Pts[(have-p.From)*3:]
	if len(pts) == 0 {
		return nil, nil
	}
	if have+len(pts)/3 > maxStrokePoints || in.points+len(pts)/3 > maxPoints {
		return nil, errFull
	}
	s.Pts = append(s.Pts, pts...)
	in.points += len(pts) / 3
	return map[string]any{"op": "points", "id": s.ID, "from": have, "pts": pts}, nil
}

// remove nimmt Striche heraus und liefert sie mit ihrer bisherigen Stelle.
func (in *instance) remove(ids []string) []placed {
	var out []placed
	keep := in.strokes[:0:0]
	for i, s := range in.strokes {
		if slices.Contains(ids, s.ID) {
			out = append(out, placed{i, s})
			in.points -= s.count()
			continue
		}
		keep = append(keep, s)
	}
	in.strokes = keep
	return out
}

// insert setzt Striche wieder an ihre alte Stelle (aufsteigend sortiert).
func (in *instance) insert(ps []placed) {
	for _, p := range ps {
		i := min(p.Index, len(in.strokes))
		in.strokes = slices.Insert(in.strokes, i, p.Stroke)
		in.points += p.Stroke.count()
	}
}

func ids(ps []placed) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Stroke.ID
	}
	return out
}

func (in *instance) erase(list []string) any {
	if len(list) == 0 || len(list) > maxStrokes {
		return nil
	}
	gone := in.remove(list)
	if len(gone) == 0 {
		return nil
	}
	in.remember(entry{op: opErase, strokes: gone})
	return map[string]any{"op": "remove", "ids": ids(gone)}
}

func (in *instance) clear() any {
	if len(in.strokes) == 0 {
		return nil
	}
	gone := make([]placed, len(in.strokes))
	for i, s := range in.strokes {
		gone[i] = placed{i, s}
	}
	in.strokes = nil
	in.points = 0
	in.remember(entry{op: opClear, strokes: gone})
	return map[string]any{"op": "clear"}
}

// remember legt einen Schritt in den Verlauf; Wiederholen ist danach leer.
func (in *instance) remember(e entry) {
	in.undo = append(in.undo, e)
	if len(in.undo) > maxHistory {
		in.undo = slices.Delete(in.undo, 0, len(in.undo)-maxHistory)
	}
	in.redo = nil
}

// step macht einen Schritt rückgängig (back) oder wiederholt ihn und legt
// ihn auf den anderen Stapel.
func (in *instance) step(from, to *[]entry, back bool) any {
	if len(*from) == 0 {
		return nil
	}
	e := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, e)
	// Zeichnen fügt hinzu, Radieren und Löschen nehmen weg; rückgängig
	// jeweils umgekehrt.
	adds := (e.op == opAdd) != back
	if adds {
		// Nicht doppelt einfügen (z. B. wenn ein Strich noch da ist).
		var ps []placed
		for _, p := range e.strokes {
			if in.find(p.Stroke.ID) < 0 {
				ps = append(ps, p)
			}
		}
		if in.points+countPoints(ps) > maxPoints || len(in.strokes)+len(ps) > maxStrokes {
			return nil
		}
		in.insert(ps)
		if len(ps) == 0 {
			return nil
		}
		return map[string]any{"op": "add", "items": ps}
	}
	gone := in.remove(ids(e.strokes))
	if len(gone) == 0 {
		return nil
	}
	return map[string]any{"op": "remove", "ids": ids(gone)}
}

func countPoints(ps []placed) int {
	n := 0
	for _, p := range ps {
		n += p.Stroke.count()
	}
	return n
}

// Handle verarbeitet die seltenen Einstellungen, die über den normalen
// Zustand laufen.
func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	p, err := parse(data)
	if err != nil {
		return err
	}
	switch action {
	case "paper":
		if !papers[p.Paper] {
			return errors.New("unbekanntes Papier")
		}
		in.paper = p.Paper
	case "aspect":
		if math.IsNaN(p.Value) || p.Value < 0.2 || p.Value > 5 {
			return errors.New("ungültiges Seitenverhältnis")
		}
		in.aspect = math.Round(p.Value*100) / 100
	case "big":
		in.big = p.On
	case "save":
		in.save = p.On
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

// View enthält nur die Einstellungen; die Striche kommen live (siehe Stream).
func (in *instance) View(a tools.Actor) any {
	return map[string]any{"paper": in.paper, "aspect": in.aspect, "width": Width, "big": in.big, "save": in.save}
}

// Leave: Schüler hinterlassen keine Daten.
func (in *instance) Leave(string) {}
