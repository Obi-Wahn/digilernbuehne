package bild

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	board   = tools.Actor{Role: tools.RoleBoard}
	student = tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Kim"}
)

func pic(t *testing.T, w int) []byte {
	t.Helper()
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, 2)))
	return b.Bytes()
}

func act(t *testing.T, in *instance, action string, data any) error {
	t.Helper()
	b, _ := json.Marshal(data)
	return in.Handle(teacher, action, b)
}

func TestUploadAndShow(t *testing.T) {
	in := Tool{}.New().(*instance)
	if err := in.Upload([]byte("kein Bild")); err == nil {
		t.Fatal("ungültige Datei angenommen")
	}
	for w := 1; w <= 3; w++ {
		if err := in.Upload(pic(t, w)); err != nil {
			t.Fatal(err)
		}
	}
	a, b, c := in.images[0].id, in.images[1].id, in.images[2].id
	if in.current != c || a == b || len(a) != 32 {
		t.Fatalf("neues Bild nicht gezeigt oder IDs schlecht: %v", in.current)
	}
	if v := in.View(board).(map[string]any); v["current"] != c || v["images"] != nil {
		t.Fatalf("Tafel: %v", v)
	}
	if v := in.View(student).(map[string]any); v["current"] != c || v["images"] != nil {
		t.Fatalf("Schüler: %v", v)
	}
	if err := act(t, in, "show", map[string]any{"id": a}); err != nil || in.current != a {
		t.Fatalf("zeigen: %v", err)
	}
	act(t, in, "step", map[string]any{"dir": -1})
	if in.current != c {
		t.Fatal("zurückblättern vom ersten Bild sollte zum letzten springen")
	}
	act(t, in, "remove", map[string]any{"id": c})
	if in.current != b || len(in.images) != 2 {
		t.Fatalf("nach dem Löschen: %v", in.current)
	}
	if _, _, ok := in.File(c); ok {
		t.Fatal("gelöschtes Bild noch abrufbar")
	}
	if data, mime, ok := in.File(a); !ok || mime != "image/png" || len(data) == 0 {
		t.Fatal("Bild nicht abrufbar")
	}
	if err := act(t, in, "fit", map[string]any{"fit": "quer"}); err == nil {
		t.Fatal("unbekannte Darstellung angenommen")
	}
	if err := act(t, in, "fit", map[string]any{"fit": FitCover}); err != nil || in.fit != FitCover {
		t.Fatal(err)
	}
	if err := in.Handle(student, "show", json.RawMessage(`{"id":"`+a+`"}`)); err != tools.ErrForbidden {
		t.Fatal("Schüler darf Bilder wechseln")
	}
	act(t, in, "hide", nil)
	if v := in.View(board).(map[string]any); v["current"] != "" {
		t.Fatal("ausgeblendet, aber noch sichtbar")
	}
	act(t, in, "clear", nil)
	if len(in.images) != 0 {
		t.Fatal("nicht geleert")
	}
}

func TestLimits(t *testing.T) {
	in := Tool{}.New().(*instance)
	for range maxImages {
		if err := in.Upload(pic(t, 1)); err != nil {
			t.Fatal(err)
		}
	}
	if err := in.Upload(pic(t, 1)); err == nil {
		t.Fatal("zu viele Bilder angenommen")
	}
}
