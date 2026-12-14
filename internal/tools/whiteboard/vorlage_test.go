package whiteboard

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestTemplate(t *testing.T) {
	src := Tool{}.New().(*instance)
	src.Handle(tools.Teacher, "paper", json.RawMessage(`{"paper":"karo"}`))
	src.Stream(tools.Teacher, "begin", json.RawMessage(`{"id":"a1","kind":"stift","color":"rot","size":20,"pts":[1,2,50,3,4,50]}`))
	b, _ := json.Marshal(src.Template())

	dst := Tool{}.New().(*instance)
	if err := dst.ApplyTemplate(b); err != nil {
		t.Fatal(err)
	}
	if dst.paper != "karo" || len(dst.strokes) != 1 || dst.points != 2 || len(dst.undo) != 0 {
		t.Fatalf("%+v", dst)
	}
	bad := Tool{}.New().(*instance)
	if err := bad.ApplyTemplate(json.RawMessage(`{"strokes":[{"id":"x","kind":"pinsel","color":"rot","size":20,"pts":[]}]}`)); err == nil {
		t.Fatal("ungültiger Strich sollte abgelehnt werden")
	}
}
