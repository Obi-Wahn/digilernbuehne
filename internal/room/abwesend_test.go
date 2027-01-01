package room

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/gruppen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/nachricht"
	"github.com/obi-wahn/digilernbuehne/internal/tools/wortwolke"
)

type awayRoom struct {
	t       *testing.T
	r       *Room
	teacher *fakeClient
	kids    map[string]*fakeClient
}

func kid(id, name string) *fakeClient {
	return &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: id, Name: name}}
}

// newAwayRoom: Fuchs und Eule in einer Gruppe, Meldungen mit Ort für Schüler sichtbar.
func newAwayRoom(t *testing.T) *awayRoom {
	t.Helper()
	r := NewHub(tools.NewRegistry(meldungen.Tool{}, gruppen.Tool{}, nachricht.Tool{}, wortwolke.Tool{})).Create()
	f := &awayRoom{t: t, r: r, teacher: &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "t"}}, kids: map[string]*fakeClient{}}
	r.Join(f.teacher)
	for id, name := range map[string]string{"f": "Fuchs", "e": "Eule"} {
		f.kids[id] = kid(id, name)
		r.Join(f.kids[id])
	}
	for _, id := range []string{"meldungen", "gruppen", "nachricht"} {
		f.do("", "students", fmt.Sprintf(`{"tool":%q,"on":true}`, id))
	}
	f.do("gruppen", "make", `{"by":"anzahl","n":1}`)
	f.do("meldungen", "places", `{"ask":true,"own":true,"places":["Pausenhalle","U001"]}`)
	f.do("nachricht", "send", `{"text":"Nur für dich","to":"f"}`)
	r.Handle(f.kids["f"], act("meldungen", "place", `{"place":"U001"}`))
	r.Handle(f.kids["f"], act("meldungen", "set", `{"status":"hilfe"}`))
	return f
}

func (f *awayRoom) do(tool, action, data string) {
	f.t.Helper()
	f.r.Handle(f.teacher, act(tool, action, data))
	if m := f.teacher.last(f.t); m["type"] == "error" {
		f.t.Fatalf("%s/%s: %v", tool, action, m["message"])
	}
}

// view liefert die Ansicht, die actor gerade bekäme.
func (f *awayRoom) view(a tools.Actor) map[string]any {
	f.t.Helper()
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	var out map[string]any
	if err := json.Unmarshal(mustJSON(f.r.stateLocked(a)), &out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *awayRoom) away() []any {
	l, _ := f.view(f.teacher.actor)["room"].(map[string]any)["away"].([]any)
	return l
}

func (f *awayRoom) kidState(id string) string {
	tl := f.view(f.kids[id].actor)["tools"].(map[string]any)
	m := tl["meldungen"].(map[string]any)
	return fmt.Sprint(m["place"], " ", m["status"], " ", tl["gruppen"].(map[string]any)["nr"], " ", len(tl["nachricht"].(map[string]any)["messages"].([]any)))
}

// Reißt nur die Verbindung ab, bleibt alles und ist beim Wiederkommen da.
func TestAwayKeepsStudentData(t *testing.T) {
	f := newAwayRoom(t)
	const full = "U001 hilfe 1 1"
	if got := f.kidState("f"); got != full {
		t.Fatalf("vorher: %s", got)
	}
	f.r.Leave(f.kids["f"])
	if a := f.away(); len(a) != 1 || a[0].(map[string]any)["name"] != "Fuchs" {
		t.Fatalf("abwesend: %v", a)
	}
	if n := f.view(f.teacher.actor)["room"].(map[string]any)["studentCount"]; n != float64(1) {
		t.Fatalf("verbunden: %v", n)
	}
	// Nur die Lehrkraft erfährt, wer weg ist.
	for _, a := range []tools.Actor{{Role: tools.RoleBoard}, f.kids["e"].actor} {
		if f.view(a)["room"].(map[string]any)["away"] != nil {
			t.Fatalf("%s sieht Abwesende", a.Role)
		}
	}
	f.r.Join(f.kids["f"])
	if got := f.kidState("f"); got != full || len(f.away()) != 0 {
		t.Fatalf("nach dem Wiederkommen: %s, abwesend %v", got, f.away())
	}
}

// Das alte Gerät trennt sich erst, wenn das neue schon da ist.
func TestAwayLateDisconnect(t *testing.T) {
	f := newAwayRoom(t)
	f.r.Join(kid("f", "Fuchs"))
	f.r.Leave(f.kids["f"])
	if len(f.away()) != 0 || f.kidState("f") != "U001 hilfe 1 1" {
		t.Fatalf("abwesend %v, Stand %s", f.away(), f.kidState("f"))
	}
}

func TestDismissAndForgetDeleteEverything(t *testing.T) {
	const empty = " " + " 0 0"
	f := newAwayRoom(t)
	f.r.Dismiss(f.kids["f"])
	if got := f.kidState("f"); got != empty || len(f.away()) != 0 {
		t.Fatalf("nach Verlassen: %q, abwesend %v", got, f.away())
	}

	f = newAwayRoom(t)
	f.r.Handle(f.teacher, act("", "forget", `{"clientId":"f"}`))
	if f.teacher.last(t)["type"] != "error" {
		t.Fatal("verbundene Schüler dürfen nicht entfernt werden")
	}
	f.r.Leave(f.kids["f"])
	f.r.Handle(f.kids["e"], act("", "forget", `{"clientId":"f"}`))
	if f.kids["e"].last(t)["type"] != "error" || len(f.away()) != 1 {
		t.Fatal("Schüler dürfen niemanden entfernen")
	}
	f.do("", "forget", `{"clientId":"f"}`)
	if got := f.kidState("f"); got != empty || len(f.away()) != 0 {
		t.Fatalf("nach dem Entfernen: %q, abwesend %v", got, f.away())
	}
}

// Werkzeuge ohne tools.Keeper (hier die anonyme Wortwolke) vergessen die
// Zuordnung zum Gerät weiter sofort.
func TestAwayOtherToolsStillForget(t *testing.T) {
	f := newAwayRoom(t)
	f.do("", "students", `{"tool":"wortwolke","on":true}`)
	f.r.Handle(f.kids["f"], act("wortwolke", "submit", `{"text":"Meer"}`))
	mine := func() int {
		return len(f.view(f.kids["f"].actor)["tools"].(map[string]any)["wortwolke"].(map[string]any)["mine"].([]any))
	}
	before := mine()
	f.r.Leave(f.kids["f"])
	if before != 1 || mine() != 0 {
		t.Fatalf("Wörter des Geräts: %d, nach dem Abbruch %d", before, mine())
	}
}

func TestAwayLimit(t *testing.T) {
	r := NewHub(tools.NewRegistry(meldungen.Tool{})).Create()
	for i := range maxAway + 1 {
		c := kid(fmt.Sprintf("k%d", i), "Kind")
		r.Join(c)
		r.Leave(c)
		r.mu.Lock()
		s := r.away[c.actor.ClientID]
		s.since = time.Unix(int64(i), 0)
		r.away[c.actor.ClientID] = s
		r.mu.Unlock()
	}
	if _, first := r.away["k0"]; len(r.away) != maxAway || first {
		t.Fatalf("%d Abwesende, ältester noch da: %v", len(r.away), first)
	}
}
