package zufall

import (
	"encoding/json"
	"errors"
)

// vorlage enthält nur die Einstellung, nie gezogene Namen.
type vorlage struct {
	NoRepeat bool `json:"noRepeat"`
}

// Template liefert die Einstellung „jeder einmal“.
func (in *instance) Template() any { return vorlage{in.noRepeat} }

// ApplyTemplate übernimmt die Einstellung „jeder einmal“.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	in.noRepeat = v.NoRepeat
	return nil
}
