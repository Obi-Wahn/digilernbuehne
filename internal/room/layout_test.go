package room

import (
	"maps"
	"math"
	"slices"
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

	// Ausblenden und wieder anzeigen: Ist der alte Platz noch frei, bleibt er.
	r.Handle(teacher, act("", "move", `{"tool":"timer","x":0.5,"y":0.5,"w":0.4,"h":0.5}`))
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

func sameSize(size [2]float64) func(string) [2]float64 {
	return func(string) [2]float64 { return size }
}

// checkTiles prüft, dass alles auf der Bühne liegt und sich nichts überdeckt.
func checkTiles(t *testing.T, l *layout, shown []string) {
	t.Helper()
	for i, id := range shown {
		r, ok := l.rects[id]
		if !ok || r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 || r.X+r.W > 1+1e-3 || r.Y+r.H > 1+1e-3 {
			t.Fatalf("%s liegt nicht auf der Bühne: %v", id, r)
		}
		for _, o := range shown[:i] {
			if overlapsAny(r, []Rect{l.rects[o]}) {
				t.Fatalf("überlappt: %s %v und %s %v", id, r, o, l.rects[o])
			}
		}
	}
}

func TestLayoutPlacesNewToolInFreeSpot(t *testing.T) {
	l := newLayout()
	size := sameSize([2]float64{0.4, 0.5})
	var shown []string
	for _, id := range []string{"a", "b", "c", "d"} {
		before := maps.Clone(l.rects)
		if err := l.place(id, shown, size, nil); err != nil {
			t.Fatal(err)
		}
		shown = append(shown, id)
		checkTiles(t, &l, shown)
		// Solange Platz ist, bewegt sich nichts.
		for o, r := range before {
			if l.rects[o] != r {
				t.Fatalf("%s ist ohne Not gerückt: %v statt %v", o, l.rects[o], r)
			}
		}
	}
	if err := l.place("x", nil, size, &[2]float64{math.NaN(), 0}); err == nil {
		t.Fatal("NaN hätte abgelehnt werden müssen")
	}
}

// fullStage ist der Aufbau der mitgelieferten Vorlage „Gruppenarbeit“: zwei
// Kacheln oben, drei unten, nichts frei.
func fullStage(t *testing.T, g Grid) (*layout, []string) {
	t.Helper()
	l := newLayout()
	if err := l.setGrid(g); err != nil {
		t.Fatal(err)
	}
	shown := []string{"a", "b", "c", "d", "e"}
	for i, r := range []Rect{{0, 0, 0.5, 0.5833}, {0.5, 0, 0.5, 0.5833}, {0, 0.5833, 0.3333, 0.4167}, {0.3333, 0.5833, 0.3333, 0.4167}, {0.6667, 0.5833, 0.3333, 0.4167}} {
		if err := l.set(shown[i], r); err != nil {
			t.Fatal(err)
		}
	}
	return &l, shown
}

func TestLayoutMakesRoom(t *testing.T) {
	// Oben zwei große Werkzeuge, sonst kleine.
	size := func(id string) [2]float64 {
		if id == "a" || id == "b" {
			return [2]float64{10.0 / 24, 6.0 / 12}
		}
		return [2]float64{6.0 / 24, 4.0 / 12}
	}
	for _, g := range []Grid{{true, 12, 6}, {true, 24, 12}, {true, 48, 24}, {false, 24, 12}} {
		l, shown := fullStage(t, g)
		before := maps.Clone(l.rects)
		if err := l.place("neu", shown, size, nil); err != nil {
			t.Fatal(err)
		}
		all := append(slices.Clone(shown), "neu")
		checkTiles(t, l, all)
		// Im üblichen Raster rückt nur die untere Reihe zusammen.
		if g == DefaultGrid && (l.rects["a"] != before["a"] || l.rects["b"] != before["b"]) {
			t.Fatalf("Raster %v: obere Reihe hat sich geändert: %v", g, l.rects)
		}
		if !(l.rects["c"].X < l.rects["d"].X && l.rects["d"].X < l.rects["e"].X) {
			t.Fatalf("Raster %v: Reihenfolge geändert: %v", g, l.rects)
		}
		// Wieder herunternehmen: alles wie vorher.
		l.remove(shown)
		for id, r := range before {
			if l.rects[id] != r {
				t.Fatalf("Raster %v: %s nicht zurück: %v statt %v", g, id, l.rects[id], r)
			}
		}
		// Und noch einmal: wieder ohne Überlappung.
		if err := l.place("neu", shown, size, nil); err != nil {
			t.Fatal(err)
		}
		checkTiles(t, l, all)
	}
}

func TestLayoutMakesRoomForMany(t *testing.T) {
	size := sameSize([2]float64{8.0 / 24, 6.0 / 12})
	l, shown := fullStage(t, DefaultGrid)
	before := maps.Clone(l.rects)
	first := slices.Clone(shown)
	extra := []string{"f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q"}
	for _, id := range extra {
		if err := l.place(id, shown, size, nil); err != nil {
			t.Fatal(err)
		}
		shown = append(shown, id)
		checkTiles(t, l, shown)
	}
	// In beliebiger Reihenfolge wieder weg: am Ende liegt alles wie zuerst.
	for _, id := range extra {
		shown = slices.DeleteFunc(shown, func(s string) bool { return s == id })
		l.remove(shown)
		checkTiles(t, l, shown)
	}
	for _, id := range first {
		if l.rects[id] != before[id] {
			t.Fatalf("%s nicht zurück: %v statt %v", id, l.rects[id], before[id])
		}
	}
	// Aufräumen überdeckt auch bei voller Bühne nichts.
	all := append(first, extra...)
	l.arrange(all, size)
	checkTiles(t, l, all)
}

func TestLayoutKeepsManualChanges(t *testing.T) {
	size := sameSize([2]float64{6.0 / 24, 4.0 / 12})
	l, shown := fullStage(t, DefaultGrid)
	if err := l.place("neu", shown, size, nil); err != nil {
		t.Fatal(err)
	}
	if err := l.set("a", Rect{0, 0, 0.25, 0.5}); err != nil {
		t.Fatal(err)
	}
	before := maps.Clone(l.rects)
	l.remove(shown)
	if !maps.Equal(before, l.rects) {
		t.Fatalf("nach dem Verschieben von Hand zurückgerückt: %v statt %v", l.rects, before)
	}

	// Von Hand über ein anderes geschoben, dann herunter und wieder drauf:
	// Beim Hinzufügen überdeckt es nichts mehr.
	if err := l.set("neu", Rect{0.5, 0.25, 0.25, round(4.0 / 12)}); err != nil {
		t.Fatal(err)
	}
	l.remove(shown)
	if err := l.place("neu", shown, size, nil); err != nil {
		t.Fatal(err)
	}
	checkTiles(t, l, append(slices.Clone(shown), "neu"))
}

func TestLayoutDropMakesRoom(t *testing.T) {
	// Einstieg: links Aufgabe über Timer, rechts die Wortwolke.
	sizes := map[string][2]float64{"aufgabe": {9, 6}, "timer": {5, 4}, "wortwolke": {10, 6}, "neu": {6, 3}}
	size := func(id string) [2]float64 { return [2]float64{sizes[id][0] / 24, sizes[id][1] / 12} }
	shown := []string{"aufgabe", "timer", "wortwolke"}
	all := append(slices.Clone(shown), "neu")
	for x := 0; x <= 18; x++ {
		for y := 0; y <= 9; y++ {
			l := newLayout()
			_ = l.set("aufgabe", Rect{0, 0, 10.0 / 24, 0.5})
			_ = l.set("timer", Rect{0, 0.5, 10.0 / 24, 0.5})
			_ = l.set("wortwolke", Rect{10.0 / 24, 0, 14.0 / 24, 1})
			before := maps.Clone(l.rects)
			at := [2]float64{float64(x) / 24, float64(y) / 12}
			if err := l.place("neu", shown, size, &at); err != nil {
				t.Fatal(err)
			}
			checkTiles(t, &l, all)
			// Es landet in der Nähe der Stelle, an die es gezogen wurde.
			if d := centerDistance(l.rects["neu"], Rect{at[0], at[1], size("neu")[0], size("neu")[1]}); d > 0.35 {
				t.Errorf("nach %d/%d gezogen, liegt bei %v (Abstand %.2f)", x, y, l.rects["neu"], d)
			}
			l.remove(shown)
			for id, r := range before {
				if l.rects[id] != r {
					t.Fatalf("%s nicht zurück: %v statt %v", id, l.rects[id], r)
				}
			}
		}
	}

	// Freie Stelle: liegt genau dort, nichts bewegt sich.
	l := newLayout()
	_ = l.set("timer", Rect{0, 0, 0.25, 0.5})
	if err := l.place("neu", []string{"timer"}, size, &[2]float64{0.5, 0.5}); err != nil {
		t.Fatal(err)
	}
	if want := (Rect{0.5, 0.5, 0.25, 0.25}); l.rects["neu"] != want || l.rects["timer"] != (Rect{0, 0, 0.25, 0.5}) {
		t.Fatalf("frei abgelegt: %v", l.rects)
	}
}

func TestLayoutLaterToolStaysFree(t *testing.T) {
	l := newLayout()
	size := sameSize([2]float64{5.0 / 24, 4.0 / 12})
	if err := l.set("gross", Rect{0, 0, 1, 1}); err != nil {
		t.Fatal(err)
	}
	if err := l.place("a", []string{"gross"}, size, nil); err != nil {
		t.Fatal(err)
	}
	if err := l.place("b", []string{"gross", "a"}, size, nil); err != nil {
		t.Fatal(err)
	}
	checkTiles(t, &l, []string{"gross", "a", "b"})
	// b liegt im Platz, der für a entstanden ist: gross darf es nicht zudecken.
	l.remove([]string{"gross", "b"})
	checkTiles(t, &l, []string{"gross", "b"})
	l.remove([]string{"gross"})
	if l.rects["gross"] != (Rect{0, 0, 1, 1}) {
		t.Fatalf("nicht zurück: %v", l.rects["gross"])
	}
}
