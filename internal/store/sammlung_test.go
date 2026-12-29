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

	c := s.Templates(0)
	a, err := c.Save("  Mathe   Einstieg ", []string{"timer"}, []byte(`{"version":1}`), false)
	if err != nil || a.Name != "Mathe Einstieg" {
		t.Fatalf("%v %v", a, err)
	}
	if _, err := c.Save("mathe einstieg", nil, []byte(`{}`), false); !errors.Is(err, ErrExists) {
		t.Fatalf("gleicher Name (andere Schreibung): %v", err)
	}
	b, err := c.Save("mathe einstieg", []string{"aufgabe"}, []byte(`{"version":1,"x":2}`), true)
	if err != nil || b.ID != a.ID {
		t.Fatalf("überschreiben: %v %v", b, err)
	}
	if _, data, _ := c.Get(a.ID); string(data) != `{"version":1,"x":2}` {
		t.Fatalf("Inhalt %s", data)
	}
	free, _ := c.FreeName("Mathe Einstieg")
	if free != "Mathe Einstieg (2)" {
		t.Fatalf("freier Name %q", free)
	}
	long := strings.Repeat("ä", MaxName)
	c.Save(long, nil, []byte(`{}`), false)
	if free, _ := c.FreeName(long); len([]rune(free)) > MaxName || !strings.HasSuffix(free, "(2)") {
		t.Fatalf("freier langer Name %q", free)
	}
	if _, err := c.Save(" ", nil, []byte(`{}`), false); err == nil {
		t.Fatal("leerer Name")
	}
	if _, err := c.Save(long+"x", nil, []byte(`{}`), false); err == nil {
		t.Fatal("zu langer Name")
	}
	if err := c.Rename(a.ID, long); !errors.Is(err, ErrExists) {
		t.Fatalf("umbenennen auf vergebenen Namen: %v", err)
	}
	if err := c.Rename(a.ID, "Deutsch"); err != nil {
		t.Fatal(err)
	}
	list, _ := c.All()
	if len(list) != 2 || list[0].Name != "Deutsch" || list[0].List[0] != "aufgabe" {
		t.Fatalf("Liste %+v", list)
	}
	if err := c.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("doppelt löschen: %v", err)
	}
	// Verläufe liegen getrennt und dürfen gleich heißen wie eine Vorlage.
	if _, err := s.Flows(0).Save(long, []string{"Einstieg"}, []byte(`{}`), false); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Flows(0).All(); len(list) != 1 || list[0].List[0] != "Einstieg" {
		t.Fatalf("Verläufe %+v", list)
	}
}
