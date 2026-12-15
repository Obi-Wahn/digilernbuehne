package whiteboard

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func pic(w int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, 2)))
	return b.Bytes()
}

func handle(t *testing.T, in *instance, action, data string) {
	t.Helper()
	if err := in.Handle(teacher, action, json.RawMessage(data)); err != nil {
		t.Fatalf("%s: %v", action, err)
	}
}

func TestUploadReplacesEmptyPage(t *testing.T) {
	in := Tool{}.New().(*instance)
	if err := in.Upload(tools.Upload{Data: []byte("kein Bild")}); err == nil {
		t.Fatal("ungültige Datei angenommen")
	}
	if err := in.Upload(tools.Upload{Data: pic(1)}); err != nil {
		t.Fatal(err)
	}
	if len(in.pages) != 1 || in.cur().bg == nil {
		t.Fatalf("leere Seite nicht ersetzt: %d Seiten", len(in.pages))
	}
	if err := in.Upload(tools.Upload{Data: pic(2)}); err != nil {
		t.Fatal(err)
	}
	if len(in.pages) != 2 || in.current != 1 {
		t.Fatalf("zweite Seite: %d Seiten, gezeigt %d", len(in.pages), in.current)
	}
	f, ok := in.File(in.cur().bg.id)
	if !ok || f.Mime != "image/png" || f.Name != "" {
		t.Fatalf("Hintergrund nicht abrufbar: %v %v", ok, f.Mime)
	}
	if _, ok := in.File("gibtsnicht"); ok {
		t.Fatal("unbekannte Datei geliefert")
	}
	if in.Size() == 0 {
		t.Fatal("Speicher nicht gezählt")
	}
	if err := in.Upload(tools.Upload{Data: pic(1), Kind: tools.KindDownload}); err == nil {
		t.Fatal("Datei zum Herunterladen angenommen")
	}
}

func TestStrokesPerPage(t *testing.T) {
	in := Tool{}.New().(*instance)
	first := in.cur().id
	stream(t, in, teacher, "begin", `{"id":"a","kind":"stift","color":"rot","size":40,"pts":[1,2,50]}`)
	handle(t, in, "addPage", `{}`)
	second := in.cur().id
	if second == first || in.current != 1 || len(in.cur().strokes) != 0 {
		t.Fatal("neue Seite nicht leer oder nicht gezeigt")
	}
	out := stream(t, in, teacher, "begin", `{"id":"b","kind":"stift","color":"rot","size":40,"pts":[1,2,50,3,4,50]}`)
	if out.All.(map[string]any)["page"] != second {
		t.Fatalf("Nachricht ohne Seite: %v", out.All)
	}
	// Striche auf eine nicht gezeigte Seite (z. B. gerade umgeblättert).
	stream(t, in, teacher, "points", `{"page":"`+first+`","id":"a","from":1,"pts":[5,6,50]}`)
	if len(in.pages[0].strokes[0].Pts) != 6 || in.points != 4 {
		t.Fatalf("Punkte auf Seite 1: %v, %d", in.pages[0].strokes[0].Pts, in.points)
	}
	// Rückgängig wirkt nur auf die eigene Seite.
	stream(t, in, teacher, "undo", `{}`)
	if len(in.cur().strokes) != 0 || len(in.pages[0].strokes) != 1 {
		t.Fatal("Rückgängig auf falscher Seite")
	}
	all := stream(t, in, student, "sync", ``).Sender.(map[string]any)
	if all["page"] != second {
		t.Fatalf("sync: %v", all)
	}
	// Unbekannte Seite: nichts passiert.
	out = stream(t, in, teacher, "begin", `{"page":"weg","id":"c","kind":"stift","color":"rot","size":40}`)
	if out.All != nil {
		t.Fatal("Strich auf unbekannte Seite")
	}
	handle(t, in, "page", `{"id":"`+first+`"}`)
	if in.current != 0 {
		t.Fatal("Seite nicht gewechselt")
	}
	handle(t, in, "page", `{"index":1}`)
	if in.current != 1 {
		t.Fatal("Seite per Stelle nicht gewechselt")
	}
	if err := in.Handle(teacher, "page", json.RawMessage(`{"index":5}`)); err == nil {
		t.Fatal("unbekannte Seite angenommen")
	}
	// Seite 1 entfernen: Punkte werden frei, Seite 2 bleibt gezeigt.
	handle(t, in, "removePage", `{"id":"`+first+`"}`)
	if len(in.pages) != 1 || in.cur().id != second || in.points != 0 {
		t.Fatalf("nach Entfernen: %d Seiten, %d Punkte", len(in.pages), in.points)
	}
	// Die letzte Seite wird durch eine leere ersetzt.
	handle(t, in, "removePage", `{}`)
	if len(in.pages) != 1 || in.cur().id == second {
		t.Fatal("letzte Seite nicht ersetzt")
	}
}

func TestPageLimitsAndView(t *testing.T) {
	in := Tool{}.New().(*instance)
	for range maxPages - 1 {
		handle(t, in, "addPage", `{}`)
	}
	if err := in.Handle(teacher, "addPage", nil); err == nil {
		t.Fatal("zu viele Seiten")
	}
	if err := in.Upload(tools.Upload{Data: pic(1)}); err == nil {
		t.Fatal("zu viele Seiten per Upload")
	}
	if err := in.Handle(student, "addPage", nil); err != tools.ErrForbidden {
		t.Fatal("Schüler darf Seiten anlegen")
	}
	handle(t, in, "removeAll", `{}`)
	if len(in.pages) != 1 || in.current != 0 {
		t.Fatal("nicht alle Seiten entfernt")
	}
	v := in.View(student).(map[string]any)
	if _, ok := v["pages"]; ok || v["count"] != 1 || v["bg"] != "" {
		t.Fatalf("Schüleransicht: %v", v)
	}
	if _, ok := in.View(teacher).(map[string]any)["pages"]; !ok {
		t.Fatal("Lehrkraft ohne Seitenliste")
	}
}

func TestTemplateSkipsBackgroundPage(t *testing.T) {
	in := Tool{}.New().(*instance)
	if err := in.Upload(tools.Upload{Data: pic(1)}); err != nil {
		t.Fatal(err)
	}
	stream(t, in, teacher, "begin", `{"id":"a","kind":"stift","color":"rot","size":40,"pts":[1,2,50]}`)
	if v := in.Template().(vorlage); len(v.Strokes) != 0 {
		t.Fatal("Striche einer PDF-Seite in der Vorlage")
	}
}
