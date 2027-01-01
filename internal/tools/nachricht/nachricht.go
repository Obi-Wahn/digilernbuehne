// Package nachricht ist das Werkzeug „Mitteilung“: Die Lehrkraft schickt
// kurze Mitteilungen an die Schüler, an alle oder an einzelne, auf Wunsch mit
// Dateien zum Herunterladen. Es ist die Gegenrichtung zu den Meldungen
// (Schüler an Lehrkraft):
//
//   - Lehrkraft: schreibt, hängt Dateien an, wählt Empfänger, sieht, wer
//     gelesen hat;
//   - Tafel: nur Mitteilungen an alle, nie Mitteilungen an einzelne; bei
//     Dateien nur einen Hinweis;
//   - Schüler: Mitteilungen an alle und an sich selbst, mit Dateien.
//
// Dateien werden erst als Entwurf hochgeladen (nur die Lehrkraft sieht sie)
// und gehören nach dem Senden zur Mitteilung. Alles liegt nur im
// Arbeitsspeicher (internal/ablage). Verlässt ein Schüler den Raum, werden
// Mitteilungen nur an ihn (samt Dateien) und seine Lesebestätigungen
// gelöscht; reißt nur die Verbindung ab, bleiben sie. Das frühere Werkzeug „Dateien“ ist hierin aufgegangen.
package nachricht

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/ablage"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	// MaxText ist die größte Länge einer Nachricht in Zeichen.
	MaxText = 300
	// MaxMessages ist die Zahl der Nachrichten, die behalten werden. Ältere
	// fallen samt Dateien weg.
	MaxMessages = 20
	// MaxFiles ist die Zahl der Dateien an einer Mitteilung.
	MaxFiles = 5
)

// Tool ist das Nachrichten-Werkzeug.
type Tool struct {
	Now func() time.Time
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "nachricht",
		Name:        "Mitteilung",
		Description: "Kurze Mitteilungen an alle Schüler oder an einzelne, auf Wunsch mit Dateien zum Herunterladen. Die Tafel zeigt nur Mitteilungen an alle.",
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
	Files  ablage.List
}

type instance struct {
	now      func() time.Time
	seq      int
	messages []*message // älteste zuerst
	students []tools.Student
	draft    ablage.List // Dateien für die nächste Mitteilung, nur für die Lehrkraft
}

// Upload hängt eine Datei an die nächste Mitteilung.
func (in *instance) Upload(u tools.Upload) error {
	if in.draft.Len() >= MaxFiles {
		return fmt.Errorf("An eine Mitteilung passen höchstens %d Dateien.", MaxFiles)
	}
	_, err := in.draft.Add(u.Name, u.Data)
	return err
}

// File liefert eine Datei aus dem Entwurf oder einer Mitteilung. Die IDs
// sind zufällig; die Ansichten verraten sie nur den Empfängern.
func (in *instance) File(id string) (tools.File, bool) {
	if f, ok := in.draft.File(id); ok {
		return f, true
	}
	for _, m := range in.messages {
		if f, ok := m.Files.File(id); ok {
			return f, true
		}
	}
	return tools.File{}, false
}

// Size liefert den Speicher aller Dateien.
func (in *instance) Size() int {
	n := in.draft.Size()
	for _, m := range in.messages {
		n += m.Files.Size()
	}
	return n
}

// KeepsAway: siehe tools.Keeper.
func (in *instance) KeepsAway() {}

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
	// Umbenennen, Entfernen, Leeren betreffen die Dateien des Entwurfs.
	if ok, err := in.draft.Handle(action, data); ok {
		return err
	}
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
		if text == "" && in.draft.Len() == 0 {
			return errors.New("Die Mitteilung ist leer.")
		}
		if utf8.RuneCountInString(text) > MaxText {
			return errors.New("Die Mitteilung ist zu lang (höchstens 300 Zeichen).")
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
		m.Files, in.draft = in.draft, ablage.List{}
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
		in.draft.Clear()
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
	ID     int           `json:"id"`
	Text   string        `json:"text"`
	To     string        `json:"to,omitempty"`
	ToName string        `json:"toName,omitempty"`
	At     int64         `json:"at"`
	ReadBy []string      `json:"readBy"`
	Files  []ablage.Item `json:"files"`
}

type student struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
}

type boardMessage struct {
	ID    int           `json:"id"`
	Text  string        `json:"text"`
	At    int64         `json:"at"`
	Files []ablage.Item `json:"files"`
}

type studentMessage struct {
	ID      int           `json:"id"`
	Text    string        `json:"text"`
	At      int64         `json:"at"`
	Private bool          `json:"private,omitempty"`
	Read    bool          `json:"read,omitempty"`
	Files   []ablage.Item `json:"files"`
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
			list = append(list, teacherMessage{m.ID, m.Text, m.To, m.ToName, m.At.UnixMilli(), names, m.Files.View(a.Role)})
		}
		students := make([]student, 0, len(in.students))
		for _, s := range in.students {
			students = append(students, student{s.ClientID, s.Name})
		}
		return map[string]any{"messages": list, "students": students, "draft": in.draft.View(a.Role), "maxFiles": MaxFiles}
	case tools.RoleBoard:
		list := []boardMessage{}
		for i := len(in.messages) - 1; i >= 0; i-- {
			if m := in.messages[i]; m.To == "" {
				list = append(list, boardMessage{m.ID, m.Text, m.At.UnixMilli(), m.Files.View(a.Role)})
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
			list = append(list, studentMessage{m.ID, m.Text, m.At.UnixMilli(), m.To != "", read, m.Files.View(a.Role)})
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
