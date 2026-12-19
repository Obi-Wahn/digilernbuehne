// Package nachricht lässt die Lehrkraft kurze Nachrichten an die Schüler
// schicken, an alle oder an einzelne. Es ist die Gegenrichtung zu den
// Meldungen (Schüler an Lehrkraft):
//
//   - Lehrkraft: schreibt, wählt Empfänger, sieht, wer gelesen hat;
//   - Tafel: nur Nachrichten an alle, nie Nachrichten an einzelne;
//   - Schüler: Nachrichten an alle und an sich selbst.
//
// Nachrichten liegen nur im Arbeitsspeicher. Verlässt ein Schüler den Raum,
// werden Nachrichten nur an ihn und seine Lesebestätigungen gelöscht.
package nachricht

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	// MaxText ist die größte Länge einer Nachricht in Zeichen.
	MaxText = 300
	// MaxMessages ist die Zahl der Nachrichten, die behalten werden. Ältere
	// fallen weg.
	MaxMessages = 20
)

// Tool ist das Nachrichten-Werkzeug.
type Tool struct {
	Now func() time.Time
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "nachricht",
		Name:        "Nachricht",
		Description: "Kurze Nachrichten an alle Schüler oder an einzelne. Die Tafel zeigt nur Nachrichten an alle.",
		StudentView: true,
		Size:        [2]float64{10.0 / 24, 4.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	now := t.Now
	if now == nil {
		now = time.Now
	}
	return &instance{now: now}
}

type message struct {
	ID     int
	Text   string
	To     string // ClientID des Empfängers, leer für alle
	ToName string
	At     time.Time
	Read   map[string]string // ClientID -> Name
}

type instance struct {
	now      func() time.Time
	seq      int
	messages []*message // älteste zuerst
	students []tools.Student
}

func (in *instance) SetStudents(list []tools.Student) { in.students = list }

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	switch a.Role {
	case tools.RoleTeacher:
		return in.handleTeacher(action, data)
	case tools.RoleStudent:
		if action != "read" {
			return tools.ErrUnknownAction(action)
		}
		var p struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
		m := in.find(p.ID)
		if m == nil || !forStudent(m, a.ClientID) {
			return errors.New("diese Nachricht gibt es nicht mehr")
		}
		m.Read[a.ClientID] = a.Name
		return nil
	}
	return tools.ErrForbidden
}

func (in *instance) handleTeacher(action string, data json.RawMessage) error {
	switch action {
	case "send":
		var p struct {
			Text string `json:"text"`
			To   string `json:"to"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Nachricht")
		}
		text := strings.TrimSpace(strings.ReplaceAll(p.Text, "\r\n", "\n"))
		if text == "" {
			return errors.New("Die Nachricht ist leer.")
		}
		if utf8.RuneCountInString(text) > MaxText {
			return errors.New("Die Nachricht ist zu lang (höchstens 300 Zeichen).")
		}
		m := &message{Text: text, At: in.now(), Read: map[string]string{}}
		if p.To != "" {
			name, ok := in.studentName(p.To)
			if !ok {
				return errors.New("Dieser Schüler ist nicht mehr verbunden.")
			}
			m.To, m.ToName = p.To, name
		}
		in.seq++
		m.ID = in.seq
		in.messages = append(in.messages, m)
		if n := len(in.messages) - MaxMessages; n > 0 {
			in.messages = in.messages[n:]
		}
	case "delete":
		var p struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
		in.messages = deleteWhere(in.messages, func(m *message) bool { return m.ID == p.ID })
	case "clearAll":
		in.messages = nil
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) find(id int) *message {
	for _, m := range in.messages {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (in *instance) studentName(clientID string) (string, bool) {
	for _, s := range in.students {
		if s.ClientID == clientID {
			return s.Name, true
		}
	}
	return "", false
}

func forStudent(m *message, clientID string) bool {
	return m.To == "" || m.To == clientID
}

func deleteWhere(list []*message, del func(*message) bool) []*message {
	out := list[:0]
	for _, m := range list {
		if !del(m) {
			out = append(out, m)
		}
	}
	return out
}

type teacherMessage struct {
	ID     int      `json:"id"`
	Text   string   `json:"text"`
	To     string   `json:"to,omitempty"`
	ToName string   `json:"toName,omitempty"`
	At     int64    `json:"at"`
	ReadBy []string `json:"readBy"`
}

type student struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
}

type boardMessage struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	At   int64  `json:"at"`
}

type studentMessage struct {
	ID      int    `json:"id"`
	Text    string `json:"text"`
	At      int64  `json:"at"`
	Private bool   `json:"private,omitempty"`
	Read    bool   `json:"read,omitempty"`
}

// View liefert die Nachrichten, neueste zuerst.
func (in *instance) View(a tools.Actor) any {
	switch a.Role {
	case tools.RoleTeacher:
		list := make([]teacherMessage, 0, len(in.messages))
		for i := len(in.messages) - 1; i >= 0; i-- {
			m := in.messages[i]
			names := make([]string, 0, len(m.Read))
			for _, n := range m.Read {
				names = append(names, n)
			}
			sort.Strings(names)
			list = append(list, teacherMessage{m.ID, m.Text, m.To, m.ToName, m.At.UnixMilli(), names})
		}
		students := make([]student, 0, len(in.students))
		for _, s := range in.students {
			students = append(students, student{s.ClientID, s.Name})
		}
		return map[string]any{"messages": list, "students": students}
	case tools.RoleBoard:
		list := []boardMessage{}
		for i := len(in.messages) - 1; i >= 0; i-- {
			if m := in.messages[i]; m.To == "" {
				list = append(list, boardMessage{m.ID, m.Text, m.At.UnixMilli()})
			}
		}
		return map[string]any{"messages": list}
	case tools.RoleStudent:
		list := []studentMessage{}
		for i := len(in.messages) - 1; i >= 0; i-- {
			m := in.messages[i]
			if !forStudent(m, a.ClientID) {
				continue
			}
			_, read := m.Read[a.ClientID]
			list = append(list, studentMessage{m.ID, m.Text, m.At.UnixMilli(), m.To != "", read})
		}
		return map[string]any{"messages": list}
	}
	return nil
}

// Leave löscht Nachrichten nur an diesen Schüler und seine Lesebestätigungen.
func (in *instance) Leave(clientID string) {
	in.messages = deleteWhere(in.messages, func(m *message) bool { return m.To == clientID })
	for _, m := range in.messages {
		delete(m.Read, clientID)
	}
}
