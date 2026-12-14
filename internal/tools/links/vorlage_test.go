package links

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestTemplate(t *testing.T) {
	src := Tool{}.New().(*instance)
	src.Handle(tools.Teacher, "add", json.RawMessage(`{"title":"Wörterbuch","url":"example.org"}`))
	src.Handle(tools.Teacher, "add", json.RawMessage(`{"title":"Lernplattform","url":"https://lernen.example"}`))
	src.Handle(tools.Teacher, "visible", json.RawMessage(`{"id":1,"on":false}`))
	src.Handle(tools.Teacher, "focus", json.RawMessage(`{"id":2}`))
	src.Handle(tools.Teacher, "style", json.RawMessage(`{"style":"einzeln"}`))
	b, _ := json.Marshal(src.Template())

	dst := Tool{}.New().(*instance)
	if err := dst.ApplyTemplate(b); err != nil {
		t.Fatal(err)
	}
	if len(dst.links) != 2 || dst.links[0].visible || dst.links[0].url != "https://example.org" ||
		dst.focus != dst.links[1].id || dst.style != src.style {
		t.Fatalf("%+v %+v", dst, dst.links[0])
	}
	if err := (Tool{}.New()).(*instance).ApplyTemplate(json.RawMessage(`{"links":[{"title":"x","url":"javascript:alert(1)"}]}`)); err == nil {
		t.Fatal("javascript: sollte abgelehnt werden")
	}
}
