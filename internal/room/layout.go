package room

import (
	"errors"
	"maps"
	"math"
	"slices"
)

// Die Bühne ist die Fläche der Tafel, auf der die Werkzeuge liegen. Position
// und Größe eines Werkzeugs werden als Anteil der Bühne angegeben (0 bis 1),
// damit das Layout auf jeder Bildschirmgröße gleich aussieht.
//
// Die Lehrkraft legt die Werkzeuge frei ab. Ein neues Werkzeug bekommt seine
// Standardgröße und den ersten freien Platz oder die Stelle, an der sie es
// auf die Bühne gezogen hat. Ist nichts mehr frei, rücken die anderen
// Werkzeuge zusammen (platz.go).

// Rect ist Position und Größe eines Werkzeugs auf der Bühne.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Grid ist das Raster, an dem Werkzeuge einrasten.
type Grid struct {
	On   bool `json:"on"`
	Cols int  `json:"cols"`
	Rows int  `json:"rows"`
}

// GridSizes sind die wählbaren Rastergrößen (Spalten × Zeilen). Die Werte
// lassen sich gut halbieren, dritteln und vierteln.
var GridSizes = [][2]int{{12, 6}, {24, 12}, {48, 24}}

// DefaultGrid ist das Raster eines neuen Raums.
var DefaultGrid = Grid{On: true, Cols: 24, Rows: 12}

const (
	minSize = 0.04 // kleinste Breite/Höhe ohne Raster
	// defaultAspect ist das Seitenverhältnis der Bühne, bis die Tafel ihr
	// echtes meldet.
	defaultAspect = 16.0 / 9.0
)

// LayoutView ist der Teil des Zustands, den Tafel und Lehrkraft für die
// Anordnung brauchen.
type LayoutView struct {
	Grid   Grid            `json:"grid"`
	Rects  map[string]Rect `json:"rects"`
	Aspect float64         `json:"aspect"`
	// Screen ist die Breite der Bühne auf der Tafel in CSS-Pixeln, damit die
	// Vorschau der Lehrkraft dieselben Schriftgrößen verwenden kann.
	Screen int `json:"screen,omitempty"`
	// Colors sind die eigenen Farben einzelner Kacheln (Werkzeug → Farbe).
	// Kacheln ohne Eintrag nutzen das Farbschema der Tafel.
	Colors map[string]string `json:"colors,omitempty"`
}

// TileColors sind die wählbaren Farben einer Kachel ("" = wie das
// Farbschema). Die Farbwerte stehen im CSS ([data-farbe]).
var TileColors = []string{"", "blau", "gruen", "gelb", "orange", "rot", "pink", "lila"}

type layout struct {
	grid   Grid
	rects  map[string]Rect // auch für ausgeblendete Werkzeuge, damit sie an ihren Platz zurückkehren
	aspect float64
	screen int
	colors map[string]string // eigene Kachelfarben, bleiben auch beim Ausblenden
	// made sind die Anordnungen vor jedem Zusammenrücken, die neueste zuletzt.
	made []made
	// cleared ist die Anordnung vor dem letzten Leeren oder nil (leeren.go).
	cleared *cleared
}

func newLayout() layout {
	return layout{grid: DefaultGrid, rects: map[string]Rect{}, aspect: defaultAspect, colors: map[string]string{}}
}

// view liefert die Rechtecke aller angezeigten Werkzeuge.
func (l *layout) view(shown []string) *LayoutView {
	v := &LayoutView{Grid: l.grid, Rects: map[string]Rect{}, Aspect: round(l.aspect), Screen: l.screen}
	for _, id := range shown {
		if r, ok := l.rects[id]; ok {
			v.Rects[id] = r
		}
	}
	// Alle Farben, damit die Lehrkraft sie auch bei Werkzeugen sieht, die
	// gerade nicht auf der Tafel liegen.
	if len(l.colors) > 0 {
		v.Colors = maps.Clone(l.colors)
	}
	return v
}

// place gibt einem neu angezeigten Werkzeug einen Platz: an der Stelle at
// (linke obere Ecke), sonst den alten, sonst einen freien. Ist die Stelle at
// belegt oder nichts frei, rücken die anderen Werkzeuge zusammen. others sind
// die bereits angezeigten Werkzeuge, sizeOf liefert die Standardgrößen.
func (l *layout) place(id string, others []string, sizeOf func(string) [2]float64, at *[2]float64) error {
	var drop *Rect // belegte Stelle, an die das Werkzeug gezogen wurde
	if at != nil {
		if !finite(at[0], at[1]) {
			return errors.New("ungültige Position")
		}
		size := sizeOf(id)
		r := l.snap(Rect{at[0], at[1], size[0], size[1]})
		if slices.Contains(others, id) || !overlapsAny(r, l.rectsOf(others)) {
			return l.set(id, r)
		}
		drop = &r
	} else if r, ok := l.rects[id]; ok {
		if slices.Contains(others, id) || !overlapsAny(r, l.rectsOf(others)) {
			return nil
		}
	}
	before := map[string]Rect{}
	for _, o := range others {
		if r, ok := l.rects[o]; ok {
			before[o] = r
		}
	}
	if l.add(id, others, sizeOf, drop) {
		l.remember(id, before)
	}
	return nil
}

// freeSpot sucht Zeile für Zeile von oben links den ersten Platz der Größe
// size, der nichts überdeckt.
func (l *layout) freeSpot(size [2]float64, taken []Rect) (Rect, bool) {
	c := l.cells()
	cols, rows := c[0], c[1]
	w := math.Min(cols, math.Max(1, math.Round(size[0]*cols)))
	h := math.Min(rows, math.Max(1, math.Round(size[1]*rows)))
	for y := 0.0; y+h <= rows; y++ {
		for x := 0.0; x+w <= cols; x++ {
			r := Rect{x / cols, y / rows, w / cols, h / rows}
			if !overlapsAny(r, taken) {
				return roundRect(r), true
			}
		}
	}
	return Rect{}, false
}

// arrange legt alle angezeigten Werkzeuge einmal in Standardgröße ohne
// Überlappung neben- und untereinander; reicht der Platz nicht, werden sie
// kleiner. Danach bleiben sie frei verschiebbar.
func (l *layout) arrange(shown []string, sizeOf func(string) [2]float64) {
	l.made = nil
	for i, id := range shown {
		l.add(id, shown[:i], sizeOf, nil)
	}
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// setColor gibt einer Kachel eine eigene Farbe ("" = wie das Farbschema).
func (l *layout) setColor(id, color string) error {
	if !slices.Contains(TileColors, color) {
		return errors.New("unbekannte Kachelfarbe")
	}
	if color == "" {
		delete(l.colors, id)
	} else {
		l.colors[id] = color
	}
	return nil
}

// set setzt Position und Größe eines Werkzeugs.
func (l *layout) set(id string, r Rect) error {
	if !finite(r.X, r.Y, r.W, r.H) {
		return errors.New("ungültige Position")
	}
	l.rects[id] = l.snap(r)
	l.made = nil // von Hand geändert: nichts mehr von selbst zurückrücken
	return nil
}

// setGrid ändert das Raster. Beim Einschalten rasten alle Werkzeuge ein.
func (l *layout) setGrid(g Grid) error {
	if !slices.Contains(GridSizes, [2]int{g.Cols, g.Rows}) {
		return errors.New("unbekannte Rastergröße")
	}
	l.grid = g
	l.made = nil
	if g.On {
		for id, r := range l.rects {
			l.rects[id] = l.snap(r)
		}
	}
	return nil
}

// setScreen merkt sich Größe und Seitenverhältnis der Bühne auf der Tafel.
func (l *layout) setScreen(w, h float64) error {
	if !(w >= 100 && h >= 100 && w <= 20000 && h <= 20000) {
		return errors.New("ungültige Bildschirmgröße")
	}
	l.aspect = math.Min(4, math.Max(0.5, w/h))
	l.screen = int(w)
	return nil
}

// snap begrenzt r auf die Bühne und lässt es am Raster einrasten.
func (l *layout) snap(r Rect) Rect {
	minW, minH := minSize, minSize
	if l.grid.On {
		cw, ch := 1/float64(l.grid.Cols), 1/float64(l.grid.Rows)
		r.W = math.Round(r.W/cw) * cw
		r.H = math.Round(r.H/ch) * ch
		r.X = math.Round(r.X/cw) * cw
		r.Y = math.Round(r.Y/ch) * ch
		minW, minH = cw, ch
	}
	r.W = math.Min(1, math.Max(minW, r.W))
	r.H = math.Min(1, math.Max(minH, r.H))
	r.X = math.Min(1-r.W, math.Max(0, r.X))
	r.Y = math.Min(1-r.H, math.Max(0, r.Y))
	return roundRect(r)
}

func overlapsAny(r Rect, others []Rect) bool {
	const eps = 1e-3 // Rects sind auf vier Stellen gerundet
	for _, o := range others {
		if r.X < o.X+o.W-eps && o.X < r.X+r.W-eps && r.Y < o.Y+o.H-eps && o.Y < r.Y+r.H-eps {
			return true
		}
	}
	return false
}

func round(v float64) float64 { return math.Round(v*10000) / 10000 }

func roundRect(r Rect) Rect { return Rect{round(r.X), round(r.Y), round(r.W), round(r.H)} }
