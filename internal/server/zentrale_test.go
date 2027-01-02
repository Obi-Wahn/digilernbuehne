package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/gruppen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/sitzplan"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
	"github.com/obi-wahn/digilernbuehne/web"
)

// Anmeldung über die Schulapp-Zentrale:
// Lehrkräfte und Kinder kommen mit ihren Konten aus der Zentrale an. Ohne
// Zentrale bleibt alles wie bisher. Alle Namen sind erfunden.

const testGeheimnis = "z-geheimnis-fuer-tests-0123456789abcdef"

var schluesselNr int

// zSchluessel baut einen Einmal-Schlüssel wie die Zentrale (zentrale/einmalschluessel.py).
func zSchluessel(geheim string, inhalt map[string]any) string {
	schluesselNr++
	k := map[string]any{"v": 1, "app": "digilernbuehne", "klassen": []any{},
		"exp": time.Now().Unix() + 60, "n": fmt.Sprintf("n-%d-%d", schluesselNr, time.Now().UnixNano())}
	for a, b := range inhalt {
		k[a] = b
	}
	roh, _ := json.Marshal(k)
	teil := base64.RawURLEncoding.EncodeToString(roh)
	mac := hmac.New(sha256.New, []byte(geheim))
	mac.Write([]byte(teil))
	return teil + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func key(inhalt map[string]any) string { return zSchluessel(testGeheimnis, inhalt) }

func body(k string) string { return fmt.Sprintf(`{"key":%q}`, k) }

func newZentraleServer(t *testing.T, geheim string) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	auth := NewAuth(st)
	if err := auth.SetPIN("1234"); err != nil {
		t.Fatal(err)
	}
	hub := room.NewHub(tools.NewRegistry(timer.Tool{}, gruppen.Tool{}, sitzplan.Tool{}))
	ts := httptest.NewServer(New(Config{ZentraleSchluessel: geheim}, hub, auth, web.Static()))
	t.Cleanup(ts.Close)
	return ts
}

var klasse5a = []any{map[string]any{"id": "kl-5a", "name": "5a"}}

func lehrkraftAusZentrale(t *testing.T, ts *httptest.Server, rolle, id, name string) string {
	t.Helper()
	var out struct{ Token string }
	k := key(map[string]any{"rolle": rolle, "id": id, "name": name, "klassen": klasse5a})
	want(t, "Anmeldung über die Zentrale", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(k), &out), 200)
	if out.Token == "" {
		t.Fatal("kein Token")
	}
	return out.Token
}

func TestZentraleOhneGeheimnis(t *testing.T) {
	ts := newTestServer(t)
	var info map[string]any
	want(t, "info", apiCall(t, ts, "", "GET", "/api/info", "", &info), 200)
	if info["zentraleAktiv"] != false || info["zentrale"] != float64(1) {
		t.Errorf("info: %v", info)
	}
	a, _ := info["anmeldung"].(map[string]any)
	if info["app"] != "digilernbuehne" || a["lehrkraft"] != "/lehrkraft" || a["schueler"] != "/schueler" || a["namensliste"] != true {
		t.Errorf("Anmeldung: %v", info)
	}
	k := key(map[string]any{"rolle": "lehrkraft", "id": "k-mueller", "name": "Frau Müller"})
	want(t, "Schlüssel ohne Zentrale", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(k), nil), 410)
	want(t, "Kind ohne Zentrale", apiCall(t, ts, "", "POST", "/api/zentrale/schueler", body(k), nil), 410)
	_, st := login(t, ts, "1234")
	want(t, "PIN wie immer", st, 200)
}

func TestZentraleGeheimnis(t *testing.T) {
	for _, f := range []struct{ neu, frueher, will string }{
		{"n", "f", "n"}, {"", "f", "f"}, {" ", "f", "f"}, {"n", "", "n"}, {"", "", ""},
	} {
		t.Setenv("ZENTRALE_SCHLUESSEL", f.neu)
		t.Setenv("DIGILERNBUEHNE_ZENTRALE_SCHLUESSEL", f.frueher)
		if g := ZentraleGeheimnis(); g != f.will {
			t.Errorf("%+v: %q", f, g)
		}
	}
}

func TestZentraleSchluesselPruefen(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	lk := map[string]any{"rolle": "lehrkraft", "id": "k-mueller", "name": "Frau Müller"}
	falsch := zSchluessel("ein-ganz-anderes-geheimnis-0123456789", lk)
	want(t, "falsche Unterschrift", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(falsch), nil), 410)
	alt := key(map[string]any{"rolle": "lehrkraft", "id": "k-mueller", "exp": time.Now().Unix() - 1})
	want(t, "abgelaufen", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(alt), nil), 410)
	fremd := key(map[string]any{"rolle": "lehrkraft", "id": "k-mueller", "app": "netzwerkstatt"})
	want(t, "andere App", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(fremd), nil), 410)
	k := key(lk)
	want(t, "gilt", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(k), nil), 200)
	want(t, "nur einmal", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(k), nil), 410)
	kind := key(map[string]any{"rolle": "kind", "id": "c1", "name": "Mia", "klassen": klasse5a})
	want(t, "Kind als Lehrkraft", apiCall(t, ts, "", "POST", "/api/zentrale/anmelden", body(kind), nil), 400)
}

func TestZentraleLehrkraft(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	tok := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-mueller", "Frau Müller")
	var ich struct {
		Konto    accountView
		Zentrale bool
		Klassen  []Klasse
	}
	want(t, "konto", apiCall(t, ts, tok, "GET", "/api/konto", "", &ich), 200)
	if ich.Konto.Name != "Frau Müller" || !ich.Konto.Zentrale || !ich.Zentrale || len(ich.Klassen) != 1 || ich.Klassen[0].Name != "5a" {
		t.Errorf("konto: %+v", ich)
	}
	// Die gemeinsame PIN gilt weiter, Lehrer-Konten sind nicht eingerichtet.
	pinTok, st := login(t, ts, "1234")
	want(t, "gemeinsame PIN bleibt", st, 200)
	var anmeldung map[string]bool
	apiCall(t, ts, "", "GET", "/api/anmeldung", "", &anmeldung)
	if anmeldung["konten"] {
		t.Error("Konten aus der Zentrale zählen als Lehrer-Konten")
	}
	want(t, "keine eigene PIN", apiCall(t, ts, tok, "POST", "/api/konto/pin", `{"neu":"mueller-123"}`, nil), 404)
	want(t, "kein Einrichten", apiCall(t, ts, tok, "POST", "/api/konten/einrichten", `{"name":"X","pin":"x-123456"}`, nil), 409)

	// Tafeln: jede sieht nur ihre eigenen.
	var raum struct{ Code string }
	want(t, "Tafel", apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-5a"}`, &raum), 201)
	var rooms struct{ Rooms []room.Summary }
	apiCall(t, ts, tok, "GET", "/api/rooms", "", &rooms)
	if len(rooms.Rooms) != 1 || rooms.Rooms[0].Klasse != "5a" {
		t.Errorf("eigene Tafeln: %+v", rooms.Rooms)
	}
	apiCall(t, ts, pinTok, "GET", "/api/rooms", "", &rooms)
	if len(rooms.Rooms) != 0 {
		t.Errorf("PIN sieht Tafel aus der Zentrale: %+v", rooms.Rooms)
	}
	// Eine fremde Klasse lässt sich nicht wählen.
	want(t, "fremde Klasse", apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-9z"}`, &raum), 201)
	apiCall(t, ts, tok, "GET", "/api/rooms", "", &rooms)
	for _, r := range rooms.Rooms {
		if r.Code == raum.Code && r.Klasse != "" {
			t.Errorf("fremde Klasse übernommen: %+v", r)
		}
	}

	// Beim zweiten Mal dasselbe Konto, mit neuem Namen aus der Zentrale.
	tok2 := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-mueller", "Frau Müller-Lang")
	var ich2 struct{ Konto accountView }
	apiCall(t, ts, tok2, "GET", "/api/konto", "", &ich2)
	if ich2.Konto.ID != ich.Konto.ID || ich2.Konto.Name != "Frau Müller-Lang" {
		t.Errorf("zweites Mal: %+v, vorher %+v", ich2.Konto, ich.Konto)
	}
}

func TestZentraleAdminUebernimmtVerwaltung(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	pinTok, _ := login(t, ts, "1234")
	want(t, "einrichten", apiCall(t, ts, pinTok, "POST", "/api/konten/einrichten", `{"name":"Wagner","pin":"wagner-123"}`, nil), 201)
	var raum struct{ Code string }
	apiCall(t, ts, pinTok, "POST", "/api/rooms", `{}`, &raum)
	want(t, "Vorlage", apiCall(t, ts, pinTok, "POST", "/api/vorlagen", `{"room":"`+raum.Code+`","name":"Meine Stunde"}`, nil), 200)

	tok := lehrkraftAusZentrale(t, ts, "admin", "k-wagner", "Herr Wagner")
	var ich struct{ Konto accountView }
	apiCall(t, ts, tok, "GET", "/api/konto", "", &ich)
	if !ich.Konto.Admin || ich.Konto.Zentrale || ich.Konto.Name != "Wagner" {
		t.Errorf("Admin nicht mit der Verwaltung verbunden: %+v", ich.Konto)
	}
	var liste struct{ Vorlagen []map[string]any }
	apiCall(t, ts, tok, "GET", "/api/vorlagen", "", &liste)
	if n := eigene(liste.Vorlagen); n != 1 {
		t.Errorf("Vorlagen der Verwaltung: %d", n)
	}
	// Die PIN der Verwaltung gilt weiter als Notzugang.
	_, st := loginAs(t, ts, "Wagner", "wagner-123")
	want(t, "PIN der Verwaltung", st, 200)
}

func kindAusZentrale(t *testing.T, ts *httptest.Server, rolle, name string) (string, []map[string]any) {
	t.Helper()
	var out struct {
		Token  string
		Name   string
		Tafeln []map[string]any
	}
	k := key(map[string]any{"rolle": rolle, "id": "c-" + name, "name": name, "klassen": klasse5a})
	want(t, "Kind über die Zentrale", apiCall(t, ts, "", "POST", "/api/zentrale/schueler", body(k), &out), 200)
	return out.Token, out.Tafeln
}

func TestZentraleKind(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	tok := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-mueller", "Frau Müller")

	// Noch keine Tafel: das Kind wartet.
	kind, tafeln := kindAusZentrale(t, ts, "kind", "Mia")
	if len(tafeln) != 0 {
		t.Errorf("Tafeln vor dem Start: %v", tafeln)
	}
	var raum, ohne struct{ Code string }
	apiCall(t, ts, tok, "POST", "/api/rooms", `{"klasse":"kl-5a"}`, &raum)
	apiCall(t, ts, tok, "POST", "/api/rooms", `{}`, &ohne)
	var warte struct{ Tafeln []map[string]any }
	want(t, "Tafeln der Klasse", apiCall(t, ts, kind, "GET", "/api/zentrale/tafeln", "", &warte), 200)
	if len(warte.Tafeln) != 1 || warte.Tafeln[0]["code"] != raum.Code || warte.Tafeln[0]["lehrkraft"] != "Frau Müller" {
		t.Fatalf("Tafeln der Klasse: %v", warte.Tafeln)
	}
	want(t, "ohne Anmeldung", apiCall(t, ts, "falsch", "GET", "/api/zentrale/tafeln", "", nil), 401)

	// In der Tafel der Klasse zählt der Name aus der Zentrale.
	mia := dial(t, ts, map[string]any{"role": "schueler", "room": raum.Code, "name": "Prinzessin", "kind": kind})
	st := mia.until(func(m map[string]any) bool { return m["type"] == "state" })
	if you := st["room"].(map[string]any)["you"].(map[string]any); you["name"] != "Mia" {
		t.Errorf("Name in der Tafel der Klasse: %v", you)
	}
	// In einer anderen Tafel (per Raumcode) ist das Kind ein Gast mit eigenem Namen.
	gast := dial(t, ts, map[string]any{"role": "schueler", "room": ohne.Code, "name": "Mia G.", "kind": kind})
	st = gast.until(func(m map[string]any) bool { return m["type"] == "state" })
	if you := st["room"].(map[string]any)["you"].(map[string]any); you["name"] != "Mia G." {
		t.Errorf("Name als Gast: %v", you)
	}

	// Klasse ohne Kinderliste: Das Kind tippt seinen Namen.
	klasse, _ := kindAusZentrale(t, ts, "klasse", "")
	ben := dial(t, ts, map[string]any{"role": "schueler", "room": raum.Code, "name": "Ben", "kind": klasse})
	st = ben.until(func(m map[string]any) bool { return m["type"] == "state" })
	if you := st["room"].(map[string]any)["you"].(map[string]any); you["name"] != "Ben" {
		t.Errorf("Name ohne Kinderliste: %v", you)
	}

	// „Alle abmelden“ trennt die Kinder der Klasse.
	k := key(map[string]any{"rolle": "abmelden", "klassen": klasse5a})
	want(t, "abmelden", apiCall(t, ts, "", "POST", "/api/zentrale/abmelden", body(k), nil), 200)
	m := mia.until(func(m map[string]any) bool { return m["type"] == "error" })
	if m["fatal"] != true {
		t.Errorf("abgemeldet: %v", m)
	}
	want(t, "danach", apiCall(t, ts, kind, "GET", "/api/zentrale/tafeln", "", nil), 401)
}

func TestZentraleKontoUebergeben(t *testing.T) {
	ts := newZentraleServer(t, testGeheimnis)
	mueller := lehrkraftAusZentrale(t, ts, "lehrkraft", "k-mueller", "Frau Müller")
	var raum struct{ Code string }
	apiCall(t, ts, mueller, "POST", "/api/rooms", `{}`, &raum)
	want(t, "private Vorlage", apiCall(t, ts, mueller, "POST", "/api/vorlagen", `{"room":"`+raum.Code+`","name":"Einstieg"}`, nil), 200)
	wagner := lehrkraftAusZentrale(t, ts, "admin", "k-wagner", "Herr Wagner")
	apiCall(t, ts, wagner, "POST", "/api/rooms", `{}`, &raum)
	want(t, "gleicher Name", apiCall(t, ts, wagner, "POST", "/api/vorlagen", `{"room":"`+raum.Code+`","name":"Einstieg"}`, nil), 200)

	uebergeben := func(alt, an, rolle string) (int, map[string]any) {
		var out map[string]any
		k := key(map[string]any{"rolle": rolle, "id": alt, "an": an})
		return apiCall(t, ts, "", "POST", "/api/zentrale/konto", body(k), &out), out
	}
	st, _ := uebergeben("k-mueller", "k-mueller", "konto-uebergeben")
	want(t, "an sich selbst", st, 400)
	st, _ = uebergeben("k-mueller", "k-wagner", "lehrkraft")
	want(t, "falsche Rolle", st, 400)
	st, out := uebergeben("k-mueller", "k-wagner", "konto-uebergeben")
	want(t, "übergeben", st, 200)
	if out["vorlagen"] != float64(1) {
		t.Errorf("Antwort: %v", out)
	}
	var liste struct{ Vorlagen []map[string]any }
	apiCall(t, ts, wagner, "GET", "/api/vorlagen", "", &liste)
	if n := eigene(liste.Vorlagen); n != 2 {
		t.Errorf("Vorlagen des Admins: %d", n)
	}
	want(t, "alte Anmeldung", apiCall(t, ts, mueller, "GET", "/api/rooms", "", nil), 401)
	// Schon gelöscht (z. B. nachgeholt nach einem Neustart): kein Fehler.
	st, out = uebergeben("k-mueller", "k-wagner", "konto-uebergeben")
	want(t, "noch einmal", st, 200)
	if out["vorlagen"] != float64(0) {
		t.Errorf("noch einmal: %v", out)
	}
}

// eigene zählt die Vorlagen ohne die mitgelieferten.
func eigene(liste []map[string]any) int {
	n := 0
	for _, v := range liste {
		if v["mitgeliefert"] != true {
			n++
		}
	}
	return n
}
