package beitreten

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	board   = tools.Actor{Role: tools.RoleBoard}
	student = tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Kim"}
)

func view(t *testing.T, in tools.Instance, a tools.Actor) map[string]any {
	t.Helper()
	v, ok := in.View(a).(map[string]any)
	if !ok {
		t.Fatalf("View(%s) = %v", a.Role, in.View(a))
	}
	return v
}

func TestStandardZeigtAlles(t *testing.T) {
	in := Tool{}.New()
	v := view(t, in, board)
	if v["adresse"] != true || v["code"] != true {
		t.Fatalf("Standard: %v", v)
	}
	if in.View(student) != nil {
		t.Fatal("Schüler dürfen nichts sehen")
	}
}

func TestAusblenden(t *testing.T) {
	in := Tool{}.New()
	if err := in.Handle(teacher, "zeige", json.RawMessage(`{"field":"adresse","on":false}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "zeige", json.RawMessage(`{"field":"code","on":false}`)); err != nil {
		t.Fatal(err)
	}
	v := view(t, in, board)
	if v["adresse"] != false || v["code"] != false {
		t.Fatalf("ausgeblendet: %v", v)
	}
	if err := in.Handle(teacher, "zeige", json.RawMessage(`{"field":"code","on":true}`)); err != nil {
		t.Fatal(err)
	}
	if view(t, in, board)["code"] != true {
		t.Fatal("Raumcode wieder einblenden")
	}
}

func TestNurLehrkraft(t *testing.T) {
	in := Tool{}.New()
	for _, a := range []tools.Actor{board, student} {
		if err := in.Handle(a, "zeige", json.RawMessage(`{"field":"code","on":false}`)); err != tools.ErrForbidden {
			t.Fatalf("%s: %v", a.Role, err)
		}
	}
	if err := in.Handle(teacher, "zeige", json.RawMessage(`{"field":"name","on":false}`)); err == nil {
		t.Fatal("unbekanntes Feld angenommen")
	}
	if err := in.Handle(teacher, "los", nil); err == nil {
		t.Fatal("unbekannte Aktion angenommen")
	}
}
