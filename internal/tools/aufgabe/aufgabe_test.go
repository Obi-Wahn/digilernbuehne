package aufgabe

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestStudentsOnlyWhenShared(t *testing.T) {
	teacher := tools.Actor{Role: tools.RoleTeacher}
	student := tools.Actor{Role: tools.RoleStudent}
	in := Tool{}.New()
	if err := in.Handle(teacher, "set", json.RawMessage(`{"title":"Seite 12","text":"Nr. 3a bis c","style":"frei"}`)); err != nil {
		t.Fatal(err)
	}
	if in.View(student) != nil {
		t.Fatal("ohne Freigabe sollen Schüler die Aufgabe nicht sehen")
	}
	if v := in.View(tools.Actor{Role: tools.RoleBoard}).(map[string]any); v["text"] != "Nr. 3a bis c" {
		t.Fatalf("Tafel: %v", v)
	}
	if err := in.Handle(teacher, "set", json.RawMessage(`{"text":"Lies den Text.","students":true}`)); err != nil {
		t.Fatal(err)
	}
	if v := in.View(student); v == nil {
		t.Fatal("mit Freigabe sollen Schüler die Aufgabe sehen")
	}
	long, _ := json.Marshal(map[string]string{"text": strings.Repeat("x", MaxText+1)})
	if err := in.Handle(teacher, "set", long); err == nil {
		t.Fatal("zu langer Text sollte abgelehnt werden")
	}
}

func levels(steps []Step) string {
	var b strings.Builder
	for _, s := range steps {
		b.WriteString(strings.Repeat(">", s.Level) + s.Text + "|")
	}
	return b.String()
}

func TestParseStepsIndent(t *testing.T) {
	got := levels(ParseSteps("Lesen\n\tMarkieren\n\t\tUnterstreichen\n\n  Nachschlagen\nFragen\n\t\t\tzu tief"))
	if want := "Lesen|>Markieren|>>Unterstreichen|>Nachschlagen|Fragen|>zu tief|"; got != want {
		t.Fatalf("Ebenen:\n got %s\nwant %s", got, want)
	}
}

func TestParseStepsMarkers(t *testing.T) {
	text := "1. Lies S. 34.\na) Markiere Wörter.\nb) Schlage nach.\ni) im Lexikon\nii) im Internet\n2) Beantworte Fragen.\n2.1 Frage eins\n- Vergleiche.\nz. B. so"
	got := levels(ParseSteps(text))
	want := "Lies S. 34.|>Markiere Wörter.|>Schlage nach.|>>im Lexikon|>>im Internet|Beantworte Fragen.|>Frage eins|Vergleiche.|z. B. so|"
	if got != want {
		t.Fatalf("Aufzählung:\n got %s\nwant %s", got, want)
	}
	// „i)“ nach „h)“ ist ein Buchstabe, kein römisches i.
	if got := levels(ParseSteps("1. Teil\ng) g\nh) h\ni) i")); got != "Teil|>g|>h|>i|" {
		t.Fatalf("Buchstabe i: %s", got)
	}
}

func TestWalkSteps(t *testing.T) {
	teacher := tools.Actor{Role: tools.RoleTeacher}
	board := tools.Actor{Role: tools.RoleBoard}
	in := Tool{}.New()
	set := func(js string) {
		t.Helper()
		if err := in.Handle(teacher, "set", json.RawMessage(js)); err != nil {
			t.Fatal(err)
		}
	}
	set(`{"text":"Eins\n\tEins a\nZwei\nDrei","walk":true}`)
	v := in.View(board).(map[string]any)
	if v["current"] != 0 || len(v["steps"].([]Step)) != 4 || v["style"] != StyleNumbers {
		t.Fatalf("Start: %v", v)
	}
	if _, ok := v["text"]; ok {
		t.Fatal("bei Schritten braucht die Tafel den Rohtext nicht")
	}
	if err := in.Handle(teacher, "step", json.RawMessage(`{"index":3}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "step", json.RawMessage(`{"index":4}`)); err == nil {
		t.Fatal("Schritt 5 gibt es nicht")
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleStudent}, "step", json.RawMessage(`{"index":0}`)); err != tools.ErrForbidden {
		t.Fatal("nur die Lehrkraft darf weiterschalten")
	}
	set(`{"text":"Eins\nZwei","walk":true}`)
	if v := in.View(board).(map[string]any); v["current"] != 1 {
		t.Fatalf("aktueller Schritt sollte auf den letzten rutschen: %v", v["current"])
	}
	set(`{"text":"Eins\nZwei","walk":false}`)
	if v := in.View(board).(map[string]any); v["current"] != -1 {
		t.Fatalf("ohne Durchgehen kein aktueller Schritt: %v", v["current"])
	}
	set(`{"text":"Freier Text","style":"frei","walk":true}`)
	if v := in.View(board).(map[string]any); v["walk"] != false || v["text"] != "Freier Text" {
		t.Fatalf("freier Text: %v", v)
	}
	if err := in.Handle(teacher, "set", json.RawMessage(`{"style":"quatsch"}`)); err == nil {
		t.Fatal("unbekannte Darstellung sollte abgelehnt werden")
	}
}

func TestFilesWithoutText(t *testing.T) {
	in := Tool{}.New().(*instance)
	student := tools.Actor{Role: tools.RoleStudent, ClientID: "s1"}
	if in.View(student) != nil {
		t.Fatal("Schüler sehen leere Aufgabe")
	}
	if err := in.Upload(tools.Upload{Data: []byte("Text"), Name: "Hinweise.txt"}); err != nil {
		t.Fatal(err)
	}
	v, ok := in.View(student).(map[string]any)
	if !ok || v["onlyFiles"] != true || v["title"] != nil {
		t.Fatalf("Schüler sollen nur die Dateien sehen: %v", v)
	}
	if err := in.Handle(tools.Actor{Role: tools.RoleTeacher}, "dateien-leeren", nil); err != nil || in.files.Len() != 0 {
		t.Fatal("leeren", err)
	}
}

// Zwei Lehrkräfte: Nur Genanntes ändert sich, und jedes Feld nennt, wer es war.
func TestSetKeepsOtherFields(t *testing.T) {
	in := Tool{}.New()
	set := func(name, data string) map[string]any {
		t.Helper()
		a := tools.Actor{Role: tools.RoleTeacher, Name: name}
		if err := in.Handle(a, "set", json.RawMessage(data)); err != nil {
			t.Fatal(err)
		}
		return in.View(a).(map[string]any)
	}
	set("Eule", `{"title":"Seite 12","text":"Nr. 3","size":"l"}`)
	set("Fuchs", `{"text":"Nr. 4"}`)
	v := set("Dachs", `{"students":true}`)
	if v["title"] != "Seite 12" || v["text"] != "Nr. 4" || v["size"] != "l" || v["students"] != true {
		t.Fatalf("Angaben: %v", v)
	}
	if von := v["von"].(map[string]string); von["title"] != "Eule" || von["text"] != "Fuchs" {
		t.Fatalf("von: %v", von)
	}
	if b := in.View(tools.Actor{Role: tools.RoleBoard}).(map[string]any); b["von"] != nil {
		t.Fatal("die Tafel braucht den Namen nicht")
	}
}
