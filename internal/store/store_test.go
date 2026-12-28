package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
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

func TestOnlyOwnerMayRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows kennt diese Dateirechte nicht")
	}
	path := filepath.Join(t.TempDir(), "test.db")
	check := func(when string) {
		t.Helper()
		for _, p := range []string{path, path + "-wal", path + "-shm"} {
			fi, err := os.Stat(p)
			if err != nil {
				t.Fatalf("%s: %v", when, err)
			}
			if m := fi.Mode().Perm(); m != 0o600 {
				t.Errorf("%s: %s hat Rechte %o", when, filepath.Base(p), m)
			}
		}
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("x", "1"); err != nil {
		t.Fatal(err)
	}
	check("neu")
	s.Close()

	// Datenbank einer älteren Version, für alle lesbar.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	check("vorhanden")
	if v, err := s.Setting("x"); err != nil || v != "1" {
		t.Fatalf("v=%q err=%v", v, err)
	}
}
