// Package beitreten zeigt auf der Tafel einen QR-Code, mit dem Schüler dem
// Raum beitreten, dazu die Adresse des Servers und den Raumcode. Den
// QR-Code selbst liefert der Server unter /qr.png; das Werkzeug merkt sich
// nur, was davon zu sehen ist.
package beitreten

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Tool ist das Werkzeug „Beitreten (QR-Code)“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "beitreten",
		Name:        "Beitreten (QR-Code)",
		Description: "QR-Code, Adresse und Raumcode, damit Schüler beitreten können.",
		// Schüler sind schon im Raum, sie brauchen den QR-Code nicht.
		StudentView: false,
		Size:        [2]float64{5.0 / 24, 6.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{address: true, code: true} }

type instance struct {
	address bool // Adresse des Servers unter dem QR-Code zeigen
	code    bool // Raumcode unter dem QR-Code zeigen
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	if action != "zeige" {
		return tools.ErrUnknownAction(action)
	}
	var p struct {
		Field string `json:"field"`
		On    bool   `json:"on"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return errors.New("ungültige Angabe")
	}
	switch p.Field {
	case "adresse":
		in.address = p.On
	case "code":
		in.code = p.On
	default:
		return errors.New("unbekannte Angabe")
	}
	return nil
}

func (in *instance) View(a tools.Actor) any {
	if a.Role == tools.RoleStudent {
		return nil
	}
	return map[string]any{"adresse": in.address, "code": in.code}
}

func (in *instance) Leave(string) {}
