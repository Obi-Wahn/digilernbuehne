package room

import (
	"math"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
)

func layoutOf(t *testing.T, c *fakeClient) map[string]any {
	t.Helper()
	l, ok := c.last(t)["room"].(map[string]any)["layout"].(map[string]any)
	if !ok {
		t.Fatal("kein Layout im Zustand")
	}
	return l
}

func rectOf(t *testing.T, c *fakeClient, id string) Rect {
	t.Helper()
	r, ok := layoutOf(t, c)["rects"].(map[string]any)[id].(map[string]any)
	if !ok {
		t.Fatalf("kein Rechteck für %s", id)
	}
	return Rect{r["x"].(float64), r["y"].(float64), r["w"].(float64), r["h"].(float64)}
}

func TestLayoutMoveSnapAndPermissions(t *testing.T) {
	hub := NewHub(tools.NewRegistry(timer.Tool{}, meldungen.Tool{}))
	r := hub.Create()
	board := &fakeClient{actor: tools.Actor{Role: tools.RoleBoard, ClientID: "board"}}
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "teacher"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Kim"}}
	r.Join(board)
	r.Join(teacher)
	r.Join(student)

	r.Handle(teacher, act("", "show", `{"tool":"timer"}`))
	r.Handle(teacher, act("", "show", `{"tool":"meldungen"}`))
	// Neue Werkzeuge bekommen ihre Standardgröße, nebeneinander ohne Überlappung.
	tr, mr := rectOf(t, board, "timer"), rectOf(t, board, "meldungen")
	if want := (timer.Tool{}).Info().SizeOf(); math.Abs(tr.W-want[0]) > 1e-3 || math.Abs(tr.H-want[1]) > 1e-3 || tr.X != 0 || tr.Y != 0 {
		t.Fatalf("Timer %v, erwartet Standardgröße %v oben links", tr, want)
	}
	if overlapsAny(tr, []Rect{mr}) {
		t.Fatalf("überlappt: %v und %v", tr, mr)
	}
	// Schüler sehen dieselbe Anordnung wie die Tafel.
	if got := rectOf(t, student, "timer"); got != tr {
		t.Fatalf("Schüler: %v, Tafel: %v", got, tr)
	}
	studentMsgs := student.count()

	// Verschieben mit Raster 24×12: rastet ein.
	r.Handle(teacher, act("", "move", `{"tool":"timer","x":0.51,"y":0.26,"w":0.3,"h":0.4}`))
	got := rectOf(t, board, "timer")
	want := Rect{round(12.0 / 24), round(3.0 / 12), round(7.0 / 24), round(5.0 / 12)}
	if got != want {
		t.Fatalf("eingerastet %v, erwartet %v", got, want)
	}
	if shown := board.last(t)["room"].(map[string]any)["shown"].([]any); shown[len(shown)-1] != "timer" {
		t.Fatalf("verschobenes Werkzeug sollte oben liegen: %v", shown)
	}
	// Schüler bekommen die Anordnung nicht bei jeder Bewegung, sondern
	// gebündelt nach einer kurzen Pause.
	r.Handle(teacher, act("", "move", `{"tool":"timer","x":0.51,"y":0.26,"w":0.3,"h":0.4}`))
	if student.count() != studentMsgs {
		t.Fatal("Schüler sollten beim Verschieben nicht sofort Nachrichten bekommen")
	}
	time.Sleep(studentDelay + 150*time.Millisecond)
	if student.count() != studentMsgs+1 {
		t.Fatalf("Schüler: %d Nachrichten nach dem Verschieben, erwartet 1", student.count()-studentMsgs)
	}
	if got := rectOf(t, student, "timer"); got != want {
		t.Fatalf("Schüler: %v, erwartet %v", got, want)
	}

	// Über den Rand hinaus wird begrenzt.
	r.Handle(teacher, act("", "move", `{"tool":"timer","x":0.9,"y":-1,"w":0.5,"h":2}`))
	if got := rectOf(t, board, "timer"); got.X+got.W > 1+1e-9 || got.Y != 0 || got.H != 1 {
		t.Fatalf("nicht begrenzt: %v", got)
	}

	// Ohne Raster bleibt die Position frei.
	r.Handle(teacher, act("", "grid", `{"on":false,"cols":24,"rows":12}`))
	r.Handle(teacher, act("", "move", `{"tool":"timer","x":0.123,"y":0.2,"w":0.3,"h":0.3}`))
	if got := rectOf(t, board, "timer"); got.X != 0.123 {
		t.Fatalf("ohne Raster verschoben auf %v", got)
	}
	// Einschalten lässt alles einrasten.
	r.Handle(teacher, act("", "grid", `{"on":true,"cols":12,"rows":6}`))
	if got := rectOf(t, board, "timer"); math.Abs(got.X*12-math.Round(got.X*12)) > 1e-3 {
		t.Fatalf("nicht eingerastet: %v", got)
	}
	r.Handle(teacher, act("", "grid", `{"on":true,"cols":7,"rows":3}`))
	if teacher.last(t)["type"] != "error" {
		t.Fatal("unbekannte Rastergröße sollte abgelehnt werden")
	}

	// Tafel und Schüler dürfen nichts verschieben, die Tafel meldet nur ihre Größe.
	for _, c := range []*fakeClient{board, student} {
		r.Handle(c, act("", "move", `{"tool":"timer","x":0,"y":0,"w":1,"h":1}`))
		if c.last(t)["type"] != "error" {
			t.Fatalf("%s durfte verschieben", c.actor.Role)
		}
	}
	r.Handle(board, act("", "screen", `{"w":1920,"h":1032}`))
	if a := layoutOf(t, teacher)["aspect"].(float64); math.Abs(a-1920.0/1032) > 1e-3 {
		t.Fatalf("Seitenverhältnis %v", a)
	}
	r.Handle(teacher, act("", "screen", `{"w":1920,"h":1032}`))
	if teacher.last(t)["type"] != "error" {
		t.Fatal("nur die Tafel meldet ihre Größe")
	}

	// Ausblenden und wieder anzeigen: alter Platz bleibt.
	before := rectOf(t, board, "timer")
	r.Handle(teacher, act("", "hide", `{"tool":"timer"}`))
	r.Handle(teacher, act("", "show", `{"tool":"timer"}`))
	if got := rectOf(t, board, "timer"); got != before {
		t.Fatalf("Platz nicht behalten: %v statt %v", got, before)
	}

	// Auf die Bühne gezogen: liegt an der Stelle, in Standardgröße, eingerastet.
	r.Handle(teacher, act("", "hide", `{"tool":"timer"}`))
	r.Handle(teacher, act("", "show", `{"tool":"timer","at":[0.49,0.51]}`))
	got = rectOf(t, board, "timer")
	if want := (Rect{0.5, 0.5, 0.25, round(4.0 / 12)}); got != want {
		t.Fatalf("abgelegt bei %v, erwartet %v", got, want)
	}
	r.Handle(teacher, act("", "show", `{"tool":"timer","at":[0.9,0.9]}`))
	if got := rectOf(t, board, "timer"); got.X+got.W > 1+1e-9 || got.Y+got.H > 1+1e-9 {
		t.Fatalf("am Rand nicht begrenzt: %v", got)
	}

	// Aufräumen: alles in Standardgröße (am Raster 12×6) ohne Überlappung.
	r.Handle(teacher, act("", "move", `{"tool":"meldungen","x":0.5,"y":0.5,"w":0.5,"h":0.5}`))
	r.Handle(teacher, act("", "arrange", ""))
	tr, mr = rectOf(t, board, "timer"), rectOf(t, board, "meldungen")
	if overlapsAny(tr, []Rect{mr}) || mr.W != 0.25 || mr.H >= 0.5 {
		t.Fatalf("aufgeräumt: %v und %v", tr, mr)
	}
}

func TestLayoutPlacesNewToolInFreeSpot(t *testing.T) {
	l := newLayout()
	size := [2]float64{0.4, 0.5}
	var shown []string
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		if err := l.place(id, shown, size, nil); err != nil {
			t.Fatal(err)
		}
		shown = append(shown, id)
	}
	for i, id := range shown {
		r := l.rects[id]
		if r.X+r.W > 1+1e-9 || r.Y+r.H > 1+1e-9 || r.X < 0 || r.Y < 0 {
			t.Fatalf("außerhalb: %v", r)
		}
		// Die ersten vier passen ohne Überlappung, das fünfte liegt in der Mitte.
		for _, o := range shown[:i] {
			if i < 4 && overlapsAny(r, []Rect{l.rects[o]}) {
				t.Fatalf("überlappt: %s %v und %s %v", id, r, o, l.rects[o])
			}
		}
	}
	if err := l.place("x", nil, size, &[2]float64{math.NaN(), 0}); err == nil {
		t.Fatal("NaN hätte abgelehnt werden müssen")
	}
}
