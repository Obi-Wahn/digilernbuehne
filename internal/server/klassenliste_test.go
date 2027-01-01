package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Mit der Klassenliste der Zentrale sieht nur die Lehrkraft, wer noch nicht
// angemeldet ist. Alle Namen sind erfunden.
func TestZentraleKlassenliste(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	tok := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-linde", "Frau Linde")
	liste := func(namen ...string) []any {
		var l []any
		for _, n := range namen {
			l = append(l, map[string]any{"id": "c-" + n, "name": n})
		}
		return l
	}
	anmelden := func(name string, kinder []any) string {
		t.Helper()
		var out struct{ Token string }
		k := key(map[string]any{"rolle": "kind", "id": "c-" + name, "name": name, "klassen": klasse5a, "kinder": kinder})
		want(t, "Kind mit Klassenliste", apiCall(t, ts, "", "POST", "/api/zentrale/schueler", body(k), &out), 200)
		return out.Token
	}
	// Das Kind ist vor der Tafel da.
	mia := anmelden("Mia", liste("Ben", "Lea", "Mia"))
	var raum struct{ Code string }
	apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-5a"}`, &raum)
	lk := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": tok})
	warte := func(fehlen ...string) {
		t.Helper()
		lk.until(func(m map[string]any) bool {
			r, ok := m["room"].(map[string]any)
			if !ok {
				return false
			}
			roster, ok := r["roster"].(map[string]any)
			if !ok {
				return fehlen == nil
			}
			var got []string
			for _, n := range roster["missing"].([]any) {
				got = append(got, n.(string))
			}
			return fehlen != nil && slices.Equal(got, fehlen)
		})
	}
	beitreten := func(name, kind string) *wsConn {
		return dial(t, ts, map[string]any{"role": tools.RoleStudent, "room": raum.Code, "name": name, "kind": kind})
	}
	warte("Ben", "Lea", "Mia")

	// Die Schülergeräte bekommen die Liste nicht.
	k := beitreten("Mia", mia)
	k.until(func(m map[string]any) bool {
		r, ok := m["room"].(map[string]any)
		if ok && r["roster"] != nil {
			t.Error("Schüler bekommt die Klassenliste")
		}
		return ok
	})
	warte("Ben", "Lea")
	// Offline ist nicht dasselbe wie nicht angemeldet.
	k.c.CloseNow()
	lk.until(func(m map[string]any) bool {
		r, ok := m["room"].(map[string]any)
		if !ok {
			return false
		}
		away, _ := r["away"].([]any)
		return len(away) == 1 && away[0].(map[string]any)["listed"] == true
	})
	// Ein Gast gleichen Namens zählt nicht als Kind der Liste, und eine neue
	// Liste ersetzt die alte.
	dial(t, ts, map[string]any{"role": tools.RoleStudent, "room": raum.Code, "name": "Ben"})
	anmelden("Ben", liste("Ben", "Lea", "Mia", "Tom"))
	warte("Ben", "Lea", "Tom")
	// „Alle abmelden“ vergisst die Liste.
	want(t, "abmelden", apiCall(t, ts, "", "POST", "/api/zentrale/abmelden", body(key(map[string]any{"rolle": "abmelden", "klassen": klasse5a})), nil), 200)
	warte()
}

// Die größte Klasse der Zentrale (60 Kinder mit langen Namen) passt hinein.
func TestZentraleKlassenlisteGross(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	var kinder []any
	for i := range 60 {
		kinder = append(kinder, map[string]any{"id": fmt.Sprintf("%08d", i), "name": strings.Repeat("Ä", 30)})
	}
	k := key(map[string]any{"rolle": "kind", "id": "00000001", "name": "Mia", "klassen": klasse5a, "kinder": kinder})
	want(t, "große Liste", apiCall(t, ts, "", "POST", "/api/zentrale/schueler", body(k), nil), 200)
}
