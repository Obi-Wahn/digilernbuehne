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
		ID        int64
		Name      string
		ToolNames []string
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/vorlagen", `{"room":"`+code+`","name":"Einstieg"}`, &saved); st != http.StatusOK ||
		saved.Name != "Einstieg" || len(saved.ToolNames) != 1 {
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
	if len(list.Vorlagen) != 1 || list.Vorlagen[0]["name"] != "Einstieg (2)" {
		t.Fatalf("Liste %v", list)
	}
}
