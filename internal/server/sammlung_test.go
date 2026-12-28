package server

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestTemplatesAPI(t *testing.T) {
	ts := newTestServer(t)
	token, _ := login(t, ts, "1234")

	// Ohne Anmeldung geht nichts.
	if st := apiCall(t, ts, "", http.MethodGet, "/api/vorlagen", "", nil); st != http.StatusUnauthorized {
		t.Fatalf("ohne Token: %d", st)
	}

	var created map[string]any
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", &created)
	code := created["code"].(string)
	if _, ok := created["hinweise"]; ok {
		t.Fatal("ohne Vorlage keine Hinweise")
	}
	lk := dial(t, ts, map[string]any{"role": "lehrkraft", "room": code, "token": token})
	lk.until(func(m map[string]any) bool { return m["type"] == "state" })
	lk.send(map[string]any{"type": "action", "action": "show", "data": map[string]any{"tool": "timer"}})
	lk.send(map[string]any{"type": "action", "tool": "timer", "action": "set", "data": map[string]any{"seconds": 90}})
	lk.until(func(m map[string]any) bool {
		tm, _ := m["tools"].(map[string]any)["timer"].(map[string]any)
		return tm != nil && tm["durationMs"] == float64(90000)
	})

	var saved struct {
		ID     int64
		Name   string
		Inhalt []string
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen", `{"room":"`+code+`","name":"Einstieg"}`, &saved); st != http.StatusOK ||
		saved.Name != "Einstieg" || len(saved.Inhalt) != 1 {
		t.Fatalf("speichern: %d %+v", st, saved)
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen", `{"room":"`+code+`","name":"einstieg"}`, nil); st != http.StatusConflict {
		t.Fatalf("doppelter Name: %d", st)
	}
	id := strconv.FormatInt(saved.ID, 10)

	// Neue Tafel mit Vorlage.
	var withTmpl map[string]any
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", `{"vorlage":`+id+`}`, &withTmpl)
	if h, ok := withTmpl["hinweise"].([]any); !ok || len(h) != 0 {
		t.Fatalf("Tafel mit Vorlage: %v", withTmpl)
	}
	lk2 := dial(t, ts, map[string]any{"role": "lehrkraft", "room": withTmpl["code"], "token": token})
	st := lk2.until(func(m map[string]any) bool { return m["type"] == "state" })
	if sh := st["room"].(map[string]any)["shown"].([]any); len(sh) != 1 || sh[0] != "timer" {
		t.Fatalf("shown %v", sh)
	}
	if tm := st["tools"].(map[string]any)["timer"].(map[string]any); tm["durationMs"] != float64(90000) {
		t.Fatalf("timer %v", tm)
	}

	// Herunterladen und wieder einlesen.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/vorlagen/"+id+"/datei", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(res.Header.Get("Content-Disposition"), "Einstieg.dlb-vorlage.json") || !strings.Contains(string(file), `"art": "digilernbuehne-vorlage"`) {
		t.Fatalf("Datei: %s %s", res.Header.Get("Content-Disposition"), file)
	}
	var imported struct{ Name string }
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen/import", string(file), &imported); st != http.StatusCreated || imported.Name != "Einstieg (2)" {
		t.Fatalf("einlesen: %d %+v", st, imported)
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen/import", `{"art":"etwas anderes"}`, nil); st != http.StatusBadRequest {
		t.Fatalf("fremde Datei: %d", st)
	}

	// In die erste Tafel laden, umbenennen, löschen.
	var applied map[string]any
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen/"+id+"/laden", `{"room":"`+code+`"}`, &applied); st != http.StatusOK {
		t.Fatalf("laden: %d %v", st, applied)
	}
	if st := apiCall(t, ts, token, http.MethodPut, "/api/vorlagen/"+id+"/name", `{"name":"Einstieg (2)"}`, nil); st != http.StatusConflict {
		t.Fatalf("umbenennen auf vergebenen Namen: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPut, "/api/vorlagen/"+id+"/name", `{"name":"Start"}`, nil); st != http.StatusNoContent {
		t.Fatalf("umbenennen: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodDelete, "/api/vorlagen/"+id, "", nil); st != http.StatusNoContent {
		t.Fatalf("löschen: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen/"+id+"/laden", `{"room":"`+code+`"}`, nil); st != http.StatusNotFound {
		t.Fatalf("gelöschte Vorlage laden: %d", st)
	}
	var list struct{ Vorlagen []map[string]any }
	apiCall(t, ts, token, http.MethodGet, "/api/vorlagen", "", &list)
	own, builtin := 0, ""
	for _, v := range list.Vorlagen {
		if v["mitgeliefert"] == true {
			builtin = strconv.Itoa(int(v["id"].(float64)))
		} else if own++; v["name"] != "Einstieg (2)" {
			t.Fatalf("Liste %v", list)
		}
	}
	if own != 1 || builtin == "" {
		t.Fatalf("Liste %v", list)
	}

	// Mitgelieferte lassen sich laden, aber nicht ändern.
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen/"+builtin+"/laden", `{"room":"`+code+`"}`, nil); st != http.StatusOK {
		t.Fatalf("mitgelieferte laden: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodDelete, "/api/vorlagen/"+builtin, "", nil); st != http.StatusNotFound {
		t.Fatalf("mitgelieferte löschen: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPut, "/api/vorlagen/"+builtin+"/name", `{"name":"X"}`, nil); st != http.StatusNotFound {
		t.Fatalf("mitgelieferte umbenennen: %d", st)
	}
}

func TestFlowsAPI(t *testing.T) {
	ts := newTestServer(t)
	token, _ := login(t, ts, "1234")
	if st := apiCall(t, ts, "", http.MethodGet, "/api/verlaeufe", "", nil); st != http.StatusUnauthorized {
		t.Fatalf("ohne Token: %d", st)
	}
	if st := apiCall(t, ts, "", http.MethodPost, "/api/vorlagen/-1/phase", `{}`, nil); st != http.StatusUnauthorized {
		t.Fatalf("Phase ohne Token: %d", st)
	}
	var room map[string]any
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", &room)
	code := room["code"].(string)
	body := `{"room":"` + code + `","name":"Brüche"}`
	if st := apiCall(t, ts, token, http.MethodPost, "/api/verlaeufe", body, nil); st != http.StatusConflict {
		t.Fatalf("ohne Verlauf speichern: %d", st)
	}
	for _, id := range []string{"-1", "-2"} {
		if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen/"+id+"/phase", `{"room":"`+code+`"}`, nil); st != http.StatusOK {
			t.Fatalf("Phase anhängen: %d", st)
		}
	}
	// Vorschau einer Phase nur mit Anmeldung.
	if st := apiCall(t, ts, "", http.MethodGet, "/api/rooms/"+code+"/phasen/1", "", nil); st != http.StatusUnauthorized {
		t.Fatalf("Vorschau ohne Token: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodGet, "/api/rooms/"+code+"/phasen/999", "", nil); st != http.StatusNotFound {
		t.Fatalf("Vorschau unbekannt: %d", st)
	}
	var saved struct {
		ID     int64
		Inhalt []string
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/verlaeufe", body, &saved); st != http.StatusOK || len(saved.Inhalt) != 2 {
		t.Fatalf("speichern: %d %v", st, saved)
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/verlaeufe", body, nil); st != http.StatusConflict {
		t.Fatalf("doppelter Name: %d", st)
	}
	id := strconv.FormatInt(saved.ID, 10)

	// Datei mitnehmen; als Vorlage wird sie abgelehnt.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/verlaeufe/"+id+"/datei", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.HasSuffix(res.Header.Get("Content-Disposition"), ".dlb-verlauf.json") {
		t.Fatalf("Dateiname %q", res.Header.Get("Content-Disposition"))
	}
	var imported struct{ Name string }
	if st := apiCall(t, ts, token, http.MethodPost, "/api/verlaeufe/import", string(file), &imported); st != http.StatusCreated || imported.Name != "Brüche (2)" {
		t.Fatalf("einlesen: %d %v", st, imported)
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen/import", string(file), nil); st != http.StatusBadRequest {
		t.Fatalf("Verlauf als Vorlage: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/verlaeufe/import", `{"art":"digilernbuehne-verlauf","name":"leer","verlauf":{"version":1}}`, nil); st != http.StatusBadRequest {
		t.Fatalf("Verlauf ohne Phasen: %d", st)
	}

	// Neue Tafel mit Verlauf, eigener und mitgelieferter; unbekannter legt keine an.
	for _, v := range []string{id, "-1"} {
		var r map[string]any
		if st := apiCall(t, ts, token, http.MethodPost, "/api/rooms", `{"verlauf":`+v+`}`, &r); st != http.StatusCreated || r["hinweise"] == nil {
			t.Fatalf("Tafel mit Verlauf %s: %d %v", v, st, r)
		}
	}
	var before, after struct{ Rooms []any }
	apiCall(t, ts, token, http.MethodGet, "/api/rooms", "", &before)
	if st := apiCall(t, ts, token, http.MethodPost, "/api/rooms", `{"verlauf":999}`, nil); st != http.StatusNotFound {
		t.Fatalf("unbekannter Verlauf: %d", st)
	}
	apiCall(t, ts, token, http.MethodGet, "/api/rooms", "", &after)
	if len(before.Rooms) != len(after.Rooms) {
		t.Fatal("Tafel trotz Fehler angelegt")
	}
}
