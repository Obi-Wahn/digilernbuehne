package uhr

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestParsePlan(t *testing.T) {
	plan, err := ParsePlan("8:00 Ankommen\n\n08.15-09.00 Mathematik\n9:00 – 9:20  Pause ")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(plan); got != "[{08:00  Ankommen} {08:15 09:00 Mathematik} {09:00 09:20 Pause}]" {
		t.Fatalf("Ablauf: %s", got)
	}
	for _, bad := range []string{"Mathe", "25:00 Spät", "8:61 Komisch"} {
		if _, err := ParsePlan(bad); err == nil {
			t.Fatalf("%q sollte abgelehnt werden", bad)
		}
	}
}

func TestHandle(t *testing.T) {
	teacher := tools.Actor{Role: tools.RoleTeacher}
	in := Tool{}.New()
	if err := in.Handle(teacher, "plan", json.RawMessage(`{"text":"10:00 Sport"}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "analog", json.RawMessage(`{"on":false}`)); err != nil {
		t.Fatal(err)
	}
	v := in.View(tools.Actor{Role: tools.RoleBoard}).(map[string]any)
	if v["analog"] != false || len(v["plan"].([]Entry)) != 1 {
		t.Fatalf("Ansicht: %v", v)
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleStudent}, "analog", nil); err != tools.ErrForbidden {
		t.Fatal("nur die Lehrkraft darf einstellen")
	}
}
