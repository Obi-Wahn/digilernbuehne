package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSettingsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Setting("x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("erwartet ErrNotFound, bekommen %v", err)
	}
	if err := s.SetSetting("x", "1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("x", "2"); err != nil {
		t.Fatal(err)
	}
	s.Close()

	// Erneutes Öffnen darf Migrationen nicht doppelt ausführen.
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, err := s.Setting("x"); err != nil || v != "2" {
		t.Fatalf("v=%q err=%v", v, err)
	}
}
