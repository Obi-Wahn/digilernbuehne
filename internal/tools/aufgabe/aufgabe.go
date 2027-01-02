// Package aufgabe zeigt eine Aufgabenstellung auf der Tafel und auf Wunsch
// auch auf den Schülergeräten. Die Aufgabe ist entweder freier Text oder ein
// Ablauf aus Schritten mit bis zu drei Ebenen. Auf Wunsch geht die Lehrkraft
// die Schritte durch; der aktuelle Schritt wird dann überall hervorgehoben.
//
// An die Aufgabe lassen sich Dateien hängen (internal/ablage). Die Tafel
// zeigt dann nur einen Hinweis, die Schülergeräte bekommen die Dateien zum
// Herunterladen, auch wenn der Aufgabentext nur auf der Tafel steht.
package aufgabe

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/ablage"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Grenzen für Titel, Text und Schritte.
const (
	MaxTitle = 120
	MaxText  = 4000
	MaxSteps = 40
	MaxLevel = 2 // Ebenen 0, 1 und 2
)

// Darstellungen der Aufgabe.
const (
	StyleFree    = "frei"     // freier Text wie geschrieben
	StyleNumbers = "nummern"  // 1. / 1.1 / 1.1.1
	StyleMixed   = "gemischt" // 1. / a) / i)
	StyleBullets = "punkte"   // Aufzählungspunkte
)

// Tool ist die Aufgabe.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "aufgabe",
		Name:        "Aufgabe",
		Description: "Aufgabenstellung oder Ablauf in Schritten, auf Wunsch auch auf den Schülergeräten.",
		StudentView: true,
		Size:        [2]float64{9.0 / 24, 6.0 / 12},
	}
}

func (Tool) New() tools.Instance {
	return &instance{size: "m", style: StyleNumbers, steps: []Step{}, current: -1}
}

// Step ist ein Schritt der Aufgabe. Level 0 ist die oberste Ebene.
type Step struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
}

type instance struct {
	title, text string
	von         struct{ Title, Text string } // Name der Lehrkraft, die das Feld zuletzt geändert hat
	students    bool                         // auch auf Schülergeräten zeigen
	size        string                       // Schriftgröße auf der Tafel: s, m, l
	style       string
	steps       []Step
	walk        bool // Schritte durchgehen
	current     int  // aktueller Schritt beim Durchgehen, -1 = keiner
	files       ablage.List
}

// Upload hängt eine Datei an die Aufgabe.
func (in *instance) Upload(u tools.Upload) error {
	_, err := in.files.Add(u.Name, u.Data)
	return err
}

// Size liefert den Speicher der angehängten Dateien.
func (in *instance) Size() int { return in.files.Size() }

// File liefert eine angehängte Datei.
func (in *instance) File(name string) (tools.File, bool) { return in.files.File(name) }

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	if ok, err := in.files.Handle(action, data); ok {
		return err
	}
	switch action {
	case "set":
		return in.set(a, data)
	case "step":
		var p struct {
			Index int `json:"index"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültiger Schritt")
		}
		if p.Index < -1 || p.Index >= len(in.steps) {
			return errors.New("diesen Schritt gibt es nicht")
		}
		in.current = p.Index
		return nil
	default:
		return tools.ErrUnknownAction(action)
	}
}

// set ändert die genannten Angaben, alle anderen bleiben. So überschreibt ein
// Häkchen nicht den Text, den eine zweite Lehrkraft gerade übernommen hat.
func (in *instance) set(a tools.Actor, data json.RawMessage) error {
	p := struct {
		Title    string `json:"title"`
		Text     string `json:"text"`
		Students bool   `json:"students"`
		Size     string `json:"size"`
		Style    string `json:"style"`
		Walk     bool   `json:"walk"`
	}{in.title, in.text, in.students, in.size, in.style, in.walk}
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
	switch p.Style {
	case StyleFree, StyleNumbers, StyleMixed, StyleBullets:
	case "":
		p.Style = StyleNumbers
	default:
		return errors.New("unbekannte Darstellung")
	}
	steps := []Step{}
	if p.Style != StyleFree {
		steps = ParseSteps(p.Text)
		if len(steps) > MaxSteps {
			return errors.New("höchstens 40 Schritte")
		}
	} else {
		p.Walk = false
	}
	if p.Title != in.title {
		in.von.Title = a.Name
	}
	if p.Text != in.text {
		in.von.Text = a.Name
	}
	in.title, in.text, in.students, in.size, in.style = p.Title, p.Text, p.Students, p.Size, p.Style
	in.steps = steps
	switch {
	case !p.Walk || len(steps) == 0:
		in.current = -1
	case !in.walk || in.current < 0:
		in.current = 0 // beim Einschalten mit dem ersten Schritt beginnen
	case in.current >= len(steps):
		in.current = len(steps) - 1
	}
	in.walk = p.Walk
	return nil
}

func (in *instance) View(a tools.Actor) any {
	files := in.files.View(a.Role)
	if a.Role == tools.RoleStudent && !in.students {
		// Ohne Aufgabentext bekommen Schüler nur die Dateien.
		if len(files) == 0 {
			return nil
		}
		return map[string]any{"onlyFiles": true, "files": files}
	}
	v := map[string]any{
		"files": files,
		"title": in.title, "students": in.students, "size": in.size,
		"style": in.style, "steps": in.steps, "walk": in.walk, "current": in.current,
	}
	// Der Rohtext ist nur für die Lehrkraft (zum Bearbeiten) und für freien
	// Text nötig.
	if a.Role == tools.RoleTeacher || in.style == StyleFree {
		v["text"] = in.text
	}
	if a.Role == tools.RoleTeacher {
		v["von"] = map[string]string{"title": in.von.Title, "text": in.von.Text}
	}
	return v
}

func (in *instance) Leave(string) {}
