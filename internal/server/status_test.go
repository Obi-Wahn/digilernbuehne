package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func getStatus(t *testing.T, url, token string) (statusInfo, string, int) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url+"/api/status", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var s statusInfo
	json.Unmarshal(b, &s)
	return s, string(b), res.StatusCode
}

func TestStatus(t *testing.T) {
	ts, srv, hub := newLimitedServer(t, 20, 30, 5)
	srv.cfg.Version = "v1.2.3"
	if _, body, code := getStatus(t, ts.URL, "falsch"); code != http.StatusUnauthorized || strings.Contains(body, "version") {
		t.Fatalf("ohne Anmeldung: %d %s", code, body)
	}
	token, _ := login(t, ts, "1234")
	rm := hub.Create()
	student := dial(t, ts, map[string]any{"role": "schueler", "room": rm.Code, "name": "Otter", "clientId": "geraet-0001"})
	student.read()
	dial(t, ts, map[string]any{"role": "lehrkraft", "room": rm.Code, "token": token}).read()
	dial(t, ts, map[string]any{"role": "tafel"}).read() // wartende Anzeige

	s, body, _ := getStatus(t, ts.URL, token)
	if s.Version != "v1.2.3" || s.Boards != (boardStatus{1, 5, 1, 30}) || s.Hub.Configured {
		t.Fatalf("Status: %+v", s)
	}
	if want := (deviceStatus{3, 20, 1, 1, 1, 3, 10}); s.Devices != want {
		t.Fatalf("Geräte: %+v, erwartet %+v", s.Devices, want)
	}
	for _, private := range []string{"Otter", rm.Code, "geraet-0001", "127.0.0.1"} {
		if strings.Contains(body, private) {
			t.Errorf("Status verrät %q: %s", private, body)
		}
	}

	// Getrennte Geräte zählen nicht mehr.
	student.c.CloseNow()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		s, _, _ = getStatus(t, ts.URL, token)
		if s.Devices.Count == 2 && s.Devices.Students == 0 && s.Boards.FullestStudents == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("nach dem Trennen: %+v", s)
		}
	}
}
