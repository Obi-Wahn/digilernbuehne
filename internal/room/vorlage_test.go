package room

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/abstimmung"
	"github.com/obi-wahn/digilernbuehne/internal/tools/aufgabe"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/nachricht"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
	"github.com/obi-wahn/digilernbuehne/internal/tools/wortwolke"
	"github.com/obi-wahn/digilernbuehne/internal/tools/zufall"
)

func templateRegistry() *tools.Registry {
	return tools.NewRegistry(timer.Tool{}, meldungen.Tool{}, aufgabe.Tool{}, abstimmung.Tool{}, wortwolke.Tool{}, zufall.Tool{})
}

func TestTemplateRoundTrip(t *testing.T) {
	hub := NewHub(templateRegistry())
	src := hub.Create()
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "lk"}}
	student := &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Fuchs"}}
	src.Join(teacher)
	src.Join(student)
	for _, m := range []Message{
		act("", "grid", `{"on":true,"cols":12,"rows":6}`),
		act("", "show", `{"tool":"timer"}`),
		act("", "show", `{"tool":"aufgabe"}`),
		act("", "move", `{"tool":"aufgabe","x":0.5,"y":0.5,"w":0.5,"h":0.5}`),
		act("", "students", `{"tool":"wortwolke","on":true}`),
		act("", "background", `{"color":"tafelgruen","pattern":"karo"}`),
		act("", "scheme", `{"scheme":"sand"}`),
		act("", "tileColor", `{"tool":"timer","color":"gelb"}`),
		act("timer", "set", `{"seconds":420}`),
		act("timer", "start", ``),
		act("aufgabe", "set", `{"title":"Brüche","text":"Lies S. 12\nRechne Nr. 3","style":"nummern"}`),
		act("abstimmung", "start", `{"question":"Wie war's?","options":["gut","geht so"]}`),
		act("wortwolke", "prompt", `{"text":"Was fällt dir ein?"}`),
		act("zufall", "options", `{"noRepeat":true}`),
		act("meldungen", "status", `{"status":"hilfe"}`),
	} {
		src.Handle(teacher, m)
	}
	// Daten von Schülern: Stimme und Wort.
	src.Handle(student, act("abstimmung", "vote", `{"option":1}`))
	src.Handle(student, act("wortwolke", "submit", `{"text":"Pizza"}`))

	tmpl, err := src.Template()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(tmpl)
	for _, bad := range []string{"Fuchs", "Pizza", "s1", "votes", "endsAt"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("Vorlage enthält %q: %s", bad, raw)
		}
	}

	// In eine andere Tafel laden (über JSON wie aus der Datenbank).
	var loaded Template
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	dst := hub.Create()
	t2 := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "lk2"}}
	dst.Join(t2)
	hints, err := dst.ApplyTemplate(loaded, false)
	if err != nil || len(hints) > 0 {
		t.Fatalf("laden: %v %v", err, hints)
	}
	st := t2.last(t)
	room := st["room"].(map[string]any)
	if got := room["shown"].([]any); len(got) != 2 || got[0] != "timer" || got[1] != "aufgabe" {
		t.Fatalf("shown %v", got)
	}
	if fs := room["forStudents"].([]any); len(fs) != 1 || fs[0] != "wortwolke" {
		t.Fatalf("forStudents %v", fs)
	}
	lay := room["layout"].(map[string]any)
	if g := lay["grid"].(map[string]any); g["cols"].(float64) != 12 {
		t.Fatalf("grid %v", g)
	}
	if r := lay["rects"].(map[string]any)["aufgabe"].(map[string]any); r["x"].(float64) != 0.5 || r["w"].(float64) != 0.5 {
		t.Fatalf("rect %v", r)
	}
	if c := lay["colors"].(map[string]any); c["timer"] != "gelb" {
		t.Fatalf("colors %v", c)
	}
	bg := room["background"].(map[string]any)
	if bg["color"] != "tafelgruen" || bg["pattern"] != "karo" || bg["scheme"] != "sand" {
		t.Fatalf("bg %v", bg)
	}
	tl := st["tools"].(map[string]any)
	tm := tl["timer"].(map[string]any)
	if tm["durationMs"].(float64) != 420000 || tm["running"] != false {
		t.Fatalf("timer %v", tm)
	}
	if a := tl["aufgabe"].(map[string]any); a["title"] != "Brüche" || len(a["steps"].([]any)) != 2 {
		t.Fatalf("aufgabe %v", a)
	}
	ab := tl["abstimmung"].(map[string]any)
	if len(ab["options"].([]any)) != 0 || ab["draft"] == nil {
		t.Fatalf("Abstimmung soll nur vorbereitet sein: %v", ab)
	}
	if w := tl["wortwolke"].(map[string]any); w["prompt"] != "Was fällt dir ein?" {
		t.Fatalf("wortwolke %v", w)
	}
	if z := tl["zufall"].(map[string]any); z["noRepeat"] != true {
		t.Fatalf("zufall %v", z)
	}
}

func TestApplyTemplateSkipsInvalid(t *testing.T) {
	hub := NewHub(templateRegistry())
	r := hub.Create()
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "lk"}}
	r.Join(teacher)
	r.Handle(teacher, act("timer", "set", `{"seconds":60}`))
	tmpl := Template{
		Version: 1,
		Shown:   []string{"timer", "gibtsnicht", "timer", "aufgabe"},
		Grid:    Grid{On: true, Cols: 7, Rows: 7},
		Rects:   map[string]Rect{"timer": {X: -5, Y: 9, W: 3, H: 0.2}},
		Colors:  map[string]string{"timer": "neon"},
		Background: TemplateBackground{
			Color: "regenbogen", Scheme: "dunkel",
		},
		Tools: map[string]json.RawMessage{
			"timer":      json.RawMessage(`{"seconds":999999999}`),
			"abstimmung": json.RawMessage(`{"options":["nur eine"]}`),
			"fremd":      json.RawMessage(`{}`),
		},
	}
	hints, err := r.ApplyTemplate(tmpl, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(hints) < 5 {
		t.Fatalf("Hinweise %v", hints)
	}
	st := teacher.last(t)
	room := st["room"].(map[string]any)
	if got := room["shown"].([]any); len(got) != 2 {
		t.Fatalf("shown %v", got)
	}
	rc := room["layout"].(map[string]any)["rects"].(map[string]any)["timer"].(map[string]any)
	if rc["x"].(float64) < 0 || rc["x"].(float64)+rc["w"].(float64) > 1.0001 {
		t.Fatalf("Rechteck nicht begrenzt: %v", rc)
	}
	// Ungültiger Timer: Standard statt der alten 60 Sekunden.
	if tm := st["tools"].(map[string]any)["timer"].(map[string]any); tm["durationMs"].(float64) != 300000 {
		t.Fatalf("timer %v", tm)
	}
	if _, err := r.ApplyTemplate(Template{Version: 99}, false); err == nil {
		t.Fatal("neuere Version sollte abgelehnt werden")
	}
}

// Ältere Vorlagen mit dem Werkzeug „Dateien“ zeigen stattdessen die
// Mitteilung, in der es aufgegangen ist.
func TestApplyTemplateRenamedTool(t *testing.T) {
	hub := NewHub(tools.NewRegistry(timer.Tool{}, nachricht.Tool{}))
	r := hub.Create()
	teacher := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "lk"}}
	r.Join(teacher)
	hints, err := r.ApplyTemplate(Template{
		Version: 1,
		Shown:   []string{"timer", "dateien"},
		Rects:   map[string]Rect{"dateien": {X: 0.5, Y: 0, W: 0.5, H: 0.5}},
		Colors:  map[string]string{"dateien": "gelb"},
		Grid:    Grid{On: true, Cols: 24, Rows: 12},
		Background: TemplateBackground{
			Color: "tafelgruen", Scheme: "dunkel",
		},
	}, false)
	if err != nil || len(hints) != 0 {
		t.Fatalf("hints %v, err %v", hints, err)
	}
	room := teacher.last(t)["room"].(map[string]any)
	shown := room["shown"].([]any)
	if len(shown) != 2 || shown[1] != "nachricht" {
		t.Fatalf("shown %v", shown)
	}
	rc := room["layout"].(map[string]any)["rects"].(map[string]any)["nachricht"].(map[string]any)
	if rc["x"].(float64) != 0.5 {
		t.Fatalf("Rechteck %v", rc)
	}
}
