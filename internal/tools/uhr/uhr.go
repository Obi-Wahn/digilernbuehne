// Package uhr zeigt eine Uhr, analog oder digital, mit Datum. Die Geräte
// zeigen ihre Uhrzeit selbst an (abgeglichen mit der Serverzeit).
package uhr

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Tool ist die Uhr.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "uhr",
		Name:        "Uhr",
		Description: "Analoge oder digitale Uhr mit Datum.",
		StudentView: true,
		Size:        [2]float64{6.0 / 24, 5.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{analog: true} }

type instance struct {
	analog bool
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	if action != "analog" {
		return tools.ErrUnknownAction(action)
	}
	var p struct {
		On bool `json:"on"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return errors.New("ungültige Angabe")
	}
	in.analog = p.On
	return nil
}

func (in *instance) View(tools.Actor) any {
	return map[string]any{"analog": in.analog}
}

func (in *instance) Leave(string) {}
