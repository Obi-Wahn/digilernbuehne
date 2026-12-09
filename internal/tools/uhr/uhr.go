// Package uhr zeigt eine Uhr (analog oder digital) und einen einfachen
// Tagesablauf. Die Geräte zeigen ihre Uhrzeit selbst an und markieren den
// gerade laufenden Abschnitt des Ablaufs.
package uhr

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Grenzen für den Ablauf.
const (
	MaxEntries = 20
	MaxText    = 80
)

// Tool ist die Uhr.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "uhr",
		Name:        "Uhr und Ablauf",
		Description: "Analoge oder digitale Uhr mit einfachem Stunden- oder Tagesablauf.",
		StudentView: true,
		Size:        [2]float64{6.0 / 24, 5.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{analog: true, plan: []Entry{}} }

// Entry ist ein Abschnitt des Ablaufs. Zeiten im Format HH:MM.
type Entry struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
	Text  string `json:"text"`
}

type instance struct {
	analog bool
	plan   []Entry
}

// lineRe erkennt „8:00 Text“, „08.00-08.45 Text“ oder „8:00 – 8:45 Text“.
var lineRe = regexp.MustCompile(`^(\d{1,2})[:.](\d{2})(?:\s*[-–]\s*(\d{1,2})[:.](\d{2}))?\s+(.+)$`)

func clock(h, m string) (string, bool) {
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	if hh > 23 || mm > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", hh, mm), true
}

// ParsePlan liest einen Ablauf, eine Zeile pro Abschnitt. Leere Zeilen
// werden übersprungen.
func ParsePlan(text string) ([]Entry, error) {
	out := []Entry{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := lineRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("Zeile %d: bitte so schreiben: 08:00 Mathe oder 08:00-08:45 Mathe", i+1)
		}
		e := Entry{Text: strings.TrimSpace(m[5])}
		var ok bool
		if e.Start, ok = clock(m[1], m[2]); !ok {
			return nil, fmt.Errorf("Zeile %d: ungültige Uhrzeit", i+1)
		}
		if m[3] != "" {
			if e.End, ok = clock(m[3], m[4]); !ok {
				return nil, fmt.Errorf("Zeile %d: ungültige Uhrzeit", i+1)
			}
		}
		if utf8.RuneCountInString(e.Text) > MaxText {
			return nil, fmt.Errorf("Zeile %d: Text ist zu lang", i+1)
		}
		out = append(out, e)
		if len(out) > MaxEntries {
			return nil, fmt.Errorf("höchstens %d Zeilen", MaxEntries)
		}
	}
	return out, nil
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	switch action {
	case "plan":
		var p struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültiger Ablauf")
		}
		plan, err := ParsePlan(p.Text)
		if err != nil {
			return err
		}
		in.plan = plan
	case "analog":
		var p struct {
			On bool `json:"on"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
		in.analog = p.On
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) View(tools.Actor) any {
	return map[string]any{"analog": in.analog, "plan": in.plan}
}

func (in *instance) Leave(string) {}
