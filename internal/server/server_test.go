package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/bild"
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

	// Eine neue Tafel wartet als Anzeige mit Datum und Uhrzeit.
	board := dial(t, ts, map[string]any{"role": "tafel"})
	standby := board.read()
	display, _ := standby["display"].(string)
	if standby["type"] != "standby" || len(display) != displayCodeLength {
		t.Fatalf("standby: %v", standby)
	}

	if _, status := login(t, ts, "0000"); status != http.StatusUnauthorized {
		t.Fatalf("falsche PIN: Status %d", status)
	}
	token, status := login(t, ts, "1234")
	if status != http.StatusOK || token == "" {
		t.Fatalf("Login: %d", status)
	}

	// Raumliste und Anzeigen nur mit Token.
	for _, path := range []string{"/api/rooms", "/api/displays"} {
		res, _ := http.Get(ts.URL + path)
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s ohne Token: %d", path, res.StatusCode)
		}
		res.Body.Close()
	}
	var displays struct{ Displays []DisplayInfo }
	if st := apiCall(t, ts, token, http.MethodGet, "/api/displays", "", &displays); st != http.StatusOK ||
		len(displays.Displays) != 1 || displays.Displays[0].Code != display {
		t.Fatalf("Anzeigen: %d %+v", st, displays)
	}

	// Lehrkraft legt eine Tafel an und schickt sie auf die Anzeige.
	var created map[string]string
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", &created)
	code := created["code"]
	if st := apiCall(t, ts, token, http.MethodPost, "/api/displays/"+strings.ToLower(display), `{"room":"`+code+`"}`, nil); st != http.StatusNoContent {
		t.Fatalf("zuweisen: %d", st)
	}
	welcome := board.read()
	if welcome["type"] != "welcome" || welcome["room"] != code {
		t.Fatalf("welcome: %v", welcome)
	}
	if !strings.Contains(welcome["joinUrl"].(string), "/schueler?raum="+code) {
		t.Fatalf("joinUrl: %v", welcome["joinUrl"])
	}
	// Die Anzeige wartet nicht mehr.
	if st := apiCall(t, ts, token, http.MethodPost, "/api/displays/"+display, `{"room":"`+code+`"}`, nil); st != http.StatusNotFound {
		t.Fatalf("doppelt zuweisen: %d", st)
	}

	// Lehrkraft ohne gültiges Token wird abgewiesen.
	bad := dial(t, ts, map[string]any{"role": "lehrkraft", "room": code, "token": "falsch"})
	if m := bad.read(); m["type"] != "error" || m["fatal"] != true {
		t.Fatalf("erwartet Fehler: %v", m)
	}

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
	var res *http.Response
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

func apiCall(t *testing.T, ts *httptest.Server, token, method, path, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func TestEndBoard(t *testing.T) {
	ts := newTestServer(t)
	token, _ := login(t, ts, "1234")
	board := dial(t, ts, map[string]any{"role": "tafel", "display": "ABC"})
	if m := board.read(); m["display"] != "ABC" {
		t.Fatalf("standby: %v", m)
	}
	var created map[string]string
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", &created)
	code := created["code"]
	apiCall(t, ts, token, http.MethodPost, "/api/displays/ABC", `{"room":"`+code+`"}`, nil)
	board.until(func(m map[string]any) bool { return m["type"] == "state" })
	student := dial(t, ts, map[string]any{"role": "schueler", "room": code, "name": "Ben"})
	student.until(func(m map[string]any) bool { return m["type"] == "state" })

	if st := apiCall(t, ts, "falsch", http.MethodDelete, "/api/rooms/"+code, "", nil); st != http.StatusUnauthorized {
		t.Fatalf("ohne Anmeldung beendet: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodDelete, "/api/rooms/"+code, "", nil); st != http.StatusNoContent {
		t.Fatalf("beenden: %d", st)
	}
	board.until(func(m map[string]any) bool { return m["type"] == "ended" })
	student.until(func(m map[string]any) bool { return m["type"] == "error" && m["fatal"] == true })

	// Die Anzeige meldet sich wieder als wartend mit ihrem Code.
	again := dial(t, ts, map[string]any{"role": "tafel", "room": code, "display": "ABC"})
	if m := again.read(); m["type"] != "standby" || m["display"] != "ABC" {
		t.Fatalf("nach dem Beenden: %v", m)
	}
}

func TestDisplayKeepsCodeAfterReload(t *testing.T) {
	ts := newTestServer(t)
	first := dial(t, ts, map[string]any{"role": "tafel", "room": "ZZZZZ"})
	code := first.read()["display"].(string)
	first.c.Close(websocket.StatusNormalClosure, "")

	// Nach dem Neuladen meldet sich die Anzeige mit ihrem bisherigen Code.
	deadline := time.Now().Add(2 * time.Second)
	for {
		again := dial(t, ts, map[string]any{"role": "tafel", "display": code})
		m := again.read()
		if m["display"] == code {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Code nicht behalten: %v", m)
		}
		again.c.Close(websocket.StatusNormalClosure, "")
		time.Sleep(20 * time.Millisecond)
	}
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

// Ein gefälschter Host-Header darf nichts in die CSP schreiben.
func TestConnectSrc(t *testing.T) {
	cases := map[string]string{
		"192.168.1.20:8080":       "'self' ws://192.168.1.20:8080 wss://192.168.1.20:8080",
		"tafel.local":             "'self' ws://tafel.local wss://tafel.local",
		"[fd00::1]:8080":          "'self' ws://[fd00::1]:8080 wss://[fd00::1]:8080",
		"":                        "'self'",
		"a.example; script-src *": "'self'",
		"a.example;report-uri=x":  "'self'",
		"a.example:80;x":          "'self'",
		"a.example *":             "'self'",
		"[nicht-ip]:80":           "'self'",
		"[fd00::1]":               "'self' ws://[fd00::1] wss://[fd00::1]",
		"fd00::1":                 "'self'",
		"a.example:":              "'self'",
	}
	for host, want := range cases {
		if got := connectSrc(host); got != want {
			t.Errorf("connectSrc(%q) = %q, erwartet %q", host, got, want)
		}
	}
}

// Jedes wählbare Motiv braucht seine Zeichnung (als SVG ausgeliefert).
func TestBackgroundMotifs(t *testing.T) {
	ts := newTestServer(t)
	for _, m := range room.BackgroundMotifs {
		if m == "" {
			continue
		}
		res, err := http.Get(ts.URL + "/hintergruende/" + m + ".svg")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "image/svg+xml") {
			t.Errorf("Motiv %s: %d %s", m, res.StatusCode, res.Header.Get("Content-Type"))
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

func TestBackgroundImage(t *testing.T) {
	ts := newTestServer(t)
	token, _ := login(t, ts, "1234")
	var created map[string]string
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", &created)
	code := created["code"]
	board := dial(t, ts, map[string]any{"role": "tafel", "room": code})
	board.until(func(m map[string]any) bool { return m["type"] == "state" })
	path := "/api/rooms/" + code + "/hintergrund"
	pic := tinyPNG(t)

	if st := apiCall(t, ts, "falsch", http.MethodPost, path, pic, nil); st != http.StatusUnauthorized {
		t.Fatalf("ohne Anmeldung hochgeladen: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, path, "<svg></svg>", nil); st != http.StatusBadRequest {
		t.Fatalf("falscher Dateityp: %d", st)
	}
	big := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 3<<20)
	if st := apiCall(t, ts, token, http.MethodPost, path, big, nil); st != http.StatusRequestEntityTooLarge {
		t.Fatalf("zu groß: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, path, pic, nil); st != http.StatusNoContent {
		t.Fatalf("hochladen: %d", st)
	}
	m := board.until(func(m map[string]any) bool {
		bg, _ := m["room"].(map[string]any)["background"].(map[string]any)
		return bg != nil && bg["image"] != nil
	})
	url := m["room"].(map[string]any)["background"].(map[string]any)["image"].(string)
	res, err := http.Get(ts.URL + url)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" || string(body) != pic {
		t.Fatalf("Bild abrufen: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}

	// Mit „Tafel beenden“ ist das Bild weg.
	apiCall(t, ts, token, http.MethodDelete, "/api/rooms/"+code, "", nil)
	res, _ = http.Get(ts.URL + url)
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("nach dem Beenden noch abrufbar: %d", res.StatusCode)
	}
}

// tinyPNG liefert ein gültiges PNG ohne Metadaten.
func tinyPNG(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestToolUpload(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	auth := NewAuth(st)
	auth.SetPIN("1234")
	hub := room.NewHub(tools.NewRegistry(timer.Tool{}, bild.Tool{}))
	ts := httptest.NewServer(New(Config{}, hub, auth, web.Static()))
	t.Cleanup(ts.Close)

	token, _ := login(t, ts, "1234")
	var created map[string]string
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", &created)
	code := created["code"]
	board := dial(t, ts, map[string]any{"role": "tafel", "room": code})
	board.until(func(m map[string]any) bool { return m["type"] == "state" })
	teacher := dial(t, ts, map[string]any{"role": "lehrkraft", "room": code, "token": token})
	teacher.until(func(m map[string]any) bool { return m["type"] == "state" })
	teacher.send(map[string]any{"type": "action", "action": "show", "data": map[string]any{"tool": "bild"}})

	path := "/api/rooms/" + code + "/werkzeuge/bild"
	img := tinyPNG(t)
	if st := apiCall(t, ts, "falsch", http.MethodPost, path, img, nil); st != http.StatusUnauthorized {
		t.Fatalf("ohne Anmeldung hochgeladen: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, "/api/rooms/"+code+"/werkzeuge/timer", img, nil); st != http.StatusBadRequest {
		t.Fatalf("Werkzeug ohne Dateien: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, path, "%PDF-1.4", nil); st != http.StatusBadRequest {
		t.Fatalf("falscher Dateityp: %d", st)
	}
	big := img + strings.Repeat("\x00", tools.MaxUpload)
	if st := apiCall(t, ts, token, http.MethodPost, path, big, nil); st != http.StatusRequestEntityTooLarge {
		t.Fatalf("zu groß: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, path, img, nil); st != http.StatusNoContent {
		t.Fatalf("hochladen: %d", st)
	}
	m := board.until(func(m map[string]any) bool {
		v, _ := m["tools"].(map[string]any)["bild"].(map[string]any)
		return v != nil && v["current"] != ""
	})
	v := m["tools"].(map[string]any)["bild"].(map[string]any)
	if _, ok := v["images"]; ok {
		t.Fatal("Tafel sieht die Liste aller Bilder")
	}
	id := v["current"].(string)
	res, err := http.Get(ts.URL + path + "/" + id)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" || string(body) != img {
		t.Fatalf("Bild abrufen: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res, _ := http.Get(ts.URL + path + "/0123456789abcdef"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("unbekanntes Bild: %d", res.StatusCode)
	}

	// Datei zum Herunterladen: Name aus der Anfrage, Abruf als Anhang.
	if st := apiCall(t, ts, token, http.MethodPost, path+"?art=unsinn", "Hallo", nil); st != http.StatusBadRequest {
		t.Fatalf("unbekannte Art: %d", st)
	}
	if st := apiCall(t, ts, token, http.MethodPost, path+"?art=download&name="+url.QueryEscape("Übung 1.txt"), "Hallo", nil); st != http.StatusNoContent {
		t.Fatalf("Datei hochladen: %d", st)
	}
	m = board.until(func(m map[string]any) bool {
		v, _ := m["tools"].(map[string]any)["bild"].(map[string]any)
		f, _ := v["files"].([]any)
		return len(f) == 1
	})
	file := m["tools"].(map[string]any)["bild"].(map[string]any)["files"].([]any)[0].(map[string]any)
	if _, ok := file["cleaned"]; ok {
		t.Error("Tafel erfährt Details zur Bereinigung")
	}
	res, err = http.Get(ts.URL + path + "/" + file["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if cd := res.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") || !strings.Contains(cd, "%C3%9Cbung%201.txt") || string(body) != "Hallo" {
		t.Fatalf("Download: %q %q", cd, body)
	}

	apiCall(t, ts, token, http.MethodDelete, "/api/rooms/"+code, "", nil)
	res, _ = http.Get(ts.URL + path + "/" + id)
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("nach dem Beenden noch abrufbar: %d", res.StatusCode)
	}
}
