package whiteboard

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// vorlage ist ein vorbereitetes Tafelbild: Papier, Grundfarbe und Striche der Lehrkraft.
type vorlage struct {
	Paper   string    `json:"paper"`
	Surface string    `json:"surface,omitempty"` // "weiss" = weiße Fläche
	Big     bool      `json:"big"`
	NoSave  bool      `json:"noSave,omitempty"` // Schüler dürfen nicht speichern (fehlt in älteren Vorlagen)
	Strokes []*Stroke `json:"strokes,omitempty"`
}

// Template liefert Papier und Striche der gezeigten Seite (nur Zeichnungen
// der Lehrkraft; Schüler zeichnen hier nicht). Seiten mit Hintergrund (z. B.
// aus einem PDF) kommen nicht in die Vorlage, weil Vorlagen keine Bilder
// speichern; Striche ohne ihre Seite ergäben keinen Sinn. Aus demselben
// Grund fehlen verschiebbare Bilder, die Striche daneben bleiben aber.
func (in *instance) Template() any {
	v := vorlage{Paper: in.paper, Surface: in.surface, Big: in.big, NoSave: !in.save}
	if pg := in.cur(); pg.bg == nil {
		for _, s := range pg.strokes {
			if s.pic == nil {
				v.Strokes = append(v.Strokes, s)
			}
		}
	}
	return v
}

// ApplyTemplate zeichnet die gespeicherten Striche mit denselben Prüfungen
// und Grenzen wie beim Zeichnen. Rückgängig machen beginnt danach leer.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	b, _ := json.Marshal(map[string]any{"paper": v.Paper})
	if err := in.Handle(tools.Teacher, "paper", b); err != nil {
		return err
	}
	if !surfaces[v.Surface] {
		return errors.New("unbekannte Grundfarbe")
	}
	in.surface = v.Surface
	in.big = v.Big
	in.save = !v.NoSave
	for _, s := range v.Strokes {
		if s == nil {
			continue
		}
		if s.Kind == kindText {
			p := payload{ID: s.ID, Group: "vorlage", Color: s.Color, Size: s.Size, Pts: s.Pts, Text: s.Text, Lines: s.Lines, Widths: s.Widths, Wrap: s.Wrap}
			if in.cur().find(s.ID) >= 0 {
				continue
			}
			if _, err := in.text(in.cur(), p); err != nil {
				return err
			}
			continue
		}
		if _, err := in.begin(in.cur(), payload{ID: s.ID, Kind: s.Kind, Color: s.Color, Size: s.Size, Pts: s.Pts, Straight: s.Straight}); err != nil {
			return err
		}
	}
	in.cur().undo, in.cur().redo = nil, nil
	return nil
}
