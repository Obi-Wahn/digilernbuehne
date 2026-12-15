package whiteboard

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// vorlage ist ein vorbereitetes Tafelbild: Papier und Striche der Lehrkraft.
type vorlage struct {
	Paper   string    `json:"paper"`
	Big     bool      `json:"big"`
	NoSave  bool      `json:"noSave,omitempty"` // Schüler dürfen nicht speichern (fehlt in älteren Vorlagen)
	Strokes []*Stroke `json:"strokes,omitempty"`
}

// Template liefert Papier und Striche (nur Zeichnungen der Lehrkraft;
// Schüler zeichnen hier nicht).
func (in *instance) Template() any {
	return vorlage{Paper: in.paper, Big: in.big, NoSave: !in.save, Strokes: in.strokes}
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
	in.big = v.Big
	in.save = !v.NoSave
	for _, s := range v.Strokes {
		if s == nil {
			continue
		}
		if _, err := in.begin(payload{ID: s.ID, Kind: s.Kind, Color: s.Color, Size: s.Size, Pts: s.Pts}); err != nil {
			return err
		}
	}
	in.undo, in.redo = nil, nil
	return nil
}
