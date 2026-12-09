// Package arbeitsform zeigt die aktuelle Sozialform (Stillarbeit,
// Partnerarbeit, Gruppenarbeit, Unterrichtsgespräch) und eine Ampel für die
// Lautstärke, groß auf der Tafel und auf den Schülergeräten.
package arbeitsform

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Forms sind die erlaubten Arbeitsformen.
var Forms = []string{"still", "partner", "gruppe", "plenum"}

// Lights sind die erlaubten Ampelfarben.
var Lights = []string{"rot", "gelb", "gruen"}

// Tool ist das Werkzeug „Arbeitsform und Ampel“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "arbeitsform",
		Name:        "Arbeitsform und Ampel",
		Description: "Stillarbeit, Partnerarbeit, Gruppenarbeit oder Gespräch und eine Ampel für die Lautstärke.",
		StudentView: true,
		Size:        [2]float64{6.0 / 24, 4.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{form: "still"} }

type instance struct {
	form  string // "" = keine Arbeitsform anzeigen
	light string // "" = keine Ampel anzeigen
}

func valid(v string, allowed []string) bool {
	if v == "" {
		return true
	}
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	var p struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return errors.New("ungültige Angabe")
	}
	switch action {
	case "form":
		if !valid(p.Value, Forms) {
			return errors.New("unbekannte Arbeitsform")
		}
		in.form = p.Value
	case "light":
		if !valid(p.Value, Lights) {
			return errors.New("unbekannte Ampelfarbe")
		}
		in.light = p.Value
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) View(tools.Actor) any {
	return map[string]any{"form": in.form, "light": in.light}
}

func (in *instance) Leave(string) {}
