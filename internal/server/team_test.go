package server

import (
	"fmt"
	"net/http/httptest"
	"testing"
)

// kollege legt ein Konto mit eigener PIN an und meldet es an.
func kollege(t *testing.T, ts *httptest.Server, adm, name string) (tok string, id int64) {
	t.Helper()
	var k kontoAntwort
	want(t, "anlegen", apiCall(t, ts, adm, "POST", "/api/konten", fmt.Sprintf(`{"name":%q}`, name), &k), 201)
	tok, _ = loginAs(t, ts, name, k.PIN)
	want(t, "eigene PIN", apiCall(t, ts, tok, "POST", "/api/konto/pin", `{"neu":"geheim-123"}`, nil), 204)
	return tok, k.Konto.ID
}

func isState(m map[string]any) bool { return m["type"] == "state" }
func isFatal(m map[string]any) bool { return m["type"] == "error" && m["fatal"] == true }

func teamOf(m map[string]any) map[string]any {
	if !isState(m) {
		return nil
	}
	team, _ := m["room"].(map[string]any)["team"].(map[string]any)
	return team
}

func TestTeamTeaching(t *testing.T) {
	ts := newTestServer(t)
	eule, _ := login(t, ts, "1234")
	var raum struct{ Code string }
	apiCall(t, ts, eule, "POST", "/api/rooms", `{}`, &raum)
	c := "/api/rooms/" + raum.Code
	want(t, "ohne Konten", apiCall(t, ts, eule, "POST", c+"/lehrkraefte", `{"name":"Fuchs"}`, nil), 409)

	// Beim Einrichten der Konten verbindet sich die offene Ansicht neu.
	alt := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": eule})
	alt.until(isState)
	apiCall(t, ts, eule, "POST", "/api/konten/einrichten", `{"name":"Eule","pin":"eule-123"}`, nil)
	alt.until(func(m map[string]any) bool { return m["type"] == "rejoin" })

	fuchs, fuchsID := kollege(t, ts, eule, "Fuchs")
	dachs, dachsID := kollege(t, ts, eule, "Dachs")
	biber, _ := kollege(t, ts, eule, "Biber")
	invite := func(tok, name string) int {
		return apiCall(t, ts, tok, "POST", c+"/lehrkraefte", fmt.Sprintf(`{"name":%q}`, name), nil)
	}
	want(t, "fremde Tafel", invite(fuchs, "Dachs"), 404)
	want(t, "unbekannt", invite(eule, "Fuch"), 404)
	want(t, "sich selbst", invite(eule, "eule"), 400)
	want(t, "einladen", invite(eule, " fuchs "), 204)
	want(t, "noch einmal", invite(eule, "Fuchs"), 204)
	want(t, "zweite", invite(eule, "Dachs"), 204)
	want(t, "dritte", invite(eule, "Biber"), 409)
	want(t, "nicht eingeladen", apiCall(t, ts, biber, "POST", "/api/vorlagen/-1/laden", `{"room":"`+raum.Code+`"}`, nil), 404)

	var rooms struct{ Rooms []map[string]any }
	apiCall(t, ts, fuchs, "GET", "/api/rooms", "", &rooms)
	if len(rooms.Rooms) != 1 || rooms.Rooms[0]["von"] != "Eule" {
		t.Fatalf("Liste der Eingeladenen: %v", rooms.Rooms)
	}

	// Eingeladene bedienen alles, beenden und einladen dürfen sie nicht.
	want(t, "beenden", apiCall(t, ts, fuchs, "DELETE", c, "", nil), 403)
	want(t, "weiter einladen", invite(fuchs, "Biber"), 403)
	want(t, "andere entfernen", apiCall(t, ts, fuchs, "DELETE", fmt.Sprintf("%s/lehrkraefte/%d", c, dachsID), "", nil), 403)

	we := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": eule})
	we.until(isState)
	wf := dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": fuchs})
	wf.until(func(m map[string]any) bool {
		team := teamOf(m)
		return team != nil && team["own"] == false && fmt.Sprint(team["with"]) == "[Eule]" && team["guests"] == nil
	})
	we.until(func(m map[string]any) bool { return fmt.Sprint(teamOf(m)["with"]) == "[Fuchs]" })
	wf.send(map[string]any{"type": "action", "tool": "", "action": "show", "data": map[string]any{"tool": "timer"}})
	wf.send(map[string]any{"type": "action", "tool": "", "action": "clear"})
	if m := we.until(func(m map[string]any) bool { return m["type"] == "notice" }); m["message"] != "Fuchs hat die Tafel geleert." {
		t.Errorf("Hinweis: %v", m)
	}
	want(t, "Vorlage laden", apiCall(t, ts, fuchs, "POST", "/api/vorlagen/-1/laden", `{"room":"`+raum.Code+`"}`, nil), 200)
	we.until(func(m map[string]any) bool { return m["message"] == "Fuchs hat eine Vorlage geladen." })

	// Entfernen trennt sofort, danach ist die Tafel wieder unbekannt.
	want(t, "entfernen", apiCall(t, ts, eule, "DELETE", fmt.Sprintf("%s/lehrkraefte/%d", c, fuchsID), "", nil), 204)
	wf.until(isFatal)
	wf = dial(t, ts, map[string]any{"role": "lehrkraft", "room": raum.Code, "token": fuchs})
	wf.until(isFatal)
	want(t, "danach", apiCall(t, ts, fuchs, "POST", "/api/vorlagen/-1/laden", `{"room":"`+raum.Code+`"}`, nil), 404)

	// Selbst aufhören; ein gelöschtes Konto verliert seine Einladung.
	want(t, "aufhören", apiCall(t, ts, dachs, "DELETE", fmt.Sprintf("%s/lehrkraefte/%d", c, dachsID), "", nil), 204)
	want(t, "wieder einladen", invite(eule, "Fuchs"), 204)
	want(t, "Konto löschen", apiCall(t, ts, eule, "DELETE", fmt.Sprintf("/api/konten/%d", fuchsID), "", nil), 204)
	we.until(func(m map[string]any) bool { team := teamOf(m); return team != nil && team["guests"] == nil })
	want(t, "beenden", apiCall(t, ts, eule, "DELETE", c, "", nil), 204)
}

// Mit gemeinsamer PIN gibt es keine Namen, nur die Zahl der Geräte.
func TestTeamSharedPIN(t *testing.T) {
	ts := newTestServer(t)
	tok, _ := login(t, ts, "1234")
	var raum struct{ Code string }
	apiCall(t, ts, tok, "POST", "/api/rooms", `{}`, &raum)
	hello := func() map[string]any {
		return map[string]any{"role": "lehrkraft", "room": raum.Code, "token": tok}
	}
	a := dial(t, ts, hello())
	a.until(isState)
	dial(t, ts, hello())
	a.until(func(m map[string]any) bool {
		team := teamOf(m)
		return team["devices"] == float64(2) && team["own"] == true
	})
}
