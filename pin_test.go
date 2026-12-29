package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/server"
	"github.com/obi-wahn/digilernbuehne/internal/store"
)

func runPIN(t *testing.T, b pinBefehl, dir, stdin string) (int, pinAntwort) {
	t.Helper()
	b.json = true
	var out, errOut bytes.Buffer
	code := pinAusfuehren(b, dir, strings.NewReader(stdin), &out, &errOut)
	var a pinAntwort
	if err := json.Unmarshal(out.Bytes(), &a); err != nil {
		t.Fatalf("keine gültige JSON-Ausgabe %q: %v", out.String(), err)
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Errorf("erwartet genau eine Zeile, bekommen %q", out.String())
	}
	return code, a
}

func TestPINCommands(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "daten")

	code, a := runPIN(t, pinBefehl{status: true}, dir, "")
	if code != exitOK || !a.OK || a.PINSet == nil || *a.PINSet {
		t.Fatalf("Status ohne Datenbank: %d %+v", code, a)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("-pin-status darf nichts anlegen")
	}

	code, a = runPIN(t, pinBefehl{neu: true}, dir, "")
	if code != exitOK || !a.OK || a.Action != "new" || len(a.PIN) != 6 {
		t.Fatalf("-neue-pin: %d %+v", code, a)
	}

	code, a = runPIN(t, pinBefehl{status: true}, dir, "")
	if code != exitOK || a.PINSet == nil || !*a.PINSet {
		t.Fatalf("Status nach -neue-pin: %d %+v", code, a)
	}

	code, a = runPIN(t, pinBefehl{stdin: true}, dir, "geheim\r\n")
	if code != exitOK || !a.OK || a.Action != "set" || a.PIN != "" {
		t.Fatalf("-pin-stdin: %d %+v", code, a)
	}

	code, a = runPIN(t, pinBefehl{setzen: "12"}, dir, "")
	if code != exitUngueltig || a.OK || a.ErrorCode != "invalid_pin" {
		t.Fatalf("zu kurze PIN: %d %+v", code, a)
	}

	code, a = runPIN(t, pinBefehl{stdin: true}, dir, "")
	if code != exitUngueltig || a.ErrorCode != "invalid_pin" {
		t.Fatalf("leere Standardeingabe: %d %+v", code, a)
	}

	code, a = runPIN(t, pinBefehl{neu: true, status: true}, dir, "")
	if code != exitUngueltig || a.ErrorCode != "usage" {
		t.Fatalf("zwei Befehle: %d %+v", code, a)
	}
}

func TestPINStorageError(t *testing.T) {
	// Eine Datei an Stelle des Datenordners: Anlegen schlägt fehl.
	file := filepath.Join(t.TempDir(), "keinordner")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	code, a := runPIN(t, pinBefehl{neu: true}, file, "")
	if code != exitFehler || a.ErrorCode != "storage" {
		t.Fatalf("erwartet storage-Fehler, bekommen %d %+v", code, a)
	}
}

// Mit Lehrer-Konten setzen die PIN-Befehle die PIN der Verwaltung.
func TestPINCommandsWithAccounts(t *testing.T) {
	dir := t.TempDir()
	runPIN(t, pinBefehl{setzen: "1234"}, dir, "")
	st, err := store.Open(filepath.Join(dir, dbDateiname))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.SetupAccounts("Eule", "hash"); err != nil {
		t.Fatal(err)
	}
	code, a := runPIN(t, pinBefehl{neu: true}, dir, "")
	if code != exitOK || a.Account != "Eule" {
		t.Fatalf("-neue-pin: %d %+v", code, a)
	}
	auth := server.NewAuth(st)
	tok, err := auth.Login("192.0.2.1", "Eule", a.PIN)
	if err != nil {
		t.Fatalf("neue PIN der Verwaltung: %v", err)
	}
	if lk, ok := auth.Teacher(tok); !ok || !lk.Admin {
		t.Errorf("angemeldet als %+v", lk)
	}
}
