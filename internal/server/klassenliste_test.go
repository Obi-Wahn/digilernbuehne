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

// Öffnet eine Lehrkraft die DigiLernbühne aus der Zentrale, kommt die Liste
// vorab: Sitzplan und Gruppen kennen die Klasse, bevor ein Kind da ist.
func TestZentraleListeVorab(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	var info struct{ Anmeldung map[string]any }
	apiCall(t, ts, "", "GET", "/api/info", "", &info)
	if info.Anmeldung["namenslisteVorab"] != true {
		t.Fatalf("/api/info: %v", info.Anmeldung)
	}
	kinder := []any{map[string]any{"id": "c1", "name": "Ben"}, map[string]any{"id": "c2", "name": "Mia"}}
	felder := func(mehr map[string]any) string {
		f := map[string]any{"rolle": "klassenliste", "klassen": klasse5a, "kinder": kinder}
		for k, v := range mehr {
			f[k] = v
		}
		return body(key(f))
	}
	const pfad = "/api/zentrale/klassenliste"
	want(t, "andere Rolle", apiCall(t, ts, "", "POST", pfad, felder(map[string]any{"rolle": "kind"}), nil), 400)
	want(t, "ohne Klasse", apiCall(t, ts, "", "POST", pfad, felder(map[string]any{"klassen": []any{}}), nil), 400)
	want(t, "ohne Schlüssel", apiCall(t, ts, "", "POST", pfad, body("falsch"), nil), 410)
	einmal := felder(nil)
	want(t, "Liste", apiCall(t, ts, "", "POST", pfad, einmal, nil), 200)
	want(t, "noch einmal", apiCall(t, ts, "", "POST", pfad, einmal, nil), 410)

	tok := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-linde", "Frau Linde")
	var raum struct{ Code string }
	apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-5a"}`, &raum)
	lk := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": tok})
	zahl := func(n int) {
		t.Helper()
		lk.until(func(m map[string]any) bool {
			ts, _ := m["tools"].(map[string]any)
			g, _ := ts["gruppen"].(map[string]any)
			p, _ := ts["sitzplan"].(map[string]any)
			ohne, _ := g["without"].([]any)
			leute, _ := p["people"].([]any)
			return len(ohne) == n && len(leute) == n
		})
	}
	zahl(2)
	// Eine neue Liste kommt auch in einer laufenden Tafel an.
	want(t, "neue Liste", apiCall(t, ts, "", "POST", pfad, felder(map[string]any{"kinder": append(kinder, map[string]any{"id": "c3", "name": "Tom"})}), nil), 200)
	zahl(3)
}
