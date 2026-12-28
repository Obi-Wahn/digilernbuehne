package whiteboard

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestLaserIsPassedOnButNotKept(t *testing.T) {
	in := Tool{}.New().(*instance)
	for _, d := range []string{
		`{"id":"p","kind":"punkt","pts":[100,200]}`,
		`{"id":"s","kind":"strich","from":0,"pts":[100,200,300,400]}`,
		`{"id":"s","kind":"strich","from":2,"end":true}`,
		`{"id":"p","kind":"punkt","off":true}`,
	} {
		m, ok := stream(t, in, teacher, "laser", d).All.(map[string]any)
		if !ok || m["op"] != "laser" || m["page"] != in.cur().id {
			t.Fatalf("%s: nicht weitergereicht: %v", d, m)
		}
	}
	if pg := in.cur(); len(pg.strokes) != 0 || len(pg.undo) != 0 || in.points != 0 {
		t.Fatal("der Laser darf keine Spuren in der Zeichnung hinterlassen")
	}
}

func TestLaserKeepsRedo(t *testing.T) {
	in := Tool{}.New().(*instance)
	stream(t, in, teacher, "begin", `{"id":"a","kind":"stift","color":"rot","size":40,"pts":[10,20,50]}`)
	stream(t, in, teacher, "undo", `{}`)
	stream(t, in, teacher, "laser", `{"id":"p","kind":"punkt","pts":[1,2]}`)
	stream(t, in, teacher, "redo", `{}`)
	if len(in.cur().strokes) != 1 {
		t.Fatal("Wiederholen geht nach dem Laser nicht mehr")
	}
}

func TestLaserChecks(t *testing.T) {
	in := Tool{}.New().(*instance)
	m := stream(t, in, teacher, "laser", `{"id":"p","kind":"punkt","pts":[-5,999999]}`).All.(map[string]any)
	if got := m["pts"].([]int); !slices.Equal(got, []int{0, maxCoord}) {
		t.Fatalf("nicht begrenzt: %v", got)
	}
	long, _ := json.Marshal(map[string]any{"id": "s", "kind": "strich", "pts": make([]int, maxLaserValues+2)})
	for _, d := range []string{
		`{"id":"a b","kind":"punkt","pts":[1,2]}`,
		`{"id":"a","kind":"stift","pts":[1,2]}`,
		`{"id":"a","kind":"strich","pts":[1,2,3]}`,
		`{"id":"a","kind":"strich","from":-1,"pts":[1,2]}`,
		string(long),
	} {
		if _, _, err := in.Stream(teacher, "laser", json.RawMessage(d)); err == nil {
			t.Errorf("%.60s: Fehler erwartet", d)
		}
	}
	if _, _, err := in.Stream(student, "laser", json.RawMessage(`{"id":"a","kind":"punkt","pts":[1,2]}`)); !errors.Is(err, tools.ErrForbidden) {
		t.Errorf("Schüler dürfen nicht zeigen: %v", err)
	}
}
