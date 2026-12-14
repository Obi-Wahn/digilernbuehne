package uhr

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

type vorlage struct {
	Analog bool `json:"analog"`
}

// Template liefert die Darstellung der Uhr.
func (in *instance) Template() any { return vorlage{in.analog} }

// ApplyTemplate übernimmt die Darstellung der Uhr.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	b, _ := json.Marshal(map[string]bool{"on": v.Analog})
	return in.Handle(tools.Teacher, "analog", b)
}
