package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

// openOld legt eine Datenbank im Stand vor den Lehrer-Konten an.
func openOld(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range append(append([]string{}, migrations[:3]...),
		`PRAGMA user_version = 3`,
		`INSERT INTO settings VALUES('teacher_pin_hash', 'alt')`,
		`INSERT INTO vorlagen(id, name, tools, data, updated) VALUES(7, 'Einstieg', '["timer"]', '{"version":1}', 42)`,
		`INSERT INTO verlaeufe(id, name, phasen, data, updated) VALUES(9, 'Stunde 1', '["A","B"]', '{"version":1}', 43)`,
	) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestUpgradeKeepsEntries(t *testing.T) {
	s, err := Open(openOld(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if on, err := s.HasAccounts(); on || err != nil {
		t.Fatalf("nach dem Aktualisieren gibt es noch keine Konten: %v %v", on, err)
	}
	v, _ := s.Templates(0).All()
	f, _ := s.Flows(0).All()
	if len(v) != 1 || v[0].ID != 7 || v[0].Name != "Einstieg" || v[0].List[0] != "timer" || v[0].Updated != 42 || !v[0].Own {
		t.Fatalf("Vorlagen %+v", v)
	}
	if len(f) != 1 || f[0].ID != 9 || len(f[0].List) != 2 {
		t.Fatalf("Verläufe %+v", f)
	}

	adm, err := s.SetupAccounts(" Eule ", "neu")
	if err != nil || adm.Name != "Eule" {
		t.Fatalf("%+v %v", adm, err)
	}
	if h, _ := s.Setting(AdminPINKey); h != "neu" {
		t.Errorf("PIN der Verwaltung %q", h)
	}
	if _, err := s.SetupAccounts("Fuchs", "x"); !errors.Is(err, ErrAccountsActive) {
		t.Errorf("zweimal einrichten: %v", err)
	}
	fuchs, err := s.AddAccount("Fuchs", "f")
	if err != nil {
		t.Fatal(err)
	}
	v, _ = s.Templates(fuchs.ID).All()
	if len(v) != 1 || v[0].Own || !v[0].Shared || v[0].Owner != "Eule" {
		t.Fatalf("vorhandene Vorlage aus Sicht eines anderen Kontos: %+v", v)
	}
}

func TestAccountsAndSharing(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	adm, _ := s.SetupAccounts("Eule", "e")
	a, _ := s.AddAccount("Ärmel", "a")
	b, _ := s.AddAccount("Biber", "b")
	if _, err := s.AddAccount("ärmel", "x"); !errors.Is(err, ErrAccountExists) {
		t.Errorf("gleicher Name mit Umlaut: %v", err)
	}
	if got, err := s.AccountByName(" ÄRMEL "); err != nil || got.ID != a.ID || !got.StartPIN || got.PINHash != "a" {
		t.Errorf("Suche: %+v %v", got, err)
	}
	if err := s.RenameAccount(b.ID, "eule"); !errors.Is(err, ErrAccountExists) {
		t.Errorf("umbenennen auf vergebenen Namen: %v", err)
	}
	if err := s.SetAccountPIN(a.ID, "a2", false, "falsch"); err == nil {
		t.Error("PIN trotz veraltetem Hash ersetzt")
	}
	if err := s.SetAccountPIN(a.ID, "a2", false, "a"); err != nil {
		t.Error(err)
	}
	if err := s.SetAccountPIN(adm.ID, "e2", false, ""); err != nil {
		t.Error(err)
	}
	if h, _ := s.Setting(AdminPINKey); h != "e2" {
		t.Errorf("PIN der Verwaltung %q", h)
	}

	ca, cb, ce := s.Templates(a.ID), s.Templates(b.ID), s.Templates(adm.ID)
	ea, _ := ca.Save("Start", nil, []byte(`{"v":"a"}`), false)
	if _, err := cb.Save("Start", nil, []byte(`{"v":"b"}`), false); err != nil {
		t.Fatalf("gleicher Name in anderem Konto: %v", err)
	}
	ce.Save("Start", nil, []byte(`{"v":"e"}`), false)
	if _, _, err := cb.Get(ea.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("private Vorlage für andere lesbar: %v", err)
	}
	if err := cb.Share(ea.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("fremde Vorlage freigegeben: %v", err)
	}
	if err := ca.Share(ea.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, data, err := cb.Get(ea.ID); err != nil || string(data) != `{"v":"a"}` {
		t.Errorf("freigegebene Vorlage: %s %v", data, err)
	}
	if cb.Rename(ea.ID, "X") == nil || cb.Delete(ea.ID) == nil || ce.Delete(ea.ID) == nil {
		t.Error("fremde Vorlage geändert oder gelöscht")
	}
	if e, err := ca.Save("Start", nil, []byte(`{"v":"a2"}`), true); err != nil || !e.Shared {
		t.Errorf("Überschreiben behält die Freigabe: %+v %v", e, err)
	}

	ca.Save("Privat", nil, []byte(`{}`), false)
	if err := s.DeleteAccount(a.ID); err != nil {
		t.Fatal(err)
	}
	list, _ := ce.All()
	if len(list) != 2 || list[0].Name != "Start" || list[1].Name != "Start (2)" || list[1].ID != ea.ID || !list[1].Own {
		t.Errorf("nach dem Löschen: %+v", list)
	}
	if s.DeleteAccount(adm.ID) == nil {
		t.Error("Verwaltung gelöscht")
	}
}
