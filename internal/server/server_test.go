package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
	"github.com/obi-wahn/digilernbuehne/web"
)

func newTestServer(t *testing.T) *httptest.Server {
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
	hub := room.NewHub(tools.NewRegistry(timer.Tool{}))
	ts := httptest.NewServer(New(Config{}, hub, auth, web.Static()))
	t.Cleanup(ts.Close)
	return ts
}

type wsConn struct {
	t *testing.T
	c *websocket.Conn
}

func dial(t *testing.T, ts *httptest.Server, hello map[string]any) *wsConn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {ts.URL}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	hello["type"] = "hello"
	w := &wsConn{t, c}
	w.send(hello)
	return w
}

func (w *wsConn) send(v any) {
	b, _ := json.Marshal(v)
	if err := w.c.Write(context.Background(), websocket.MessageText, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wsConn) read() map[string]any {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, b, err := w.c.Read(ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	var m map[string]any
	json.Unmarshal(b, &m)
	return m
}

// until liest, bis eine Nachricht ok erfüllt.
func (w *wsConn) until(ok func(map[string]any) bool) map[string]any {
	w.t.Helper()
	for range 20 {
		if m := w.read(); ok(m) {
			return m
		}
	}
	w.t.Fatal("erwartete Nachricht kam nicht")
	return nil
}

func login(t *testing.T, ts *httptest.Server, pin string) (string, int) {
	res, err := http.Post(ts.URL+"/api/login", "application/json", bytes.NewBufferString(`{"pin":"`+pin+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]string
	json.NewDecoder(res.Body).Decode(&body)
	return body["token"], res.StatusCode
}

func TestEndToEnd(t *testing.T) {
	ts := newTestServer(t)

	// Tafel eröffnet einen Raum.
	board := dial(t, ts, map[string]any{"role": "tafel"})
	welcome := board.read()
	code, _ := welcome["room"].(string)
	if welcome["type"] != "welcome" || len(code) != room.CodeLength {
		t.Fatalf("welcome: %v", welcome)
	}
	if !strings.Contains(welcome["joinUrl"].(string), "/schueler?raum="+code) {
		t.Fatalf("joinUrl: %v", welcome["joinUrl"])
	}

	// Lehrkraft ohne gültiges Token wird abgewiesen.
	bad := dial(t, ts, map[string]any{"role": "lehrkraft", "room": code, "token": "falsch"})
	if m := bad.read(); m["type"] != "error" || m["fatal"] != true {
		t.Fatalf("erwartet Fehler: %v", m)
	}

	if _, status := login(t, ts, "0000"); status != http.StatusUnauthorized {
		t.Fatalf("falsche PIN: Status %d", status)
	}
	token, status := login(t, ts, "1234")
	if status != http.StatusOK || token == "" {
		t.Fatalf("Login: %d", status)
	}

	// Raumliste nur mit Token.
	res, _ := http.Get(ts.URL + "/api/rooms")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("Raumliste ohne Token: %d", res.StatusCode)
	}
	res.Body.Close()

	teacher := dial(t, ts, map[string]any{"role": "lehrkraft", "room": strings.ToLower(code), "token": token})
	teacher.until(func(m map[string]any) bool { return m["type"] == "welcome" })

	// Schüler ohne Namen wird abgewiesen, mit Namen aufgenommen.
	anon := dial(t, ts, map[string]any{"role": "schueler", "room": code, "name": "   "})
	if m := anon.read(); m["type"] != "error" {
		t.Fatalf("Schüler ohne Namen: %v", m)
	}
	student := dial(t, ts, map[string]any{"role": "schueler", "room": code, "name": "Anna\x07"})
	student.until(func(m map[string]any) bool { return m["type"] == "welcome" })

	teacher.send(map[string]any{"type": "action", "tool": "", "action": "show", "data": map[string]any{"tool": "timer"}})
	teacher.send(map[string]any{"type": "action", "tool": "timer", "action": "set", "data": map[string]any{"seconds": 90}})
	teacher.send(map[string]any{"type": "action", "tool": "timer", "action": "start"})

	running := func(m map[string]any) bool {
		if m["type"] != "state" {
			return false
		}
		tv, ok := m["tools"].(map[string]any)["timer"].(map[string]any)
		return ok && tv["running"] == true && tv["durationMs"] == float64(90000)
	}
	board.until(running)
	st := student.until(running)
	if name := st["room"].(map[string]any)["you"].(map[string]any)["name"]; name != "Anna" {
		t.Fatalf("Name wurde nicht bereinigt: %q", name)
	}

	// Unbekannter Raum.
	lost := dial(t, ts, map[string]any{"role": "schueler", "room": "ZZZZZ", "name": "Ben"})
	if m := lost.read(); m["type"] != "error" {
		t.Fatalf("unbekannter Raum: %v", m)
	}

	// QR-Code wird lokal erzeugt.
	res, _ = http.Get(ts.URL + "/qr.png?raum=" + code)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("QR: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	res.Body.Close()
}

func TestTeacherCreatesBoard(t *testing.T) {
	ts := newTestServer(t)

	create := func(token string) *http.Response {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/rooms", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// Ohne Anmeldung darf niemand Tafeln anlegen.
	res := create("")
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ohne Token: %d", res.StatusCode)
	}

	token, _ := login(t, ts, "1234")
	res = create(token)
	var body map[string]string
	json.NewDecoder(res.Body).Decode(&body)
	res.Body.Close()
	code := body["code"]
	if res.StatusCode != http.StatusCreated || len(code) != room.CodeLength {
		t.Fatalf("anlegen: %d %v", res.StatusCode, body)
	}
	if !strings.HasSuffix(body["boardUrl"], "/tafel?raum="+code) || !strings.HasSuffix(body["joinUrl"], "/schueler?raum="+code) {
		t.Fatalf("Links: %v", body)
	}

	// Die neue Tafel steht in der Raumliste, noch ohne Anzeigegerät.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/rooms", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, _ = http.DefaultClient.Do(req)
	var list struct{ Rooms []room.Summary }
	json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	if len(list.Rooms) != 1 || list.Rooms[0].Code != code || list.Rooms[0].BoardOnline {
		t.Fatalf("Raumliste: %+v", list.Rooms)
	}

	// Lehrkraft verbindet sich, danach übernimmt ein Anzeigegerät den Raum.
	teacher := dial(t, ts, map[string]any{"role": "lehrkraft", "room": code, "token": token})
	if w := teacher.read(); w["type"] != "welcome" || !strings.HasSuffix(w["boardUrl"].(string), "/tafel?raum="+code) {
		t.Fatalf("welcome: %v", w)
	}
	board := dial(t, ts, map[string]any{"role": "tafel", "room": strings.ToLower(code)})
	if w := board.read(); w["room"] != code {
		t.Fatalf("Tafel hat einen anderen Raum geöffnet: %v", w)
	}
	teacher.until(func(m map[string]any) bool {
		return m["type"] == "state" && m["room"].(map[string]any)["boardOnline"] == true
	})
}

func TestPagesAndHeaders(t *testing.T) {
	ts := newTestServer(t)
	for _, p := range []string{"/", "/tafel", "/lehrkraft", "/schueler", "/js/client.js", "/tools/timer.js", "/css/app.css"} {
		res, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
		if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
			t.Errorf("%s: CSP fehlt", p)
		}
	}
}

func TestLoginLockout(t *testing.T) {
	ts := newTestServer(t)
	for range maxFails {
		login(t, ts, "9999")
	}
	if _, status := login(t, ts, "1234"); status != http.StatusTooManyRequests {
		t.Fatalf("nach %d Fehlversuchen erwartet 429, bekommen %d", maxFails, status)
	}
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"  Anna  ":              "Anna",
		"A\tB\nC":               "A B C",
		"Ü\u0000ber":            "Über",
		strings.Repeat("x", 40): strings.Repeat("x", maxNameRunes),
	}
	for in, want := range cases {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, erwartet %q", in, got, want)
		}
	}
}
