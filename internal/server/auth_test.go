package server

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/store"
)

// Ein zweiter Prozess (hier: eine zweite Datenbankverbindung) setzt die PIN
// neu, während der Server läuft. Die neue PIN muss sofort gelten und alte
// Anmeldungen müssen verfallen.
func TestPINChangeFromOtherProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	stServer, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer stServer.Close()
	server := NewAuth(stServer)
	if err := server.SetPIN("1111"); err != nil {
		t.Fatal(err)
	}
	tok, err := server.Login("192.0.2.1", "", "1111")
	if err != nil {
		t.Fatal(err)
	}
	if !server.Valid(tok) {
		t.Fatal("frisches Token sollte gültig sein")
	}

	stCLI, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := NewAuth(stCLI).SetPIN("2222"); err != nil {
		t.Fatal(err)
	}
	stCLI.Close()

	if server.Valid(tok) {
		t.Error("altes Token gilt nach PIN-Wechsel noch")
	}
	if _, err := server.Login("192.0.2.1", "", "1111"); !errors.Is(err, ErrWrongPIN) {
		t.Errorf("alte PIN: erwartet ErrWrongPIN, bekommen %v", err)
	}
	tok2, err := server.Login("192.0.2.1", "", "2222")
	if err != nil {
		t.Fatalf("neue PIN wird nicht angenommen: %v", err)
	}
	if !server.Valid(tok2) {
		t.Error("neues Token sollte gültig sein")
	}
	server.cleanup()
	server.mu.Lock()
	n := len(server.tokens)
	server.mu.Unlock()
	if n != 1 {
		t.Errorf("nach Aufräumen erwartet 1 Token, sind %d", n)
	}
}

func TestSetPINInvalid(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := NewAuth(st).SetPIN("12"); !errors.Is(err, ErrInvalidPIN) {
		t.Errorf("erwartet ErrInvalidPIN, bekommen %v", err)
	}
}
