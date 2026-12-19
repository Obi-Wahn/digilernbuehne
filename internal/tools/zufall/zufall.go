// Package zufall wählt zufällig einen der gerade verbundenen Schüler aus.
//
// Es gibt keine gespeicherte Namensliste: Gezogen wird nur aus den Namen,
// mit denen Schüler gerade im Raum sind. Wer den Raum verlässt, verschwindet
// auch aus Verlauf und Auswahl.
package zufall

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// HistoryLen begrenzt den Verlauf für die Lehrkraft.
const HistoryLen = 10

// Tool ist die Zufallsauswahl.
type Tool struct {
	// IntN liefert eine Zufallszahl in [0, n). Kann in Tests ersetzt werden.
	IntN func(n int) int
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "zufall",
		Name:        "Zufallsauswahl",
		Description: "Zieht einen Namen aus den gerade verbundenen Schülern. Es wird keine Namensliste gespeichert.",
		StudentView: true,
		Size:        [2]float64{8.0 / 24, 4.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	intN := t.IntN
	if intN == nil {
		intN = rand.IntN
	}
	return &instance{intN: intN, noRepeat: true, drawn: map[string]bool{}}
}

type instance struct {
	intN     func(int) int
	students []tools.Student
	noRepeat bool            // jeder kommt einmal dran, dann neue Runde
	drawn    map[string]bool // ClientIDs, die in dieser Runde schon dran waren
	current  *tools.Student
	seq      int
	history  []tools.Student // neueste zuerst
	newRound bool            // die letzte Ziehung hat eine neue Runde begonnen
}

func (in *instance) SetStudents(list []tools.Student) { in.students = list }

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	switch action {
	case "pick":
		return in.pick()
	case "clear":
		in.current = nil
		in.seq++
	case "reset":
		clear(in.drawn)
		in.current, in.history, in.newRound = nil, nil, false
		in.seq++
	case "options":
		var p struct {
			NoRepeat bool `json:"noRepeat"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Einstellung")
		}
		in.noRepeat = p.NoRepeat
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) pick() error {
	if len(in.students) == 0 {
		return errors.New("es ist noch kein Schüler verbunden")
	}
	candidates := in.students
	in.newRound = false
	if in.noRepeat {
		candidates = in.open()
		if len(candidates) == 0 {
			clear(in.drawn)
			in.newRound = true
			candidates = in.students
		}
	}
	// Nach Möglichkeit nicht zweimal hintereinander dieselbe Person.
	if in.current != nil && len(candidates) > 1 {
		id := in.current.ClientID
		candidates = slices.DeleteFunc(slices.Clone(candidates), func(s tools.Student) bool { return s.ClientID == id })
	}
	s := candidates[in.intN(len(candidates))]
	in.current = &s
	in.drawn[s.ClientID] = true
	in.history = append([]tools.Student{s}, in.history...)
	if len(in.history) > HistoryLen {
		in.history = in.history[:HistoryLen]
	}
	in.seq++
	return nil
}

// open liefert die Schüler, die in dieser Runde noch nicht dran waren.
func (in *instance) open() []tools.Student {
	var out []tools.Student
	for _, s := range in.students {
		if !in.drawn[s.ClientID] {
			out = append(out, s)
		}
	}
	return out
}

func (in *instance) View(a tools.Actor) any {
	name := ""
	if in.current != nil {
		name = in.current.Name
	}
	switch a.Role {
	case tools.RoleTeacher:
		hist := make([]string, 0, len(in.history))
		for _, s := range in.history {
			hist = append(hist, s.Name)
		}
		currentID := ""
		if in.current != nil {
			currentID = in.current.ClientID
		}
		return map[string]any{
			"name": name, "currentId": currentID, "seq": in.seq, "noRepeat": in.noRepeat,
			"total": len(in.students), "open": len(in.open()),
			"history": hist, "newRound": in.newRound,
		}
	case tools.RoleBoard:
		return map[string]any{"name": name, "seq": in.seq}
	case tools.RoleStudent:
		// Schüler sehen nur, ob sie selbst dran sind.
		return map[string]any{"you": in.current != nil && in.current.ClientID == a.ClientID, "seq": in.seq}
	}
	return nil
}

func (in *instance) Leave(clientID string) {
	delete(in.drawn, clientID)
	if in.current != nil && in.current.ClientID == clientID {
		in.current = nil
		in.seq++
	}
	in.history = slices.DeleteFunc(in.history, func(s tools.Student) bool { return s.ClientID == clientID })
}
