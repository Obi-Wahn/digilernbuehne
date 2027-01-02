package main

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/mitgeliefert"
	"github.com/obi-wahn/digilernbuehne/internal/room"
)

// Die mitgelieferten Vorlagen müssen mit allen Werkzeugen des Programms ohne
// Hinweis laden und genau so auf der Tafel liegen, wie sie gemeint sind.
func TestMitgelieferteVorlagen(t *testing.T) {
	hub := room.NewHub(registry(nil))
	check := func(name string, tm room.Template) {
		r := hub.Create()
		hints, err := r.ApplyTemplate(tm, false)
		if err != nil || len(hints) > 0 {
			t.Errorf("%s: %v %v", name, hints, err)
		}
		got, _ := r.Template()
		if len(got.Shown) != len(tm.Shown) || len(tm.Shown) == 0 {
			t.Errorf("%s: zeigt %v statt %v", name, got.Shown, tm.Shown)
		}
		for i, a := range tm.Shown {
			ra, ok := tm.Rects[a]
			if !ok || got.Rects[a] != ra {
				t.Errorf("%s: %s liegt auf %v statt %v", name, a, got.Rects[a], ra)
			}
			for _, b := range tm.Shown[:i] {
				rb := tm.Rects[b]
				if ra.X+0.001 < rb.X+rb.W && rb.X+0.001 < ra.X+ra.W && ra.Y+0.001 < rb.Y+rb.H && rb.Y+0.001 < ra.Y+ra.H {
					t.Errorf("%s: %s überdeckt %s", name, a, b)
				}
			}
		}
	}
	list := mitgeliefert.Templates()
	if len(list) != 17 {
		t.Errorf("%d Vorlagen", len(list))
	}
	namen := map[string]bool{}
	for _, e := range list {
		if e.Area == "" || namen[e.Name] {
			t.Errorf("%s: kein Bereich oder Name doppelt", e.Name)
		}
		namen[e.Name] = true
		var tm room.Template
		if err := json.Unmarshal(e.Data, &tm); err != nil || e.ID >= 0 || e.Name == "" {
			t.Fatal(e.ID, e.Name, err)
		}
		check(e.Name, tm)
	}
	for _, e := range mitgeliefert.Flows() {
		var f room.Flow
		if err := json.Unmarshal(e.Data, &f); err != nil {
			t.Fatal(err)
		}
		if err := f.Check(); err != nil || e.ID >= 0 {
			t.Fatal(e.Name, err)
		}
	}
}
