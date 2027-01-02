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
// Das Whiteboard hat Seiten. Jede Seite hat eigene Striche und eigenes
// Rückgängig; gezeigt wird immer eine Seite für alle. Eine Seite kann ein
// Bild als Hintergrund haben, z. B. eine Seite aus einem PDF (aus GoodNotes
// o. ä. exportiert), auf der die Lehrkraft weiterschreibt. PDFs wandelt die
// Lehrkraft-Ansicht vorher mit PDF.js in Seitenbilder um (wie beim Bild).
// Der Hintergrund liegt oben links und ist Width Einheiten breit, damit
// Striche und Seite auf allen Geräten zueinander passen. Alternativ liegen
// Bilder und PDF-Seiten verschiebbar auf der Seite (siehe bilder.go).
//
// Alles liegt nur im Arbeitsspeicher. Schüler zeichnen nicht mit und
// hinterlassen keine Daten. Metadaten der Bilder werden beim Hochladen
// entfernt (internal/bilddatei).
package whiteboard

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/bilddatei"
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

	// maxPages reicht für ein PDF mit einigen Seiten.
	maxPages = 30
	// maxImage ist die größte Hintergrund-Datei in Bytes.
	maxImage = 10 << 20
	// maxImages begrenzt den Speicher aller Hintergründe und Bilder.
	maxImages = 60 << 20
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

// Grundfarbe der Fläche: "" = Farbe der Kachel (folgt dem Farbschema der
// Tafel), "weiss" = immer weiß wie ein echtes Whiteboard.
var surfaces = map[string]bool{"": true, "weiss": true}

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

func (Tool) New() tools.Instance {
	return &instance{pages: []*page{newPage()}, aspect: 1.6, save: true}
}

// cur ist die gezeigte Seite.
func (in *instance) cur() *page { return in.pages[in.current] }

// pageOf liefert die Seite mit der ID id; leer heißt: die gezeigte Seite.
func (in *instance) pageOf(id string) *page {
	if id == "" {
		return in.cur()
	}
	for _, pg := range in.pages {
		if pg.id == id {
			return pg
		}
	}
	return nil
}

// Stroke ist ein Strich.
type Stroke struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Color string `json:"color"`
	// Size ist die Strichbreite in Einheiten (bei voller Druckstärke etwas mehr).
	Size int `json:"size"`
	// Pts sind die Punkte als x, y, Druck, x, y, Druck, …
	Pts []int `json:"pts"`
	// Straight: gerade Linie oder Form (Pfeil, Rechteck, Tabelle …). Die
	// Punkte werden mit geraden Stücken verbunden statt geglättet, und die
	// Breite bleibt gleich (Druck des ersten Punkts). Ein späterer Punkt mit
	// Druck 0 setzt neu an, ohne Linie vom Punkt davor.
	Straight bool `json:"straight,omitempty"`

	// Nur bei getipptem Text (Art „text“, siehe text.go): der Text, seine
	// fertig umbrochenen Zeilen mit ihren Breiten, und die Breite, auf der er
	// umbrochen wird (0 = bis zum Rand der Fläche).
	Text   string   `json:"text,omitempty"`
	Lines  []string `json:"lines,omitempty"`
	Widths []int    `json:"widths,omitempty"`
	Wrap   int      `json:"wrap,omitempty"`

	// Nur bei verschiebbaren Bildern (Art „bild“, siehe bilder.go): Name der
	// Datei zum Abruf, die Datei selbst und Höhe/Breite.
	Image string `json:"image,omitempty"`
	pic   *picture
	ratio float64
}

// count ist die Zahl der Punkte. Zeichen in Texten zählen für die
// Speichergrenze mit.
func (s *Stroke) count() int { return len(s.Pts)/3 + len(s.Text)/4 }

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
	opMove  = "move"  // Striche verschoben
	opText  = "text"  // Text getippt oder geändert
)

type entry struct {
	op      string
	strokes []placed
	// Bei opMove und opText: group hält die vielen kleinen Schritte eines
	// Ziehens oder Tippens zu einem Eintrag zusammen.
	group string
	// Nur bei opMove: welche Striche von wo nach wo.
	moves []move
	// Nur bei opText: der Text vorher und nachher (nil = nicht da) und seine Stelle.
	id            string
	index         int
	before, after *Stroke
}

// move verschiebt einen Strich; die Lage ist die seines ersten Punkts, bei
// Bildern dazu die Breite (sonst 0).
type move struct {
	id       string
	from, to [3]int
}

// position ist die Lage eines Strichs in einer Nachricht.
type position struct {
	ID string `json:"id"`
	X  int    `json:"x"`
	Y  int    `json:"y"`
	// Nur bei Bildern: Breite (0 = bleibt) und Höhe. Die Höhe folgt immer
	// der Breite; Angaben vom Browser zählen nicht.
	W int `json:"w,omitempty"`
	H int `json:"h,omitempty"`
}

// background ist der Hintergrund einer Seite.
type background struct {
	id   string // zufällig, Teil der Adresse
	data []byte
	mime string
}

// page ist eine Seite mit eigenen Strichen und eigenem Verlauf.
type page struct {
	id      string
	bg      *background // nil = nur Papier
	strokes []*Stroke

	undo, redo []entry
}

func newID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func newPage() *page { return &page{id: newID()} }

type instance struct {
	pages   []*page
	current int // Stelle der gezeigten Seite
	points  int // Punkte aller Striche auf allen Seiten
	paper   string
	surface string   // Grundfarbe der Fläche (siehe surfaces)
	aspect  float64  // Breite/Höhe der Kachel, damit schmale Schülergeräte die Form kennen
	big     bool     // auf Schülergeräten bildschirmfüllend zeigen
	save    bool     // Schüler dürfen das Whiteboard als Bild speichern
	pending *picture // hochgeladen, aber noch nicht auf einer Seite
}

type payload struct {
	Page     string   `json:"page"` // Seite, auf die sich die Aktion bezieht ("" = gezeigte)
	Index    *int     `json:"index"`
	ID       string   `json:"id"`
	IDs      []string `json:"ids"`
	Kind     string   `json:"kind"`
	Color    string   `json:"color"`
	Size     int      `json:"size"`
	From     int      `json:"from"`
	Pts      []int    `json:"pts"`
	Straight bool     `json:"straight"`
	Paper    string   `json:"paper"`
	Surface  string   `json:"surface"`
	Value    float64  `json:"value"`
	On       bool     `json:"on"`

	// Verschieben: neue Lage der Striche, Kennung des Ziehens, und ob noch
	// weitere Schritte folgen.
	Items []position `json:"items"`
	Group string     `json:"group"`
	Live  bool       `json:"live"`

	// Getippter Text (siehe text.go).
	Text   string   `json:"text"`
	Lines  []string `json:"lines"`
	Widths []int    `json:"widths"`
	Wrap   int      `json:"wrap"`

	Ref string `json:"ref"` // Kennung eines hochgeladenen Bildes

	// Laserpointer: Strich fertig, Laser sofort aus (siehe laser.go).
	End bool `json:"end"`
	Off bool `json:"off"`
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
	case "begin", "points", "shape", "end", "image", "text", "erase", "move", "undo", "redo", "clear", "laser":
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
	pg := in.pageOf(p.Page)
	if pg == nil {
		return tools.Live{}, true, nil // Seite inzwischen entfernt
	}
	var out map[string]any
	switch action {
	case "begin":
		out, err = in.begin(pg, p)
	case "points":
		out, err = in.addPoints(pg, p)
	case "shape":
		out, err = in.shape(pg, p)
	case "end":
		if idPattern.MatchString(p.ID) {
			out = map[string]any{"op": "end", "id": p.ID}
		}
	case "image":
		out, err = in.place(pg, p)
	case "text":
		out, err = in.text(pg, p)
	case "erase":
		out = in.erase(pg, p.IDs)
	case "move":
		out = in.move(pg, p)
	case "undo":
		out = in.step(pg, &pg.undo, &pg.redo, true)
	case "redo":
		out = in.step(pg, &pg.redo, &pg.undo, false)
	case "clear":
		out = in.clear(pg)
	case "laser":
		out, err = laser(p)
	}
	if err != nil {
		return tools.Live{}, true, err
	}
	if out == nil {
		return tools.Live{}, true, nil
	}
	// Jede Nachricht nennt ihre Seite, damit Geräte, die gerade eine andere
	// zeigen, sie nicht auf die falsche Seite zeichnen.
	out["page"] = pg.id
	return tools.Live{All: out}, true, nil
}

// all ist der vollständige Stand für ein Gerät, das neu dazukommt.
func (in *instance) all() map[string]any {
	pg := in.cur()
	strokes := pg.strokes
	if strokes == nil {
		strokes = []*Stroke{}
	}
	return map[string]any{"op": "all", "page": pg.id, "strokes": strokes}
}

func (pg *page) find(id string) int {
	return slices.IndexFunc(pg.strokes, func(s *Stroke) bool { return s.ID == id })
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

func (in *instance) begin(pg *page, p payload) (map[string]any, error) {
	if !idPattern.MatchString(p.ID) || !kinds[p.Kind] || !colors[p.Color] || p.Size < 5 || p.Size > 1000 {
		return nil, errors.New("ungültiger Strich")
	}
	if pg.find(p.ID) >= 0 {
		return nil, nil // schon bekannt, z. B. doppelt geschickt
	}
	if err := checkPoints(p.Pts); err != nil {
		return nil, err
	}
	if len(pg.strokes) >= maxStrokes || in.points+len(p.Pts)/3 > maxPoints || len(p.Pts)/3 > maxStrokePoints {
		return nil, errFull
	}
	s := &Stroke{ID: p.ID, Kind: p.Kind, Color: p.Color, Size: p.Size, Pts: p.Pts, Straight: p.Straight}
	if s.Pts == nil {
		s.Pts = []int{}
	}
	pg.strokes = append(pg.strokes, s)
	in.points += s.count()
	pg.remember(entry{op: opAdd, strokes: []placed{{len(pg.strokes) - 1, s}}})
	return map[string]any{"op": "begin", "stroke": s}, nil
}

// addPoints hängt Punkte an einen Strich. from ist die Nummer des ersten
// neuen Punkts; schon bekannte Punkte werden übersprungen, damit doppelt
// geschickte Nachrichten nichts verdoppeln.
func (in *instance) addPoints(pg *page, p payload) (map[string]any, error) {
	i := pg.find(p.ID)
	if i < 0 {
		return nil, nil // z. B. inzwischen wegradiert oder gelöscht
	}
	if err := checkPoints(p.Pts); err != nil {
		return nil, err
	}
	s := pg.strokes[i]
	if s.boxed() {
		return nil, errors.New("ungültige Punkte")
	}
	have := s.count()
	if p.From < 0 || p.From > have {
		return nil, errors.New("ungültige Punkte")
	}
	known := (have - p.From) * 3
	if known >= len(p.Pts) {
		return nil, nil // alles schon bekannt, z. B. verspätet geschickt
	}
	pts := p.Pts[known:]
	if have+len(pts)/3 > maxStrokePoints || in.points+len(pts)/3 > maxPoints {
		return nil, errFull
	}
	s.Pts = append(s.Pts, pts...)
	in.points += len(pts) / 3
	return map[string]any{"op": "points", "id": s.ID, "from": have, "pts": pts}, nil
}

// shape ersetzt die Punkte eines Strichs durch eine gerade Linie oder Form,
// die der Browser erkannt hat (Stift am Ende kurz stillgehalten). Der
// Strich behält seine Stelle im Verlauf: Rückgängig nimmt die Form weg.
func (in *instance) shape(pg *page, p payload) (map[string]any, error) {
	i := pg.find(p.ID)
	if i < 0 {
		return nil, nil // inzwischen wegradiert oder gelöscht
	}
	if len(p.Pts) < 6 {
		return nil, errors.New("ungültige Form")
	}
	if err := checkPoints(p.Pts); err != nil {
		return nil, err
	}
	s := pg.strokes[i]
	if s.boxed() {
		return nil, errors.New("ungültige Form")
	}
	if len(p.Pts)/3 > maxStrokePoints || in.points-s.count()+len(p.Pts)/3 > maxPoints {
		return nil, errFull
	}
	in.points += len(p.Pts)/3 - s.count()
	s.Pts = p.Pts
	s.Straight = true
	return map[string]any{"op": "shape", "id": s.ID, "pts": s.Pts}, nil
}

// remove nimmt Striche heraus und liefert sie mit ihrer bisherigen Stelle.
func (in *instance) remove(pg *page, ids []string) []placed {
	var out []placed
	keep := pg.strokes[:0:0]
	for i, s := range pg.strokes {
		if slices.Contains(ids, s.ID) {
			out = append(out, placed{i, s})
			in.points -= s.count()
			continue
		}
		keep = append(keep, s)
	}
	pg.strokes = keep
	return out
}

// insert setzt Striche wieder an ihre alte Stelle (aufsteigend sortiert).
func (in *instance) insert(pg *page, ps []placed) {
	for _, p := range ps {
		i := min(p.Index, len(pg.strokes))
		pg.strokes = slices.Insert(pg.strokes, i, p.Stroke)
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

func (in *instance) erase(pg *page, list []string) map[string]any {
	if len(list) == 0 || len(list) > maxStrokes {
		return nil
	}
	gone := in.remove(pg, list)
	if len(gone) == 0 {
		return nil
	}
	pg.remember(entry{op: opErase, strokes: gone})
	return map[string]any{"op": "remove", "ids": ids(gone)}
}

// position liefert die Lage des Strichs: seinen ersten Punkt und bei Bildern
// die Breite.
func (s *Stroke) position() [3]int { return [3]int{s.Pts[0], s.Pts[1], s.width()} }

// place ist die Lage des Strichs für eine Nachricht.
func (s *Stroke) place() position {
	p := position{ID: s.ID, X: s.Pts[0], Y: s.Pts[1], W: s.width()}
	if p.W > 0 {
		p.H = s.Pts[4] - s.Pts[1]
	}
	return p
}

// moveTo verschiebt den Strich so, dass sein erster Punkt bei to liegt. Er
// bleibt dabei ganz innerhalb der erlaubten Koordinaten und behält seine Form.
// Bilder bekommen dabei die Breite to[2].
func (s *Stroke) moveTo(to [3]int) {
	s.resize(to[2])
	for axis := range 2 {
		lo, hi := s.Pts[axis], s.Pts[axis]
		for i := axis; i < len(s.Pts); i += 3 {
			lo, hi = min(lo, s.Pts[i]), max(hi, s.Pts[i])
		}
		d := min(max(to[axis], 0), maxCoord) - s.Pts[axis]
		d = min(max(d, -lo), maxCoord-hi)
		for i := axis; i < len(s.Pts); i += 3 {
			s.Pts[i] += d
		}
	}
}

// index ordnet den IDs der Seite ihre Striche zu.
func (pg *page) index() map[string]*Stroke {
	m := make(map[string]*Stroke, len(pg.strokes))
	for _, s := range pg.strokes {
		m[s.ID] = s
	}
	return m
}

// move verschiebt Striche an eine neue Lage. Beim Ziehen kommen viele solche
// Nachrichten mit derselben group; zusammen sind sie ein Schritt im Verlauf.
// Die Lage ist absolut, doppelte Nachrichten verschieben also nichts doppelt.
func (in *instance) move(pg *page, p payload) map[string]any {
	if !idPattern.MatchString(p.Group) || len(p.Items) == 0 || len(p.Items) > maxStrokes {
		return nil
	}
	strokes := pg.index()
	var e *entry
	known := map[string]int{} // Stelle in e.moves
	if n := len(pg.undo); n > 0 && pg.undo[n-1].op == opMove && pg.undo[n-1].group == p.Group {
		e = &pg.undo[n-1]
		for i, m := range e.moves {
			known[m.id] = i
		}
	}
	var out []position
	for _, it := range p.Items {
		s := strokes[it.ID]
		if s == nil || len(s.Pts) == 0 {
			continue // inzwischen wegradiert oder gelöscht
		}
		if e == nil {
			pg.remember(entry{op: opMove, group: p.Group})
			e = &pg.undo[len(pg.undo)-1]
		}
		from := s.position()
		s.moveTo([3]int{it.X, it.Y, it.W})
		to := s.position()
		if i, ok := known[s.ID]; ok {
			e.moves[i].to = to
		} else {
			known[s.ID] = len(e.moves)
			e.moves = append(e.moves, move{s.ID, from, to})
		}
		out = append(out, s.place())
	}
	if len(out) == 0 {
		return nil
	}
	// Wieder ganz am Anfang (z. B. Ziehen abgebrochen): kein Schritt nötig.
	if !p.Live && !slices.ContainsFunc(e.moves, func(m move) bool { return m.from != m.to }) {
		pg.undo = pg.undo[:len(pg.undo)-1]
	}
	res := map[string]any{"op": "move", "items": out, "group": p.Group}
	if p.Live {
		res["live"] = true
	}
	return res
}

// stepMove schiebt Striche zurück (back) oder wieder an die neue Lage.
func (in *instance) stepMove(pg *page, e entry, back bool) map[string]any {
	strokes := pg.index()
	var out []position
	for _, m := range e.moves {
		s := strokes[m.id]
		if s == nil {
			continue
		}
		if back {
			s.moveTo(m.from)
		} else {
			s.moveTo(m.to)
		}
		out = append(out, s.place())
	}
	if len(out) == 0 {
		return nil
	}
	return map[string]any{"op": "move", "items": out}
}

func (in *instance) clear(pg *page) map[string]any {
	if len(pg.strokes) == 0 {
		return nil
	}
	gone := make([]placed, len(pg.strokes))
	for i, s := range pg.strokes {
		gone[i] = placed{i, s}
		in.points -= s.count()
	}
	pg.strokes = nil
	pg.remember(entry{op: opClear, strokes: gone})
	return map[string]any{"op": "clear"}
}

// remember legt einen Schritt in den Verlauf; Wiederholen ist danach leer.
func (pg *page) remember(e entry) {
	pg.undo = append(pg.undo, e)
	if len(pg.undo) > maxHistory {
		pg.undo = slices.Delete(pg.undo, 0, len(pg.undo)-maxHistory)
	}
	pg.redo = nil
}

// step macht einen Schritt rückgängig (back) oder wiederholt ihn und legt
// ihn auf den anderen Stapel.
func (in *instance) step(pg *page, from, to *[]entry, back bool) map[string]any {
	if len(*from) == 0 {
		return nil
	}
	e := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, e)
	if e.op == opMove {
		return in.stepMove(pg, e, back)
	}
	if e.op == opText {
		return in.stepText(pg, e, back)
	}
	// Zeichnen fügt hinzu, Radieren und Löschen nehmen weg; rückgängig
	// jeweils umgekehrt.
	adds := (e.op == opAdd) != back
	if adds {
		// Nicht doppelt einfügen (z. B. wenn ein Strich noch da ist).
		var ps []placed
		for _, p := range e.strokes {
			if pg.find(p.Stroke.ID) < 0 {
				ps = append(ps, p)
			}
		}
		if in.points+countPoints(ps) > maxPoints || len(pg.strokes)+len(ps) > maxStrokes {
			return nil
		}
		in.insert(pg, ps)
		if len(ps) == 0 {
			return nil
		}
		return map[string]any{"op": "add", "items": ps}
	}
	gone := in.remove(pg, ids(e.strokes))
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

func (pg *page) countPoints() int {
	n := 0
	for _, s := range pg.strokes {
		n += s.count()
	}
	return n
}

// ---------- Seiten und Hintergründe ----------

func (in *instance) imageBytes() int {
	n := 0
	for _, pg := range in.pages {
		if pg.bg != nil {
			n += len(pg.bg.data)
		}
	}
	in.pictures(func(p *picture) { n += len(p.data) })
	return n
}

// Size liefert den Speicher aller Hintergründe und Bilder (für die Speichergrenzen).
func (in *instance) Size() int { return in.imageBytes() }

// empty meldet eine Seite ohne Hintergrund und ohne Striche.
func (pg *page) empty() bool { return pg.bg == nil && len(pg.strokes) == 0 }

// Upload legt ein Bild (z. B. eine PDF-Seite) als neue Seite mit
// Hintergrund hinten an und zeigt sie. Ist das Whiteboard noch ganz leer,
// ersetzt es die leere Seite. Verschiebbare Bilder (KindElement) nimmt
// uploadPicture an.
func (in *instance) Upload(u tools.Upload) error {
	if u.Kind != tools.KindDefault && u.Kind != tools.KindElement {
		return errors.New("das Whiteboard nimmt nur Bilder an")
	}
	if len(u.Data) > maxImage {
		return fmt.Errorf("das Bild ist zu groß (höchstens %d MB)", maxImage>>20)
	}
	if u.Kind == tools.KindElement {
		return in.uploadPicture(u)
	}
	onlyEmpty := len(in.pages) == 1 && in.pages[0].empty()
	if !onlyEmpty && len(in.pages) >= maxPages {
		return fmt.Errorf("es sind höchstens %d Seiten möglich, bitte erst eine entfernen", maxPages)
	}
	clean, mime, err := bilddatei.Clean(u.Data)
	if err != nil {
		return err
	}
	if in.imageBytes()+len(clean) > maxImages {
		in.Trim()
	}
	if in.imageBytes()+len(clean) > maxImages {
		return fmt.Errorf("zusammen sind höchstens %d MB Seitenbilder möglich, bitte erst eine Seite entfernen", maxImages>>20)
	}
	pg := newPage()
	pg.bg = &background{id: newID(), data: clean, mime: mime}
	if onlyEmpty {
		in.pages[0] = pg
		in.current = 0
		return nil
	}
	in.pages = append(in.pages, pg)
	in.current = len(in.pages) - 1
	return nil
}

// File liefert den Hintergrund einer Seite oder ein Bild anhand seiner ID.
func (in *instance) File(name string) (tools.File, bool) {
	for _, pg := range in.pages {
		if pg.bg != nil && pg.bg.id == name {
			return tools.File{Data: pg.bg.data, Mime: pg.bg.mime}, true
		}
	}
	var f tools.File
	in.pictures(func(p *picture) {
		if p.id == name {
			f = tools.File{Data: p.data, Mime: p.mime}
		}
	})
	return f, f.Data != nil
}

// removePage nimmt eine Seite heraus. Die letzte Seite wird stattdessen
// durch eine leere ersetzt.
func (in *instance) removePage(id string) {
	i := slices.IndexFunc(in.pages, func(pg *page) bool { return pg.id == id })
	if i < 0 {
		return
	}
	in.points -= in.pages[i].countPoints()
	if len(in.pages) == 1 {
		in.pages[0] = newPage()
		in.current = 0
		return
	}
	in.pages = slices.Delete(in.pages, i, i+1)
	if in.current > i || in.current >= len(in.pages) {
		in.current--
	}
	in.current = max(0, in.current)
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
	case "surface":
		if !surfaces[p.Surface] {
			return errors.New("unbekannte Grundfarbe")
		}
		in.surface = p.Surface
	case "aspect":
		if math.IsNaN(p.Value) || p.Value < 0.2 || p.Value > 5 {
			return errors.New("ungültiges Seitenverhältnis")
		}
		in.aspect = math.Round(p.Value*100) / 100
	case "big":
		in.big = p.On
	case "save":
		in.save = p.On
	case "page":
		// Seite zeigen: per ID oder per Stelle (z. B. erste neue PDF-Seite).
		i := slices.IndexFunc(in.pages, func(pg *page) bool { return pg.id == p.ID })
		if p.Index != nil {
			i = *p.Index
		}
		if i < 0 || i >= len(in.pages) {
			return errors.New("diese Seite gibt es nicht mehr")
		}
		in.current = i
	case "addPage":
		// Leere Seite hinter der gezeigten einfügen.
		if len(in.pages) >= maxPages {
			return fmt.Errorf("es sind höchstens %d Seiten möglich", maxPages)
		}
		in.current++
		in.pages = slices.Insert(in.pages, in.current, newPage())
	case "removePage":
		if p.ID == "" {
			p.ID = in.cur().id
		}
		in.removePage(p.ID)
	case "removeAll":
		in.pages = []*page{newPage()}
		in.current = 0
		in.points = 0
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

// View enthält die Einstellungen und die Seiten; die Striche kommen live
// (siehe Stream). bg ist die ID des Hintergrunds der gezeigten Seite, die
// Adresse baut das Frontend (/api/rooms/{code}/werkzeuge/whiteboard/{bg}).
func (in *instance) View(a tools.Actor) any {
	pg := in.cur()
	bg := ""
	if pg.bg != nil {
		bg = pg.bg.id
	}
	v := map[string]any{
		"paper": in.paper, "surface": in.surface, "aspect": in.aspect, "width": Width, "big": in.big, "save": in.save,
		"page": pg.id, "bg": bg, "index": in.current, "count": len(in.pages),
	}
	if a.Role == tools.RoleTeacher {
		// Für die Seitenleiste der Lehrkraft: Seiten mit Hintergrund.
		list := make([]map[string]any, len(in.pages))
		for i, p := range in.pages {
			item := map[string]any{"id": p.id, "strokes": len(p.strokes)}
			if p.bg != nil {
				item["bg"] = p.bg.id
			}
			list[i] = item
		}
		v["pages"] = list
		v["maxPages"] = maxPages
		v["maxPictures"] = maxPictures
	}
	return v
}

// Leave: Schüler hinterlassen keine Daten.
func (in *instance) Leave(string) {}
