package room

import (
	"errors"
	"math"
	"slices"
)

// Die Bühne ist die Fläche der Tafel, auf der die Werkzeuge liegen. Position
// und Größe eines Werkzeugs werden als Anteil der Bühne angegeben (0 bis 1),
// damit das Layout auf jeder Bildschirmgröße gleich aussieht.
//
// Solange die Lehrkraft nichts verschiebt, ordnet der Raum die Werkzeuge
// automatisch in Kacheln an. Sobald sie ein Werkzeug verschiebt oder in der
// Größe ändert, wird das aktuelle Layout eingefroren und gilt frei.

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
	Auto   bool            `json:"auto"`
	Grid   Grid            `json:"grid"`
	Rects  map[string]Rect `json:"rects"`
	Aspect float64         `json:"aspect"`
	// Screen ist die Breite der Bühne auf der Tafel in CSS-Pixeln, damit die
	// Vorschau der Lehrkraft dieselben Schriftgrößen verwenden kann.
	Screen int `json:"screen,omitempty"`
}

type layout struct {
	manual bool
	grid   Grid
	rects  map[string]Rect // auch für ausgeblendete Werkzeuge, damit sie an ihren Platz zurückkehren
	aspect float64
	screen int
}

func newLayout() layout {
	return layout{grid: DefaultGrid, rects: map[string]Rect{}, aspect: defaultAspect}
}

// view liefert die Rechtecke aller angezeigten Werkzeuge.
func (l *layout) view(shown []string) *LayoutView {
	v := &LayoutView{Auto: !l.manual, Grid: l.grid, Rects: map[string]Rect{}, Aspect: round(l.aspect), Screen: l.screen}
	if l.manual {
		for _, id := range shown {
			if r, ok := l.rects[id]; ok {
				v.Rects[id] = r
			}
		}
	} else {
		v.Rects = autoRects(shown, l.aspect)
	}
	return v
}

// freeze übernimmt die automatische Anordnung als freies Layout.
func (l *layout) freeze(shown []string) {
	if l.manual {
		return
	}
	l.manual = true
	clear(l.rects)
	for id, r := range autoRects(shown, l.aspect) {
		l.rects[id] = l.snap(r)
	}
}

// place sucht für ein neu angezeigtes Werkzeug einen Platz, falls es noch
// keinen hat. others sind die bereits angezeigten Werkzeuge.
func (l *layout) place(id string, others []string) {
	if !l.manual {
		return
	}
	if _, ok := l.rects[id]; ok {
		return
	}
	var taken []Rect
	for _, o := range others {
		if r, ok := l.rects[o]; ok && o != id {
			taken = append(taken, r)
		}
	}
	cols, rows := l.grid.Cols, l.grid.Rows
	if !l.grid.On {
		cols, rows = 48, 24
	}
	for _, size := range [][2]float64{{1.0 / 3, 1.0 / 2}, {1.0 / 4, 1.0 / 3}, {1.0 / 6, 1.0 / 4}} {
		w := math.Max(1, math.Round(size[0]*float64(cols))) / float64(cols)
		h := math.Max(1, math.Round(size[1]*float64(rows))) / float64(rows)
		for y := 0; float64(y)/float64(rows)+h <= 1+1e-9; y++ {
			for x := 0; float64(x)/float64(cols)+w <= 1+1e-9; x++ {
				r := Rect{float64(x) / float64(cols), float64(y) / float64(rows), w, h}
				if !overlapsAny(r, taken) {
					l.rects[id] = roundRect(r)
					return
				}
			}
		}
	}
	// Kein freier Platz: leicht versetzt in die Mitte legen.
	off := float64(len(taken)%5) * 0.03
	l.rects[id] = l.snap(Rect{0.3 + off, 0.25 + off, 0.4, 0.5})
}

// set setzt Position und Größe eines Werkzeugs.
func (l *layout) set(id string, r Rect) error {
	for _, v := range []float64{r.X, r.Y, r.W, r.H} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("ungültige Position")
		}
	}
	l.rects[id] = l.snap(r)
	return nil
}

// setGrid ändert das Raster. Beim Einschalten rasten alle Werkzeuge ein.
func (l *layout) setGrid(g Grid) error {
	if !slices.Contains(GridSizes, [2]int{g.Cols, g.Rows}) {
		return errors.New("unbekannte Rastergröße")
	}
	l.grid = g
	if g.On {
		for id, r := range l.rects {
			l.rects[id] = l.snap(r)
		}
	}
	return nil
}

// arrange schaltet zurück auf automatische Anordnung.
func (l *layout) arrange() {
	l.manual = false
	clear(l.rects)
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

// autoRects verteilt die Werkzeuge in gleich großen Kacheln, Zeile für
// Zeile. In einer unvollständigen letzten Zeile werden die Kacheln breiter.
func autoRects(ids []string, aspect float64) map[string]Rect {
	out := map[string]Rect{}
	n := len(ids)
	if n == 0 {
		return out
	}
	rows := autoRows(n, aspect)
	perRow := (n + rows - 1) / rows
	h := 1 / float64(rows)
	for i, id := range ids {
		row := i / perRow
		inRow := perRow
		if row == rows-1 {
			inRow = n - row*perRow
		}
		col := i - row*perRow
		w := 1 / float64(inRow)
		out[id] = roundRect(Rect{float64(col) * w, float64(row) * h, w, h})
	}
	return out
}

// autoRows wählt die Zeilenzahl so, dass die Kacheln möglichst wenig von
// einem Seitenverhältnis von etwa 4:3 abweichen.
func autoRows(n int, aspect float64) int {
	best, bestScore := 1, math.Inf(1)
	for rows := 1; rows <= n; rows++ {
		cols := (n + rows - 1) / rows
		tile := aspect * float64(rows) / float64(cols)
		score := math.Abs(math.Log(tile / (4.0 / 3.0)))
		if score < bestScore-1e-9 {
			best, bestScore = rows, score
		}
	}
	return best
}

func overlapsAny(r Rect, others []Rect) bool {
	const eps = 1e-6
	for _, o := range others {
		if r.X < o.X+o.W-eps && o.X < r.X+r.W-eps && r.Y < o.Y+o.H-eps && o.Y < r.Y+r.H-eps {
			return true
		}
	}
	return false
}

func round(v float64) float64 { return math.Round(v*10000) / 10000 }

func roundRect(r Rect) Rect { return Rect{round(r.X), round(r.Y), round(r.W), round(r.H)} }
