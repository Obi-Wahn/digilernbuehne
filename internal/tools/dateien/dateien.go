// Package dateien verteilt Dateien der Lehrkraft (z. B. ein Arbeitsblatt
// als PDF oder Word-Datei) an die Schülergeräte. Die Tafel zeigt nur, dass
// Dateien bereitstehen; herunterladen können sie die Schüler auf ihren
// Geräten. Die Dateien liegen nur im Arbeitsspeicher (internal/ablage).
package dateien

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/ablage"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Tool ist das Werkzeug „Dateien“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "dateien",
		Name:        "Dateien",
		Description: "Dateien zum Herunterladen auf die Schülergeräte verteilen; die Tafel zeigt nur einen Hinweis.",
		StudentView: true,
		Size:        [2]float64{8.0 / 24, 5.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{} }

type instance struct {
	files ablage.List
	note  string // kurzer Hinweis der Lehrkraft, z. B. „bis Freitag bearbeiten“
}

// MaxNote ist die Länge des Hinweises in Zeichen.
const MaxNote = 200

func (in *instance) Upload(u tools.Upload) error {
	_, err := in.files.Add(u.Name, u.Data)
	return err
}

func (in *instance) File(name string) (tools.File, bool) { return in.files.File(name) }

// Size liefert den Speicher der Dateien.
func (in *instance) Size() int { return in.files.Size() }

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	if ok, err := in.files.Handle(action, data); ok {
		return err
	}
	if action != "note" {
		return tools.ErrUnknownAction(action)
	}
	var p struct {
		Note string `json:"note"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return errors.New("ungültiger Hinweis")
	}
	if len([]rune(p.Note)) > MaxNote {
		return errors.New("der Hinweis ist zu lang")
	}
	in.note = p.Note
	return nil
}

func (in *instance) View(a tools.Actor) any {
	return map[string]any{"files": in.files.View(a.Role), "note": in.note, "max": ablage.MaxFiles}
}

func (in *instance) Leave(string) {}
