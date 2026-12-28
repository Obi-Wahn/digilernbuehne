package room

import (
	"maps"
	"slices"
	"testing"
)

func TestClearAndUndo(t *testing.T) {
	f := newFlowRoom(t)
	do := func(action, data string) { f.r.Handle(f.teacher, act("", action, data)) }
	do("show", `{"tool":"wortwolke"}`)
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"bleibt"}`))
	do("show", `{"tool":"timer"}`)
	do("move", `{"tool":"timer","x":0.5,"y":0.5,"w":0.25,"h":0.25}`)
	shown, rects := slices.Clone(f.r.shown), maps.Clone(f.r.layout.rects)

	do("clear", ``)
	if len(f.r.shown) != 0 {
		t.Fatalf("Tafel nicht leer: %v", f.r.shown)
	}
	if f.tool("wortwolke")["prompt"] != "bleibt" {
		t.Fatal("Inhalt beim Leeren verloren")
	}
	do("clear", ``) // Doppelklick
	do("unclear", ``)
	if !slices.Equal(f.r.shown, shown) || !maps.Equal(f.r.layout.rects, rects) {
		t.Fatalf("nicht wie vorher: %v %v", f.r.shown, f.r.layout.rects)
	}
	do("unclear", ``)
	if msg := f.teacher.last(t); msg["type"] != "error" {
		t.Fatalf("zweites Zurücknehmen: Fehler erwartet, war %v", msg["type"])
	}
}

func TestClearOnlyTeacher(t *testing.T) {
	f := newFlowRoom(t)
	f.r.Handle(f.teacher, act("", "show", `{"tool":"timer"}`))
	f.r.Handle(f.student, act("", "clear", ``))
	if len(f.r.shown) != 1 {
		t.Fatal("Schüler darf die Tafel nicht leeren")
	}
}

func TestUnclearKeepsNewTools(t *testing.T) {
	size := sameSize([2]float64{6.0 / 24, 4.0 / 12})
	l, shown := fullStage(t, DefaultGrid)
	l.clear(shown)
	if err := l.place("neu", nil, size, nil); err != nil {
		t.Fatal(err)
	}
	back, err := l.unclear([]string{"neu"}, size)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(back, append(slices.Clone(shown), "neu")) {
		t.Fatalf("falsche Werkzeuge: %v", back)
	}
	checkTiles(t, l, back)
}
