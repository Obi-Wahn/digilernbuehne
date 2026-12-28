package main

import (
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/demo"
	"github.com/obi-wahn/digilernbuehne/internal/room"
)

// Die Demo-Tafel muss sich mit allen Werkzeugen des Programms ohne Hinweis
// ausfüllen lassen, auch wenn sich Vorlagen oder Werkzeuge ändern.
func TestDemoTafel(t *testing.T) {
	hub := room.NewHub(registry(nil))
	rm, hints := demo.Start(hub)
	if rm == nil || len(hints) > 0 {
		t.Fatal(rm, hints)
	}
	defer hub.End(rm.Code)
	_, f, err := rm.Flow()
	if err != nil {
		t.Fatal(err)
	}
	gezeigt := map[string]bool{}
	for _, p := range f.Phases {
		for _, id := range p.Template.Shown {
			gezeigt[id] = true
		}
	}
	for _, info := range registry(nil).Infos() {
		// Die Schul-Apps brauchen eine Zentrale.
		if !gezeigt[info.ID] && info.ID != "schulapps" {
			t.Errorf("%s kommt in der Demo nicht vor", info.Name)
		}
	}
}
