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

// bench bündelt ein Werkzeug mit Kurzformen für die Tests.
type bench struct {
	*testing.T
	in *instance
}

func neu(t *testing.T) bench { return bench{t, Tool{Shuffle: noShuffle}.New().(*instance)} }

func (b bench) do(a tools.Actor, action, data string) {
	b.Helper()
	if err := b.in.Handle(a, action, json.RawMessage(data)); err != nil {
		b.Fatalf("%s %s: %v", action, data, err)
	}
}

func (b bench) fails(a tools.Actor, action, data string) {
	b.Helper()
	if b.in.Handle(a, action, json.RawMessage(data)) == nil {
		b.Fatalf("%s %s hätte scheitern müssen", action, data)
	}
}

func (b bench) want(groups string) {
	b.Helper()
	got := ""
	for i, g := range b.in.groups {
		if i > 0 {
			got += " | "
		}
		for j, s := range g {
			if j > 0 {
				got += ","
			}
			got += s.ClientID
		}
	}
	if got != groups {
		b.Fatalf("Gruppen %q, erwartet %q", got, groups)
	}
}

func kid(id string) tools.Actor {
	return tools.Actor{Role: tools.RoleStudent, ClientID: id, Name: "Kind " + id[2:]}
}

func TestPrepareWithRoster(t *testing.T) {
	b := neu(t)
	b.in.SetRoster(roster(5))
	b.in.SetStudents(append(roster(1), tools.Student{ClientID: "gast", Name: "Gast"}))
	// Nur Verbundene oder die ganze Klasse samt Gästen.
	b.do(teacher, "make", `{"by":"anzahl","n":2,"online":true}`)
	b.want("id0 | gast")
	if n := len(b.in.unassigned()); n != 0 {
		t.Fatalf("nur Verbundene: %d ohne Gruppe", n)
	}
	b.do(teacher, "absent", `{"clientId":"id4","on":true}`)
	b.do(teacher, "make", `{"by":"anzahl","n":2}`)
	b.want("gast,id1,id3 | id0,id2")
	v := b.in.View(teacher).(map[string]any)
	if k := v["groups"].([]groupView)[0].Kids; !k[0].Guest || !k[0].Online || k[1].Guest || k[1].Online {
		t.Fatalf("Kennzeichnung %+v", k)
	}
	if k := v["absent"].([]kidView); len(k) != 1 || k[0].ID != "id4" {
		t.Fatalf("fehlt %+v", k)
	}
	// Umsetzen, „fehlt“ und zurücknehmen.
	b.do(teacher, "move", `{"clientId":"id1","group":2}`)
	b.do(teacher, "absent", `{"clientId":"id3","on":true}`)
	b.want("gast | id0,id2,id1")
	b.do(teacher, "undo", ``)
	b.want("gast,id3 | id0,id2,id1")
	if b.in.absences["id3"] {
		t.Fatal("„fehlt“ nicht zurückgenommen")
	}
	b.do(teacher, "move", `{"clientId":"id4","group":1}`)
	if b.in.absences["id4"] {
		t.Fatal("wer eine Gruppe bekommt, fehlt nicht")
	}
	b.fails(teacher, "move", `{"clientId":"fremd","group":1}`)
	b.fails(teacher, "move", `{"clientId":"id1","group":3}`)

	// Geänderte Liste: neuer Name, neues Kind, ein Kind weniger.
	list := roster(6)
	list[1].Name = "Umbenannt"
	b.in.SetRoster(append(list[:2:2], list[3:]...))
	b.want("gast,id3,id4 | id0,id2,id1")
	kids := b.in.View(teacher).(map[string]any)["groups"].([]groupView)[1].Kids
	if kids[1].ID != "id2" || !kids[1].Guest || kids[2].Name != "Umbenannt" {
		t.Fatalf("nach neuer Liste %+v", kids)
	}
	if u := b.in.unassigned(); len(u) != 1 || u[0].ClientID != "id5" {
		t.Fatalf("neues Kind: %v", u)
	}
	// Wer auf der Liste steht, bleibt beim Verlassen in der Gruppe, Gäste nicht.
	b.in.Leave("id0")
	b.in.Leave("gast")
	b.want("id3,id4 | id0,id2,id1")
	for b.in.Handle(teacher, "undo", nil) == nil {
		if b.in.groupOf("gast") >= 0 {
			t.Fatal("„Rückgängig“ holt einen Gast zurück, der gegangen ist")
		}
	}
}

func TestStudentsChoose(t *testing.T) {
	b := neu(t)
	b.in.SetRoster(roster(6))
	b.in.SetStudents(append(roster(4), tools.Student{ClientID: "gast", Name: "Gast"}))
	b.fails(kid("id0"), "join", `{"group":1}`)
	b.fails(teacher, "choose", `{"n":17,"max":2}`)
	b.fails(teacher, "choose", `{"n":2,"max":0}`)
	b.fails(teacher, "open", ``)
	b.do(teacher, "choose", `{"n":2,"max":2}`)
	b.do(kid("id0"), "join", `{"group":1}`)
	b.do(kid("id1"), "join", `{"group":1}`)
	b.fails(kid("id2"), "join", `{"group":1}`) // voll
	b.fails(kid("id2"), "join", `{"group":3}`)
	b.do(kid("id1"), "join", `{"group":2}`) // wechseln
	b.do(kid("id2"), "join", `{"group":1}`)
	b.want("id0,id2 | id1")

	// Namen sehen nur Kinder der Klasse.
	sicht := func(id string) map[string]any {
		return b.in.View(tools.Actor{Role: tools.RoleStudent, ClientID: id}).(map[string]any)
	}
	if c := sicht("id3")["groups"].([]choiceView)[0]; c.N != 2 || len(c.Members) != 2 {
		t.Fatalf("Kind sieht %+v", c)
	}
	b.do(tools.Actor{Role: tools.RoleStudent, ClientID: "gast", Name: "Gast"}, "join", `{"group":2}`)
	if g := sicht("gast"); g["nr"] != 2 || g["members"] != nil || g["groups"].([]choiceView)[0].Members != nil {
		t.Fatalf("Gast sieht %+v", g)
	}

	// Die Lehrkraft darf überbuchen; „Rückgängig“ lässt stehen, was Schüler wählen.
	b.do(teacher, "move", `{"clientId":"id4","group":1}`)
	b.do(kid("id2"), "quit", ``)
	b.do(kid("id3"), "quit", ``)
	b.want("id0,id4 | id1,gast")
	b.do(teacher, "undo", ``)
	b.want("id0 | id1,gast")
	if !b.in.choosing {
		t.Fatal("die Auswahl sollte weiterlaufen")
	}
	// Übrige verteilen, bis alles voll ist.
	b.do(teacher, "addLate", ``)
	b.want("id0,id2 | id1,gast")
	b.fails(teacher, "addLate", ``)
	b.do(teacher, "resize", `{"n":3,"max":2}`)
	b.do(teacher, "addLate", ``)
	b.want("id0,id2 | id1,gast | id3,id4")

	// Gesperrt: niemand wechselt, jedes Gerät sieht nur die eigene Gruppe.
	b.do(teacher, "lock", ``)
	b.fails(kid("id0"), "join", `{"group":3}`)
	b.fails(kid("id0"), "quit", ``)
	if v := sicht("id0"); v["groups"] != nil || len(v["members"].([]string)) != 2 {
		t.Fatalf("nach dem Sperren %+v", v)
	}
	b.do(teacher, "open", ``)
	b.do(teacher, "resize", `{"n":2,"max":2}`)
	b.want("id0,id2 | id1,gast")
	// Eine neue Einteilung beendet die Auswahl, auch beim Zurücknehmen.
	b.do(teacher, "make", `{"by":"anzahl","n":1}`)
	b.do(teacher, "undo", ``)
	b.want("id0,id2 | id1,gast")
	if b.in.choosing {
		t.Fatal("Zurücknehmen öffnet die Auswahl nicht wieder")
	}
	b.fails(kid("id0"), "make", `{"by":"anzahl","n":1}`)
}

func TestTopics(t *testing.T) {
	b := neu(t)
	b.in.SetStudents(roster(4))
	b.do(teacher, "topics", `{"topics":["  Wolken\n ","","Regen"]}`)
	b.fails(teacher, "topics", `{"topics":["12345678901234567890123456789012345678901"]}`)
	b.do(teacher, "make", `{"by":"anzahl","n":2}`)
	b.do(teacher, "make", `{"by":"anzahl","n":3}`)
	g := b.in.View(tools.Actor{Role: tools.RoleBoard}).(map[string]any)["groups"].([]groupView)
	if g[0].Topic != "Wolken" || g[1].Topic != "" || g[2].Topic != "Regen" {
		t.Fatalf("Themen %+v", g)
	}
	if v := b.in.View(kid("id0")).(map[string]any); v["topic"] != "Wolken" {
		t.Fatalf("Schüler sieht %v", v)
	}
	b.do(teacher, "clear", ``)
	if b.in.topics[0] != "" {
		t.Fatal("Auflösen löscht auch die Themen")
	}
	b.do(teacher, "undo", ``)
	if b.in.topics[0] != "Wolken" || len(b.in.groups) != 3 {
		t.Fatal("Rückgängig holt Gruppen und Themen zurück")
	}
	b.fails(kid("id0"), "topics", `{"topics":["x"]}`)
}
