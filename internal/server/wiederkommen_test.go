package server

import (
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func clientIDOf(t *testing.T, w *wsConn) string {
	t.Helper()
	m := w.until(func(m map[string]any) bool { return m["type"] == "welcome" })
	return m["clientId"].(string)
}

// Ein Kind aus der Zentrale ist auf jedem Gerät derselbe Schüler, auch nach
// geschlossenem Tab. Namen sind erfunden.
func TestZentraleKindWirdWiedererkannt(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	tok := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-linde", "Frau Linde")
	var raum, zweite struct{ Code string }
	apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-5a"}`, &raum)
	apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-5a"}`, &zweite)
	id := func(rolle, name, code, tab string) string {
		kind, _ := kindAusZentrale(t, ts, rolle, name)
		return clientIDOf(t, dial(t, ts, map[string]any{"role": tools.RoleStudent, "room": code, "name": name, "kind": kind, "clientId": tab}))
	}

	mia := id("kind", "Mia", raum.Code, "tab-00000001")
	if got := id("kind", "Mia", raum.Code, "tab-00000002"); got != mia {
		t.Errorf("anderes Gerät: %s statt %s", got, mia)
	}
	if got := id("kind", "Ben", raum.Code, "tab-00000001"); got == mia {
		t.Error("ein anderes Kind am selben Gerät bekommt Mias Angaben")
	}
	if got := id("kind", "Mia", zweite.Code, "tab-00000001"); got == mia {
		t.Error("die Kennung ist in jeder Tafel gleich")
	}
	// Ohne Kinderliste gibt es nur den Tab, nie den Namen.
	if got := id("klasse", "Mia", raum.Code, "tab-00000003"); got != "tab-00000003" {
		t.Errorf("Klasse ohne Kinderliste: %s", got)
	}
	// Ein Gast kann sich nicht mit der Kennung eines Kindes anmelden.
	gast := dial(t, ts, map[string]any{"role": tools.RoleStudent, "room": raum.Code, "name": "Mia", "clientId": mia})
	if got := clientIDOf(t, gast); got == mia {
		t.Error("Gast übernimmt die Kennung eines Kindes")
	}
}

// „Verlassen“ vergisst den Schüler, ein Abbruch merkt ihn sich, „Alle
// abmelden“ vergisst auch, wer gerade keine Verbindung hat.
func TestVerlassenAbbruchAbmelden(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	tok := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-linde", "Frau Linde")
	var raum struct{ Code string }
	apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-5a"}`, &raum)
	lk := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": tok})
	warte := func(verbunden, weg int) {
		t.Helper()
		lk.until(func(m map[string]any) bool {
			r, ok := m["room"].(map[string]any)
			if !ok {
				return false
			}
			away, _ := r["away"].([]any)
			return r["studentCount"] == float64(verbunden) && len(away) == weg
		})
	}
	beitreten := func(name string) *wsConn {
		kind, _ := kindAusZentrale(t, ts, "kind", name)
		return dial(t, ts, map[string]any{"role": "schueler", "room": raum.Code, "name": name, "kind": kind})
	}

	mia := beitreten("Mia")
	warte(1, 0)
	mia.c.CloseNow()
	warte(0, 1)
	ben := beitreten("Ben")
	warte(1, 1)
	ben.send(map[string]any{"type": "action", "action": "leave"})
	warte(0, 1)
	ben = beitreten("Ben")
	warte(1, 1)
	want(t, "abmelden", apiCall(t, ts, "", "POST", "/api/zentrale/abmelden", body(key(map[string]any{"rolle": "abmelden", "klassen": klasse5a})), nil), 200)
	ben.until(func(m map[string]any) bool { return m["fatal"] == true })
	ben.c.CloseNow()
	warte(0, 0)
}
