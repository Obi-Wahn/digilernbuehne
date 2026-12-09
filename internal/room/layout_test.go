package room

import (
	"math"
	"testing"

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
	if layoutOf(t, board)["auto"] != true {
		t.Fatal("neuer Raum sollte automatisch anordnen")
	}
	if _, has := student.last(t)["room"].(map[string]any)["layout"]; has {
		t.Fatal("Schüler brauchen kein Layout")
	}
	studentMsgs := len(student.msgs)

	// Verschieben mit Raster 24×12: rastet ein und friert das Layout ein.
	r.Handle(teacher, act("", "move", `{"tool":"timer","x":0.51,"y":0.26,"w":0.3,"h":0.4}`))
	got := rectOf(t, board, "timer")
	want := Rect{round(12.0 / 24), round(3.0 / 12), round(7.0 / 24), round(5.0 / 12)}
	if got != want {
		t.Fatalf("eingerastet %v, erwartet %v", got, want)
	}
	if layoutOf(t, board)["auto"] != false {
		t.Fatal("nach dem Verschieben sollte das Layout frei sein")
	}
	if shown := board.last(t)["room"].(map[string]any)["shown"].([]any); shown[len(shown)-1] != "timer" {
		t.Fatalf("verschobenes Werkzeug sollte oben liegen: %v", shown)
	}
	if len(student.msgs) != studentMsgs {
		t.Fatal("Schüler sollten beim Verschieben keine Nachrichten bekommen")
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

	// Automatisch anordnen.
	r.Handle(teacher, act("", "arrange", ""))
	if layoutOf(t, board)["auto"] != true {
		t.Fatal("arrange sollte zurück auf automatisch schalten")
	}
}

func TestLayoutPlacesNewToolInFreeSpot(t *testing.T) {
	l := newLayout()
	l.freeze(nil)
	l.place("a", nil)
	l.place("b", []string{"a"})
	l.place("c", []string{"a", "b"})
	rs := []Rect{l.rects["a"], l.rects["b"], l.rects["c"]}
	for i := range rs {
		if rs[i].X+rs[i].W > 1+1e-9 || rs[i].Y+rs[i].H > 1+1e-9 {
			t.Fatalf("außerhalb: %v", rs[i])
		}
		for j := range i {
			if overlapsAny(rs[i], []Rect{rs[j]}) {
				t.Fatalf("überlappt: %v und %v", rs[i], rs[j])
			}
		}
	}
}

func TestAutoRectsCoverStage(t *testing.T) {
	for n := 1; n <= 9; n++ {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = string(rune('a' + i))
		}
		area := 0.0
		for _, r := range autoRects(ids, 16.0/9) {
			area += r.W * r.H
		}
		if math.Abs(area-1) > 1e-3 {
			t.Fatalf("n=%d: Fläche %v", n, area)
		}
	}
}
