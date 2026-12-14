package room

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// liveTool reicht "draw" live weiter und beantwortet "sync" nur dem Absender.
type liveTool struct{}

func (liveTool) Info() tools.Info {
	return tools.Info{ID: "live", Name: "Live", StudentView: true}
}
func (liveTool) New() tools.Instance { return &liveInstance{} }

type liveInstance struct{ n int }

func (l *liveInstance) Stream(a tools.Actor, action string, _ json.RawMessage) (tools.Live, bool, error) {
	switch action {
	case "draw":
		if a.Role != tools.RoleTeacher {
			return tools.Live{}, true, tools.ErrForbidden
		}
		l.n++
		return tools.Live{All: map[string]int{"n": l.n}}, true, nil
	case "sync":
		return tools.Live{Sender: map[string]int{"all": l.n}}, true, nil
	}
	return tools.Live{}, false, nil
}
func (l *liveInstance) Handle(tools.Actor, string, json.RawMessage) error { return nil }
func (l *liveInstance) View(tools.Actor) any                              { return map[string]int{"n": l.n} }
func (l *liveInstance) Leave(string)                                      {}

func TestLiveActions(t *testing.T) {
	hub := NewHub(tools.NewRegistry(liveTool{}))
	r := hub.Create()
	board := &fakeClient{actor: tools.Actor{Role: tools.RoleBoard, ClientID: "board"}}
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "teacher"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Fuchs"}}
	r.Join(board)
	r.Join(teacher)
	r.Join(student)

	// Nicht auf der Tafel: nur die Lehrkraft bekommt die Live-Nachricht.
	nb, ns := board.count(), student.count()
	r.Handle(teacher, act("live", "draw", ""))
	if m := teacher.last(t); m["type"] != "live" || m["tool"] != "live" || m["data"].(map[string]any)["n"] != float64(1) {
		t.Fatalf("Lehrkraft: %v", m)
	}
	if board.count() != nb || student.count() != ns {
		t.Fatal("Live-Nachricht an Geräte, die das Werkzeug nicht sehen")
	}

	// Auf der Tafel: alle bekommen sie, aber keinen vollständigen Zustand.
	r.Handle(teacher, act("", "show", `{"tool":"live"}`))
	nb, ns, nt := board.count(), student.count(), teacher.count()
	r.Handle(teacher, act("live", "draw", ""))
	for name, c := range map[string]*fakeClient{"Tafel": board, "Schüler": student} {
		if m := c.last(t); m["type"] != "live" {
			t.Fatalf("%s: %v", name, m)
		}
	}
	if board.count() != nb+1 || student.count() != ns+1 || teacher.count() != nt+1 {
		t.Fatal("es sollte genau eine Nachricht pro Gerät sein")
	}

	// Schüler dürfen nicht zeichnen, aber den Stand holen; die Antwort geht nur an sie.
	r.Handle(student, act("live", "draw", ""))
	if m := student.last(t); m["type"] != "error" {
		t.Fatalf("Schüler zeichnet: %v", m)
	}
	nb = board.count()
	r.Handle(student, act("live", "sync", ""))
	if m := student.last(t); m["type"] != "live" || m["data"].(map[string]any)["all"] != float64(2) {
		t.Fatalf("sync: %v", m)
	}
	if board.count() != nb {
		t.Fatal("sync-Antwort ging an andere Geräte")
	}

	// Nach dem Abnehmen darf die Tafel nichts mehr holen.
	r.Handle(teacher, act("", "hide", `{"tool":"live"}`))
	r.Handle(board, act("live", "sync", ""))
	if m := board.last(t); m["type"] != "error" {
		t.Fatalf("Tafel nach hide: %v", m)
	}
}
