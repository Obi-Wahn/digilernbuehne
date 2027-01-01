// Package gruppen verteilt die gerade verbundenen Schüler zufällig auf
// Gruppen. Jedes Kind sieht seine Gruppe auf dem eigenen Gerät.
//
// Gruppen liegen nur im Arbeitsspeicher. Wer den Raum verlässt, wird aus
// seiner Gruppe entfernt; reißt nur die Verbindung ab, bleibt er darin.
package gruppen

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// MaxGroups begrenzt die Anzahl der Gruppen.
const MaxGroups = 16

// Tool ist das Gruppen-Werkzeug.
type Tool struct {
	// Shuffle mischt n Elemente. Kann in Tests ersetzt werden.
	Shuffle func(n int, swap func(i, j int))
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "gruppen",
		Name:        "Gruppen bilden",
		Description: "Verteilt die verbundenen Schüler zufällig auf Gruppen. Jedes Kind sieht seine Gruppe auf dem eigenen Gerät.",
		StudentView: true,
		Size:        [2]float64{10.0 / 24, 6.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	sh := t.Shuffle
	if sh == nil {
		sh = rand.Shuffle
	}
	return &instance{shuffle: sh}
}

type instance struct {
	shuffle  func(int, func(i, j int))
	students []tools.Student
	groups   [][]tools.Student
	seq      int
}

// KeepsAway: siehe tools.Keeper.
func (in *instance) KeepsAway() {}

// Groups liefert die Gruppen für andere Werkzeuge (z. B. Meldungen).
func (in *instance) Groups() [][]tools.Student { return in.groups }

func (in *instance) SetStudents(list []tools.Student) { in.students = list }

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	switch action {
	case "make":
		var p struct {
			By string `json:"by"` // "anzahl" oder "groesse"
			N  int    `json:"n"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
		return in.make(p.By, p.N)
	case "addLate":
		in.addLate()
	case "clear":
		in.groups = nil
	default:
		return tools.ErrUnknownAction(action)
	}
	in.seq++
	return nil
}

func (in *instance) make(by string, n int) error {
	if len(in.students) == 0 {
		return errors.New("es ist noch kein Schüler verbunden")
	}
	if n < 1 || n > 50 {
		return errors.New("bitte eine Zahl zwischen 1 und 50 angeben")
	}
	count := n
	switch by {
	case "anzahl":
	case "groesse":
		// Lieber etwas größere Gruppen als eine Restgruppe mit einer Person.
		count = max(1, len(in.students)/n)
	default:
		return errors.New("unbekannte Art der Einteilung")
	}
	count = min(count, len(in.students), MaxGroups)

	list := slices.Clone(in.students)
	in.shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	in.groups = make([][]tools.Student, count)
	for i, s := range list {
		in.groups[i%count] = append(in.groups[i%count], s)
	}
	in.seq++
	return nil
}

// addLate verteilt Schüler, die nach der Einteilung beigetreten sind, auf
// die jeweils kleinste Gruppe.
func (in *instance) addLate() {
	if len(in.groups) == 0 {
		return
	}
	for _, s := range in.unassigned() {
		smallest := 0
		for i, g := range in.groups {
			if len(g) < len(in.groups[smallest]) {
				smallest = i
			}
		}
		in.groups[smallest] = append(in.groups[smallest], s)
	}
}

func (in *instance) unassigned() []tools.Student {
	var out []tools.Student
	for _, s := range in.students {
		if in.groupOf(s.ClientID) < 0 {
			out = append(out, s)
		}
	}
	return out
}

func (in *instance) groupOf(clientID string) int {
	for i, g := range in.groups {
		for _, s := range g {
			if s.ClientID == clientID {
				return i
			}
		}
	}
	return -1
}

type groupView struct {
	Nr      int      `json:"nr"`
	Members []string `json:"members"`
}

func names(list []tools.Student) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.Name
	}
	return out
}

func (in *instance) View(a tools.Actor) any {
	switch a.Role {
	case tools.RoleTeacher, tools.RoleBoard:
		groups := make([]groupView, len(in.groups))
		for i, g := range in.groups {
			groups[i] = groupView{i + 1, names(g)}
		}
		v := map[string]any{"groups": groups, "seq": in.seq, "total": len(in.students)}
		if a.Role == tools.RoleTeacher {
			v["unassigned"] = names(in.unassigned())
			// Für die Klassenliste der Lehrkraft: Gerät -> Gruppennummer.
			groupOf := map[string]int{}
			for i, g := range in.groups {
				for _, s := range g {
					groupOf[s.ClientID] = i + 1
				}
			}
			v["groupOf"] = groupOf
		}
		return v
	case tools.RoleStudent:
		i := in.groupOf(a.ClientID)
		if i < 0 {
			return map[string]any{"nr": 0, "seq": in.seq}
		}
		return map[string]any{"nr": i + 1, "members": names(in.groups[i]), "seq": in.seq}
	}
	return nil
}

func (in *instance) Leave(clientID string) {
	for i := range in.groups {
		in.groups[i] = slices.DeleteFunc(in.groups[i], func(s tools.Student) bool { return s.ClientID == clientID })
	}
}
