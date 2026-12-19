package zufall

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var teacher = tools.Actor{Role: tools.RoleTeacher}

func students(names ...string) []tools.Student {
	out := make([]tools.Student, len(names))
	for i, n := range names {
		out[i] = tools.Student{ClientID: "id-" + n, Name: n}
	}
	return out
}

func TestPickWithoutRepeat(t *testing.T) {
	in := Tool{IntN: func(int) int { return 0 }}.New()
	in.(tools.StudentAware).SetStudents(students("Alex", "Bo", "Cem"))

	seen := map[string]bool{}
	for range 3 {
		if err := in.Handle(teacher, "pick", nil); err != nil {
			t.Fatal(err)
		}
		v := in.View(teacher).(map[string]any)
		name := v["name"].(string)
		if v["currentId"] == "" {
			t.Fatalf("currentId fehlt: %v", v)
		}
		if seen[name] {
			t.Fatalf("%s doppelt gezogen", name)
		}
		seen[name] = true
	}
	if open := in.View(teacher).(map[string]any)["open"]; open != 0 {
		t.Fatalf("open = %v", open)
	}
	// Vierte Ziehung beginnt neue Runde, aber nicht mit derselben Person.
	last := in.View(teacher).(map[string]any)["name"]
	if err := in.Handle(teacher, "pick", nil); err != nil {
		t.Fatal(err)
	}
	v := in.View(teacher).(map[string]any)
	if v["name"] == last || v["newRound"] != true {
		t.Fatalf("neue Runde: %v", v)
	}
}

func TestStudentSeesOnlyOwnTurnAndLeaveForgets(t *testing.T) {
	in := Tool{IntN: func(int) int { return 0 }}.New()
	in.(tools.StudentAware).SetStudents(students("Alex", "Bo"))
	if err := in.Handle(teacher, "pick", nil); err != nil {
		t.Fatal(err)
	}
	alex := tools.Actor{Role: tools.RoleStudent, ClientID: "id-Alex"}
	bo := tools.Actor{Role: tools.RoleStudent, ClientID: "id-Bo"}
	if in.View(alex).(map[string]any)["you"] != true || in.View(bo).(map[string]any)["you"] != false {
		t.Fatal("Schüler sollen nur sehen, ob sie selbst dran sind")
	}
	if b, _ := json.Marshal(in.View(bo)); string(b) != `{"seq":1,"you":false}` {
		t.Fatalf("Schüleransicht verrät zu viel: %s", b)
	}
	in.Leave("id-Alex")
	v := in.View(teacher).(map[string]any)
	if v["name"] != "" || len(v["history"].([]string)) != 0 {
		t.Fatalf("nach Verlassen: %v", v)
	}
}

func TestErrors(t *testing.T) {
	in := Tool{}.New()
	if err := in.Handle(teacher, "pick", nil); err == nil {
		t.Fatal("ohne Schüler sollte pick fehlschlagen")
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleStudent}, "pick", nil); err != tools.ErrForbidden {
		t.Fatalf("Schüler: %v", err)
	}
}
