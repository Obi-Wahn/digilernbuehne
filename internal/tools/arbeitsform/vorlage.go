package arbeitsform

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

type vorlage struct {
	Form  string `json:"form"`
	Light string `json:"light"`
}

// Template liefert Arbeitsform und Ampel.
func (in *instance) Template() any { return vorlage{in.form, in.light} }

// ApplyTemplate übernimmt Arbeitsform und Ampel.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	for _, a := range [][2]string{{"form", v.Form}, {"light", v.Light}} {
		b, _ := json.Marshal(map[string]string{"value": a[1]})
		if err := in.Handle(tools.Teacher, a[0], b); err != nil {
			return err
		}
	}
	return nil
}
