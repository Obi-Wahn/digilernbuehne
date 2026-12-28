package wortwolke

import (
	"encoding/json"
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

func list(in tools.Instance, a tools.Actor, field string) []map[string]any {
	return in.View(a).(map[string]any)[field].([]map[string]any)
}

func TestClean(t *testing.T) {
	ok := map[string][2]string{
		"  Sonne ":       {"Sonne", "sonne"},
		"Mond!":          {"Mond", "mond"},
		"„Fotosynthese“": {"Fotosynthese", "fotosynthese"},
		"rote  \t Beete": {"rote Beete", "rote beete"},
		"42":             {"42", "42"},
		"Ähre":           {"Ähre", "ähre"},
	}
	for in, want := range ok {
		text, key, err := Clean(in)
		if err != nil || text != want[0] || key != want[1] {
			t.Errorf("Clean(%q) = %q, %q, %v", in, text, key, err)
		}
	}
	for _, in := range []string{"", "   ", "!!!", "--", strings.Repeat("a", 31)} {
		if _, _, err := Clean(in); err == nil {
			t.Errorf("Clean(%q): erwartet Fehler", in)
		}
	}
}

func TestFreigabeUndTafel(t *testing.T) {
	in := Tool{}.New()
	do(t, in, student("a"), "submit", `{"text":"Sonne"}`)
	do(t, in, student("b"), "submit", `{"text":"sonne"}`)
	do(t, in, student("c"), "submit", `{"text":"Regen"}`)

	if w := list(in, board, "words"); len(w) != 0 {
		t.Fatalf("Tafel zeigt Wörter vor der Freigabe: %v", w)
	}
	p := list(in, teacher, "pending")
	if len(p) != 2 || p[0]["text"] != "Sonne" || p[0]["count"] != 2 || p[0]["key"] != "sonne" {
		t.Fatalf("wartende Wörter: %v", p)
	}
	do(t, in, teacher, "approve", `{"key":"sonne"}`)
	do(t, in, teacher, "reject", `{"key":"regen"}`)
	w := list(in, board, "words")
	if len(w) != 1 || w[0]["text"] != "Sonne" || w[0]["count"] != 2 {
		t.Fatalf("Tafel: %v", w)
	}
	// Schon freigegebenes Wort zählt sofort, abgelehntes bleibt weg.
	do(t, in, student("d"), "submit", `{"text":"SONNE"}`)
	do(t, in, student("d"), "submit", `{"text":"regen"}`)
	if w := list(in, board, "words"); len(w) != 1 || w[0]["count"] != 3 {
		t.Fatalf("Tafel nach erneutem Einschicken: %v", w)
	}
	if p := list(in, teacher, "pending"); len(p) != 0 {
		t.Fatalf("es sollte nichts warten: %v", p)
	}
	mine := list(in, student("d"), "mine")
	if len(mine) != 2 || mine[0]["status"] != Approved || mine[1]["status"] != Rejected {
		t.Fatalf("eigene Wörter: %v", mine)
	}
	// Alle freigeben
	do(t, in, student("e"), "submit", `{"text":"Wind"}`)
	do(t, in, teacher, "approveAll", "")
	if w := list(in, board, "words"); len(w) != 2 {
		t.Fatalf("nach „alle freigeben“: %v", w)
	}
	// Keine Namen oder Gerätekennungen bei Lehrkraft und Tafel
	for _, a := range []tools.Actor{teacher, board} {
		b, _ := json.Marshal(in.View(a))
		if strings.Contains(string(b), "Name ") {
			t.Errorf("%s sieht Namen: %s", a.Role, b)
		}
	}
}

func TestLimitUndGeschlossen(t *testing.T) {
	in := Tool{}.New()
	do(t, in, teacher, "limit", `{"limit":1}`)
	do(t, in, student("a"), "submit", `{"text":"eins"}`)
	if err := in.Handle(student("a"), "submit", json.RawMessage(`{"text":"zwei"}`)); err == nil {
		t.Fatal("Limit überschritten")
	}
	// Auch nach Verlassen und Neuverbinden gilt das Limit.
	in.Leave("a")
	if err := in.Handle(student("a"), "submit", json.RawMessage(`{"text":"zwei"}`)); err == nil {
		t.Fatal("Limit nach Neuverbinden überschritten")
	}
	if m := list(in, student("a"), "mine"); len(m) != 0 {
		t.Fatalf("eigene Wörter nach Verlassen nicht gelöscht: %v", m)
	}
	do(t, in, teacher, "limit", `{"limit":0}`)
	do(t, in, student("b"), "submit", `{"text":"x1"}`)
	if err := in.Handle(student("b"), "submit", json.RawMessage(`{"text":"X1"}`)); err == nil {
		t.Fatal("gleiches Wort doppelt vom selben Gerät")
	}
	do(t, in, teacher, "open", `{"on":false}`)
	if err := in.Handle(student("b"), "submit", json.RawMessage(`{"text":"x2"}`)); err == nil {
		t.Fatal("Einschicken trotz geschlossener Sammlung")
	}
	if err := in.Handle(teacher, "limit", json.RawMessage(`{"limit":7}`)); err == nil {
		t.Fatal("ungültiges Limit angenommen")
	}
	if err := in.Handle(student("b"), "approve", json.RawMessage(`{"key":"x1"}`)); err == nil {
		t.Fatal("Schüler darf freigeben")
	}
	do(t, in, teacher, "clear", "")
	if len(list(in, teacher, "pending")) != 0 || in.View(teacher).(map[string]any)["open"] != false {
		t.Fatal("Leeren löscht Wörter nicht oder ändert Einstellungen")
	}
}

func TestKeinDuplikatNachNeuverbinden(t *testing.T) {
	in := Tool{}.New()
	do(t, in, student("a"), "submit", `{"text":"Sonne"}`)
	do(t, in, student("b"), "submit", `{"text":"Sonne"}`)
	in.Leave("a")
	if err := in.Handle(student("a"), "submit", json.RawMessage(`{"text":"sonne"}`)); err == nil {
		t.Fatal("gleiches Wort nach Neuverbinden doppelt angenommen")
	}
	if w := in.(*instance).words["sonne"]; w.count != 2 {
		t.Fatalf("gezählt: %d, erwartet 2", w.count)
	}
	// Ein anderes Wort geht weiterhin, und eine neue Runde beginnt leer.
	do(t, in, student("a"), "submit", `{"text":"Mond"}`)
	do(t, in, teacher, "clear", "")
	do(t, in, student("a"), "submit", `{"text":"Sonne"}`)
}
