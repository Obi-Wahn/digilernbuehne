package whiteboard

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func textMsg(group, text string, live bool) string {
	return fmt.Sprintf(`{"id":"t","group":%q,"live":%v,"color":"blau","size":400,"pts":[100,200,50,900,700,50],"text":%q,"lines":[%q],"widths":[800]}`, group, live, text, text)
}

func current(in *instance) string {
	i := in.cur().find("t")
	if i < 0 {
		return ""
	}
	return in.cur().strokes[i].Text
}

func TestTextTypingIsOneStep(t *testing.T) {
	in := twoStrokes(t)
	before := in.points
	for _, s := range []string{"H", "Ha", "Hallo"} {
		out := stream(t, in, teacher, "text", textMsg("g1", s, true)).All.(map[string]any)
		if out["op"] != "text" || out["live"] != true || out["group"] != "g1" || out["stroke"].(*Stroke).Text != s {
			t.Fatalf("Nachricht %v", out)
		}
	}
	stream(t, in, teacher, "text", textMsg("g1", "Hallo", false))
	if current(in) != "Hallo" || len(in.cur().undo) != 3 {
		t.Fatalf("%q, Verlauf %d", current(in), len(in.cur().undo))
	}
	// Ändern ist ein eigener Schritt, Verschieben dazwischen auch.
	stream(t, in, teacher, "move", `{"group":"m","items":[{"id":"t","x":1100,"y":200}]}`)
	stream(t, in, teacher, "text", strings.Replace(textMsg("g2", "Hallo Welt", false), "[100,200,50,900,700,50]", "[1100,200,50,1900,700,50]", 1))
	stream(t, in, teacher, "undo", "")
	if current(in) != "Hallo" || pts(in, "t")[0] != 1100 {
		t.Fatalf("rückgängig: %q %v", current(in), pts(in, "t"))
	}
	stream(t, in, teacher, "undo", "")
	stream(t, in, teacher, "undo", "")
	if current(in) != "" || in.points != before {
		t.Fatalf("Text sollte weg sein: %q, Punkte %d statt %d", current(in), in.points, before)
	}
	for range 3 {
		stream(t, in, teacher, "redo", "")
	}
	if current(in) != "Hallo Welt" || pts(in, "t")[0] != 1100 {
		t.Fatalf("wiederholt: %q %v", current(in), pts(in, "t"))
	}
	// Radieren und zurückholen.
	stream(t, in, teacher, "erase", `{"ids":["t"]}`)
	stream(t, in, teacher, "undo", "")
	if current(in) != "Hallo Welt" {
		t.Fatal("Text sollte wieder da sein")
	}
	stream(t, in, teacher, "clear", "")
	if in.points != 0 {
		t.Fatalf("Punkte %d", in.points)
	}
}

func TestTextCancelledLeavesNoStep(t *testing.T) {
	in := Tool{}.New().(*instance)
	stream(t, in, teacher, "text", textMsg("g1", "Ha", true))
	stream(t, in, teacher, "text", `{"id":"t","group":"g1"}`)
	if current(in) != "" || len(in.cur().undo) != 0 || in.points != 0 {
		t.Fatalf("%q %d %d", current(in), len(in.cur().undo), in.points)
	}
	stream(t, in, teacher, "text", textMsg("g2", "Alt", false))
	stream(t, in, teacher, "text", textMsg("g3", "Neu", true))
	stream(t, in, teacher, "text", textMsg("g3", "Alt", false))
	if current(in) != "Alt" || len(in.cur().undo) != 1 {
		t.Fatalf("%q, Verlauf %d", current(in), len(in.cur().undo))
	}
	// Ganz geleerter Text verschwindet und kommt mit Rückgängig wieder.
	stream(t, in, teacher, "text", `{"id":"t","group":"g4","text":"  \n"}`)
	if current(in) != "" {
		t.Fatal("leerer Text sollte verschwinden")
	}
	stream(t, in, teacher, "undo", "")
	if current(in) != "Alt" {
		t.Fatal("Text sollte wieder da sein")
	}
}

func TestTextChecks(t *testing.T) {
	in := twoStrokes(t)
	ok := textMsg("g", "Hallo", false)
	for name, msg := range map[string]string{
		"Farbe":           strings.Replace(ok, "blau", "url(x)", 1),
		"Größe":           strings.Replace(ok, `"size":400`, `"size":9`, 1),
		"Zeilen anders":   strings.Replace(ok, `"lines":["Hallo"]`, `"lines":["Hölle"]`, 1),
		"Breiten fehlen":  strings.Replace(ok, `"widths":[800]`, `"widths":[]`, 1),
		"Steuerzeichen":   textMsg("g", "a\u0007b", false),
		"zu lang":         textMsg("g", strings.Repeat("ä", maxText+1), false),
		"verdrehte Ecken": strings.Replace(ok, "[100,200,50,900,700,50]", "[900,200,50,100,700,50]", 1),
		"Strich":          strings.Replace(ok, `"id":"t"`, `"id":"a"`, 1),
		"ohne Gruppe":     strings.Replace(ok, `"group":"g"`, `"group":""`, 1),
	} {
		if _, _, err := in.Stream(teacher, "text", json.RawMessage(msg)); err == nil {
			t.Errorf("%s: sollte abgelehnt werden", name)
		}
	}
	if _, _, err := in.Stream(tools.Actor{Role: tools.RoleStudent}, "text", json.RawMessage(ok)); err == nil {
		t.Error("Schüler dürfen nicht tippen")
	}
	stream(t, in, teacher, "text", ok)
	if _, _, err := in.Stream(teacher, "points", json.RawMessage(`{"id":"t","from":2,"pts":[1,1,1]}`)); err == nil {
		t.Error("Text nimmt keine Punkte an")
	}
}

func TestTextInTemplate(t *testing.T) {
	src := Tool{}.New().(*instance)
	stream(t, src, teacher, "text", `{"id":"t","group":"g","color":"rot","size":300,"wrap":900,"pts":[0,0,50,800,750,50],"text":"eins zwei","lines":["eins","zwei"],"widths":[700,800]}`)
	b, _ := json.Marshal(src.Template())
	dst := Tool{}.New().(*instance)
	if err := dst.ApplyTemplate(b); err != nil {
		t.Fatal(err)
	}
	if len(dst.cur().strokes) != 1 || !dst.cur().strokes[0].same(src.cur().strokes[0]) || len(dst.cur().undo) != 0 || dst.points != src.points {
		t.Fatalf("%+v", dst.cur().strokes)
	}
}
