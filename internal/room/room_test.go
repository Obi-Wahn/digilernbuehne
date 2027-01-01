package room

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"sync"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
)

type fakeClient struct {
	actor tools.Actor
	mu    sync.Mutex
	msgs  [][]byte
}

func (f *fakeClient) Actor() tools.Actor { return f.actor }
func (f *fakeClient) Send(b []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, b)
}
func (f *fakeClient) End(b []byte) { f.Send(b) }

func (f *fakeClient) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.msgs)
}

func (f *fakeClient) last(t *testing.T) map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var m map[string]any
	if err := json.Unmarshal(f.msgs[len(f.msgs)-1], &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func act(tool, action, data string) Message {
	m := Message{Type: "action", Tool: tool, Action: action}
	if data != "" {
		m.Data = json.RawMessage(data)
	}
	return m
}

func TestVisibilityAndPermissions(t *testing.T) {
	hub := NewHub(tools.NewRegistry(timer.Tool{}, meldungen.Tool{}))
	r := hub.Create()
	if len(r.Code) != CodeLength {
		t.Fatalf("Code %q", r.Code)
	}
	if got, ok := hub.Get(" " + strings.ToLower(r.Code)); !ok || got != r {
		t.Fatal("Raum sollte unabhängig von Groß-/Kleinschreibung gefunden werden")
	}

	board := &fakeClient{actor: tools.Actor{Role: tools.RoleBoard, ClientID: "board"}}
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "teacher"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Anna"}}
	r.Join(board)
	r.Join(teacher)
	r.Join(student)

	// Vor der Freigabe sehen Tafel und Schüler keine Werkzeuge.
	if tl := board.last(t)["tools"].(map[string]any); len(tl) != 0 {
		t.Fatalf("Tafel sieht Werkzeuge vor Freigabe: %v", tl)
	}
	// Die Lehrkraft sieht alle Werkzeuge und die Schülernamen.
	st := teacher.last(t)
	if tl := st["tools"].(map[string]any); len(tl) != 2 {
		t.Fatalf("Lehrkraft: %v", tl)
	}
	if students := st["room"].(map[string]any)["students"].([]any); len(students) != 1 {
		t.Fatalf("Schülerliste: %v", students)
	}
	// Die Tafel bekommt keine Namen.
	if _, has := board.last(t)["room"].(map[string]any)["students"]; has {
		t.Fatal("Tafel darf keine Schülernamen erhalten")
	}

	// Schüler dürfen nichts freigeben oder nicht freigegebene Werkzeuge nutzen.
	r.Handle(student, act("", "show", `{"tool":"timer"}`))
	if student.last(t)["type"] != "error" {
		t.Fatal("Schüler hätte nicht freigeben dürfen")
	}
	r.Handle(student, act("meldungen", "set", `{"status":"hilfe"}`))
	if student.last(t)["type"] != "error" {
		t.Fatal("nicht freigegebenes Werkzeug hätte abgelehnt werden müssen")
	}

	r.Handle(teacher, act("", "show", `{"tool":"meldungen"}`))
	r.Handle(student, act("meldungen", "set", `{"status":"hilfe"}`))
	bt := board.last(t)["tools"].(map[string]any)
	if counts := bt["meldungen"].(map[string]any)["counts"].(map[string]any); counts["hilfe"] != float64(1) {
		t.Fatalf("Tafel-Anzahl: %v", counts)
	}

	// Verlässt der Schüler den Raum, ist seine Meldung weg.
	r.Dismiss(student)
	bt = board.last(t)["tools"].(map[string]any)
	if counts := bt["meldungen"].(map[string]any)["counts"].(map[string]any); counts["hilfe"] != float64(0) {
		t.Fatalf("nach Verlassen: %v", counts)
	}

	r.Handle(teacher, act("", "hide", `{"tool":"meldungen"}`))
	if shown := board.last(t)["room"].(map[string]any)["shown"].([]any); len(shown) != 0 {
		t.Fatalf("nach hide: %v", shown)
	}
}

// Werkzeuge mit StudentAware kennen immer die gerade verbundenen Schüler.
type rosterTool struct{ got *[]tools.Student }

func (rosterTool) Info() tools.Info      { return tools.Info{ID: "roster", Name: "Roster"} }
func (t rosterTool) New() tools.Instance { return &rosterInstance{got: t.got} }

type rosterInstance struct{ got *[]tools.Student }

func (r *rosterInstance) SetStudents(l []tools.Student)                     { *r.got = l }
func (r *rosterInstance) Handle(tools.Actor, string, json.RawMessage) error { return nil }
func (r *rosterInstance) View(tools.Actor) any                              { return nil }
func (r *rosterInstance) Leave(string)                                      {}

func TestStudentAwareGetsRoster(t *testing.T) {
	var got []tools.Student
	hub := NewHub(tools.NewRegistry(rosterTool{&got}))
	r := hub.Create()
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "t"}}
	bo := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "b", Name: "Bo"}}
	bo2 := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "b", Name: "Bo"}}
	alex := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "a", Name: "alex"}}
	r.Join(teacher) // legt die Instanz an (Lehrkraft sieht alle Werkzeuge)
	r.Join(bo)
	r.Join(bo2) // zweiter Tab desselben Schülers
	r.Join(alex)
	if len(got) != 2 || got[0].Name != "alex" || got[1].Name != "Bo" {
		t.Fatalf("Liste: %+v", got)
	}
	r.Leave(bo)
	if len(got) != 2 {
		t.Fatalf("Bo ist noch mit einem Tab da: %+v", got)
	}
	r.Leave(bo2)
	if len(got) != 1 || got[0].Name != "alex" {
		t.Fatalf("nach Verlassen: %+v", got)
	}
}

func TestHubEnd(t *testing.T) {
	h := NewHub(tools.NewRegistry())
	r := h.Create()
	board := &fakeClient{actor: tools.Actor{Role: tools.RoleBoard, ClientID: "board"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Anna"}}
	r.Join(board)
	r.Join(student)
	r.Join(&fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Anna"}}) // zweiter Tab

	// Die Raumliste zählt Geräte-IDs, nicht Verbindungen.
	if l := h.List(0); len(l) != 1 || l[0].StudentCount != 1 || !l[0].BoardOnline {
		t.Fatalf("Raumliste: %+v", l)
	}

	if !h.End(strings.ToLower(r.Code)) {
		t.Fatal("Raum nicht beendet")
	}
	if _, ok := h.Get(r.Code); ok {
		t.Fatal("Raum existiert noch")
	}
	if m := board.last(t); m["type"] != "ended" {
		t.Fatalf("Tafel: %v", m)
	}
	if m := student.last(t); m["type"] != "error" || m["fatal"] != true {
		t.Fatalf("Schüler: %v", m)
	}
	// Wer sich danach noch verbindet, wird sofort abgewiesen.
	late := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "t"}}
	r.Join(late)
	if m := late.last(t); m["fatal"] != true {
		t.Fatalf("spät: %v", m)
	}
	if h.End(r.Code) {
		t.Fatal("doppelt beendet")
	}
}

// Werkzeuge lassen sich für Schüler freigeben, ohne dass sie auf der Tafel liegen.
func TestForStudentsWithoutBoard(t *testing.T) {
	hub := NewHub(tools.NewRegistry(timer.Tool{}, meldungen.Tool{}))
	r := hub.Create()
	board := &fakeClient{actor: tools.Actor{Role: tools.RoleBoard, ClientID: "board"}}
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "teacher"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Anna"}}
	r.Join(board)
	r.Join(teacher)
	r.Join(student)

	// Nur die Lehrkraft darf freigeben.
	r.Handle(student, act("", "students", `{"tool":"meldungen","on":true}`))
	if student.last(t)["type"] != "error" {
		t.Fatal("Schüler hätte nicht freigeben dürfen")
	}

	r.Handle(teacher, act("", "students", `{"tool":"meldungen","on":true}`))
	sr := student.last(t)["room"].(map[string]any)
	if shown := sr["shown"].([]any); len(shown) != 1 || shown[0] != "meldungen" {
		t.Fatalf("Schüler sollte Meldungen sehen: %v", shown)
	}
	if _, has := sr["forStudents"]; has {
		t.Fatal("Schüler brauchen forStudents nicht")
	}
	if _, has := student.last(t)["tools"].(map[string]any)["meldungen"]; !has {
		t.Fatal("Schüler bekommt keinen Zustand für Meldungen")
	}
	if fs := teacher.last(t)["room"].(map[string]any)["forStudents"].([]any); len(fs) != 1 {
		t.Fatalf("Lehrkraft forStudents: %v", fs)
	}
	// Die Tafel sieht davon nichts.
	b := board.last(t)
	if shown := b["room"].(map[string]any)["shown"].([]any); len(shown) != 0 {
		t.Fatalf("Tafel shown: %v", shown)
	}
	if tl := b["tools"].(map[string]any); len(tl) != 0 {
		t.Fatalf("Tafel sieht Werkzeuge: %v", tl)
	}
	// Schüler dürfen das Werkzeug bedienen, die Tafel nicht.
	r.Handle(student, act("meldungen", "set", `{"status":"fertig"}`))
	if student.last(t)["type"] == "error" {
		t.Fatalf("Schüler-Aktion abgelehnt: %v", student.last(t))
	}
	r.Handle(board, act("meldungen", "clearAll", ""))
	if board.last(t)["type"] != "error" {
		t.Fatal("Tafel hätte nicht freigegebenes Werkzeug nicht bedienen dürfen")
	}

	// Wieder aus: Schüler sehen und bedienen es nicht mehr.
	r.Handle(teacher, act("", "students", `{"tool":"meldungen","on":false}`))
	if shown := student.last(t)["room"].(map[string]any)["shown"].([]any); len(shown) != 0 {
		t.Fatalf("nach Ausschalten: %v", shown)
	}
	r.Handle(student, act("meldungen", "set", `{"status":"hilfe"}`))
	if student.last(t)["type"] != "error" {
		t.Fatal("nach Ausschalten hätte die Aktion abgelehnt werden müssen")
	}
	r.Handle(teacher, act("", "students", `{"tool":"gibtsnicht","on":true}`))
	if teacher.last(t)["type"] != "error" {
		t.Fatal("unbekanntes Werkzeug hätte abgelehnt werden müssen")
	}
}

func TestBackground(t *testing.T) {
	hub := NewHub(tools.NewRegistry(timer.Tool{}))
	r := hub.Create()
	board := &fakeClient{actor: tools.Actor{Role: tools.RoleBoard, ClientID: "board"}}
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "teacher"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Kim"}}
	r.Join(board)
	r.Join(teacher)
	r.Join(student)
	bg := func(c *fakeClient) map[string]any {
		b, _ := c.last(t)["room"].(map[string]any)["background"].(map[string]any)
		return b
	}
	if b := bg(board); b["color"] != "standard" || b["pattern"] != nil || b["scheme"] != "dunkel" {
		t.Fatalf("Standard-Hintergrund: %v", b)
	}
	if b := bg(student); b["color"] != "standard" {
		t.Fatalf("Schüler sehen den Hintergrund der Tafel: %v", b)
	}
	r.Handle(teacher, act("", "background", `{"color":"tafelgruen","pattern":"karo"}`))
	if b := bg(board); b["color"] != "tafelgruen" || b["pattern"] != "karo" {
		t.Fatalf("Hintergrund: %v", b)
	}
	r.Handle(teacher, act("", "background", `{"color":"tafelgruen","pattern":"karo","motif":"herbst"}`))
	if b := bg(board); b["motif"] != "herbst" || b["pattern"] != nil {
		t.Fatalf("Motiv ersetzt das Muster: %v", b)
	}
	r.Handle(teacher, act("", "background", `{"color":"tafelgruen","pattern":"karo"}`))
	if b := bg(board); b["motif"] != nil || b["pattern"] != "karo" {
		t.Fatalf("Motiv abgewählt: %v", b)
	}
	for _, bad := range []string{`{"color":"#ff0000"}`, `{"color":"weiss","pattern":"url(x)"}`, `{"color":"weiss","motif":"../x"}`} {
		r.Handle(teacher, act("", "background", bad))
		if teacher.last(t)["type"] != "error" {
			t.Fatalf("%s hätte abgelehnt werden müssen", bad)
		}
	}
	r.Handle(board, act("", "background", `{"color":"weiss"}`))
	if board.last(t)["type"] != "error" {
		t.Fatal("nur die Lehrkraft wählt den Hintergrund")
	}

	// Farbschema der Tafel: unabhängig vom Hintergrund, nur die Lehrkraft.
	r.Handle(teacher, act("", "scheme", `{"scheme":"hell"}`))
	if b := bg(board); b["scheme"] != "hell" || b["color"] != "tafelgruen" {
		t.Fatalf("Farbschema: %v", b)
	}
	r.Handle(teacher, act("", "scheme", `{"scheme":"lila"}`))
	if teacher.last(t)["type"] != "error" {
		t.Fatal("unbekanntes Farbschema hätte abgelehnt werden müssen")
	}
	r.Handle(student, act("", "scheme", `{"scheme":"dunkel"}`))
	if student.last(t)["type"] != "error" {
		t.Fatal("nur die Lehrkraft wählt das Farbschema")
	}
	r.Handle(teacher, act("", "scheme", `{"scheme":"auto"}`))
	if b := bg(board); b["scheme"] != "auto" {
		t.Fatalf("Farbschema auto: %v", b)
	}
	for _, s := range []string{"tafelgruen", "sand"} {
		r.Handle(teacher, act("", "scheme", `{"scheme":"`+s+`"}`))
		if b := bg(board); b["scheme"] != s {
			t.Fatalf("farbiges Thema %s: %v", s, b)
		}
	}

	if err := r.SetBackgroundImage([]byte("kein Bild")); err == nil {
		t.Fatal("Text hätte abgelehnt werden müssen")
	}
	if err := r.SetBackgroundImage(tinyPNG()); err != nil {
		t.Fatal(err)
	}
	if b := bg(board); b["image"] == nil {
		t.Fatalf("Bild fehlt: %v", b)
	}
	r.Handle(teacher, act("", "noImage", ""))
	if _, _, ok := r.BackgroundImage(0); ok || bg(board)["image"] != nil {
		t.Fatal("Bild hätte entfernt werden müssen")
	}
}

// tinyPNG liefert ein gültiges, kleines PNG.
func tinyPNG() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	return b.Bytes()
}

func TestTileColor(t *testing.T) {
	hub := NewHub(tools.NewRegistry(timer.Tool{}))
	r := hub.Create()
	board := &fakeClient{actor: tools.Actor{Role: tools.RoleBoard, ClientID: "board"}}
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "teacher"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Kim"}}
	r.Join(board)
	r.Join(teacher)
	r.Join(student)
	colors := func(c *fakeClient) map[string]any {
		m, _ := c.last(t)["room"].(map[string]any)["layout"].(map[string]any)["colors"].(map[string]any)
		return m
	}
	// Farbe lässt sich schon wählen, bevor das Werkzeug auf der Tafel liegt.
	r.Handle(teacher, act("", "tileColor", `{"tool":"timer","color":"orange"}`))
	if c := colors(teacher); c["timer"] != "orange" {
		t.Fatalf("Farbe vor dem Anzeigen: %v", c)
	}
	r.Handle(teacher, act("", "show", `{"tool":"timer"}`))
	if c := colors(board); c["timer"] != "orange" {
		t.Fatalf("Kachelfarbe: %v", c)
	}
	r.Handle(teacher, act("", "tileColor", `{"tool":"timer","color":"url(x)"}`))
	if teacher.last(t)["type"] != "error" {
		t.Fatal("unbekannte Farbe hätte abgelehnt werden müssen")
	}
	r.Handle(teacher, act("", "tileColor", `{"tool":"gibtsnicht","color":"rot"}`))
	if teacher.last(t)["type"] != "error" {
		t.Fatal("unbekanntes Werkzeug hätte abgelehnt werden müssen")
	}
	r.Handle(student, act("", "tileColor", `{"tool":"timer","color":"rot"}`))
	if student.last(t)["type"] != "error" {
		t.Fatal("nur die Lehrkraft wählt die Kachelfarbe")
	}
	r.Handle(teacher, act("", "tileColor", `{"tool":"timer","color":""}`))
	if c := colors(board); c != nil {
		t.Fatalf("Farbe zurückgesetzt: %v", c)
	}
}
