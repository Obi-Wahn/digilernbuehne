package wortwolke

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// vorlage enthält nur Frage und Grenze, nie eingeschickte Wörter.
type vorlage struct {
	Prompt string `json:"prompt"`
	Limit  int    `json:"limit"`
}

// Template liefert Frage und Wörter pro Gerät.
func (in *instance) Template() any { return vorlage{in.prompt, in.limit} }

// ApplyTemplate übernimmt Frage und Grenze.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	b, _ := json.Marshal(map[string]any{"text": v.Prompt, "limit": v.Limit})
	if err := in.Handle(tools.Teacher, "prompt", b); err != nil {
		return err
	}
	return in.Handle(tools.Teacher, "limit", b)
}
