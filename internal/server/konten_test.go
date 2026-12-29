package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func loginAs(t *testing.T, ts *httptest.Server, name, pin string) (string, int) {
	t.Helper()
	var out struct{ Token string }
	st := apiCall(t, ts, "", "POST", "/api/login", fmt.Sprintf(`{"name":%q,"pin":%q}`, name, pin), &out)
	return out.Token, st
}

func want(t *testing.T, what string, got, status int) {
	t.Helper()
	if got != status {
		t.Errorf("%s: Status %d, erwartet %d", what, got, status)
	}
}

type kontoAntwort struct {
	Konto accountView `json:"konto"`
	PIN   string      `json:"pin"`
}

func TestAccounts(t *testing.T) {
	ts := newTestServer(t)
	alt, _ := login(t, ts, "1234")
	andere, _ := login(t, ts, "1234")
	var raum struct{ Code string }
	apiCall(t, ts, alt, "POST", "/api/rooms", `{}`, &raum)

	// Ohne Konten: Verwaltung und Freigabe gibt es noch nicht.
	want(t, "Liste ohne Konten", apiCall(t, ts, alt, "GET", "/api/konten", "", nil), 403)
	want(t, "bisherige PIN", apiCall(t, ts, alt, "POST", "/api/konten/einrichten", `{"name":"Eule","pin":"1234"}`, nil), 400)
	want(t, "ohne Anmeldung", apiCall(t, ts, "", "POST", "/api/konten/einrichten", `{"name":"Eule","pin":"eule-123"}`, nil), 401)
	want(t, "einrichten", apiCall(t, ts, alt, "POST", "/api/konten/einrichten", `{"name":"Eule","pin":"eule-123"}`, nil), 201)

	// Wer einrichtet, bleibt angemeldet und behält die Tafel, andere nicht.
	var rooms struct{ Rooms []map[string]any }
	want(t, "Verwaltung bleibt", apiCall(t, ts, alt, "GET", "/api/rooms", "", &rooms), 200)
	if len(rooms.Rooms) != 1 {
		t.Errorf("Tafeln der Verwaltung: %v", rooms.Rooms)
	}
	want(t, "andere Anmeldung", apiCall(t, ts, andere, "GET", "/api/rooms", "", nil), 401)
	_, st := login(t, ts, "1234")
	want(t, "gemeinsame PIN", st, 401)
	_, st = login(t, ts, "eule-123")
	want(t, "PIN ohne Namen", st, 401)

	var fuchs kontoAntwort
	want(t, "anlegen", apiCall(t, ts, alt, "POST", "/api/konten", `{"name":"Fuchs"}`, &fuchs), 201)
	want(t, "doppelt anlegen", apiCall(t, ts, alt, "POST", "/api/konten", `{"name":"fuchs"}`, nil), 409)

	// Mit der Start-PIN geht nur das Festlegen der eigenen PIN.
	tok, st := loginAs(t, ts, "FUCHS", fuchs.PIN)
	want(t, "Start-PIN", st, 200)
	want(t, "Tafel mit Start-PIN", apiCall(t, ts, tok, "POST", "/api/rooms", `{}`, nil), 403)
	want(t, "Start-PIN behalten", apiCall(t, ts, tok, "POST", "/api/konto/pin", fmt.Sprintf(`{"neu":%q}`, fuchs.PIN), nil), 400)
	want(t, "zu kurz", apiCall(t, ts, tok, "POST", "/api/konto/pin", `{"neu":"12345"}`, nil), 400)
	want(t, "eigene PIN", apiCall(t, ts, tok, "POST", "/api/konto/pin", `{"neu":"fuchs-123"}`, nil), 204)
	want(t, "danach", apiCall(t, ts, tok, "GET", "/api/rooms", "", &rooms), 200)
	if len(rooms.Rooms) != 0 {
		t.Errorf("fremde Tafeln in der Liste: %v", rooms.Rooms)
	}
	want(t, "ohne bisherige PIN", apiCall(t, ts, tok, "POST", "/api/konto/pin", `{"alt":"falsch","neu":"fuchs-456"}`, nil), 400)

	// Fremde Tafel: nirgends erreichbar, wie eine unbekannte.
	c := "/api/rooms/" + raum.Code
	want(t, "beenden", apiCall(t, ts, tok, "DELETE", c, "", nil), 404)
	want(t, "Hintergrund", apiCall(t, ts, tok, "POST", c+"/hintergrund", "x", nil), 404)
	want(t, "Datei", apiCall(t, ts, tok, "POST", c+"/werkzeuge/bild", "x", nil), 404)
	want(t, "Phase", apiCall(t, ts, tok, "GET", c+"/phasen/1", "", nil), 404)
	want(t, "Anzeige", apiCall(t, ts, tok, "POST", "/api/displays/ABC", `{"room":"`+raum.Code+`"}`, nil), 404)
	want(t, "als Vorlage", apiCall(t, ts, tok, "POST", "/api/vorlagen", `{"room":"`+raum.Code+`","name":"X"}`, nil), 404)
	want(t, "hineinladen", apiCall(t, ts, tok, "POST", "/api/vorlagen/-1/laden", `{"room":"`+raum.Code+`"}`, nil), 404)
	ws := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": tok})
	if m := ws.read(); m["type"] != "error" || m["fatal"] != true {
		t.Errorf("fremde Tafel geöffnet: %v", m)
	}
	for _, x := range [][2]string{{"GET", "/api/konten"}, {"POST", "/api/konten"}, {"POST", "/api/konten/1/pin"}, {"DELETE", "/api/konten/1"}, {"PUT", "/api/konten/1/name"}} {
		want(t, "Verwaltung als Lehrkraft "+x[1], apiCall(t, ts, tok, x[0], x[1], `{"name":"X"}`, nil), 403)
	}
	want(t, "Verwaltung zurücksetzen", apiCall(t, ts, alt, "POST", "/api/konten/1/pin", "", nil), 409)
	want(t, "Verwaltung löschen", apiCall(t, ts, alt, "DELETE", "/api/konten/1", "", nil), 409)
}

func TestAccountRevoked(t *testing.T) {
	ts := newTestServer(t)
	adm, _ := login(t, ts, "1234")
	apiCall(t, ts, adm, "POST", "/api/konten/einrichten", `{"name":"Eule","pin":"eule-123"}`, nil)
	var k kontoAntwort
	apiCall(t, ts, adm, "POST", "/api/konten", `{"name":"Fuchs"}`, &k)
	tok, _ := loginAs(t, ts, "Fuchs", k.PIN)
	apiCall(t, ts, tok, "POST", "/api/konto/pin", `{"neu":"fuchs-123"}`, nil)

	var raum struct{ Code string }
	apiCall(t, ts, tok, "POST", "/api/rooms", `{}`, &raum)
	fatal := func(m map[string]any) bool { return m["type"] == "error" && m["fatal"] == true }
	pfad := fmt.Sprintf("/api/konten/%d", k.Konto.ID)

	// Zurückgesetzte PIN: offene Ansicht getrennt, Tafel läuft weiter.
	ws := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": tok})
	ws.until(func(m map[string]any) bool { return m["type"] == "state" })
	want(t, "zurücksetzen", apiCall(t, ts, adm, "POST", pfad+"/pin", "", &k), 200)
	ws.until(fatal)
	want(t, "altes Token", apiCall(t, ts, tok, "GET", "/api/rooms", "", nil), 401)
	_, st := loginAs(t, ts, "Fuchs", "fuchs-123")
	want(t, "alte PIN", st, 401)
	tok, _ = loginAs(t, ts, "Fuchs", k.PIN)
	apiCall(t, ts, tok, "POST", "/api/konto/pin", `{"neu":"fuchs-456"}`, nil)
	var rooms struct{ Rooms []map[string]any }
	apiCall(t, ts, tok, "GET", "/api/rooms", "", &rooms)
	if len(rooms.Rooms) != 1 {
		t.Errorf("Tafel nach neuer PIN: %v", rooms.Rooms)
	}

	// Gelöschtes Konto: Tafel beendet, Anmeldung weg.
	board := dial(t, ts, map[string]any{"role": "tafel", "room": raum.Code})
	board.until(func(m map[string]any) bool { return m["type"] == "state" })
	want(t, "löschen", apiCall(t, ts, adm, "DELETE", pfad, "", nil), 204)
	want(t, "gelöschtes Konto", apiCall(t, ts, tok, "GET", "/api/rooms", "", nil), 401)
	res, err := http.Get(ts.URL + "/qr.png?raum=" + raum.Code)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	want(t, "Tafel beendet", res.StatusCode, 404)
}

// Fehlversuche sperren nur den Namen, und die Sperre verrät nicht, ob es das
// Konto gibt.
func TestAccountLockout(t *testing.T) {
	ts := newTestServer(t)
	adm, _ := login(t, ts, "1234")
	apiCall(t, ts, adm, "POST", "/api/konten/einrichten", `{"name":"Eule","pin":"eule-123"}`, nil)
	var k kontoAntwort
	apiCall(t, ts, adm, "POST", "/api/konten", `{"name":"Fuchs"}`, &k)
	for _, name := range []string{"Fuchs", "Unbekannt"} {
		for i := range maxFails {
			_, st := loginAs(t, ts, name, "falsch")
			want(t, fmt.Sprintf("%s, Versuch %d", name, i+1), st, 401)
		}
		_, st := loginAs(t, ts, name, k.PIN)
		want(t, name+" gesperrt", st, 429)
	}
	_, st := loginAs(t, ts, "Eule", "eule-123")
	want(t, "anderes Konto", st, 200)
}
