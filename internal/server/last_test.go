package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/store"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/whiteboard"
	"github.com/obi-wahn/digilernbuehne/web"
)

func newLimitedServer(t *testing.T, conns, students, rooms int) (*httptest.Server, *Server, *room.Hub) {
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
	hub := room.NewHub(tools.NewRegistry(meldungen.Tool{}, whiteboard.Tool{}))
	hub.SetLimits(students, rooms)
	srv := New(Config{MaxConns: conns}, hub, auth, web.Static())
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return ts, srv, hub
}

func TestBucket(t *testing.T) {
	now := time.Now()
	b := newBucket(10, 3, now)
	for i := range 3 {
		if d := b.take(now); d != 0 {
			t.Fatalf("Nachricht %d wartet %v", i, d)
		}
	}
	if d := b.take(now); d != 100*time.Millisecond {
		t.Fatalf("Wartezeit %v", d)
	}
	now = now.Add(200 * time.Millisecond)
	if !b.allow(now) || b.allow(now) {
		t.Fatal("nach 200 ms genau eine weitere erwartet")
	}
}

func TestConnLimiter(t *testing.T) {
	now := time.Now()
	l := newConnLimiter(4)
	l.now = func() time.Time { return now }
	// Eine Adresse bekommt höchstens die Hälfte.
	if l.open("a") != connOK || l.open("a") != connOK || l.open("a") != connFull {
		t.Fatal("Grenze je Adresse")
	}
	if l.open("b") != connOK || l.open("b") != connOK || l.studentsFull() {
		t.Fatal("bis zur Grenze ist Platz für Schüler")
	}
	if l.open("c") != connOK || !l.studentsFull() {
		t.Fatal("darüber nur noch Lehrkraft und Tafel")
	}
	l.close("a")
	if l.studentsFull() || l.open("a") != connOK {
		t.Fatal("frei gewordener Platz")
	}

	l = newConnLimiter(4)
	l.now = func() time.Time { return now }
	for i := range connBurst {
		if l.open("a") != connOK {
			t.Fatalf("Verbindung %d abgelehnt", i)
		}
		l.close("a")
	}
	if l.open("a") != connFast || l.open("b") != connOK {
		t.Fatal("nur die schnelle Adresse wird gebremst")
	}
	l.close("b")
	now = now.Add(time.Minute)
	l.Cleanup()
	if len(l.ips) != 0 {
		t.Fatalf("%d Adressen gemerkt", len(l.ips))
	}
}

func TestFullBoardAndServer(t *testing.T) {
	ts, srv, hub := newLimitedServer(t, 6, 1, 1)
	code := hub.Create().Code
	token, _ := login(t, ts, "1234")
	if st := apiCall(t, ts, token, http.MethodPost, "/api/rooms", "", nil); st != http.StatusServiceUnavailable {
		t.Fatalf("zweite Tafel: %d", st)
	}
	student := func(id string) *wsConn {
		return dial(t, ts, map[string]any{"role": "schueler", "room": code, "name": "Test", "clientId": id})
	}
	if m := student("geraet-0001").read(); m["type"] != "welcome" {
		t.Fatalf("erster Schüler: %v", m)
	}
	second := student("geraet-0002")
	if m := second.read(); m["fatal"] != true || !strings.Contains(m["message"].(string), "voll") {
		t.Fatalf("zweiter Schüler: %v", m)
	}
	second.c.CloseNow()
	// Abgewiesene Verbindungen geben ihren Platz wieder frei.
	deadline := time.Now().Add(5 * time.Second)
	for {
		srv.conns.mu.Lock()
		n := srv.conns.total
		srv.conns.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d Verbindungen offen", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Der Testrechner ist eine einzige Adresse: höchstens 3 von 6.
	for range 2 {
		dial(t, ts, map[string]any{"role": "tafel"}).read()
	}
	c, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(ts.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if m := (&wsConn{t, c}).read(); m["message"] != errBusy || m["fatal"] == true {
		t.Fatalf("voller Server: %v", m)
	}
}

// TestLessonNotThrottled spielt eine Stunde im Zeitraffer: Eine volle Klasse
// verbindet sich gleichzeitig von einer Adresse, die Lehrkraft zeichnet
// schneller als jeder Stift, und alle melden sich. Niemand wird abgewiesen
// oder getrennt, und kein Strichpunkt geht verloren.
func TestLessonNotThrottled(t *testing.T) {
	const class, strokes = 35, 200
	ts, _, hub := newLimitedServer(t, 0, 0, 0)
	code := hub.Create().Code
	token, _ := login(t, ts, "1234")
	teacher := dial(t, ts, map[string]any{"role": "lehrkraft", "room": code, "token": token})
	teacher.send(map[string]any{"type": "action", "action": "show", "data": map[string]any{"tool": "whiteboard"}})
	teacher.send(map[string]any{"type": "action", "action": "show", "data": map[string]any{"tool": "meldungen"}})
	go func() { // Antworten der Lehrkraft-Verbindung abholen
		for {
			if _, _, err := teacher.c.Read(context.Background()); err != nil {
				return
			}
		}
	}()

	pupils := make([]*wsConn, class)
	var wg sync.WaitGroup
	for i := range pupils {
		pupils[i] = dial(t, ts, map[string]any{"role": "schueler", "room": code, "name": fmt.Sprint("Kind ", i), "clientId": fmt.Sprintf("geraet-%04d", i)})
	}
	errs := make(chan error, class)
	for _, p := range pupils {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			ends := 0
			for ends < strokes {
				_, b, err := p.c.Read(ctx)
				if err != nil {
					errs <- fmt.Errorf("nach %d Strichen: %w", ends, err)
					return
				}
				if strings.Contains(string(b), `"op":"end"`) {
					ends++
				}
			}
		}()
	}
	for _, p := range pupils {
		p.send(map[string]any{"type": "action", "tool": "meldungen", "action": "set", "data": map[string]any{"status": "hilfe"}})
	}
	time.Sleep(300 * time.Millisecond) // alle sind da, bevor gezeichnet wird
	start := time.Now()
	for i := range strokes {
		id := fmt.Sprintf("strich-%04d", i)
		wb := func(action string, data map[string]any) {
			data["id"] = id
			teacher.send(map[string]any{"type": "action", "tool": "whiteboard", "action": action, "data": data})
		}
		wb("begin", map[string]any{"color": "fg", "size": 40, "pts": []int{10, 10, 50}})
		wb("end", map[string]any{})
		time.Sleep(10 * time.Millisecond) // 200 Nachrichten pro Sekunde
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("Zeichnen dauerte %v", d)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestFloodIsThrottled(t *testing.T) {
	ts, _, hub := newLimitedServer(t, 0, 0, 0)
	code := hub.Create().Code
	p := dial(t, ts, map[string]any{"role": "schueler", "room": code, "name": "Test"})
	_, burst := msgRate(tools.RoleStudent)
	n := int(burst) + 5
	start := time.Now()
	go func() {
		for range n {
			p.c.Write(context.Background(), websocket.MessageText, []byte(`{"type":"quatsch"}`))
		}
	}()
	for got := 0; got < n; {
		if p.read()["type"] == "error" {
			got++
		}
	}
	if d := time.Since(start); d < 400*time.Millisecond {
		t.Fatalf("%d Nachrichten in %v verarbeitet", n, d)
	}
}
