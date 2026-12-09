// Package aufgabe zeigt eine Aufgabenstellung auf der Tafel und auf Wunsch
// auch auf den Schülergeräten.
package aufgabe

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Grenzen für Titel und Text.
const (
	MaxTitle = 120
	MaxText  = 4000
)

// Tool ist die Aufgabe.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "aufgabe",
		Name:        "Aufgabe",
		Description: "Aufgabenstellung auf der Tafel, auf Wunsch auch auf den Schülergeräten.",
		StudentView: true,
		Size:        [2]float64{9.0 / 24, 5.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{size: "m"} }

type instance struct {
	title, text string
	students    bool   // auch auf Schülergeräten zeigen
	size        string // Schriftgröße auf der Tafel: s, m, l
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	if action != "set" {
		return tools.ErrUnknownAction(action)
	}
	var p struct {
		Title    string `json:"title"`
		Text     string `json:"text"`
		Students bool   `json:"students"`
		Size     string `json:"size"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return errors.New("ungültige Aufgabe")
	}
	p.Title, p.Text = strings.TrimSpace(p.Title), strings.TrimRight(p.Text, " \t\r\n")
	if utf8.RuneCountInString(p.Title) > MaxTitle || utf8.RuneCountInString(p.Text) > MaxText {
		return errors.New("die Aufgabe ist zu lang")
	}
	switch p.Size {
	case "s", "m", "l":
	case "":
		p.Size = "m"
	default:
		return errors.New("unbekannte Schriftgröße")
	}
	in.title, in.text, in.students, in.size = p.Title, p.Text, p.Students, p.Size
	return nil
}

func (in *instance) View(a tools.Actor) any {
	if a.Role == tools.RoleStudent && !in.students {
		return nil
	}
	return map[string]any{"title": in.title, "text": in.text, "students": in.students, "size": in.size}
}

func (in *instance) Leave(string) {}
