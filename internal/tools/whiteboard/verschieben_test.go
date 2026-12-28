package whiteboard

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func pts(in *instance, id string) []int {
	i := in.cur().find(id)
	if i < 0 {
		return nil
	}
	return in.cur().strokes[i].Pts
}

func twoStrokes(t *testing.T) *instance {
	t.Helper()
	in := Tool{}.New().(*instance)
	stream(t, in, teacher, "begin", `{"id":"a","kind":"stift","color":"rot","size":40,"pts":[100,200,50,300,150,60]}`)
	stream(t, in, teacher, "begin", `{"id":"b","kind":"marker","color":"gelb","size":80,"pts":[500,600,50]}`)
	return in
}

func TestMoveIsOneStep(t *testing.T) {
	in := twoStrokes(t)
	// Mehrere Schritte desselben Ziehens, einer davon doppelt.
	for _, d := range []int{10, 50, 50} {
		out := stream(t, in, teacher, "move", fmt.Sprintf(`{"group":"g1","live":true,"items":[{"id":"a","x":%d,"y":200},{"id":"b","x":%d,"y":600},{"id":"weg","x":1,"y":1}]}`, 100+d, 500+d))
		if m := out.All.(map[string]any); m["op"] != "move" || m["live"] != true || len(m["items"].([]position)) != 2 {
			t.Fatalf("Nachricht %v", m)
		}
	}
	stream(t, in, teacher, "move", `{"group":"g1","items":[{"id":"a","x":1100,"y":1200},{"id":"b","x":1500,"y":1600}]}`)
	moved := []int{1100, 1200, 50, 1300, 1150, 60}
	if got := pts(in, "a"); !slices.Equal(got, moved) {
		t.Fatalf("verschoben: %v", got)
	}
	if n := len(in.cur().undo); n != 3 { // zwei Striche, ein Verschieben
		t.Fatalf("Verlauf %d", n)
	}
	out := stream(t, in, teacher, "undo", "")
	if out.All.(map[string]any)["op"] != "move" || !slices.Equal(pts(in, "a"), []int{100, 200, 50, 300, 150, 60}) || pts(in, "b")[0] != 500 {
		t.Fatalf("rückgängig: %v %v", out.All, pts(in, "a"))
	}
	stream(t, in, teacher, "redo", "")
	if !slices.Equal(pts(in, "a"), moved) || in.points != 3 {
		t.Fatalf("wiederholt: %v, Punkte %d", pts(in, "a"), in.points)
	}
	// Neues Ziehen ist ein eigener Schritt.
	stream(t, in, teacher, "move", `{"group":"g2","items":[{"id":"a","x":0,"y":1200}]}`)
	if len(in.cur().undo) != 4 {
		t.Fatalf("Verlauf %d", len(in.cur().undo))
	}
}

func TestMoveKeepsShapeAtEdge(t *testing.T) {
	in := twoStrokes(t)
	// Der zweite Punkt liegt 50 höher als der erste und darf nicht über den Rand.
	stream(t, in, teacher, "move", `{"group":"g","items":[{"id":"a","x":999999,"y":-500}]}`)
	if got := pts(in, "a"); !slices.Equal(got, []int{maxCoord - 200, 50, 50, maxCoord, 0, 60}) {
		t.Fatalf("Form nicht erhalten: %v", got)
	}
}

func TestMoveCancelledAndInvalid(t *testing.T) {
	in := twoStrokes(t)
	stream(t, in, teacher, "move", `{"group":"g","live":true,"items":[{"id":"a","x":900,"y":900}]}`)
	stream(t, in, teacher, "move", `{"group":"g","items":[{"id":"a","x":100,"y":200}]}`)
	if len(in.cur().undo) != 2 {
		t.Fatalf("abgebrochenes Ziehen steht im Verlauf: %d", len(in.cur().undo))
	}
	for _, data := range []string{
		`{"items":[{"id":"a","x":1,"y":1}]}`,
		`{"group":"g","items":[]}`,
		`{"group":"g","items":[{"id":"weg","x":1,"y":1}]}`,
		`{"group":"` + strings.Repeat("x", 40) + `","items":[{"id":"a","x":1,"y":1}]}`,
	} {
		if out := stream(t, in, teacher, "move", data); out.All != nil {
			t.Fatalf("%s wurde angenommen", data)
		}
	}
	if len(in.cur().undo) != 2 || pts(in, "a")[0] != 100 {
		t.Fatal("ungültiges Verschieben hat etwas geändert")
	}
	if _, _, err := in.Stream(student, "move", []byte(`{"group":"g","items":[{"id":"a","x":1,"y":1}]}`)); err == nil {
		t.Fatal("Schüler darf verschieben")
	}
}

func TestMoveThenEraseAndUndo(t *testing.T) {
	in := twoStrokes(t)
	stream(t, in, teacher, "move", `{"group":"g","items":[{"id":"a","x":700,"y":800}]}`)
	stream(t, in, teacher, "erase", `{"ids":["a"]}`)
	stream(t, in, teacher, "undo", "")
	if pts(in, "a")[0] != 700 {
		t.Fatalf("nach Löschen und Rückgängig: %v", pts(in, "a"))
	}
	stream(t, in, teacher, "undo", "")
	if pts(in, "a")[0] != 100 {
		t.Fatalf("Verschieben nicht rückgängig: %v", pts(in, "a"))
	}
}
