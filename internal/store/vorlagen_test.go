package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplates(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	a, err := s.SaveTemplate("  Mathe   Einstieg ", []string{"timer"}, []byte(`{"version":1}`), false)
	if err != nil || a.Name != "Mathe Einstieg" {
		t.Fatalf("%v %v", a, err)
	}
	if _, err := s.SaveTemplate("mathe einstieg", nil, []byte(`{}`), false); !errors.Is(err, ErrTemplateExists) {
		t.Fatalf("gleicher Name (andere Schreibung): %v", err)
	}
	b, err := s.SaveTemplate("mathe einstieg", []string{"aufgabe"}, []byte(`{"version":1,"x":2}`), true)
	if err != nil || b.ID != a.ID {
		t.Fatalf("überschreiben: %v %v", b, err)
	}
	if _, data, _ := s.Template(a.ID); string(data) != `{"version":1,"x":2}` {
		t.Fatalf("Inhalt %s", data)
	}
	free, _ := s.FreeTemplateName("Mathe Einstieg")
	if free != "Mathe Einstieg (2)" {
		t.Fatalf("freier Name %q", free)
	}
	long := strings.Repeat("ä", MaxTemplateName)
	s.SaveTemplate(long, nil, []byte(`{}`), false)
	if free, _ := s.FreeTemplateName(long); len([]rune(free)) > MaxTemplateName || !strings.HasSuffix(free, "(2)") {
		t.Fatalf("freier langer Name %q", free)
	}
	if _, err := s.SaveTemplate(" ", nil, []byte(`{}`), false); err == nil {
		t.Fatal("leerer Name")
	}
	if _, err := s.SaveTemplate(long+"x", nil, []byte(`{}`), false); err == nil {
		t.Fatal("zu langer Name")
	}
	if err := s.RenameTemplate(a.ID, long); !errors.Is(err, ErrTemplateExists) {
		t.Fatalf("umbenennen auf vergebenen Namen: %v", err)
	}
	if err := s.RenameTemplate(a.ID, "Deutsch"); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Templates()
	if len(list) != 2 || list[0].Name != "Deutsch" || list[0].Tools[0] != "aufgabe" {
		t.Fatalf("Liste %+v", list)
	}
	if err := s.DeleteTemplate(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTemplate(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("doppelt löschen: %v", err)
	}
}
