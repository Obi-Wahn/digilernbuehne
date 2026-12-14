package wuerfel

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

type vorlage struct {
	Count int `json:"count"`
}

// Template liefert die Zahl der Würfel.
func (in *instance) Template() any { return vorlage{len(in.values)} }

// ApplyTemplate stellt die Zahl der Würfel ein.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	b, _ := json.Marshal(map[string]int{"n": v.Count})
	return in.Handle(tools.Teacher, "count", b)
}
