package whiteboard

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Getippter Text ist ein Strich der Art kindText. Seine zwei Punkte sind wie
// bei Bildern die Ecken links oben und rechts unten, Size ist die
// Schriftgröße. Verschieben, Löschen und Rückgängig laufen damit wie bei
// allen Strichen.
//
// Jedes Gerät hat andere Systemschriften. Damit der Text trotzdem überall
// gleich aussieht, legt das Gerät der Lehrkraft die Zeilen und ihre Breiten
// fest; die anderen brechen nicht selbst um.
//
// Anlegen, Tippen, Umfärben und Größe ändern gehen alle mit der Live-Aktion
// „text“. Sie nennt immer den ganzen Text, doppelte oder verlorene
// Nachrichten schaden also nicht. Alle Schritte einer Bearbeitung tragen
// dieselbe group und sind zusammen ein Schritt im Verlauf.

const (
	kindText = "text"
	// maxText ist die größte Länge eines Textes in Zeichen.
	maxText = 1000
	// Grenzen der Schriftgröße in Einheiten.
	minTextSize, maxTextSize = 50, 4000
)

// boxed meldet Striche, deren zwei Punkte Ecken sind (Bilder und Texte).
func (s *Stroke) boxed() bool { return s.pic != nil || s.Kind == kindText }

// clone ist eine Kopie, die spätere Änderungen am Strich nicht mitmacht.
func (s *Stroke) clone() *Stroke {
	if s == nil {
		return nil
	}
	c := *s
	c.Pts = slices.Clone(s.Pts)
	c.Lines = slices.Clone(s.Lines)
	c.Widths = slices.Clone(s.Widths)
	return &c
}

// same meldet, ob zwei Fassungen eines Textes gleich sind (nil = kein Text).
func (s *Stroke) same(o *Stroke) bool {
	if s == nil || o == nil {
		return s == o
	}
	return s.Text == o.Text && s.Color == o.Color && s.Size == o.Size && s.Wrap == o.Wrap &&
		slices.Equal(s.Pts, o.Pts) && slices.Equal(s.Lines, o.Lines) && slices.Equal(s.Widths, o.Widths)
}

// letters liefert den Text ohne Leerraum: Umbrüche dürfen nur daran etwas ändern.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// newText prüft die Angaben und baut daraus den Strich. Leerer Text ergibt nil.
func newText(p payload) (*Stroke, error) {
	if strings.TrimSpace(p.Text) == "" {
		return nil, nil
	}
	bad := errors.New("ungültiger Text")
	if !colors[p.Color] || p.Size < minTextSize || p.Size > maxTextSize || len(p.Pts) != 6 || p.Wrap < 0 || p.Wrap > maxCoord {
		return nil, bad
	}
	if utf8.RuneCountInString(p.Text) > maxText {
		return nil, errors.New("Der Text ist zu lang.")
	}
	control := func(r rune) bool { return unicode.IsControl(r) }
	if strings.ContainsFunc(strings.ReplaceAll(p.Text, "\n", ""), control) ||
		len(p.Lines) != len(p.Widths) || len(p.Lines) > maxText+1 ||
		letters(strings.Join(p.Lines, "")) != letters(p.Text) {
		return nil, bad
	}
	for i, l := range p.Lines {
		if strings.ContainsFunc(l, control) || utf8.RuneCountInString(l) > maxText || p.Widths[i] < 0 || p.Widths[i] > maxCoord {
			return nil, bad
		}
	}
	if err := checkPoints(p.Pts); err != nil {
		return nil, err
	}
	if p.Pts[3] <= p.Pts[0] || p.Pts[4] <= p.Pts[1] {
		return nil, bad
	}
	return &Stroke{ID: p.ID, Kind: kindText, Color: p.Color, Size: p.Size, Pts: p.Pts,
		Text: p.Text, Lines: p.Lines, Widths: p.Widths, Wrap: p.Wrap}, nil
}

// text legt einen Text an, ändert ihn oder nimmt ihn weg (leerer Text).
func (in *instance) text(pg *page, p payload) (map[string]any, error) {
	if !idPattern.MatchString(p.ID) || !idPattern.MatchString(p.Group) {
		return nil, errors.New("ungültiger Text")
	}
	next, err := newText(p)
	if err != nil {
		return nil, err
	}
	i := pg.find(p.ID)
	var old *Stroke
	if i >= 0 {
		if old = pg.strokes[i]; old.Kind != kindText {
			return nil, errors.New("ungültiger Text")
		}
	}
	var e *entry
	if n := len(pg.undo); n > 0 && pg.undo[n-1].op == opText && pg.undo[n-1].group == p.Group && pg.undo[n-1].id == p.ID {
		e = &pg.undo[n-1]
	}
	if old == nil && next == nil && e == nil {
		return nil, nil
	}
	if next != nil {
		room := next.count()
		if old != nil {
			room -= old.count()
		} else if len(pg.strokes) >= maxStrokes {
			return nil, errFull
		}
		if in.points+room > maxPoints {
			return nil, errFull
		}
	}
	if e == nil {
		index := i
		if i < 0 {
			index = len(pg.strokes)
		}
		pg.remember(entry{op: opText, group: p.Group, id: p.ID, index: index, before: old.clone()})
		e = &pg.undo[len(pg.undo)-1]
	}
	e.after = next.clone()
	out := in.setText(pg, p.ID, e.index, next)
	out["group"] = p.Group
	if p.Live {
		out["live"] = true
	} else if e.before.same(e.after) {
		pg.undo = pg.undo[:len(pg.undo)-1] // nichts geändert: kein Schritt nötig
	}
	return out, nil
}

// setText bringt den Text id auf die Fassung s; nil nimmt ihn weg.
func (in *instance) setText(pg *page, id string, index int, s *Stroke) map[string]any {
	i := pg.find(id)
	switch {
	case s == nil:
		in.remove(pg, []string{id})
		return map[string]any{"op": "text", "id": id}
	case i >= 0:
		// Derselbe Strich bleibt, denn auch der Verlauf verweist auf ihn.
		in.points += s.count() - pg.strokes[i].count()
		*pg.strokes[i] = *s.clone()
	default:
		in.insert(pg, []placed{{index, s.clone()}})
	}
	return map[string]any{"op": "text", "id": id, "index": index, "stroke": s}
}

// stepText macht eine Bearbeitung rückgängig (back) oder wiederholt sie.
func (in *instance) stepText(pg *page, e entry, back bool) map[string]any {
	s := e.after
	if back {
		s = e.before
	}
	if s != nil && pg.find(e.id) < 0 && (len(pg.strokes) >= maxStrokes || in.points+s.count() > maxPoints) {
		return nil
	}
	return in.setText(pg, e.id, e.index, s)
}
