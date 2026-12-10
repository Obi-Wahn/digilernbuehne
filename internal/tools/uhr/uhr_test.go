package uhr

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestHandle(t *testing.T) {
	teacher := tools.Actor{Role: tools.RoleTeacher}
	in := Tool{}.New()
	if err := in.Handle(teacher, "analog", json.RawMessage(`{"on":false}`)); err != nil {
		t.Fatal(err)
	}
	v := in.View(tools.Actor{Role: tools.RoleBoard}).(map[string]any)
	if v["analog"] != false {
		t.Fatalf("Ansicht: %v", v)
	}
	if err := in.Handle(teacher, "plan", json.RawMessage(`{"text":"10:00 Sport"}`)); err == nil {
		t.Fatal("den Ablauf gibt es nicht mehr")
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleStudent}, "analog", nil); err != tools.ErrForbidden {
		t.Fatal("nur die Lehrkraft darf einstellen")
	}
}
