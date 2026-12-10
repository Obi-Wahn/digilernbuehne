package links

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	board   = tools.Actor{Role: tools.RoleBoard}
	student = tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Kim"}
)

func TestNormalize(t *testing.T) {
	ok := map[string]string{
		"schule.example":                      "https://schule.example",
		"  schule.example/iserv/file  ":       "https://schule.example/iserv/file",
		"http://192.168.1.50:3000":            "http://192.168.1.50:3000",
		"192.168.1.50:3000":                   "https://192.168.1.50:3000",
		"HTTPS://Wiki.example/Seite?a=1#teil": "https://Wiki.example/Seite?a=1#teil",
		"localhost:8080/app":                  "https://localhost:8080/app",
	}
	for in, want := range ok {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; erwartet %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "   ", "javascript:alert(1)", "file:///etc/passwd", "ftp://server.example",
		"mailto:a@b.example", "https://", "schule example", "https://name:geheim@schule.example",
		"https://" + strings.Repeat("a", 2100),
	}
	for _, in := range bad {
		if got, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) = %q, erwartet Fehler", in, got)
		}
	}
}

func act(t *testing.T, in tools.Instance, action, data string) {
	t.Helper()
	if err := in.Handle(teacher, action, json.RawMessage(data)); err != nil {
		t.Fatalf("%s %s: %v", action, data, err)
	}
}

func links(t *testing.T, in tools.Instance, a tools.Actor) []map[string]any {
	t.Helper()
	return in.View(a).(map[string]any)["links"].([]map[string]any)
}

func TestHinzufuegenSichtbarUndSchueler(t *testing.T) {
	in := Tool{}.New()
	act(t, in, "add", `{"title":"Wochenplan","url":"schule.example/plan"}`)
	act(t, in, "add", `{"url":"http://10.0.0.5:8000"}`)
	if l := links(t, in, student); len(l) != 2 || l[0]["url"] != "https://schule.example/plan" || l[1]["url"] != "http://10.0.0.5:8000" {
		t.Fatalf("Schüler: %v", l)
	}
	if _, has := links(t, in, student)[0]["qr"]; has {
		t.Fatal("Schüler brauchen keinen QR-Code")
	}
	act(t, in, "visible", `{"id":1,"on":false}`)
	if l := links(t, in, student); len(l) != 1 || l[0]["id"] != 2 {
		t.Fatalf("ausgeblendeter Link sichtbar: %v", l)
	}
	if l := links(t, in, board); len(l) != 1 {
		t.Fatalf("Tafel: %v", l)
	}
	if l := links(t, in, teacher); len(l) != 2 || l[0]["visible"] != false {
		t.Fatalf("Lehrkraft sieht alle: %v", l)
	}
}

func TestNurLehrkraft(t *testing.T) {
	in := Tool{}.New()
	for _, a := range []tools.Actor{student, board} {
		if err := in.Handle(a, "add", json.RawMessage(`{"url":"schule.example"}`)); err != tools.ErrForbidden {
			t.Fatalf("%s darf keine Links anlegen: %v", a.Role, err)
		}
	}
}

func TestQRCodes(t *testing.T) {
	in := Tool{}.New()
	act(t, in, "add", `{"url":"schule.example/a"}`)
	act(t, in, "add", `{"url":"schule.example/b"}`)
	if _, has := links(t, in, board)[0]["qr"]; has {
		t.Fatal("Liste ohne QR-Codes erwartet")
	}
	act(t, in, "style", `{"style":"qr"}`)
	for _, l := range links(t, in, board) {
		if !strings.HasPrefix(l["qr"].(string), "data:image/png;base64,") {
			t.Fatalf("QR-Code fehlt: %v", l)
		}
	}
	act(t, in, "style", `{"style":"einzeln"}`)
	if l := links(t, in, board); len(l) != 1 || l[0]["id"] != 1 {
		t.Fatalf("einzeln ohne Wahl zeigt den ersten: %v", l)
	}
	act(t, in, "focus", `{"id":2}`)
	if l := links(t, in, board); len(l) != 1 || l[0]["id"] != 2 {
		t.Fatalf("gewählter Link: %v", l)
	}
	before := links(t, in, board)[0]["qr"]
	act(t, in, "edit", `{"id":2,"title":"Neu","url":"schule.example/c"}`)
	if l := links(t, in, board)[0]; l["qr"] == before || l["title"] != "Neu" {
		t.Fatal("QR-Code wurde nach Adressänderung nicht neu erzeugt")
	}
	if err := in.Handle(teacher, "style", json.RawMessage(`{"style":"bunt"}`)); err == nil {
		t.Fatal("unbekannte Darstellung angenommen")
	}
}

func TestVerschiebenLoeschenGrenze(t *testing.T) {
	in := Tool{}.New()
	act(t, in, "add", `{"url":"a.example"}`)
	act(t, in, "add", `{"url":"b.example"}`)
	act(t, in, "move", `{"id":2,"dir":-1}`)
	if l := links(t, in, teacher); l[0]["id"] != 2 {
		t.Fatalf("verschieben: %v", l)
	}
	act(t, in, "move", `{"id":2,"dir":-1}`) // schon oben: nichts passiert
	act(t, in, "remove", `{"id":2}`)
	if l := links(t, in, teacher); len(l) != 1 || l[0]["id"] != 1 {
		t.Fatalf("löschen: %v", l)
	}
	for i := 1; i < maxLinks; i++ {
		act(t, in, "add", `{"url":"c.example"}`)
	}
	if err := in.Handle(teacher, "add", json.RawMessage(`{"url":"d.example"}`)); err == nil {
		t.Fatal("mehr als 20 Links angenommen")
	}
	act(t, in, "clear", `{}`)
	if l := links(t, in, teacher); len(l) != 0 {
		t.Fatalf("leeren: %v", l)
	}
}
