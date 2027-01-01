package meldungen

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var lehrkraft = tools.Actor{Role: tools.RoleTeacher}

func schueler(id string) tools.Actor {
	return tools.Actor{Role: tools.RoleStudent, ClientID: id, Name: "Kind " + id}
}

func do(t *testing.T, in tools.Instance, a tools.Actor, action, data string) {
	t.Helper()
	if err := in.Handle(a, action, json.RawMessage(data)); err != nil {
		t.Fatalf("%s: %v", action, err)
	}
}

func fails(t *testing.T, in tools.Instance, a tools.Actor, action, data string) {
	t.Helper()
	if in.Handle(a, action, json.RawMessage(data)) == nil {
		t.Fatalf("%s %s hätte abgelehnt werden müssen", action, data)
	}
}

func setup(t *testing.T) *instance {
	t.Helper()
	in := Tool{}.New().(*instance)
	all := []tools.Student{{ClientID: "a", Name: "Kind a"}, {ClientID: "b", Name: "Kind b"}, {ClientID: "c", Name: "Kind c"}}
	in.SetStudents(all)
	do(t, in, lehrkraft, "places", `{"ask":true,"own":true,"board":true,"places":["Pausenhalle","U001"]}`)
	return in
}

func at(in *instance) string { return fmt.Sprint(in.View(lehrkraft).(map[string]any)["at"]) }

func TestOrtFuerGruppeUndEinzeln(t *testing.T) {
	in := setup(t)
	do(t, in, schueler("c"), "place", `{"place":"  Treppe   Nord "}`)
	in.SetGroups([][]tools.Student{{{ClientID: "a", Name: "Kind a"}, {ClientID: "b", Name: "Kind b"}}})
	do(t, in, schueler("a"), "place", `{"place":"u001"}`) // wie vorgegeben geschrieben
	if got := at(in); got != "map[a:U001 b:U001 c:Treppe Nord]" {
		t.Fatalf("Orte: %s", got)
	}
	v := in.View(schueler("b")).(map[string]any)
	if v["nr"] != 1 || fmt.Sprint(v["members"]) != "[Kind a Kind b]" || v["at"] != nil {
		t.Fatalf("Schüler: %v", v)
	}
	// Die Tafel zeigt Anzahlen, aber weder Namen noch eingetippte Orte.
	b, _ := json.Marshal(in.View(tools.Actor{Role: tools.RoleBoard}))
	if want := `"places":[{"place":"U001","n":2},{"place":"anderer Ort","n":1}]`; !strings.Contains(string(b), want) || strings.Contains(string(b), "Kind") || strings.Contains(string(b), "Treppe") {
		t.Fatalf("Tafel: %s", b)
	}
	in.Leave("c")
	if got := at(in); got != "map[a:U001 b:U001]" {
		t.Fatalf("nach Leave: %s", got)
	}
}

func TestRueckruf(t *testing.T) {
	in := setup(t)
	in.SetGroups([][]tools.Student{{{ClientID: "a"}, {ClientID: "b"}}})
	do(t, in, schueler("a"), "place", `{"place":"U001"}`)
	do(t, in, schueler("a"), "set", `{"status":"hilfe"}`)
	fails(t, in, schueler("a"), "back", ``)
	do(t, in, lehrkraft, "recall", ``)
	// Jedes Gerät zählt einzeln, auch wenn es den Klassenraum antippt.
	do(t, in, schueler("a"), "back", ``)
	do(t, in, schueler("a"), "place", `{"place":"Klassenraum"}`)
	if got := at(in); got != "map[a:Klassenraum b:U001]" || len(in.entries) != 0 {
		t.Fatalf("Orte %s, Meldungen %d", got, len(in.entries))
	}
	do(t, in, lehrkraft, "present", `{"clientId":"b"}`)
	if got := at(in); got != "map[a:Klassenraum b:Klassenraum]" {
		t.Fatalf("abgehakt: %s", got)
	}
	fails(t, in, lehrkraft, "present", `{"clientId":"unbekannt"}`)
	do(t, in, lehrkraft, "recallEnd", ``)
	if in.View(lehrkraft).(map[string]any)["recall"] != nil {
		t.Fatal("Rückruf läuft noch")
	}
}

func TestOrtPruefungen(t *testing.T) {
	in := setup(t)
	for _, p := range []string{"", " \u200b ", strings.Repeat("x", MaxPlaceRunes+1)} {
		b, _ := json.Marshal(map[string]string{"place": p})
		fails(t, in, schueler("a"), "place", string(b))
	}
	for _, places := range []string{`["U001","u001"]`, `["klassenraum"]`, `[""]`, `["` + strings.Join(strings.Split(strings.Repeat("x", MaxPlaces+1), ""), `1","`) + `"]`} {
		fails(t, in, lehrkraft, "places", `{"ask":true,"places":`+places+`}`)
	}
	for _, action := range []string{"places", "recall", "recallEnd", "present", "deleteAll"} {
		fails(t, in, schueler("a"), action, `{}`)
		fails(t, in, tools.Actor{Role: tools.RoleBoard}, action, `{}`)
	}
	do(t, in, lehrkraft, "places", `{"ask":true,"own":false,"places":["U001"]}`)
	fails(t, in, schueler("a"), "place", `{"place":"Dach"}`)
	do(t, in, schueler("a"), "place", `{"place":"U001"}`)
	// Ausschalten vergisst, wer wo ist, und alles sieht aus wie ohne Orte.
	do(t, in, lehrkraft, "places", `{"ask":false,"own":false,"places":["U001"]}`)
	if got := at(in); got != "map[]" {
		t.Fatalf("nach dem Ausschalten: %s", got)
	}
	fails(t, in, schueler("a"), "place", `{"place":"U001"}`)
	fails(t, in, lehrkraft, "recall", ``)
	if b, _ := json.Marshal(in.View(schueler("a"))); string(b) != `{"status":""}` {
		t.Fatalf("Schüler ohne Orte: %s", b)
	}
}

func TestAllesLoeschenBehaeltEinstellungen(t *testing.T) {
	in := setup(t)
	do(t, in, schueler("a"), "place", `{"place":"U001"}`)
	do(t, in, schueler("a"), "set", `{"status":"fertig"}`)
	do(t, in, lehrkraft, "clearAll", ``)
	if at(in) != "map[a:U001]" {
		t.Fatal("„Alle zurücksetzen“ darf die Orte nicht löschen")
	}
	do(t, in, lehrkraft, "deleteAll", ``)
	v := in.View(lehrkraft).(map[string]any)
	if at(in) != "map[]" || v["ask"] != true || len(v["places"].([]string)) != 2 {
		t.Fatalf("nach „Alles löschen“: %v", v)
	}
}
