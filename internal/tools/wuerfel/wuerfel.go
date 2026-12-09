// Package wuerfel stellt 1 bis 6 Würfel bereit. Die Lehrkraft würfelt, der
// Server bestimmt die Augenzahlen, damit alle Geräte dasselbe sehen.
package wuerfel

import (
	"encoding/json"
	"errors"
	"math/rand/v2"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// MaxDice ist die größte Anzahl Würfel.
const MaxDice = 6

// Tool ist der Würfel.
type Tool struct {
	// IntN liefert eine Zufallszahl in [0, n). Kann in Tests ersetzt werden.
	IntN func(n int) int
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "wuerfel",
		Name:        "Würfel",
		Description: "Ein bis sechs Würfel. Die Lehrkraft würfelt, die Tafel zeigt den Wurf.",
		StudentView: true,
		Size:        [2]float64{5.0 / 24, 4.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	intN := t.IntN
	if intN == nil {
		intN = rand.IntN
	}
	return &instance{intN: intN, values: []int{6}}
}

type instance struct {
	intN   func(int) int
	values []int
	seq    int // zählt Würfe, damit Geräte die Animation nur einmal zeigen
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	switch action {
	case "count":
		var p struct {
			N int `json:"n"`
		}
		if err := json.Unmarshal(data, &p); err != nil || p.N < 1 || p.N > MaxDice {
			return errors.New("bitte 1 bis 6 Würfel wählen")
		}
		vals := make([]int, p.N)
		for i := range vals {
			vals[i] = 6
			if i < len(in.values) {
				vals[i] = in.values[i]
			}
		}
		in.values = vals
	case "roll":
		for i := range in.values {
			in.values[i] = in.intN(6) + 1
		}
		in.seq++
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) View(tools.Actor) any {
	sum := 0
	for _, v := range in.values {
		sum += v
	}
	return map[string]any{"values": in.values, "sum": sum, "seq": in.seq}
}

func (in *instance) Leave(string) {}
