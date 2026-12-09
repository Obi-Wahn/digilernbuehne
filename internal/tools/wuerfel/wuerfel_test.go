package wuerfel

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestRoll(t *testing.T) {
	teacher := tools.Actor{Role: tools.RoleTeacher}
	n := 0
	in := Tool{IntN: func(int) int { n++; return n % 6 }}.New()
	if err := in.Handle(teacher, "count", json.RawMessage(`{"n":3}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "roll", nil); err != nil {
		t.Fatal(err)
	}
	v := in.View(teacher).(map[string]any)
	if fmt.Sprint(v["values"]) != "[2 3 4]" || v["sum"] != 9 || v["seq"] != 1 {
		t.Fatalf("Wurf: %v", v)
	}
	if err := in.Handle(teacher, "count", json.RawMessage(`{"n":7}`)); err == nil {
		t.Fatal("7 Würfel sollten abgelehnt werden")
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleStudent}, "roll", nil); err != tools.ErrForbidden {
		t.Fatal("Schüler dürfen nicht würfeln")
	}
}
