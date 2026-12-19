package nachricht

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/ablage"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	board   = tools.Actor{Role: tools.RoleBoard}
	fuchs   = tools.Actor{Role: tools.RoleStudent, ClientID: "f", Name: "Fuchs"}
	eule    = tools.Actor{Role: tools.RoleStudent, ClientID: "e", Name: "Eule"}
)

func setup(t *testing.T) tools.Instance {
	t.Helper()
	in := Tool{}.New()
	in.(tools.StudentAware).SetStudents([]tools.Student{{ClientID: "e", Name: "Eule"}, {ClientID: "f", Name: "Fuchs"}})
	return in
}

func send(t *testing.T, in tools.Instance, data string) {
	t.Helper()
	if err := in.Handle(teacher, "send", json.RawMessage(data)); err != nil {
		t.Fatal(err)
	}
}

func studentMessages(in tools.Instance, a tools.Actor) []studentMessage {
	return in.View(a).(map[string]any)["messages"].([]studentMessage)
}

func teacherMessages(in tools.Instance) []teacherMessage {
	return in.View(teacher).(map[string]any)["messages"].([]teacherMessage)
}

func TestEmpfaenger(t *testing.T) {
	in := setup(t)
	send(t, in, `{"text":"Bitte Heft rausholen."}`)
	send(t, in, `{"text":"Komm bitte kurz nach vorn.","to":"f"}`)

	// Die Tafel zeigt nie Nachrichten an einzelne.
	b, _ := json.Marshal(in.View(board))
	if strings.Contains(string(b), "nach vorn") || !strings.Contains(string(b), "Heft") {
		t.Fatalf("Tafel: %s", b)
	}
	// Fuchs sieht beide, die neueste zuerst; Eule nur die an alle.
	if m := studentMessages(in, fuchs); len(m) != 2 || !m[0].Private || m[1].Private {
		t.Fatalf("Fuchs: %+v", m)
	}
	if m := studentMessages(in, eule); len(m) != 1 || m[0].Text != "Bitte Heft rausholen." {
		t.Fatalf("Eule: %+v", m)
	}
	// Eule kann die Nachricht an Fuchs nicht als gelesen markieren.
	if err := in.Handle(eule, "read", json.RawMessage(`{"id":2}`)); err == nil {
		t.Fatal("fremde Nachricht sollte nicht lesbar sein")
	}
	if tm := teacherMessages(in); len(tm) != 2 || tm[0].ToName != "Fuchs" || tm[0].To != "f" {
		t.Fatalf("Lehrkraft: %+v", tm)
	}
}

func TestGelesenUndVerlassen(t *testing.T) {
	in := setup(t)
	send(t, in, `{"text":"Noch 5 Minuten."}`)
	send(t, in, `{"text":"Gut gemacht!","to":"e"}`)
	for _, a := range []tools.Actor{fuchs, eule} {
		if err := in.Handle(a, "read", json.RawMessage(`{"id":1}`)); err != nil {
			t.Fatal(err)
		}
	}
	if got := teacherMessages(in)[1].ReadBy; strings.Join(got, ",") != "Eule,Fuchs" {
		t.Fatalf("gelesen: %v", got)
	}
	if !studentMessages(in, eule)[1].Read || studentMessages(in, eule)[0].Read {
		t.Fatalf("Eule: %+v", studentMessages(in, eule))
	}

	// Eule geht: Nachricht nur an sie und ihre Lesebestätigung sind weg.
	in.Leave("e")
	tm := teacherMessages(in)
	if len(tm) != 1 || strings.Join(tm[0].ReadBy, ",") != "Fuchs" {
		t.Fatalf("nach Leave: %+v", tm)
	}
}

func TestPruefungen(t *testing.T) {
	in := setup(t)
	cases := map[string]string{
		"leer":          `{"text":"   "}`,
		"zu lang":       `{"text":"` + strings.Repeat("ä", MaxText+1) + `"}`,
		"unbekannt":     `{"text":"Hallo","to":"x"}`,
		"kaputtes JSON": `{`,
	}
	for name, data := range cases {
		if err := in.Handle(teacher, "send", json.RawMessage(data)); err == nil {
			t.Errorf("%s: sollte abgelehnt werden", name)
		}
	}
	if err := in.Handle(fuchs, "send", json.RawMessage(`{"text":"Hallo"}`)); err == nil {
		t.Error("Schüler dürfen keine Nachrichten schicken")
	}
	if err := in.Handle(board, "clearAll", nil); err != tools.ErrForbidden {
		t.Errorf("Tafel darf nichts löschen, err=%v", err)
	}
	send(t, in, `{"text":"`+strings.Repeat("ä", MaxText)+`"}`)
}

func TestGrenzeUndLoeschen(t *testing.T) {
	in := setup(t)
	for i := 0; i < MaxMessages+5; i++ {
		send(t, in, `{"text":"Nachricht"}`)
	}
	tm := teacherMessages(in)
	if len(tm) != MaxMessages || tm[0].ID != MaxMessages+5 {
		t.Fatalf("%d Nachrichten, neueste %d", len(tm), tm[0].ID)
	}
	if err := in.Handle(teacher, "delete", json.RawMessage(`{"id":25}`)); err != nil {
		t.Fatal(err)
	}
	if tm := teacherMessages(in); len(tm) != MaxMessages-1 || tm[0].ID != 24 {
		t.Fatalf("nach delete: %+v", tm[0])
	}
	if err := in.Handle(teacher, "clearAll", nil); err != nil {
		t.Fatal(err)
	}
	if n := len(studentMessages(in, fuchs)); n != 0 {
		t.Fatalf("nach clearAll: %d", n)
	}
}

func upload(t *testing.T, in tools.Instance, name, data string) {
	t.Helper()
	if err := in.(tools.Uploader).Upload(tools.Upload{Name: name, Data: []byte(data)}); err != nil {
		t.Fatal(err)
	}
}

func TestDateienAnMitteilung(t *testing.T) {
	in := setup(t)
	up := in.(tools.Uploader)
	upload(t, in, "Blatt.txt", "Aufgabe 1")

	// Der Entwurf ist nur für die Lehrkraft sichtbar.
	draft := in.View(teacher).(map[string]any)["draft"].([]ablage.Item)
	if len(draft) != 1 || len(studentMessages(in, fuchs)) != 0 {
		t.Fatalf("Entwurf: %+v", draft)
	}
	// Eine Mitteilung nur mit Datei ist erlaubt; die Datei wandert mit.
	send(t, in, `{"text":""}`)
	if d := in.View(teacher).(map[string]any)["draft"].([]ablage.Item); len(d) != 0 {
		t.Fatalf("Entwurf nach dem Senden: %+v", d)
	}
	m := studentMessages(in, eule)
	if len(m) != 1 || len(m[0].Files) != 1 || m[0].Files[0].Name != "Blatt.txt" {
		t.Fatalf("Eule: %+v", m)
	}
	if f, ok := up.File(m[0].Files[0].ID); !ok || string(f.Data) != "Aufgabe 1" {
		t.Fatalf("Datei: %+v", f)
	}
	b, _ := json.Marshal(in.View(board))
	if !strings.Contains(string(b), "Blatt.txt") {
		t.Fatalf("Tafel ohne Hinweis: %s", b)
	}

	// Datei nur an Fuchs: Eule und die Tafel erfahren nichts davon.
	upload(t, in, "Mappe.txt", "nur Fuchs")
	send(t, in, `{"text":"Für dich","to":"f"}`)
	b, _ = json.Marshal(in.View(board))
	e, _ := json.Marshal(in.View(eule))
	if strings.Contains(string(b), "Mappe") || strings.Contains(string(e), "Mappe") {
		t.Fatalf("Datei an Fuchs sichtbar: %s %s", b, e)
	}
	privat := studentMessages(in, fuchs)[0].Files[0].ID
	if in.(tools.Uploader).Size() == 0 {
		t.Fatal("Size")
	}
	// Verlässt Fuchs den Raum, ist auch seine Datei weg.
	in.Leave("f")
	if _, ok := up.File(privat); ok {
		t.Fatal("Datei an Fuchs nach dem Verlassen noch da")
	}

	// Höchstens MaxFiles Dateien je Mitteilung.
	for i := range MaxFiles {
		upload(t, in, fmt.Sprintf("d%d.txt", i), "x")
	}
	if err := up.Upload(tools.Upload{Name: "zuviel.txt", Data: []byte("x")}); err == nil {
		t.Fatal("zu viele Dateien angenommen")
	}
	if err := in.Handle(teacher, "dateien-leeren", nil); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "send", json.RawMessage(`{"text":" "}`)); err == nil {
		t.Fatal("leere Mitteilung ohne Dateien angenommen")
	}
	in.Handle(teacher, "clearAll", nil)
	if up.Size() != 0 {
		t.Fatalf("Size nach clearAll = %d", up.Size())
	}
}
