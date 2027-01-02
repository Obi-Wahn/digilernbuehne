package abstimmung

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	board   = tools.Actor{Role: tools.RoleBoard}
)

func student(id string) tools.Actor {
	return tools.Actor{Role: tools.RoleStudent, ClientID: id, Name: "Name " + id}
}

func do(t *testing.T, in tools.Instance, a tools.Actor, action, data string) {
	t.Helper()
	if err := in.Handle(a, action, json.RawMessage(data)); err != nil {
		t.Fatalf("%s %s: %v", action, data, err)
	}
}

func view(in tools.Instance, a tools.Actor) map[string]any {
	return in.View(a).(map[string]any)
}

func TestAbstimmenUndZaehlen(t *testing.T) {
	in := Tool{}.New()
	do(t, in, teacher, "start", `{"question":"  Wie war  die Stunde? ","options":["gut"," ","mittel","schlecht"]}`)
	do(t, in, student("a"), "vote", `{"option":0}`)
	do(t, in, student("b"), "vote", `{"option":0}`)
	do(t, in, student("c"), "vote", `{"option":2}`)
	// Stimme ändern
	do(t, in, student("c"), "vote", `{"option":1}`)

	v := view(in, teacher)
	if v["question"] != "Wie war die Stunde?" || !reflect.DeepEqual(v["options"], []string{"gut", "mittel", "schlecht"}) {
		t.Fatalf("Frage/Antworten: %v", v)
	}
	if !reflect.DeepEqual(v["counts"], []int{2, 1, 0}) || v["total"] != 3 {
		t.Fatalf("Zählung Lehrkraft: %v %v", v["counts"], v["total"])
	}
	// Tafel sieht das Ergebnis erst nach Freigabe.
	if _, ok := view(in, board)["counts"]; ok {
		t.Fatal("Tafel sieht Ergebnis vor der Freigabe")
	}
	if view(in, board)["total"] != 3 {
		t.Fatal("Tafel soll die Zahl der Stimmen sehen")
	}
	if m := view(in, student("c"))["mine"]; m != 1 {
		t.Fatalf("eigene Stimme = %v", m)
	}
	// Zurückziehen
	do(t, in, student("c"), "vote", `{"option":-1}`)
	if view(in, teacher)["total"] != 2 {
		t.Fatal("Zurückziehen zählt nicht")
	}
	do(t, in, teacher, "close", "")
	if err := in.Handle(student("d"), "vote", json.RawMessage(`{"option":0}`)); err == nil {
		t.Fatal("Abstimmen nach dem Beenden möglich")
	}
	if c := view(in, board)["counts"]; !reflect.DeepEqual(c, []int{2, 0, 0}) {
		t.Fatalf("Tafel nach Beenden: %v", c)
	}
}

func TestKeineNamenInAnsichten(t *testing.T) {
	in := Tool{}.New()
	do(t, in, teacher, "start", `{"options":["ja","nein"]}`)
	do(t, in, student("a"), "vote", `{"option":1}`)
	do(t, in, teacher, "reveal", `{"on":true}`)
	for _, a := range []tools.Actor{teacher, board, student("b")} {
		b, _ := json.Marshal(in.View(a))
		for _, s := range []string{"Name a", `"a"`} {
			if strings.Contains(string(b), s) {
				t.Errorf("%s sieht %s: %s", a.Role, s, b)
			}
		}
	}
}

func TestVerlassenBehaeltStimmeOhneZuordnung(t *testing.T) {
	in := Tool{}.New()
	do(t, in, teacher, "start", `{"options":["ja","nein"]}`)
	do(t, in, student("a"), "vote", `{"option":1}`)
	in.Leave("a")
	if !reflect.DeepEqual(view(in, teacher)["counts"], []int{0, 1}) {
		t.Fatal("Stimme nach Verlassen verloren")
	}
	if _, ok := in.(*instance).votes["a"]; ok {
		t.Fatal("Zuordnung Gerät → Antwort nicht gelöscht")
	}
	if err := in.Handle(student("a"), "vote", json.RawMessage(`{"option":0}`)); err == nil {
		t.Fatal("doppelte Stimme nach Neuverbinden möglich")
	}
	if view(in, student("a"))["done"] != true {
		t.Fatal("Gerät soll sehen, dass seine Stimme gezählt ist")
	}
	do(t, in, teacher, "reset", "")
	if view(in, teacher)["total"] != 0 {
		t.Fatal("Neue Runde löscht Stimmen nicht")
	}
	do(t, in, student("a"), "vote", `{"option":0}`)
}

func TestPruefungen(t *testing.T) {
	in := Tool{}.New()
	bad := []string{
		`{"options":["nur eine"]}`,
		`{"options":["1","2","3","4","5","6","7","8","9"]}`,
		`{"options":["0123456789012345678901234567890123456789012345678901234567890","b"]}`,
	}
	for _, d := range bad {
		if err := in.Handle(teacher, "start", json.RawMessage(d)); err == nil {
			t.Errorf("start %s: erwartet Fehler", d)
		}
	}
	if err := in.Handle(student("a"), "vote", json.RawMessage(`{"option":0}`)); err == nil {
		t.Error("Abstimmen ohne Abstimmung möglich")
	}
	do(t, in, teacher, "start", `{"options":["a","b"]}`)
	if err := in.Handle(student("a"), "vote", json.RawMessage(`{"option":5}`)); err == nil {
		t.Error("ungültige Antwort angenommen")
	}
	if err := in.Handle(student("a"), "start", json.RawMessage(`{"options":["a","b"]}`)); err == nil {
		t.Error("Schüler darf starten")
	}
	if err := in.Handle(board, "close", nil); err == nil {
		t.Error("Tafel darf beenden")
	}
}

func TestSchuelerzahl(t *testing.T) {
	in := Tool{}.New()
	in.(tools.StudentAware).SetStudents([]tools.Student{{ClientID: "a"}, {ClientID: "b"}})
	if view(in, teacher)["students"] != 2 {
		t.Fatal("Schülerzahl fehlt")
	}
}

func TestNochEinmalAbstimmen(t *testing.T) {
	in := Tool{}.New()
	do(t, in, teacher, "start", `{"question":"Dafür?","options":["Ja","Nein"]}`)
	if in.Handle(teacher, "again", nil) == nil {
		t.Fatal("ohne Stimmen gibt es nichts zu vergleichen")
	}
	do(t, in, student("a"), "vote", `{"option":0}`)
	do(t, in, student("b"), "vote", `{"option":1}`)
	in.Leave("b")
	do(t, in, teacher, "close", "")
	do(t, in, teacher, "again", "")

	// Die zweite Runde beginnt leer, auch wer fort war, darf wieder abstimmen.
	do(t, in, student("b"), "vote", `{"option":0}`)
	if v := view(in, teacher); !reflect.DeepEqual(v["counts"], []int{1, 0}) || !reflect.DeepEqual(v["before"], []int{1, 1}) || v["open"] != true {
		t.Fatal(v)
	}
	// Das frühere Ergebnis sehen die anderen erst mit dem neuen.
	for _, a := range []tools.Actor{board, student("a")} {
		if _, ok := view(in, a)["before"]; ok {
			t.Fatal("das alte Ergebnis ist während der Runde sichtbar")
		}
	}
	do(t, in, teacher, "close", "")
	for _, a := range []tools.Actor{board, student("a")} {
		if !reflect.DeepEqual(view(in, a)["before"], []int{1, 1}) {
			t.Fatal("der Vergleich fehlt")
		}
	}
	do(t, in, teacher, "reset", "")
	if _, ok := view(in, teacher)["before"]; ok {
		t.Fatal("„Stimmen löschen“ löscht auch das frühere Ergebnis")
	}
}
