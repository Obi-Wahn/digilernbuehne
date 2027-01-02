package room

import (
	"fmt"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/gruppen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/sitzplan"
)

// Klassenliste in Gruppen und Sitzplan. „Fehlt heute“ gilt für beide.
func TestRosterAndAbsences(t *testing.T) {
	r := NewHub(tools.NewRegistry(meldungen.Tool{}, gruppen.Tool{}, sitzplan.Tool{})).Create()
	f := &awayRoom{t: t, r: r, teacher: &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "t"}}}
	r.Join(f.teacher)
	liste := []tools.Student{{ClientID: "b", Name: "Biber"}, {ClientID: "d", Name: "Dachs"}, {ClientID: "e", Name: "Eule"}}
	r.SetRoster(liste)
	for _, id := range []string{"gruppen", "sitzplan"} {
		f.do("", "show", fmt.Sprintf(`{"tool":%q}`, id))
	}
	// abwesend liefert je Werkzeug, wer fehlt.
	abwesend := func() string {
		t.Helper()
		ts := f.view(f.teacher.actor)["tools"].(map[string]any)
		out := ""
		for _, k := range ts["gruppen"].(map[string]any)["absent"].([]any) {
			out += k.(map[string]any)["name"].(string) + " "
		}
		out += "|"
		for _, p := range ts["sitzplan"].(map[string]any)["people"].([]any) {
			if p := p.(map[string]any); p["absent"] == true {
				out += " " + p["name"].(string)
			}
		}
		return out
	}
	f.do("gruppen", "make", `{"by":"anzahl","n":1}`)
	f.do("gruppen", "absent", `{"clientId":"d","on":true}`)
	if got := abwesend(); got != "Dachs | Dachs" {
		t.Fatalf("fehlt: %q", got)
	}
	// Im Sitzplan zurückgenommen, gilt es auch für die Gruppen wieder.
	ohneDachs := f.view(f.teacher.actor)["tools"].(map[string]any)["sitzplan"].(map[string]any)["people"].([]any)
	id := ""
	for _, p := range ohneDachs {
		if p := p.(map[string]any); p["name"] == "Dachs" {
			id = fmt.Sprint(p["id"])
		}
	}
	f.do("sitzplan", "absent", `{"person":`+id+`,"on":false}`)
	if got := abwesend(); got != "|" {
		t.Fatalf("wieder da: %q", got)
	}
	f.do("sitzplan", "absent", `{"person":`+id+`,"on":true}`)
	if got := abwesend(); got != "Dachs | Dachs" {
		t.Fatalf("im Sitzplan: %q", got)
	}
	// Meldet sich das Kind an, endet „fehlt“, und es ist noch ohne Gruppe.
	dachs := kid("d", "Dachs")
	r.Join(dachs)
	if got := abwesend(); got != "|" {
		t.Fatalf("nach dem Anmelden: %q", got)
	}
	g := f.view(f.teacher.actor)["tools"].(map[string]any)["gruppen"].(map[string]any)
	if w := g["without"].([]any); len(w) != 1 || w[0].(map[string]any)["id"] != "d" {
		t.Fatalf("ohne Gruppe: %v", w)
	}
	// Ein Gast steht nicht auf der Liste.
	r.Join(kid("g", "Gans"))
	for _, s := range f.view(f.teacher.actor)["room"].(map[string]any)["students"].([]any) {
		if s := s.(map[string]any); (s["guest"] == true) != (s["clientId"] == "g") {
			t.Fatalf("Hinweis falsch: %v", s)
		}
	}
	// „Alle abmelden“ vergisst, wer nicht in der Tafel ist.
	r.SetRoster(nil)
	g = f.view(f.teacher.actor)["tools"].(map[string]any)["gruppen"].(map[string]any)
	if m := g["groups"].([]any)[0].(map[string]any)["members"].([]any); len(m) != 0 {
		t.Fatalf("nach dem Abmelden: %v", m)
	}
}
