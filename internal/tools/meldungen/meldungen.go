// Package meldungen lässt Schüler „Ich bin fertig“ oder „Ich brauche Hilfe“
// melden. Es zeigt, wie ein Werkzeug je Rolle unterschiedliche Daten
// herausgibt:
//
//   - Lehrkraft: Liste mit Namen, damit sie gezielt helfen kann;
//   - Tafel: nur Anzahlen, damit niemand bloßgestellt wird;
//   - Schüler: nur der eigene Status.
//
// Auf Wunsch fragt es auch nach dem Ort, wenn die Klasse im Schulgebäude
// verteilt arbeitet (orte.go).
//
// Meldungen und Orte liegen nur im Arbeitsspeicher und verschwinden, sobald
// ein Schüler den Raum verlässt. Reißt nur die Verbindung ab, bleiben sie.
package meldungen

import (
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Mögliche Status.
const (
	StatusFertig = "fertig"
	StatusHilfe  = "hilfe"
)

// Tool ist das Meldungen-Werkzeug.
type Tool struct {
	Now func() time.Time
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "meldungen",
		Name:        "Meldungen",
		Description: "Schüler melden „fertig“ oder „Hilfe“, auf Wunsch auch, wo sie arbeiten. Die Tafel zeigt nur Anzahlen.",
		StudentView: true,
		Size:        [2]float64{6.0 / 24, 3.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	now := t.Now
	if now == nil {
		now = time.Now
	}
	return &instance{now: now, entries: map[string]*entry{}, orte: newOrte()}
}

type entry struct {
	Name   string
	Status string
	Since  time.Time
}

type instance struct {
	now     func() time.Time
	entries map[string]*entry // nach ClientID
	orte    orte
}

// KeepsAway: siehe tools.Keeper.
func (in *instance) KeepsAway() {}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	switch a.Role {
	case tools.RoleStudent:
		if action == "place" || action == "back" {
			return in.handleOrtStudent(a, action, data)
		}
		if action != "set" {
			return tools.ErrUnknownAction(action)
		}
		var p struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Meldung")
		}
		switch p.Status {
		case "":
			delete(in.entries, a.ClientID)
		case StatusFertig, StatusHilfe:
			in.entries[a.ClientID] = &entry{Name: a.Name, Status: p.Status, Since: in.now()}
		default:
			return errors.New("unbekannter Status")
		}
	case tools.RoleTeacher:
		switch action {
		case "clear":
			var p struct {
				ClientID string `json:"clientId"`
			}
			if err := json.Unmarshal(data, &p); err != nil {
				return errors.New("ungültige Angabe")
			}
			delete(in.entries, p.ClientID)
		case "clearAll":
			clear(in.entries)
		case "deleteAll":
			clear(in.entries)
			in.orte.reset()
		default:
			return in.handleOrtTeacher(action, data)
		}
	default:
		return tools.ErrForbidden
	}
	return nil
}

type teacherEntry struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Since    int64  `json:"since"`
}

func (in *instance) View(a tools.Actor) any {
	switch a.Role {
	case tools.RoleTeacher:
		list := make([]teacherEntry, 0, len(in.entries))
		for id, e := range in.entries {
			list = append(list, teacherEntry{id, e.Name, e.Status, e.Since.UnixMilli()})
		}
		// Wer zuerst Hilfe braucht, steht oben.
		sort.Slice(list, func(i, j int) bool {
			if list[i].Status != list[j].Status {
				return list[i].Status == StatusHilfe
			}
			return list[i].Since < list[j].Since
		})
		v := map[string]any{"entries": list}
		in.orte.teacherView(v)
		return v
	case tools.RoleBoard:
		counts := map[string]int{StatusFertig: 0, StatusHilfe: 0}
		for _, e := range in.entries {
			counts[e.Status]++
		}
		v := map[string]any{"counts": counts}
		in.orte.boardView(v)
		return v
	case tools.RoleStudent:
		status := ""
		if e, ok := in.entries[a.ClientID]; ok {
			status = e.Status
		}
		v := map[string]any{"status": status}
		in.orte.studentView(v, a.ClientID)
		return v
	}
	return nil
}

func (in *instance) Leave(clientID string) {
	delete(in.entries, clientID)
	delete(in.orte.at, clientID)
}
