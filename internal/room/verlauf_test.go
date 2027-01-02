package room

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/aufgabe"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
	"github.com/obi-wahn/digilernbuehne/internal/tools/whiteboard"
	"github.com/obi-wahn/digilernbuehne/internal/tools/wortwolke"
)

type flowRoom struct {
	t       *testing.T
	hub     *Hub
	r       *Room
	teacher *fakeClient
	student *fakeClient
}

func newFlowRoom(t *testing.T) *flowRoom {
	hub := NewHub(tools.NewRegistry(timer.Tool{}, meldungen.Tool{}, aufgabe.Tool{}, wortwolke.Tool{}, whiteboard.Tool{}))
	f := &flowRoom{t: t, hub: hub, r: hub.Create(),
		teacher: &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "lk"}},
		student: &fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Fuchs"}}}
	f.r.Join(f.teacher)
	f.r.Join(f.student)
	return f
}

func tmplWith(shown ...string) Template {
	return Template{Version: 1, Shown: shown, Grid: DefaultGrid, Background: TemplateBackground{Color: "standard", Scheme: "dunkel"}}
}

func (f *flowRoom) start(names ...string) {
	f.t.Helper()
	fl := Flow{Version: 1}
	for _, n := range names {
		fl.Phases = append(fl.Phases, FlowPhase{n, tmplWith("timer", "wortwolke", "meldungen")})
	}
	if hints, err := f.r.StartFlow("Test", fl, false); err != nil || len(hints) > 0 {
		f.t.Fatal(hints, err)
	}
}

func (f *flowRoom) flow() *FlowView { return f.r.flowViewLocked() }

func (f *flowRoom) open(i int) {
	f.r.Handle(f.teacher, act("", "phase", fmt.Sprintf(`{"id":%d}`, f.flow().Phases[i].ID)))
}

func (f *flowRoom) tool(id string) map[string]any {
	return f.teacher.last(f.t)["tools"].(map[string]any)[id].(map[string]any)
}

func TestPhasesKeepTheirState(t *testing.T) {
	f := newFlowRoom(t)
	f.start("Einstieg", "Arbeit", "Abschluss")
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"Wasser?"}`))
	f.r.Handle(f.student, act("wortwolke", "submit", `{"text":"Meer"}`))
	f.r.Handle(f.teacher, act("timer", "set", `{"seconds":600}`))
	f.r.Handle(f.teacher, act("timer", "start", ``))
	f.r.Handle(f.student, act("meldungen", "set", `{"status":"hilfe"}`))

	f.open(1)
	if w := f.tool("wortwolke"); w["prompt"] != "" || len(w["pending"].([]any)) != 0 {
		t.Fatalf("neue Phase nicht frisch: %v", w)
	}
	if m := f.tool("meldungen"); len(m["entries"].([]any)) != 1 {
		t.Fatalf("Meldungen gehören der ganzen Tafel: %v", m)
	}
	f.r.Handle(f.teacher, act("timer", "set", `{"seconds":60}`))

	f.open(0)
	if w := f.tool("wortwolke"); w["prompt"] != "Wasser?" || len(w["pending"].([]any)) != 1 {
		t.Fatalf("Stand verloren: %v", w)
	}
	if tm := f.tool("timer"); tm["durationMs"].(float64) != 600000 || tm["running"] != false || tm["remainingMs"].(float64) < 590000 {
		t.Fatalf("Timer soll angehalten sein: %v", tm)
	}
	f.open(1)
	if tm := f.tool("timer"); tm["durationMs"].(float64) != 60000 {
		t.Fatalf("Timer der zweiten Phase: %v", tm)
	}
	if v := f.flow(); !v.Phases[0].Opened || !v.Phases[1].Opened || v.Phases[2].Opened || v.Current != v.Phases[1].ID {
		t.Fatalf("Verlauf %+v", v)
	}
	// Schüler erfahren nichts vom Verlauf.
	if room := f.student.last(t)["room"].(map[string]any); room["flow"] != nil || room["canRestore"] != nil {
		t.Fatalf("Schüler sehen %v", room)
	}
}

func TestStudentForgottenInRestingPhases(t *testing.T) {
	f := newFlowRoom(t)
	f.start("A", "B")
	f.r.Handle(f.student, act("wortwolke", "submit", `{"text":"Meer"}`))
	mine := func() int {
		in, _ := f.r.instanceLocked("wortwolke")
		return len(in.View(f.student.actor).(map[string]any)["mine"].([]map[string]any))
	}
	if mine() != 1 {
		t.Fatal("Wort fehlt")
	}
	f.open(1)
	f.r.Leave(f.student)
	f.open(0)
	if mine() != 0 {
		t.Fatal("Zuordnung zum Gerät ist in der ruhenden Phase geblieben")
	}
}

// Was noch der vorigen Phase gilt, darf nicht in der neuen landen.
func TestLateActionsGoToTheirPhase(t *testing.T) {
	f := newFlowRoom(t)
	f.start("A", "B")
	old := int64(f.teacher.last(t)["stands"].(map[string]any)["wortwolke"].(float64))
	if _, ok := f.teacher.last(t)["stands"].(map[string]any)["meldungen"]; ok {
		t.Fatal("Meldungen haben keinen Stand je Phase")
	}
	f.open(1)
	late := act("wortwolke", "prompt", `{"text":"zu spät"}`)
	late.Stand = old
	f.r.Handle(f.teacher, late)
	word := act("wortwolke", "submit", `{"text":"Meer"}`)
	word.Stand = old
	f.r.Handle(f.student, word)
	stroke := act("whiteboard", "begin", `{"id":"abcdefgh1","kind":"stift","color":"fg","size":25,"pts":[1,1,50]}`)
	stroke.Stand = old
	f.r.Handle(f.teacher, stroke)
	if w := f.r.tools["wortwolke"].View(f.teacher.actor).(map[string]any); w["prompt"] != "" {
		t.Fatalf("Eingabe in der falschen Phase: %v", w)
	}
	if err := f.hub.Upload(f.r, "aufgabe", old, tools.Upload{Name: "Blatt.txt", Data: []byte("Text")}); err != nil {
		t.Fatal(err)
	}
	if n := f.r.tools["aufgabe"].(tools.Uploader).Size(); n != 0 {
		t.Fatal("Datei in der falschen Phase")
	}
	if f.r.StoredBytes() == 0 {
		t.Fatal("ruhende Dateien zählen nicht zum Speicher")
	}
	f.open(0)
	if w := f.tool("wortwolke"); w["prompt"] != "zu spät" || len(w["pending"].([]any)) != 0 {
		t.Fatalf("nachgetragen: %v", w)
	}
	if pg := f.tool("whiteboard")["pages"].([]any)[0].(map[string]any); pg["strokes"].(float64) != 1 {
		t.Fatalf("Strich fehlt: %v", pg)
	}
}

func TestPhaseEditing(t *testing.T) {
	f := newFlowRoom(t)
	names := func() string {
		s := []string{}
		for _, p := range f.flow().Phases {
			s = append(s, p.Name)
		}
		return strings.Join(s, ",")
	}
	do := func(action, format string, i int, args ...any) {
		f.r.Handle(f.teacher, act("", action, fmt.Sprintf(format, append([]any{f.flow().Phases[i].ID}, args...)...)))
	}
	// Leere Tafel: Die erste Vorlage ist die erste Phase und gleich zu sehen.
	if _, err := f.r.AddPhase("Einstieg", tmplWith("timer")); err != nil || names() != "Einstieg" || len(f.r.shown) != 1 {
		t.Fatal(err, names())
	}
	f.r.AddPhase("Arbeit", tmplWith("aufgabe"))
	f.r.Handle(f.teacher, act("", "phaseNew", ``))
	if names() != "Einstieg,Arbeit,Phase 3" || f.r.flow.cur != 2 || len(f.r.shown) != 0 {
		t.Fatal(names(), f.r.flow.cur)
	}
	do("phaseRename", `{"id":%d,"name":"  Ende  "}`, 2)
	do("phaseMove", `{"id":%d,"dir":-1}`, 2)
	if names() != "Einstieg,Ende,Arbeit" || f.r.flow.cur != 1 {
		t.Fatal(names(), f.r.flow.cur)
	}
	do("phaseRemove", `{"id":%d}`, 0)
	if names() != "Ende,Arbeit" || f.r.flow.cur != 0 {
		t.Fatal(names(), f.r.flow.cur)
	}
	do("phaseRemove", `{"id":%d}`, 0) // die gezeigte: weiter zur nächsten
	if names() != "Arbeit" || f.r.flow.cur != 0 || f.r.shown[0] != "aufgabe" {
		t.Fatal(names(), f.r.flow.cur, f.r.shown)
	}
	do("phaseRemove", `{"id":%d}`, 0)
	if names() != "Arbeit" {
		t.Fatal("letzte Phase entfernt")
	}
	for range MaxPhases + 3 {
		f.r.AddPhase("mehr", tmplWith())
	}
	if len(f.flow().Phases) != MaxPhases {
		t.Fatalf("%d Phasen", len(f.flow().Phases))
	}
	if _, err := f.r.ApplyTemplate(tmplWith("timer"), false); err == nil {
		t.Fatal("Vorlage würde die Phase überschreiben")
	}
	f.r.Handle(f.student, act("", "phase", fmt.Sprintf(`{"id":%d}`, f.flow().Phases[1].ID)))
	f.r.Handle(f.student, act("", "flowEnd", ``))
	if f.r.flow == nil || f.r.flow.cur != 0 {
		t.Fatal("Schüler dürfen den Verlauf nicht bedienen")
	}
	f.r.Handle(f.teacher, act("", "flowEnd", ``))
	if f.r.flow != nil || f.r.shown[0] != "aufgabe" {
		t.Fatal("die gezeigte Phase soll stehen bleiben")
	}
}

func TestDeleteFlowAndUndo(t *testing.T) {
	f := newFlowRoom(t)
	f.start("A", "B")
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"in A"}`))
	f.open(1)
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"in B"}`))
	del := func() { f.r.Handle(f.teacher, act("", "flowEnd", ``)) }
	back := func() { f.r.Handle(f.teacher, act("", "flowBack", ``)) }

	del()
	if f.r.flow != nil || f.tool("wortwolke")["prompt"] != "in B" {
		t.Fatal("die gezeigte Phase soll stehen bleiben")
	}
	f.r.Handle(f.student, act("", "flowBack", ``))
	if f.r.flow != nil {
		t.Fatal("Schüler dürfen den Verlauf nicht zurückholen")
	}
	back()
	if v := f.flow(); v == nil || v.Current != v.Phases[1].ID {
		t.Fatalf("Verlauf nicht zurück: %+v", v)
	}
	f.open(0)
	if f.tool("wortwolke")["prompt"] != "in A" {
		t.Fatal("Stand der anderen Phase verloren")
	}

	// Nach Ablauf der Zeit ist nichts mehr da.
	del()
	f.r.forgetDeleted(f.r.deleted)
	back()
	if f.r.flow != nil || f.r.deleted != nil {
		t.Fatal("gelöschter Verlauf noch da")
	}

	// Eine neu geladene Vorlage und ein neuer Verlauf machen es endgültig.
	f.start("A", "B")
	del()
	f.r.ApplyTemplate(tmplWith("timer"), false)
	back()
	if f.r.flow != nil {
		t.Fatal("Verlauf passt nicht zur neuen Tafel")
	}
	f.start("A", "B")
	del()
	f.r.AddPhase("Neu", tmplWith("timer"))
	back()
	if v := f.flow(); len(v.Phases) != 2 || v.Phases[1].Name != "Neu" {
		t.Fatalf("neuer Verlauf überschrieben: %+v", v)
	}
}

func TestRestoreFormerBoard(t *testing.T) {
	f := newFlowRoom(t)
	f.r.Handle(f.teacher, act("", "show", `{"tool":"wortwolke"}`))
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"alt"}`))
	f.r.ApplyTemplate(tmplWith("timer"), false)
	if f.r.shown[0] != "timer" || f.teacher.last(t)["room"].(map[string]any)["canRestore"] != true {
		t.Fatal("Vorlage nicht geladen")
	}
	f.r.Handle(f.teacher, act("", "restore", ``))
	if f.r.shown[0] != "wortwolke" || f.tool("wortwolke")["prompt"] != "alt" {
		t.Fatal("vorherige Tafel nicht zurück")
	}
	f.r.Handle(f.teacher, act("", "restore", ``))
	if f.r.shown[0] != "timer" {
		t.Fatal("wieder vorwärts")
	}
	// Auch ein laufender Verlauf kommt samt Stand zurück.
	f.start("A", "B")
	f.open(1)
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"in B"}`))
	f.start("C")
	f.r.Handle(f.teacher, act("", "restore", ``))
	if len(f.flow().Phases) != 2 || f.r.flow.cur != 1 || f.tool("wortwolke")["prompt"] != "in B" {
		t.Fatalf("Verlauf nicht zurück: %+v", f.flow())
	}
}

func TestFormerBoardMakesRoomForUploads(t *testing.T) {
	f := newFlowRoom(t)
	f.hub.SetStorageLimits(100, 1000)
	file := tools.Upload{Name: "a.txt", Data: []byte(strings.Repeat("a", 60))}
	if err := f.hub.Upload(f.r, "aufgabe", 0, file); err != nil {
		t.Fatal(err)
	}
	f.start("A", "B")
	if err := f.hub.Upload(f.r, "aufgabe", 0, file); err != nil {
		t.Fatalf("die Tafel zum Zurückholen soll weichen: %v", err)
	}
	if f.r.former != nil {
		t.Fatal("vorherige Tafel noch da")
	}
	f.open(1)
	if err := f.hub.Upload(f.r, "aufgabe", 0, file); err == nil {
		t.Fatal("Dateien ruhender Phasen müssen zählen")
	}
}

// Gespeichert werden alle Phasen, auch ruhende und nie geöffnete, aber nichts
// von Schülern.
func TestSaveFlow(t *testing.T) {
	f := newFlowRoom(t)
	f.start("A", "B", "C")
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"Frage A"}`))
	f.r.Handle(f.student, act("wortwolke", "submit", `{"text":"Geheimwort"}`))
	f.open(1)
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"Frage B"}`))
	name, fl, err := f.r.Flow()
	if err != nil || name != "Test" || strings.Join(fl.Names(), "") != "ABC" {
		t.Fatal(name, fl.Names(), err)
	}
	b, _ := json.Marshal(fl)
	for _, bad := range []string{"Geheimwort", "Fuchs", "s1"} {
		if strings.Contains(string(b), bad) {
			t.Fatalf("Schülerdaten im Verlauf: %s", bad)
		}
	}
	var back Flow
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	g := newFlowRoom(t)
	if _, err := g.r.StartFlow(name, back, false); err != nil {
		t.Fatal(err)
	}
	if g.tool("wortwolke")["prompt"] != "Frage A" {
		t.Fatal("Phase A")
	}
	g.open(1)
	if g.tool("wortwolke")["prompt"] != "Frage B" {
		t.Fatal("Phase B")
	}
}

func TestBackgroundImagePerPhase(t *testing.T) {
	f := newFlowRoom(t)
	f.start("A", "B")
	if err := f.r.SetBackgroundImage(tinyPNG()); err != nil {
		t.Fatal(err)
	}
	first := f.r.bg.version
	f.open(1)
	if _, _, ok := f.r.BackgroundImage(0); ok {
		t.Fatal("Bild der ersten Phase in der zweiten")
	}
	f.r.SetBackgroundImage(tinyPNG())
	if f.r.bg.version == first {
		t.Fatal("neues Bild unter der alten Adresse")
	}
	// Die Vorschau der ruhenden Phase braucht ihr Bild.
	if _, _, ok := f.r.BackgroundImage(first); !ok {
		t.Fatal("Bild der ruhenden Phase fehlt")
	}
	if _, _, ok := f.r.BackgroundImage(12345); ok {
		t.Fatal("Bild unter falscher Adresse")
	}
	f.open(0)
	if _, _, ok := f.r.BackgroundImage(first); !ok {
		t.Fatal("Bild der ersten Phase fehlt")
	}
}

func TestPreviewLeavesBoardAlone(t *testing.T) {
	f := newFlowRoom(t)
	f.start("A", "B", "C")
	f.r.Handle(f.teacher, act("wortwolke", "prompt", `{"text":"Wasser?"}`))
	f.open(1)
	f.r.Handle(f.teacher, act("", "hide", `{"tool":"timer"}`))
	v := f.flow()
	if len(v.Phases[0].Tools) != 3 || len(v.Phases[1].Tools) != 2 || len(v.Phases[2].Tools) != 3 {
		t.Fatalf("Werkzeuge der Phasen: %+v", v.Phases)
	}

	p, err := f.r.PreviewPhase(v.Phases[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if w := p.BoardTools["wortwolke"].(map[string]any); w["prompt"] != "Wasser?" {
		t.Fatalf("ruhende Phase: %v", w)
	}
	if p.BoardTools["meldungen"] == nil || p.Stands["wortwolke"] == f.r.standID || p.Stands["meldungen"] != 0 {
		t.Fatalf("Vorschau %+v", p)
	}
	if p, err = f.r.PreviewPhase(v.Phases[2].ID); err != nil || len(p.Shown) != 3 || len(p.Layout.Rects) != 3 {
		t.Fatalf("ungeöffnete Phase: %+v %v", p, err)
	}
	if after := f.flow(); after.Current != v.Current || after.Phases[2].Opened {
		t.Fatal("die Vorschau hat die Tafel verändert")
	}
	if _, err := f.r.PreviewPhase(999); err == nil {
		t.Fatal("unbekannte Phase")
	}
}

func TestEndForgetsPhases(t *testing.T) {
	f := newFlowRoom(t)
	f.start("A", "B")
	f.open(1)
	f.start("C")
	f.hub.End(f.r.Code)
	if f.r.flow != nil || f.r.former != nil || len(f.r.restingLocked()) != 0 {
		t.Fatal("Phasen nach „Tafel beenden“ noch da")
	}
}

// Vorlagen ändern das Aussehen der laufenden Tafel nicht.
func TestVorlagenBehaltenDasAussehen(t *testing.T) {
	f := newFlowRoom(t)
	f.r.Handle(f.teacher, act("", "background", `{"color":"mint","pattern":"karo"}`))
	f.r.Handle(f.teacher, act("", "scheme", `{"scheme":"hell"}`))
	f.r.Handle(f.teacher, act("", "tileColor", `{"tool":"timer","color":"gelb"}`))
	if err := f.r.SetBackgroundImage(tinyPNG()); err != nil {
		t.Fatal(err)
	}
	bild, stored := f.r.bg.version, f.r.StoredBytes()
	check := func(wo string) {
		t.Helper()
		b := f.r.bg
		if b.color != "mint" || b.pattern != "karo" || b.scheme != "hell" || b.image == nil || f.r.layout.colors["timer"] != "gelb" {
			t.Fatalf("%s: %+v %v", wo, b.template(), f.r.layout.colors)
		}
		// Das gemeinsame Bild belegt nur einmal Platz.
		if n := f.r.StoredBytes(); n != stored {
			t.Fatalf("%s: %d statt %d Bytes", wo, n, stored)
		}
	}
	bunt := tmplWith("timer")
	bunt.Background = TemplateBackground{Color: "blau", Motif: "wald", Scheme: "dunkel"}
	bunt.Colors = map[string]string{"timer": "rot", "aufgabe": "rot"}

	if _, err := f.r.ApplyTemplate(bunt, true); err != nil || f.r.shown[0] != "timer" || f.r.layout.colors["aufgabe"] != "" {
		t.Fatal(err, f.r.shown, f.r.layout.colors)
	}
	check("Vorlage")

	// Eine neue Phase gleicht der gezeigten, auch in der Vorschau, beim
	// Speichern und wenn die andere Phase inzwischen fort ist.
	f.r.AddPhase("Zwei", bunt)
	if p, err := f.r.PreviewPhase(f.flow().Phases[1].ID); err != nil || p.Background.Scheme != "hell" || p.Background.Image == "" {
		t.Fatal(p, err)
	}
	if _, fl, err := f.r.Flow(); err != nil || fl.Phases[1].Template.Background.Color != "mint" || fl.Phases[1].Template.Colors["timer"] != "gelb" {
		t.Fatal(fl, err)
	}
	f.r.bg.clearImage()
	if _, _, ok := f.r.BackgroundImage(bild); !ok {
		t.Fatal("das Bild der ungeöffneten Phase fehlt")
	}
	f.open(1)
	check("Phase aus Vorlage")
	f.r.Handle(f.teacher, act("", "phaseNew", ``))
	check("leere Phase")

	// Ein gespeicherter Verlauf behält das Aussehen seiner Phasen, ein
	// mitgelieferter nicht. Auf einer neuen Tafel gilt das der Vorlage.
	fl := Flow{Version: 1, Phases: []FlowPhase{{"A", bunt}, {"B", bunt}}}
	f.r.StartFlow("", fl, true)
	check("Verlauf")
	f.open(1)
	check("Verlauf, zweite Phase")
	f.r.StartFlow("", fl, false)
	if f.r.bg.motif != "wald" || f.r.layout.colors["timer"] != "rot" {
		t.Fatal("eigener Verlauf ohne sein Aussehen")
	}
	neu := newFlowRoom(t).r
	if neu.ApplyTemplate(bunt, false); neu.bg.motif != "wald" || neu.layout.colors["timer"] != "rot" {
		t.Fatal("neue Tafel ohne das Aussehen der Vorlage")
	}
}
