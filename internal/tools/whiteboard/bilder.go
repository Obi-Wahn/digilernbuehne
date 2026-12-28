package whiteboard

import (
	"errors"
	"fmt"
	"math"

	"github.com/obi-wahn/digilernbuehne/internal/bilddatei"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Verschiebbare Bilder (auch PDF-Seiten) sind Striche der Art kindPicture:
// Ihre zwei Punkte sind die Ecken links oben und rechts unten. Verschieben,
// Löschen und Rückgängig laufen damit wie bei allen Strichen.
//
// Einfügen geht in zwei Schritten: Die Datei kommt per Upload
// (tools.KindElement) mit einer Kennung vom Browser, danach legt die
// Live-Aktion „image“ sie mit dieser Kennung auf die Seite.

const (
	kindPicture = "bild"
	// maxPictures begrenzt die verschiebbaren Bilder einer Seite.
	maxPictures = 30
	// minPicture ist die kleinste Breite und Höhe in Einheiten.
	minPicture = 100
)

// picture ist die Datei eines verschiebbaren Bildes. Sie bleibt im Speicher,
// solange ein Strich auf einer Seite oder im Verlauf sie braucht.
type picture struct {
	background
	ref string // Kennung vom Browser, nur bis zum Ablegen wichtig
}

// uploadPicture hält ein Bild bereit, bis „image“ es auf eine Seite legt.
// Ein noch nicht abgelegtes Bild wird dabei ersetzt.
func (in *instance) uploadPicture(u tools.Upload) error {
	if !idPattern.MatchString(u.Name) {
		return errors.New("ungültige Kennung")
	}
	clean, mime, err := bilddatei.Clean(u.Data)
	if err != nil {
		return err
	}
	in.pending = nil
	if in.imageBytes()+len(clean) > maxImages {
		in.Trim()
	}
	if in.imageBytes()+len(clean) > maxImages {
		return fmt.Errorf("zusammen sind höchstens %d MB Bilder möglich, bitte erst etwas löschen", maxImages>>20)
	}
	in.pending = &picture{background{id: newID(), data: clean, mime: mime}, u.Name}
	return nil
}

// place legt das bereitgehaltene Bild auf die Seite.
func (in *instance) place(pg *page, p payload) (map[string]any, error) {
	if !idPattern.MatchString(p.ID) || len(p.Pts) != 6 {
		return nil, errors.New("ungültiges Bild")
	}
	if pg.find(p.ID) >= 0 {
		return nil, nil // doppelt geschickt
	}
	if in.pending == nil || in.pending.ref != p.Ref {
		return nil, errors.New("Das Bild ist nicht angekommen. Bitte noch einmal einfügen.")
	}
	if err := checkPoints(p.Pts); err != nil {
		return nil, err
	}
	w, h := p.Pts[3]-p.Pts[0], p.Pts[4]-p.Pts[1]
	if w < minPicture || h < minPicture {
		return nil, errors.New("ungültiges Bild")
	}
	n := 0
	for _, s := range pg.strokes {
		if s.pic != nil {
			n++
		}
	}
	if n >= maxPictures {
		in.pending = nil
		return nil, fmt.Errorf("Auf eine Seite passen höchstens %d Bilder.", maxPictures)
	}
	if len(pg.strokes) >= maxStrokes || in.points+2 > maxPoints {
		return nil, errFull
	}
	s := &Stroke{ID: p.ID, Kind: kindPicture, Pts: p.Pts, Image: in.pending.id, pic: in.pending, ratio: float64(h) / float64(w)}
	in.pending = nil
	at := placed{len(pg.strokes), s}
	pg.strokes = append(pg.strokes, s)
	in.points += s.count()
	pg.remember(entry{op: opAdd, strokes: []placed{at}})
	return map[string]any{"op": "add", "items": []placed{at}}, nil
}

// width ist die Breite eines Bildes, 0 bei allen anderen Strichen.
func (s *Stroke) width() int {
	if s.pic == nil {
		return 0
	}
	return s.Pts[3] - s.Pts[0]
}

// resize ändert die Breite eines Bildes; die Ecke links oben bleibt, die
// Höhe folgt dem Seitenverhältnis. Bei anderen Strichen und w = 0 passiert nichts.
func (s *Stroke) resize(w int) {
	if s.pic == nil || w == 0 || w == s.width() {
		return
	}
	lo := minPicture * max(1, 1/s.ratio)
	hi := maxCoord * min(1, 1/s.ratio)
	fw := min(max(float64(w), lo), hi)
	s.Pts[3] = s.Pts[0] + int(math.Round(fw))
	s.Pts[4] = s.Pts[1] + int(math.Round(fw*s.ratio))
}

// pictures ruft f für jedes Bild einmal auf, auch für die im Verlauf.
func (in *instance) pictures(f func(*picture)) {
	seen := map[*picture]bool{}
	visit := func(p *picture) {
		if p != nil && !seen[p] {
			seen[p] = true
			f(p)
		}
	}
	visit(in.pending)
	for _, pg := range in.pages {
		for _, s := range pg.strokes {
			visit(s.pic)
		}
		for _, list := range [][]entry{pg.undo, pg.redo} {
			for _, e := range list {
				for _, p := range e.strokes {
					visit(p.Stroke.pic)
				}
			}
		}
	}
}

// Trim gibt Bilder frei, die nur noch für Rückgängig aufgehoben sind. Der
// Verlauf der betroffenen Seiten beginnt danach leer.
func (in *instance) Trim() {
	for _, pg := range in.pages {
		shown := pg.index()
		if pg.keepsDeleted(shown) {
			pg.undo, pg.redo = nil, nil
		}
	}
}

// keepsDeleted meldet, ob im Verlauf Bilder liegen, die nicht auf der Seite sind.
func (pg *page) keepsDeleted(shown map[string]*Stroke) bool {
	for _, list := range [][]entry{pg.undo, pg.redo} {
		for _, e := range list {
			for _, p := range e.strokes {
				if p.Stroke.pic != nil && shown[p.Stroke.ID] == nil {
					return true
				}
			}
		}
	}
	return false
}
