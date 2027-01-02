package whiteboard

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	eule  = tools.Actor{Role: tools.RoleTeacher, Account: 1, Name: "Eule", ClientID: "pc"}
	fuchs = tools.Actor{Role: tools.RoleTeacher, Account: 2, Name: "Fuchs", ClientID: "tablet"}
)

func draw(t *testing.T, in *instance, a tools.Actor, id string) {
	t.Helper()
	stream(t, in, a, "begin", `{"id":"`+id+`","kind":"stift","color":"rot","size":40,"pts":[10,20,50]}`)
	stream(t, in, a, "end", `{"id":"`+id+`"}`)
}

func wantIDs(t *testing.T, in *instance, ids ...string) {
	t.Helper()
	if got := strokeIDs(in); !slices.Equal(got, ids) {
		t.Fatalf("Striche %v, erwartet %v", got, ids)
	}
}

func TestUndoOnlyOwnSteps(t *testing.T) {
	in := Tool{}.New().(*instance)
	draw(t, in, eule, "a")
	draw(t, in, fuchs, "b")
	stream(t, in, eule, "undo", ``)
	wantIDs(t, in, "b")
	stream(t, in, eule, "undo", ``) // nichts Eigenes mehr
	wantIDs(t, in, "b")
	// Zeichnet Fuchs weiter, bleibt Eules Wiederholen möglich.
	draw(t, in, fuchs, "c")
	tablet := eule
	tablet.ClientID = "anderes"
	stream(t, in, tablet, "redo", ``)
	if got := strokeIDs(in); len(got) != 3 {
		t.Fatalf("Wiederholen von anderem Gerät: %v", got)
	}
	stream(t, in, tablet, "undo", ``)
	wantIDs(t, in, "b", "c")
}

func TestUndoKeepsChangedByOther(t *testing.T) {
	in := Tool{}.New().(*instance)
	draw(t, in, eule, "a")
	draw(t, in, eule, "b")
	move := func(a tools.Actor, id, group string, x int) {
		stream(t, in, a, "move", `{"group":"`+group+`","items":[{"id":"`+id+`","x":`+jsonInt(x)+`,"y":20}]}`)
	}
	move(fuchs, "b", "g1", 500)
	// Fuchs hat b verschoben: Eules Strich bleibt stehen, mit Hinweis.
	if _, _, err := in.Stream(eule, "undo", nil); !errors.Is(err, errChanged) {
		t.Fatalf("Hinweis erwartet, war %v", err)
	}
	wantIDs(t, in, "a", "b")
	stream(t, in, eule, "undo", ``)
	wantIDs(t, in, "b")
	// Fuchs nimmt nur das eigene Verschieben zurück.
	stream(t, in, fuchs, "undo", ``)
	if x := in.cur().strokes[0].Pts[0]; x != 10 {
		t.Fatalf("Lage %d", x)
	}
}

func TestUndoPartlyChanged(t *testing.T) {
	in := Tool{}.New().(*instance)
	draw(t, in, eule, "a")
	draw(t, in, eule, "b")
	stream(t, in, eule, "move", `{"group":"g1","items":[{"id":"a","x":100,"y":20},{"id":"b","x":100,"y":20}]}`)
	stream(t, in, fuchs, "move", `{"group":"g2","items":[{"id":"b","x":900,"y":20}]}`)
	out, _, err := in.Stream(eule, "undo", nil)
	if !errors.Is(err, errChanged) || out.All == nil {
		t.Fatalf("Teil zurück und Hinweis erwartet: %v %v", out.All, err)
	}
	if a, b := in.cur().strokes[0].Pts[0], in.cur().strokes[1].Pts[0]; a != 10 || b != 900 {
		t.Fatalf("Lagen %d %d", a, b)
	}
}

func TestUndoSkipsErasedByOther(t *testing.T) {
	in := Tool{}.New().(*instance)
	draw(t, in, eule, "a")
	draw(t, in, eule, "b")
	stream(t, in, fuchs, "erase", `{"ids":["b"]}`)
	stream(t, in, eule, "undo", ``) // b ist schon weg, also a
	wantIDs(t, in)
	stream(t, in, fuchs, "undo", ``)
	wantIDs(t, in, "b")
}

// Auch mit gemeinsamer PIN verschwindet kein Strich, der gerade entsteht.
func TestUndoSparesStrokeInProgress(t *testing.T) {
	in := Tool{}.New().(*instance)
	pc, tablet := teacher, teacher
	pc.ClientID, tablet.ClientID = "pc", "tablet"
	draw(t, in, tablet, "alt")
	stream(t, in, pc, "begin", `{"id":"neu","kind":"stift","color":"rot","size":40,"pts":[10,20,50]}`)
	stream(t, in, tablet, "undo", ``)
	wantIDs(t, in, "neu")
	stream(t, in, pc, "points", `{"id":"neu","from":1,"pts":[30,40,60]}`)
	stream(t, in, pc, "end", `{"id":"neu"}`)
	stream(t, in, tablet, "undo", ``) // fertig: gemeinsamer Verlauf wie bisher
	wantIDs(t, in)
}

// Zieht eine Lehrkraft, während die andere zeichnet, bleibt das Ziehen ein Schritt.
func TestMoveStaysOneStep(t *testing.T) {
	in := Tool{}.New().(*instance)
	draw(t, in, eule, "a")
	stream(t, in, eule, "move", `{"group":"g1","live":true,"items":[{"id":"a","x":100,"y":20}]}`)
	draw(t, in, fuchs, "b")
	stream(t, in, eule, "move", `{"group":"g1","items":[{"id":"a","x":200,"y":20}]}`)
	stream(t, in, eule, "undo", ``)
	if x := in.cur().strokes[0].Pts[0]; x != 10 {
		t.Fatalf("Lage %d", x)
	}
}

func jsonInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func typed(t *testing.T, in *instance, a tools.Actor, group, text string, live bool) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"id": "t", "group": group, "live": live, "text": text, "color": "rot",
		"size": 100, "pts": []int{10, 20, 0, 500, 200, 0}, "lines": []string{text}, "widths": []int{400}})
	stream(t, in, a, "text", string(b))
}

func wantText(t *testing.T, in *instance, want string) {
	t.Helper()
	got := ""
	if i := in.cur().find("t"); i >= 0 {
		got = in.cur().strokes[i].Text
	}
	if got != want {
		t.Fatalf("Text %q, erwartet %q", got, want)
	}
}

func TestUndoTextPerPerson(t *testing.T) {
	in := Tool{}.New().(*instance)
	typed(t, in, eule, "g1", "Hallo", true)
	// Fuchs arbeitet derweil woanders: Das Tippen bleibt ein Schritt.
	draw(t, in, fuchs, "b")
	typed(t, in, eule, "g1", "Hallo Welt", false)
	stream(t, in, eule, "undo", ``)
	wantText(t, in, "")
	stream(t, in, eule, "redo", ``)
	wantText(t, in, "Hallo Welt")
	// Beide ändern denselben Text, Eule zuletzt.
	typed(t, in, fuchs, "g2", "Hallo Tafel", true)
	typed(t, in, eule, "g1", "Guten Tag", false)
	if _, _, err := in.Stream(fuchs, "undo", nil); !errors.Is(err, errChanged) {
		t.Fatalf("Hinweis erwartet, war %v", err)
	}
	wantText(t, in, "Guten Tag")
	stream(t, in, eule, "undo", ``)
	wantText(t, in, "Hallo Tafel")
}

// Auch mit gemeinsamer PIN verschwindet kein Text, der gerade getippt wird.
func TestUndoSparesTextInProgress(t *testing.T) {
	in := Tool{}.New().(*instance)
	pc, tablet := teacher, teacher
	pc.ClientID, tablet.ClientID = "pc", "tablet"
	typed(t, in, pc, "g1", "Hal", true)
	stream(t, in, tablet, "undo", ``)
	wantText(t, in, "Hal")
	typed(t, in, pc, "g1", "Hallo", false)
	stream(t, in, tablet, "undo", ``)
	wantText(t, in, "")
}
