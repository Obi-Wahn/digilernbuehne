package aufgabe

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// vorlage ist die vorbereitete Aufgabe. Angehängte Dateien und der aktuelle
// Schritt gehören nicht dazu.
type vorlage struct {
	Title    string `json:"title"`
	Text     string `json:"text"`
	Students bool   `json:"students"`
	Size     string `json:"size"`
	Style    string `json:"style"`
	Walk     bool   `json:"walk"`
}

// Template liefert Titel, Text und Darstellung der Aufgabe.
func (in *instance) Template() any {
	return vorlage{in.title, in.text, in.students, in.size, in.style, in.walk}
}

// ApplyTemplate übernimmt die Aufgabe mit denselben Prüfungen wie beim
// Bearbeiten.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	b, _ := json.Marshal(v)
	return in.set(tools.Teacher, b)
}
