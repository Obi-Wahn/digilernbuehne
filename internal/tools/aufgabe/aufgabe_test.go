package aufgabe

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestStudentsOnlyWhenShared(t *testing.T) {
	teacher := tools.Actor{Role: tools.RoleTeacher}
	student := tools.Actor{Role: tools.RoleStudent}
	in := Tool{}.New()
	if err := in.Handle(teacher, "set", json.RawMessage(`{"title":"Seite 12","text":"Nr. 3a bis c"}`)); err != nil {
		t.Fatal(err)
	}
	if in.View(student) != nil {
		t.Fatal("ohne Freigabe sollen Schüler die Aufgabe nicht sehen")
	}
	if v := in.View(tools.Actor{Role: tools.RoleBoard}).(map[string]any); v["text"] != "Nr. 3a bis c" {
		t.Fatalf("Tafel: %v", v)
	}
	if err := in.Handle(teacher, "set", json.RawMessage(`{"text":"Lies den Text.","students":true}`)); err != nil {
		t.Fatal(err)
	}
	if v := in.View(student); v == nil {
		t.Fatal("mit Freigabe sollen Schüler die Aufgabe sehen")
	}
	long, _ := json.Marshal(map[string]string{"text": strings.Repeat("x", MaxText+1)})
	if err := in.Handle(teacher, "set", long); err == nil {
		t.Fatal("zu langer Text sollte abgelehnt werden")
	}
}
