package room

import (
	"errors"
	"maps"
	"slices"
)

// cleared merkt sich die Anordnung vor dem Leeren der Tafel. Die Inhalte der
// Werkzeuge bleiben beim Leeren unberührt und gehören deshalb nicht dazu.
type cleared struct {
	shown []string
	grid  Grid
	rects map[string]Rect
	over  map[string]bool
	made  []made
}

// clear nimmt alle Werkzeuge shown von der Tafel, als hätte die Lehrkraft
// jedes einzeln heruntergenommen, das neueste zuerst.
func (l *layout) clear(shown []string) {
	if len(shown) == 0 {
		return // ein zweiter Klick soll das Zurücknehmen nicht verhindern
	}
	c := &cleared{slices.Clone(shown), l.grid, maps.Clone(l.rects), maps.Clone(l.over), slices.Clone(l.made)}
	for i := len(shown) - 1; i >= 0; i-- {
		l.remove(shown[i], shown[:i])
	}
	l.cleared = c
}

// unclear nimmt das letzte Leeren zurück und liefert die Werkzeuge, die dann
// auf der Tafel liegen. shown sind die inzwischen neu gezeigten: Sie bleiben
// und machen bei Bedarf Platz.
func (l *layout) unclear(shown []string, sizeOf func(string) [2]float64) ([]string, error) {
	c := l.cleared
	if c == nil {
		return nil, errors.New("es gibt nichts zurückzuholen")
	}
	l.cleared = nil
	l.over, l.made = c.over, c.made
	for _, id := range c.shown {
		r, ok := c.rects[id]
		if !ok {
			continue
		}
		if l.grid != c.grid {
			// Das Raster hat sich geändert, die alten Plätze gelten nur ungefähr.
			l.made = nil
			if l.grid.On {
				r = l.snap(r)
			}
		}
		l.rects[id] = r
	}
	back := c.shown
	for _, id := range shown {
		if slices.Contains(back, id) {
			continue
		}
		if err := l.place(id, back, sizeOf, nil); err != nil {
			return nil, err
		}
		back = append(back, id)
	}
	return back, nil
}
