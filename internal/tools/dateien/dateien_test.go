package dateien

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/ablage"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	student = tools.Actor{Role: tools.RoleStudent, ClientID: "s1", Name: "Kim"}
)

func TestFiles(t *testing.T) {
	in := Tool{}.New().(*instance)
	if err := in.Upload(tools.Upload{Name: "Liste.txt", Data: []byte("Hallo")}); err != nil {
		t.Fatal(err)
	}
	if err := in.Upload(tools.Upload{Name: "x.exe", Data: []byte("MZ\x90\x00\x03\x00\x00\x00")}); err == nil {
		t.Error("Programm angenommen")
	}
	v := in.View(student).(map[string]any)
	files := v["files"].([]ablage.Item)
	if len(files) != 1 || files[0].Name != "Liste.txt" || files[0].Cleaned != nil {
		t.Fatalf("Schüleransicht: %+v", files)
	}
	f, ok := in.File(files[0].ID)
	if !ok || string(f.Data) != "Hallo" || f.Name != "Liste.txt" {
		t.Fatalf("File = %+v", f)
	}
	if err := in.Handle(student, "datei-entfernen", json.RawMessage(`{"id":"`+files[0].ID+`"}`)); err != tools.ErrForbidden {
		t.Error("Schüler darf nicht löschen")
	}
	if err := in.Handle(teacher, "datei-umbenennen", json.RawMessage(`{"id":"`+files[0].ID+`","name":"Namen"}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "note", json.RawMessage(`{"note":"Bis Freitag"}`)); err != nil || in.note != "Bis Freitag" {
		t.Fatal("note", err)
	}
	if f, _ := in.File(files[0].ID); f.Name != "Namen.txt" {
		t.Errorf("Name = %q", f.Name)
	}
	in.Handle(teacher, "dateien-leeren", nil)
	if in.files.Len() != 0 {
		t.Error("dateien-leeren")
	}
}
