package gruppen

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var teacher = tools.Actor{Role: tools.RoleTeacher}

func noShuffle(int, func(i, j int)) {}

func roster(n int) []tools.Student {
	out := make([]tools.Student, n)
	for i := range out {
		out[i] = tools.Student{ClientID: fmt.Sprint("id", i), Name: fmt.Sprint("Kind ", i)}
	}
	return out
}

func groupSizes(t *testing.T, in tools.Instance) []int {
	t.Helper()
	gs := in.View(teacher).(map[string]any)["groups"].([]groupView)
	out := make([]int, len(gs))
	for i, g := range gs {
		out[i] = len(g.Members)
	}
	return out
}

func TestMakeBySizeAndCount(t *testing.T) {
	in := Tool{Shuffle: noShuffle}.New()
	in.(tools.StudentAware).SetStudents(roster(7))

	if err := in.Handle(teacher, "make", json.RawMessage(`{"by":"groesse","n":2}`)); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(groupSizes(t, in)); got != "[3 2 2]" {
		t.Fatalf("Größe 2 bei 7 Kindern: %s", got)
	}
	if err := in.Handle(teacher, "make", json.RawMessage(`{"by":"anzahl","n":4}`)); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(groupSizes(t, in)); got != "[2 2 2 1]" {
		t.Fatalf("4 Gruppen bei 7 Kindern: %s", got)
	}
	if err := in.Handle(teacher, "make", json.RawMessage(`{"by":"anzahl","n":20}`)); err != nil {
		t.Fatal(err)
	}
	if got := len(groupSizes(t, in)); got != 7 {
		t.Fatalf("mehr Gruppen als Kinder: %d", got)
	}
}

func TestStudentViewLateJoinAndLeave(t *testing.T) {
	in := Tool{Shuffle: noShuffle}.New()
	sa := in.(tools.StudentAware)
	sa.SetStudents(roster(4))
	if err := in.Handle(teacher, "make", json.RawMessage(`{"by":"anzahl","n":2}`)); err != nil {
		t.Fatal(err)
	}
	me := tools.Actor{Role: tools.RoleStudent, ClientID: "id1"}
	if v := in.View(me).(map[string]any); v["nr"] != 2 || fmt.Sprint(v["members"]) != "[Kind 1 Kind 3]" {
		t.Fatalf("Schüleransicht: %v", v)
	}

	sa.SetStudents(roster(5))
	late := tools.Actor{Role: tools.RoleStudent, ClientID: "id4"}
	if v := in.View(late).(map[string]any); v["nr"] != 0 {
		t.Fatalf("Nachzügler sollte noch keine Gruppe haben: %v", v)
	}
	if u := in.View(teacher).(map[string]any)["unassigned"].([]string); len(u) != 1 {
		t.Fatalf("unassigned = %v", u)
	}
	if err := in.Handle(teacher, "addLate", nil); err != nil {
		t.Fatal(err)
	}
	if v := in.View(late).(map[string]any); v["nr"] == 0 {
		t.Fatal("Nachzügler sollte jetzt eingeteilt sein")
	}

	in.Leave("id1")
	if got := fmt.Sprint(groupSizes(t, in)); got != "[3 1]" {
		t.Fatalf("nach Verlassen: %s", got)
	}
}

func TestErrors(t *testing.T) {
	in := Tool{}.New()
	if err := in.Handle(teacher, "make", json.RawMessage(`{"by":"anzahl","n":2}`)); err == nil {
		t.Fatal("ohne Schüler sollte make fehlschlagen")
	}
	in.(tools.StudentAware).SetStudents(roster(3))
	if err := in.Handle(teacher, "make", json.RawMessage(`{"by":"anzahl","n":0}`)); err == nil {
		t.Fatal("n = 0 sollte fehlschlagen")
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleStudent}, "make", nil); err != tools.ErrForbidden {
		t.Fatal("Schüler dürfen keine Gruppen bilden")
	}
}

func TestGroupOfForTeacher(t *testing.T) {
	in := Tool{Shuffle: noShuffle}.New()
	in.(tools.StudentAware).SetStudents(roster(4))
	if err := in.Handle(teacher, "make", json.RawMessage(`{"by":"anzahl","n":2}`)); err != nil {
		t.Fatal(err)
	}
	of := in.View(teacher).(map[string]any)["groupOf"].(map[string]int)
	if len(of) != 4 || of["id0"] == 0 || of["id0"] == of["id1"] && of["id0"] == of["id2"] && of["id0"] == of["id3"] {
		t.Fatalf("groupOf %v", of)
	}
	// Die Tafel bekommt keine Zuordnung von Geräten.
	if _, ok := in.View(tools.Actor{Role: tools.RoleBoard}).(map[string]any)["groupOf"]; ok {
		t.Fatal("Tafel sieht groupOf")
	}
}
