package arbeitsform

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestSetFormAndLight(t *testing.T) {
	teacher := tools.Actor{Role: tools.RoleTeacher}
	in := Tool{}.New()
	for _, c := range []struct {
		action, data string
		ok           bool
	}{
		{"form", `{"value":"gruppe"}`, true},
		{"light", `{"value":"gelb"}`, true},
		{"form", `{"value":"tanzen"}`, false},
		{"light", `{"value":"blau"}`, false},
		{"form", `{"value":""}`, true},
	} {
		err := in.Handle(teacher, c.action, json.RawMessage(c.data))
		if (err == nil) != c.ok {
			t.Fatalf("%s %s: %v", c.action, c.data, err)
		}
	}
	v := in.View(tools.Actor{Role: tools.RoleStudent}).(map[string]any)
	if v["form"] != "" || v["light"] != "gelb" {
		t.Fatalf("Ansicht: %v", v)
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleBoard}, "light", json.RawMessage(`{"value":"rot"}`)); err != tools.ErrForbidden {
		t.Fatal("nur die Lehrkraft darf umschalten")
	}
}
