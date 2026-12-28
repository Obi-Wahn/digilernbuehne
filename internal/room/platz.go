package room

import (
	"math"
	"slices"
)

// Platz schaffen: Passt ein neues Werkzeug nirgends mehr hin, rücken die
// vorhandenen zusammen. Gesucht wird ein Bereich der Bühne, dessen Rand kein
// Werkzeug schneidet (zum Beispiel eine Reihe, eine Spalte, eine einzelne
// Kachel oder die ganze Bühne). In ihm entsteht an einer Schnittlinie ein
// Streifen für das neue Werkzeug. Dafür verschwinden erst Lücken, dann werden
// die Werkzeuge des Bereichs schmaler oder niedriger. So bleibt die Anordnung
// erkennbar, und nichts überdeckt sich neu.

const (
	// smallest ist der Anteil der Standardgröße, mit dem ein neues Werkzeug
	// noch in eine Lücke gelegt wird, bevor andere dafür rücken müssen.
	smallest = 0.75
	// cellTol gleicht Rundungsfehler aus (in Rasterzellen).
	cellTol = 0.05
	maxMade = 32
	// dropWeight sagt, wie wichtig die Stelle ist, an die ein Werkzeug
	// gezogen wurde, verglichen mit den Kosten aus cost.
	dropWeight = 1.0
	// unusedWeight bewertet Leerraum, der dabei neben ihm übrig bleibt.
	unusedWeight = 3.0
)

// made merkt sich, wie die Werkzeuge lagen, bevor sie für id gerückt sind.
type made struct {
	id     string
	before map[string]Rect
}

// span ist ein Werkzeug in Rasterzellen, je Achse (0 = x, 1 = y) Anfang und Ende.
type span struct{ from, to [2]float64 }

func (s span) size(axis int) float64 { return s.to[axis] - s.from[axis] }

// cells liefert die Einteilung der Bühne, ohne Raster eine feine.
func (l *layout) cells() [2]float64 {
	if !l.grid.On {
		return [2]float64{48, 24}
	}
	return [2]float64{float64(l.grid.Cols), float64(l.grid.Rows)}
}

func (l *layout) toSpan(r Rect) span {
	c := l.cells()
	s := span{[2]float64{r.X * c[0], r.Y * c[1]}, [2]float64{(r.X + r.W) * c[0], (r.Y + r.H) * c[1]}}
	if l.grid.On {
		for a := range 2 {
			s.from[a], s.to[a] = math.Round(s.from[a]), math.Round(s.to[a])
		}
	}
	return s
}

func (l *layout) toRect(s span) Rect {
	c := l.cells()
	return roundRect(Rect{s.from[0] / c[0], s.from[1] / c[1], s.size(0) / c[0], s.size(1) / c[1]})
}

// add legt id auf einen freien Platz. Gibt es keinen, rücken die anderen
// Werkzeuge zusammen; dann ist das Ergebnis true. Mit drop hat die Lehrkraft
// das Werkzeug auf andere gezogen: Dann entsteht der Platz möglichst dort,
// auch wenn anderswo noch etwas frei ist.
func (l *layout) add(id string, others []string, sizeOf func(string) [2]float64, drop *Rect) bool {
	var taken []Rect
	for _, o := range others {
		if r, ok := l.rects[o]; ok {
			taken = append(taken, r)
		}
	}
	size := sizeOf(id)
	if drop != nil {
		if r, ok := l.nearSpot(*drop, taken); ok {
			l.rects[id] = r
			return false
		}
		if l.makeRoom(id, others, sizeOf, drop) {
			return true
		}
	}
	for _, f := range []float64{1, 0.9, 0.8, smallest} {
		if r, ok := l.freeSpot([2]float64{size[0] * f, size[1] * f}, taken); ok {
			l.rects[id] = r
			return false
		}
	}
	if l.makeRoom(id, others, sizeOf, nil) {
		return true
	}
	// Selbst zusammengerückt ist kein Platz mehr: leicht versetzt in die Mitte.
	off := float64(len(taken)%5) * 0.03
	l.rects[id] = l.snap(Rect{(1-size[0])/2 + off, (1-size[1])/2 + off, size[0], size[1]})
	return false
}

// nearSpot sucht den freien Platz, der der Stelle drop am nächsten ist. Er
// darf höchstens eine viertel Kachel daneben liegen, sonst hätte die Lehrkraft
// etwas anderes gemeint.
func (l *layout) nearSpot(drop Rect, taken []Rect) (Rect, bool) {
	c := l.cells()
	stepX, stepY := math.Round(drop.W*c[0]/4), math.Round(drop.H*c[1]/4)
	best, found := Rect{}, false
	for dy := -stepY; dy <= stepY; dy++ {
		for dx := -stepX; dx <= stepX; dx++ {
			r := l.snap(Rect{drop.X + dx/c[0], drop.Y + dy/c[1], drop.W, drop.H})
			if !overlapsAny(r, taken) && (!found || centerDistance(r, drop) < centerDistance(best, drop)) {
				best, found = r, true
			}
		}
	}
	return best, found
}

func centerDistance(a, b Rect) float64 {
	return math.Hypot(a.X+a.W/2-b.X-b.W/2, a.Y+a.H/2-b.Y-b.H/2)
}

// makeRoom probiert alle Bereiche, Richtungen, Schnittlinien und
// Streifenbreiten durch und nimmt die Anordnung, die am wenigsten stört. Mit
// drop soll das neue Werkzeug außerdem nahe an dieser Stelle liegen.
func (l *layout) makeRoom(id string, others []string, sizeOf func(string) [2]float64, drop *Rect) bool {
	cells := l.cells()
	inCells := func(id string) [2]float64 {
		s := sizeOf(id)
		return [2]float64{math.Max(1, math.Round(s[0]*cells[0])), math.Max(1, math.Round(s[1]*cells[1]))}
	}
	var ids []string
	var tiles []span
	var std [][2]float64
	for _, o := range others {
		if r, ok := l.rects[o]; ok {
			ids, tiles, std = append(ids, o), append(tiles, l.toSpan(r)), append(std, inCells(o))
		}
	}
	want := inCells(id)
	edges := [2][]float64{edgesOf(tiles, 0, cells[0]), edgesOf(tiles, 1, cells[1])}

	best := math.Inf(1)
	var bestTiles []span
	var bestNew span
	for region := range regions(edges) {
		inside, ok := within(tiles, region)
		if !ok || len(inside) == 0 {
			continue
		}
		for axis := range 2 {
			for _, cut := range edges[axis] {
				if cut < region.from[axis]-cellTol || cut > region.to[axis]+cellTol || crosses(tiles, inside, axis, cut) {
					continue
				}
				for width := math.Ceil(want[axis] / 2); width <= want[axis] && width < region.size(axis); width++ {
					moved, strip, ok := l.squeeze(tiles, inside, region, edges[axis], axis, cut, width)
					if !ok {
						continue
					}
					// Quer zum Streifen füllt das neue Werkzeug den Bereich,
					// aber nicht als überlanges Band.
					unused := 0.0 // Leerraum neben dem neuen Werkzeug, Anteil der Bühne
					if cross := 1 - axis; strip.size(cross) > 2*want[cross] {
						unused = width * (strip.size(cross) - want[cross]) / (cells[0] * cells[1])
						if drop != nil {
							at := l.toSpan(*drop).from[cross]
							strip.from[cross] = math.Max(strip.from[cross], math.Min(at, strip.to[cross]-want[cross]))
						}
						strip.to[cross] = strip.from[cross] + want[cross]
					}
					c := cost(tiles, moved, std, strip, want)
					if drop != nil {
						c += dropWeight*centerDistance(l.toRect(strip), *drop) + unusedWeight*unused
					}
					if c < best-1e-9 {
						best, bestTiles, bestNew = c, moved, strip
					}
				}
			}
		}
	}
	if bestTiles == nil {
		return false
	}
	for i, o := range ids {
		if bestTiles[i] != tiles[i] {
			l.rects[o] = l.toRect(bestTiles[i])
		}
	}
	l.rects[id] = l.toRect(bestNew)
	return true
}

// edgesOf liefert alle Kanten der Werkzeuge und der Bühne auf einer Achse.
func edgesOf(tiles []span, axis int, end float64) []float64 {
	e := []float64{0, end}
	for _, t := range tiles {
		e = append(e, t.from[axis], t.to[axis])
	}
	slices.Sort(e)
	return slices.CompactFunc(e, func(a, b float64) bool { return math.Abs(b-a) < cellTol })
}

// regions läuft über alle Rechtecke, deren Seiten auf Kanten liegen.
func regions(edges [2][]float64) func(func(span) bool) {
	return func(yield func(span) bool) {
		for i, x0 := range edges[0] {
			for _, x1 := range edges[0][i+1:] {
				for j, y0 := range edges[1] {
					for _, y1 := range edges[1][j+1:] {
						if !yield(span{[2]float64{x0, y0}, [2]float64{x1, y1}}) {
							return
						}
					}
				}
			}
		}
	}
}

// within liefert die Werkzeuge im Bereich; ok ist false, wenn eines über
// seinen Rand ragt.
func within(tiles []span, region span) (inside []int, ok bool) {
	for i, t := range tiles {
		overlap, contained := true, true
		for a := range 2 {
			overlap = overlap && t.from[a] < region.to[a]-cellTol && t.to[a] > region.from[a]+cellTol
			contained = contained && t.from[a] > region.from[a]-cellTol && t.to[a] < region.to[a]+cellTol
		}
		if overlap && !contained {
			return nil, false
		}
		if overlap {
			inside = append(inside, i)
		}
	}
	return inside, true
}

func crosses(tiles []span, inside []int, axis int, cut float64) bool {
	return slices.ContainsFunc(inside, func(i int) bool {
		return tiles[i].from[axis] < cut-cellTol && tiles[i].to[axis] > cut+cellTol
	})
}

// squeeze schafft im Bereich bei cut einen Streifen der Breite width. Alle
// Kanten wandern dabei in gleicher Reihenfolge, deshalb kann sich nichts neu
// überdecken.
func (l *layout) squeeze(tiles []span, inside []int, region span, edges []float64, axis int, cut, width float64) (moved []span, strip span, ok bool) {
	// Abschnitte zwischen den Kanten: Lücken und von Werkzeugen belegte.
	type part struct {
		from, to float64
		gap      bool
	}
	var parts []part
	var gaps, used float64
	for i := 1; i < len(edges); i++ {
		p := part{edges[i-1], edges[i], true}
		if p.from < region.from[axis]-cellTol || p.to > region.to[axis]+cellTol {
			continue
		}
		for _, t := range inside {
			if tiles[t].from[axis] < p.to-cellTol && tiles[t].to[axis] > p.from+cellTol {
				p.gap = false
			}
		}
		if p.gap {
			gaps += p.to - p.from
		} else {
			used += p.to - p.from
		}
		parts = append(parts, p)
	}
	fromGaps := math.Min(gaps, width)
	keepGap, keepUsed := 1.0, (used-(width-fromGaps))/used
	if gaps > 0 {
		keepGap = 1 - fromGaps/gaps
	}
	if keepUsed <= 0 {
		return nil, span{}, false
	}
	// shift liefert die neue Lage einer Kante, ohne den Streifen mitzuzählen.
	shift := func(v float64) float64 {
		at := region.from[axis]
		for _, p := range parts {
			keep := keepUsed
			if p.gap {
				keep = keepGap
			}
			at += keep * (math.Min(math.Max(v, p.from), p.to) - p.from)
		}
		if l.grid.On {
			at = math.Round(at)
		}
		return at
	}
	moved = slices.Clone(tiles)
	for _, i := range inside {
		t := &moved[i]
		after := t.from[axis] > cut-cellTol
		t.from[axis], t.to[axis] = shift(t.from[axis]), shift(t.to[axis])
		if after {
			t.from[axis] += width
			t.to[axis] += width
		}
		if t.size(axis) < 1 {
			return nil, span{}, false
		}
	}
	strip = region
	strip.from[axis] = shift(cut)
	strip.to[axis] = strip.from[axis] + width
	return moved, strip, true
}

// cost bewertet eine Anordnung: Werkzeuge sollen nicht viel kleiner als ihre
// Standardgröße werden, sich wenig ändern, und möglichst viele sollen ganz
// bleiben, wie sie sind.
func cost(before, after []span, std [][2]float64, added span, want [2]float64) float64 {
	tooSmall := func(size, std float64) float64 {
		miss := math.Max(0, 1-size/std)
		c := 4 * miss * miss
		if miss > 0.5 {
			c += 8 * (miss - 0.5)
		}
		return c
	}
	sum := 0.0
	for a := range 2 {
		sum += tooSmall(added.size(a), want[a])
		// Viel größer als nötig soll das neue Werkzeug auch nicht werden.
		sum += 0.15 * math.Max(0, added.size(a)/want[a]-1)
		for i := range after {
			if before[i] == after[i] {
				continue
			}
			lost := 1 - after[i].size(a)/before[i].size(a)
			sum += tooSmall(after[i].size(a), std[i][a]) + lost*lost/2 + 0.01
			if before[i].from[a] != after[i].from[a] {
				sum += 0.01 // lieber rechts oder unten anfügen
			}
		}
	}
	return sum
}

// remember merkt sich die Anordnung, bevor Werkzeuge für id rücken.
func (l *layout) remember(id string, before map[string]Rect) {
	l.made = append(l.made, made{id, before})
	if len(l.made) > maxMade {
		l.made = slices.Delete(l.made, 0, 1)
	}
}

// remove räumt auf, nachdem ein Werkzeug von der Tafel genommen wurde; shown
// sind die übrigen. Waren andere dafür gerückt und hat die Lehrkraft seitdem
// nichts von Hand geändert, kehren sie an ihren alten Platz zurück.
func (l *layout) remove(shown []string) {
	for len(l.made) > 0 {
		last := l.made[len(l.made)-1]
		if slices.Contains(shown, last.id) {
			return
		}
		for _, o := range shown {
			// o kam später dazu und könnte im frei gewordenen Platz liegen.
			if _, ok := last.before[o]; !ok {
				return
			}
		}
		for o, r := range last.before {
			l.rects[o] = r
		}
		l.made = l.made[:len(l.made)-1]
	}
}

func (l *layout) rectsOf(ids []string) []Rect {
	var out []Rect
	for _, id := range ids {
		if r, ok := l.rects[id]; ok {
			out = append(out, r)
		}
	}
	return out
}
