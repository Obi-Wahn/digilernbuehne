package whiteboard

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func element(t *testing.T, in *instance, ref string) {
	t.Helper()
	if err := in.Upload(tools.Upload{Data: pic(4), Kind: tools.KindElement, Name: ref}); err != nil {
		t.Fatal(err)
	}
}

func withPicture(t *testing.T) *instance {
	t.Helper()
	in := twoStrokes(t)
	element(t, in, "r1")
	stream(t, in, teacher, "image", `{"id":"p","ref":"r1","pts":[1000,1000,0,3000,2000,0]}`)
	return in
}

func TestPicturePlaced(t *testing.T) {
	in := twoStrokes(t)
	element(t, in, "r1")
	if len(in.pages) != 1 || in.cur().bg != nil || len(in.cur().strokes) != 2 {
		t.Fatal("Hochladen allein hat die Seite geändert")
	}
	if _, _, err := in.Stream(teacher, "image", []byte(`{"id":"p","ref":"falsch","pts":[0,0,0,500,500,0]}`)); err == nil {
		t.Fatal("fremde Kennung angenommen")
	}
	if _, _, err := in.Stream(student, "image", []byte(`{"id":"p","ref":"r1","pts":[0,0,0,500,500,0]}`)); err == nil {
		t.Fatal("Schüler darf einfügen")
	}
	out := stream(t, in, teacher, "image", `{"id":"p","ref":"r1","pts":[1000,1000,0,3000,2000,0]}`)
	b, _ := json.Marshal(out.All)
	s := in.cur().strokes[2]
	if !strings.Contains(string(b), `"op":"add"`) || !strings.Contains(string(b), `"image":"`+s.Image+`"`) {
		t.Fatalf("Nachricht %s", b)
	}
	if f, ok := in.File(s.Image); !ok || f.Mime != "image/png" {
		t.Fatal("Bild nicht abrufbar")
	}
	if _, ok := in.File(""); ok {
		t.Fatal("leerer Name liefert eine Datei")
	}
	if _, _, err := in.Stream(teacher, "image", []byte(`{"id":"p2","ref":"r1","pts":[0,0,0,500,500,0]}`)); err == nil {
		t.Fatal("Bild zweimal abgelegt")
	}
	for _, a := range []string{"points", "shape"} {
		if _, _, err := in.Stream(teacher, a, []byte(`{"id":"p","from":2,"pts":[1,1,1,2,2,2]}`)); err == nil {
			t.Fatalf("%s ändert ein Bild", a)
		}
	}
	if _, _, err := in.Stream(teacher, "begin", []byte(`{"id":"x","kind":"bild","color":"fg","size":50,"pts":[1,1,1]}`)); err == nil {
		t.Fatal("Bild ohne Datei angenommen")
	}
}

func TestPictureMoveAndResize(t *testing.T) {
	in := withPicture(t)
	stream(t, in, teacher, "move", `{"group":"g1","items":[{"id":"p","x":2000,"y":500},{"id":"a","x":0,"y":200}]}`)
	if got := pts(in, "p"); !slices.Equal(got, []int{2000, 500, 0, 4000, 1500, 0}) {
		t.Fatalf("verschoben: %v", got)
	}
	for _, w := range []int{2500, 3001, 5000} {
		b, _ := json.Marshal(map[string]any{"group": "g2", "live": w != 5000, "items": []position{{ID: "p", X: 2000, Y: 500, W: w}}})
		stream(t, in, teacher, "move", string(b))
	}
	big := []int{2000, 500, 0, 7000, 3000, 0}
	if got := pts(in, "p"); !slices.Equal(got, big) {
		t.Fatalf("vergrößert: %v", got)
	}
	stream(t, in, teacher, "undo", "")
	if got := pts(in, "p"); !slices.Equal(got, []int{2000, 500, 0, 4000, 1500, 0}) {
		t.Fatalf("Größe rückgängig: %v", got)
	}
	stream(t, in, teacher, "redo", "")
	if got := pts(in, "p"); !slices.Equal(got, big) {
		t.Fatalf("Größe wiederholt: %v", got)
	}
	// Grenzen: nie kleiner als erlaubt, nie über die Koordinaten hinaus.
	stream(t, in, teacher, "move", `{"group":"g3","items":[{"id":"p","x":0,"y":0,"w":-5}]}`)
	if got := pts(in, "p"); got[3] != 2*minPicture || got[4] != minPicture {
		t.Fatalf("zu klein: %v", got)
	}
	stream(t, in, teacher, "move", `{"group":"g4","items":[{"id":"p","x":900,"y":900,"w":9999999}]}`)
	if got := pts(in, "p"); got[0] != 0 || got[3] != maxCoord || got[4] > maxCoord {
		t.Fatalf("zu groß: %v", got)
	}
}

func TestPictureMemory(t *testing.T) {
	in := withPicture(t)
	name, size := in.cur().strokes[2].Image, in.Size()
	stream(t, in, teacher, "erase", `{"ids":["p"]}`)
	if in.Size() != size {
		t.Fatal("gelöschtes Bild fehlt für Rückgängig")
	}
	stream(t, in, teacher, "undo", "")
	if _, ok := in.File(name); !ok || pts(in, "p") == nil {
		t.Fatal("Bild kommt nicht zurück")
	}
	in.Trim()
	if len(in.cur().undo) == 0 {
		t.Fatal("Verlauf ohne Not geleert")
	}
	stream(t, in, teacher, "clear", "")
	in.Trim()
	if in.Size() != 0 || len(in.cur().undo) != 0 {
		t.Fatalf("Speicher nicht frei: %d", in.Size())
	}
	if _, ok := in.File(name); ok {
		t.Fatal("freigegebenes Bild noch abrufbar")
	}
	in = withPicture(t)
	handle(t, in, "removePage", `{}`)
	if in.Size() != 0 || in.points != 0 {
		t.Fatal("entfernte Seite belegt noch Speicher")
	}
}

func TestPictureLimitPerPage(t *testing.T) {
	in := Tool{}.New().(*instance)
	for i := range maxPictures + 1 {
		id := string(rune('A' + i))
		if i >= 26 {
			id = "x" + string(rune('A'+i-26))
		}
		element(t, in, "r")
		_, _, err := in.Stream(teacher, "image", []byte(`{"id":"`+id+`","ref":"r","pts":[0,0,0,500,500,0]}`))
		if (err != nil) != (i == maxPictures) {
			t.Fatalf("Bild %d: %v", i+1, err)
		}
	}
}

func TestPictureNotInTemplate(t *testing.T) {
	in := withPicture(t)
	v := in.Template().(vorlage)
	if len(v.Strokes) != 2 {
		t.Fatalf("%d Striche in der Vorlage", len(v.Strokes))
	}
	b, _ := json.Marshal(v)
	if err := (Tool{}.New().(*instance)).ApplyTemplate(b); err != nil {
		t.Fatal(err)
	}
}
