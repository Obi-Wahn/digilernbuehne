package whiteboard

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	student = tools.Actor{Role: tools.RoleStudent, ClientID: "s1"}
)

func stream(t *testing.T, in *instance, a tools.Actor, action, data string) tools.Live {
	t.Helper()
	out, ok, err := in.Stream(a, action, json.RawMessage(data))
	if !ok {
		t.Fatalf("%s: keine Live-Aktion", action)
	}
	if err != nil {
		t.Fatalf("%s: %v", action, err)
	}
	return out
}

func strokeIDs(in *instance) []string {
	var out []string
	for _, s := range in.cur().strokes {
		out = append(out, s.ID)
	}
	return out
}

func TestDrawAndPoints(t *testing.T) {
	in := Tool{}.New().(*instance)
	out := stream(t, in, teacher, "begin", `{"id":"a","kind":"stift","color":"rot","size":40,"pts":[10,20,50]}`)
	if out.All == nil {
		t.Fatal("begin wird nicht weitergereicht")
	}
	stream(t, in, teacher, "points", `{"id":"a","from":1,"pts":[30,40,60,50,60,70]}`)
	// Doppelt geschickte Punkte werden übersprungen.
	out = stream(t, in, teacher, "points", `{"id":"a","from":2,"pts":[50,60,70,80,90,99]}`)
	if got := in.cur().strokes[0].Pts; len(got) != 12 || got[9] != 80 {
		t.Fatalf("Punkte %v", got)
	}
	if out.All.(map[string]any)["from"] != 3 {
		t.Fatalf("from %v", out.All)
	}
	// Werte außerhalb werden begrenzt.
	stream(t, in, teacher, "points", `{"id":"a","from":4,"pts":[-5,999999,300]}`)
	if p := in.cur().strokes[0].Pts[12:]; p[0] != 0 || p[1] != maxCoord || p[2] != 100 {
		t.Fatalf("nicht begrenzt: %v", p)
	}
	if in.points != 5 {
		t.Fatalf("points %d", in.points)
	}
	// Lücke in den Punkten ist ein Fehler.
	if _, _, err := in.Stream(teacher, "points", json.RawMessage(`{"id":"a","from":9,"pts":[1,1,1]}`)); err == nil {
		t.Fatal("Lücke nicht erkannt")
	}
}

// Eine verspätete Nachricht kann vor dem Ende des Strichs aufhören. Früher
// brach daran die Verbindung der Lehrkraft ab.
func TestPointsOnlyKnown(t *testing.T) {
	in := Tool{}.New().(*instance)
	stream(t, in, teacher, "begin", `{"id":"a","kind":"stift","color":"rot","size":40,"pts":[10,20,50,30,40,60,50,60,70]}`)
	for _, d := range []string{
		`{"id":"a","from":0,"pts":[10,20,50]}`,
		`{"id":"a","from":1,"pts":[30,40,60,50,60,70]}`,
		`{"id":"a","from":0,"pts":[]}`,
		`{"id":"a","from":0}`,
	} {
		if out := stream(t, in, teacher, "points", d); out.All != nil {
			t.Errorf("%s: weitergereicht: %v", d, out.All)
		}
	}
	if n := in.cur().strokes[0].count(); n != 3 || in.points != 3 {
		t.Fatalf("Punkte %d, gezählt %d", n, in.points)
	}
}

func TestInvalidStrokes(t *testing.T) {
	in := Tool{}.New().(*instance)
	for _, d := range []string{
		`{"id":"a","kind":"stift","color":"#ff0000","size":40}`,
		`{"id":"a","kind":"pinsel","color":"rot","size":40}`,
		`{"id":"a b","kind":"stift","color":"rot","size":40}`,
		`{"id":"a","kind":"stift","color":"rot","size":0}`,
		`{"id":"a","kind":"stift","color":"rot","size":40,"pts":[1,2]}`,
	} {
		if _, _, err := in.Stream(teacher, "begin", json.RawMessage(d)); err == nil {
			t.Errorf("angenommen: %s", d)
		}
	}
	if len(in.cur().strokes) != 0 {
		t.Fatal("ungültige Striche gespeichert")
	}
}

func TestOnlyTeacherDraws(t *testing.T) {
	in := Tool{}.New().(*instance)
	for _, action := range []string{"begin", "points", "erase", "undo", "clear"} {
		if _, ok, err := in.Stream(student, action, json.RawMessage(`{}`)); !ok || err != tools.ErrForbidden {
			t.Errorf("%s: ok=%v err=%v", action, ok, err)
		}
	}
	if err := in.Handle(student, "paper", json.RawMessage(`{"paper":"karo"}`)); err != tools.ErrForbidden {
		t.Errorf("paper: %v", err)
	}
	// Den Stand holen dürfen alle, und er geht nur an den Absender.
	out := stream(t, in, student, "sync", ``)
	if out.Sender == nil || out.All != nil {
		t.Fatalf("sync %+v", out)
	}
	// Andere Aktionen sind keine Live-Aktionen.
	if _, ok, _ := in.Stream(teacher, "paper", nil); ok {
		t.Fatal("paper als Live-Aktion behandelt")
	}
}

func TestEraseUndoRedoClear(t *testing.T) {
	in := Tool{}.New().(*instance)
	for _, id := range []string{"a", "b", "c"} {
		stream(t, in, teacher, "begin", `{"id":"`+id+`","kind":"stift","color":"fg","size":40,"pts":[1,1,50,2,2,50]}`)
	}
	stream(t, in, teacher, "erase", `{"ids":["b"]}`)
	if got := strokeIDs(in); len(got) != 2 || got[1] != "c" {
		t.Fatalf("nach Radieren %v", got)
	}
	// Rückgängig setzt b an die alte Stelle zurück.
	out := stream(t, in, teacher, "undo", ``)
	if got := strokeIDs(in); len(got) != 3 || got[1] != "b" {
		t.Fatalf("nach Rückgängig %v", got)
	}
	if out.All.(map[string]any)["op"] != "add" {
		t.Fatalf("undo %+v", out.All)
	}
	stream(t, in, teacher, "redo", ``)
	if got := strokeIDs(in); len(got) != 2 {
		t.Fatalf("nach Wiederholen %v", got)
	}
	stream(t, in, teacher, "clear", ``)
	if len(in.cur().strokes) != 0 || in.points != 0 {
		t.Fatal("nicht gelöscht")
	}
	stream(t, in, teacher, "undo", ``)
	if got := strokeIDs(in); len(got) != 2 || got[0] != "a" || got[1] != "c" || in.points != 4 {
		t.Fatalf("Löschen rückgängig: %v, %d Punkte", got, in.points)
	}
	// Radieren von b rückgängig, dann neuer Strich: Wiederholen ist leer.
	stream(t, in, teacher, "undo", ``)
	if got := strokeIDs(in); len(got) != 3 {
		t.Fatalf("%v", got)
	}
	stream(t, in, teacher, "begin", `{"id":"d","kind":"marker","color":"gelb","size":120}`)
	if out := stream(t, in, teacher, "redo", ``); out.All != nil {
		t.Fatal("Wiederholen nach neuem Strich")
	}
	// Leerer Verlauf: nichts passiert.
	in2 := Tool{}.New().(*instance)
	if out := stream(t, in2, teacher, "undo", ``); out.All != nil {
		t.Fatal("undo ohne Verlauf")
	}
}

func TestLimits(t *testing.T) {
	in := Tool{}.New().(*instance)
	in.points = maxPoints
	if _, _, err := in.Stream(teacher, "begin", json.RawMessage(`{"id":"x","kind":"stift","color":"fg","size":40,"pts":[1,1,1]}`)); err == nil {
		t.Fatal("volles Whiteboard nimmt Striche an")
	}
}

func TestHandleSettings(t *testing.T) {
	in := Tool{}.New().(*instance)
	if err := in.Handle(teacher, "paper", json.RawMessage(`{"paper":"karo"}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "paper", json.RawMessage(`{"paper":"<x>"}`)); err == nil {
		t.Fatal("unbekanntes Papier angenommen")
	}
	if err := in.Handle(teacher, "aspect", json.RawMessage(`{"value":1.777}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "aspect", json.RawMessage(`{"value":50}`)); err == nil {
		t.Fatal("Seitenverhältnis nicht geprüft")
	}
	if err := in.Handle(teacher, "big", json.RawMessage(`{"on":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(student, "big", json.RawMessage(`{"on":false}`)); err != tools.ErrForbidden {
		t.Fatalf("Schüler schaltet groß: %v", err)
	}
	if v := in.View(student).(map[string]any); v["save"] != true {
		t.Fatalf("Speichern sollte anfangs erlaubt sein: %v", v)
	}
	if err := in.Handle(student, "save", json.RawMessage(`{"on":true}`)); err != tools.ErrForbidden {
		t.Fatalf("Schüler schaltet Speichern: %v", err)
	}
	if err := in.Handle(teacher, "save", json.RawMessage(`{"on":false}`)); err != nil {
		t.Fatal(err)
	}
	v := in.View(student).(map[string]any)
	if v["paper"] != "karo" || v["aspect"] != 1.78 || v["big"] != true || v["save"] != false {
		t.Fatalf("View %v", v)
	}
}

func TestShape(t *testing.T) {
	in := Tool{}.New().(*instance)
	stream(t, in, teacher, "begin", `{"id":"a","kind":"stift","color":"rot","size":40,"pts":[10,20,50,30,40,50,50,60,50,70,80,50]}`)
	out := stream(t, in, teacher, "shape", `{"id":"a","pts":[10,20,50,70,80,50]}`)
	m := out.All.(map[string]any)
	if m["op"] != "shape" || m["id"] != "a" {
		t.Fatalf("Nachricht %v", m)
	}
	s := in.cur().strokes[0]
	if !s.Straight || len(s.Pts) != 6 || in.points != 2 {
		t.Fatalf("Form nicht übernommen: %+v, points %d", s, in.points)
	}
	// Rückgängig nimmt die Form weg, Wiederholen bringt sie zurück.
	stream(t, in, teacher, "undo", `{}`)
	if len(in.cur().strokes) != 0 || in.points != 0 {
		t.Fatal("Rückgängig")
	}
	stream(t, in, teacher, "redo", `{}`)
	if len(in.cur().strokes) != 1 || !in.cur().strokes[0].Straight || in.points != 2 {
		t.Fatal("Wiederholen")
	}
	// Unbekannter Strich: nichts passiert; zu wenige Punkte: Fehler.
	if out := stream(t, in, teacher, "shape", `{"id":"x","pts":[1,1,1,2,2,2]}`); out.All != nil {
		t.Fatal("Form für unbekannten Strich")
	}
	if _, _, err := in.Stream(teacher, "shape", json.RawMessage(`{"id":"a","pts":[1,1,1]}`)); err == nil {
		t.Fatal("ein Punkt ist keine Form")
	}
	if _, _, err := in.Stream(student, "shape", json.RawMessage(`{"id":"a","pts":[1,1,1,2,2,2]}`)); err == nil {
		t.Fatal("Schüler darf keine Form setzen")
	}
	// Vorlagen behalten die Form.
	tpl, err := json.Marshal(in.Template())
	if err != nil {
		t.Fatal(err)
	}
	in2 := Tool{}.New().(*instance)
	if err := in2.ApplyTemplate(tpl); err != nil {
		t.Fatal(err)
	}
	if !in2.cur().strokes[0].Straight {
		t.Fatal("Vorlage verliert die Form")
	}
}

// Eine Form aus dem Formen-Menü kommt als ein fertiger Strich. Punkte mit
// Druck 0 (neu ansetzen) müssen dabei und in Vorlagen erhalten bleiben.
func TestFormAusTeilstuecken(t *testing.T) {
	in := Tool{}.New().(*instance)
	pts := `[1000,1000,50,3000,1000,50,2800,900,0,3000,1000,50,2800,1100,50]`
	if _, _, err := in.Stream(tools.Teacher, "begin", json.RawMessage(`{"id":"f1","kind":"stift","color":"blau","size":50,"straight":true,"pts":`+pts+`}`)); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(in.Template())
	if err != nil {
		t.Fatal(err)
	}
	in2 := Tool{}.New().(*instance)
	if err := in2.ApplyTemplate(b); err != nil {
		t.Fatal(err)
	}
	for _, i := range []*instance{in, in2} {
		s := i.cur().strokes[0]
		got, _ := json.Marshal(s.Pts)
		if !s.Straight || string(got) != pts {
			t.Fatalf("Form verändert: %v %s", s.Straight, got)
		}
	}
	// Rückgängig nimmt die ganze Form auf einmal weg.
	if _, _, err := in.Stream(tools.Teacher, "undo", nil); err != nil {
		t.Fatal(err)
	}
	if len(in.cur().strokes) != 0 {
		t.Fatal("Form nach Rückgängig noch da")
	}
}
