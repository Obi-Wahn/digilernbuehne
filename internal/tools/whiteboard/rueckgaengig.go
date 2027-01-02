package whiteboard

import (
	"errors"
	"slices"
	"time"
)

// Rückgängig und Wiederholen. Zeichnen mehrere Lehrkräfte mit eigenen Konten
// auf einer Seite, nimmt jede nur ihre eigenen Schritte zurück, von jedem
// ihrer Geräte aus. Was die andere inzwischen verändert hat, bleibt stehen.
// Mit der gemeinsamen PIN weiß der Server nicht, wer wer ist: Dann ist der
// Verlauf gemeinsam.
//
// Ein Strich, der gerade auf einem anderen Gerät entsteht, bleibt in jedem
// Fall verschont.

// drawing merkt sich, welches Gerät einen Strich gerade zeichnet.
type drawing struct {
	client string
	last   time.Time
}

// drawingTime: So lange nach dem letzten Punkt gilt ein Strich noch als im
// Entstehen, falls sein Ende nie ankommt (Verbindung weg).
const drawingTime = 5 * time.Second

var errChanged = errors.New("Das hat die andere Lehrkraft inzwischen verändert, es bleibt stehen.")

// draws merkt sich, dass das Gerät client am Strich id zeichnet.
func (pg *page) draws(id, client string) {
	if pg.find(id) < 0 {
		return
	}
	if pg.drawing == nil {
		pg.drawing = map[string]drawing{}
	}
	now := time.Now()
	for other, d := range pg.drawing {
		if now.Sub(d.last) > drawingTime {
			delete(pg.drawing, other)
		}
	}
	pg.drawing[id] = drawing{client, now}
}

// drawnElsewhere meldet, ob ein anderes Gerät als client den mit e
// begonnenen Strich gerade noch zeichnet oder den Text noch tippt.
func (pg *page) drawnElsewhere(e entry, client string) bool {
	busy := func(id string) bool {
		d, ok := pg.drawing[id]
		return ok && d.client != client && time.Since(d.last) <= drawingTime
	}
	return e.op == opText && busy(e.id) ||
		e.op == opAdd && slices.ContainsFunc(e.strokes, func(p placed) bool { return busy(p.Stroke.ID) })
}

// touches meldet, ob der Schritt den Strich id betrifft.
func (e *entry) touches(id string) bool {
	return e.op == opText && e.id == id ||
		slices.ContainsFunc(e.strokes, func(p placed) bool { return p.Stroke.ID == id }) ||
		slices.ContainsFunc(e.moves, func(m move) bool { return m.id == id })
}

// changedSince meldet, ob jemand anderes den Strich id nach dem Schritt e
// verändert hat.
func (pg *page) changedSince(e entry, id string) bool {
	return slices.ContainsFunc(pg.undo, func(o entry) bool {
		return o.by != e.by && o.seq > e.seq && o.touches(id)
	})
}

// remember legt einen Schritt in den Verlauf; Wiederholen ist danach für
// dieselbe Lehrkraft leer.
func (pg *page) remember(e entry) {
	e.by = pg.by
	pg.push(&pg.undo, e)
	pg.redo = slices.DeleteFunc(pg.redo, func(o entry) bool { return o.by == e.by })
}

// push hängt e an list an und vergisst die ältesten Schritte derselben
// Lehrkraft, wenn es zu viele werden.
func (pg *page) push(list *[]entry, e entry) {
	pg.seq++
	e.seq = pg.seq
	*list = append(*list, e)
	own := 0
	for _, o := range *list {
		if o.by == e.by {
			own++
		}
	}
	if own > maxHistory {
		i := slices.IndexFunc(*list, func(o entry) bool { return o.by == e.by })
		*list = slices.Delete(*list, i, i+1)
	}
}

// ongoing liefert den Schritt, zu dem weitere Nachrichten mit derselben group
// gehören (Ziehen, Tippen), solange diese Lehrkraft danach nichts anderes
// gemacht und niemand sonst dieselben Striche verändert hat.
func (pg *page) ongoing(op, group string) *entry {
	for i := len(pg.undo) - 1; i >= 0; i-- {
		if e := &pg.undo[i]; e.by == pg.by {
			if e.op == op && e.group == group && !pg.overtaken(*e) {
				return e
			}
			return nil
		}
	}
	return nil
}

// overtaken meldet, ob jemand anderes seit dem Schritt e einen seiner Striche
// verändert hat.
func (pg *page) overtaken(e entry) bool {
	return e.op == opText && pg.changedSince(e, e.id) ||
		slices.ContainsFunc(e.moves, func(m move) bool { return pg.changedSince(e, m.id) })
}

// forget nimmt einen Schritt aus dem Verlauf, der nichts verändert hat.
func (pg *page) forget(e *entry) {
	seq := e.seq
	pg.undo = slices.DeleteFunc(pg.undo, func(o entry) bool { return o.seq == seq })
}

// step macht den letzten eigenen Schritt rückgängig (back) oder wiederholt
// ihn und legt ihn auf den anderen Stapel. Striche, die jemand anderes seitdem
// verändert hat, bleiben dabei wie sie sind; dann kommt zusätzlich errChanged.
// Ein Schritt, dessen Striche alle schon weg sind, wird übersprungen.
func (in *instance) step(pg *page, client string, back bool) (map[string]any, error) {
	from, to := &pg.undo, &pg.redo
	if !back {
		from, to = to, from
	}
	for i := len(*from) - 1; i >= 0; i-- {
		e := (*from)[i]
		if e.by != pg.by || (back && pg.drawnElsewhere(e, client)) {
			continue
		}
		rest, changed := pg.unchanged(e)
		*from = slices.Delete(*from, i, i+1)
		if rest.id == "" && len(rest.strokes)+len(rest.moves) == 0 {
			if changed {
				return nil, errChanged
			}
			continue
		}
		pg.push(to, rest)
		out := in.apply(pg, rest, back)
		if changed {
			return out, errChanged
		}
		return out, nil
	}
	return nil, nil
}

// unchanged liefert den Schritt ohne die Striche, die jemand anderes seitdem
// angefasst hat. changed meldet, ob davon noch welche auf der Seite sind.
func (pg *page) unchanged(e entry) (rest entry, changed bool) {
	skip := func(id string) bool {
		if !pg.changedSince(e, id) {
			return false
		}
		changed = changed || pg.find(id) >= 0
		return true
	}
	rest = e
	rest.strokes, rest.moves = nil, nil
	if e.id != "" && skip(e.id) {
		rest.id = ""
	}
	for _, p := range e.strokes {
		if !skip(p.Stroke.ID) {
			rest.strokes = append(rest.strokes, p)
		}
	}
	for _, m := range e.moves {
		if !skip(m.id) {
			rest.moves = append(rest.moves, m)
		}
	}
	return rest, changed
}

// apply führt den Schritt e rückwärts (back) oder vorwärts aus.
func (in *instance) apply(pg *page, e entry, back bool) map[string]any {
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
