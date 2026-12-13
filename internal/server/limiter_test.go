package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time      { return c.t }
func (c *fakeClock) add(d time.Duration) { c.t = c.t.Add(d) }
func testLimiter(size int) (*limiter, *fakeClock) {
	c := &fakeClock{time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)}
	l := newLimiter(3, 10*time.Minute, time.Minute, size)
	l.now = c.now
	return l, c
}

func TestLimiterLocksAndUnlocks(t *testing.T) {
	l, c := testLimiter(100)
	ip := "10.0.0.1"
	l.Fail(ip)
	l.Fail(ip)
	if l.Blocked(ip) {
		t.Fatal("nach zwei Fehlversuchen schon gesperrt")
	}
	if !l.Fail(ip) || !l.Blocked(ip) {
		t.Fatal("nach drei Fehlversuchen nicht gesperrt")
	}
	if l.Blocked("10.0.0.2") {
		t.Fatal("andere Adresse gesperrt")
	}
	c.add(time.Minute + time.Second)
	if l.Blocked(ip) {
		t.Fatal("Sperre läuft nicht ab")
	}
}

func TestLimiterOldFailsExpire(t *testing.T) {
	l, c := testLimiter(100)
	ip := "10.0.0.1"
	l.Fail(ip)
	l.Fail(ip)
	c.add(11 * time.Minute)
	if l.Fail(ip) {
		t.Fatal("alte Fehlversuche zählen noch")
	}
}

func TestLimiterCleanup(t *testing.T) {
	l, c := testLimiter(100)
	// Einzelne Fehlversuche ohne Sperre müssen auch verschwinden.
	l.Fail("10.0.0.1")
	for range 3 {
		l.Fail("10.0.0.2")
	}
	l.Cleanup()
	if l.len() != 2 {
		t.Fatalf("zu früh aufgeräumt: %d", l.len())
	}
	c.add(11 * time.Minute)
	l.Cleanup()
	if l.len() != 0 {
		t.Fatalf("nicht aufgeräumt: %d Einträge", l.len())
	}
}

func TestLimiterBounded(t *testing.T) {
	l, _ := testLimiter(50)
	for i := range 1000 {
		l.Fail(fmt.Sprintf("10.0.%d.%d", i/250, i%250))
	}
	if l.len() > 50 {
		t.Fatalf("Liste wächst unbegrenzt: %d", l.len())
	}
	// Eine gerade gesperrte Adresse bleibt gesperrt, solange Platz für
	// ungesperrte gemacht werden kann.
	for range 3 {
		l.Fail("10.9.9.9")
	}
	for i := range 40 {
		l.Fail(fmt.Sprintf("10.8.0.%d", i))
	}
	if !l.Blocked("10.9.9.9") {
		t.Fatal("gesperrte Adresse wurde vergessen")
	}
}

func TestRoomCodeLockout(t *testing.T) {
	ts := newTestServer(t)
	token, _ := login(t, ts, "1234")
	var created map[string]string
	apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", &created)
	code := created["code"]

	// Mit Bindestrich und klein geschrieben klappt der Beitritt.
	ok := dial(t, ts, map[string]any{"role": "schueler", "room": code[:4] + "-" + code[4:], "name": "Ana"})
	if m := ok.read(); m["type"] != "welcome" || m["room"] != code {
		t.Fatalf("Beitritt mit Bindestrich: %v", m)
	}

	for i := range roomMaxFails {
		w := dial(t, ts, map[string]any{"role": "schueler", "room": fmt.Sprintf("FALSCH%02d", i), "name": "Ben"})
		if m := w.read(); m["type"] != "error" {
			t.Fatalf("falscher Code angenommen: %v", m)
		}
	}
	// Jetzt ist die Adresse gesperrt, auch für den richtigen Code.
	w := dial(t, ts, map[string]any{"role": "schueler", "room": code, "name": "Ben"})
	if m := w.read(); m["type"] != "error" || m["message"] != errTooManyCodes {
		t.Fatalf("keine Sperre: %v", m)
	}
	res, err := http.Get(ts.URL + "/qr.png?raum=" + code)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("QR-Abruf trotz Sperre: %d", res.StatusCode)
	}
	// Eine Tafel mit gesperrter Adresse wartet einfach als Anzeige.
	b := dial(t, ts, map[string]any{"role": "tafel", "room": code})
	if m := b.read(); m["type"] != "standby" {
		t.Fatalf("Tafel trotz Sperre im Raum: %v", m)
	}
	// Die angemeldete Lehrkraft ist nicht betroffen.
	tw := dial(t, ts, map[string]any{"role": "lehrkraft", "room": code, "token": token})
	if m := tw.read(); m["type"] != "welcome" {
		t.Fatalf("Lehrkraft gesperrt: %v", m)
	}
}
