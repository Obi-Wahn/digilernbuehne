// Package store kapselt die lokale SQLite-Datenbank.
//
// Bewusst wird hier wenig gespeichert: Einstellungen wie der PIN-Hash der
// Lehrkraft, Konten (Name oder Kürzel und PIN-Hash), Unterrichtsvorlagen und
// -verläufe. Schülerdaten landen nicht in der Datenbank, solange
// eine Lehrkraft das nicht ausdrücklich will (z. B. später für Sitzpläne).
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"runtime"

	_ "modernc.org/sqlite" // reiner Go-Treiber, kein cgo: läuft auch auf dem Pi
)

// Store ist die Datenbank.
type Store struct {
	db *sql.DB
}

// migrations werden der Reihe nach ausgeführt; der Stand steht in
// PRAGMA user_version. Neue Migrationen nur hinten anhängen.
var migrations = []string{
	`CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	// Unterrichtsvorlagen der Lehrkräfte (Aufbau einer Tafel, ohne
	// Schülerdaten). tools sind die Werkzeuge auf der Tafel für die Übersicht.
	`CREATE TABLE vorlagen (
		id      INTEGER PRIMARY KEY AUTOINCREMENT,
		name    TEXT NOT NULL UNIQUE COLLATE NOCASE,
		tools   TEXT NOT NULL DEFAULT '[]',
		data    TEXT NOT NULL,
		updated INTEGER NOT NULL
	)`,
	// Unterrichtsverläufe: mehrere Vorlagen als Phasen, ebenfalls ohne
	// Schülerdaten. phasen sind die Namen der Phasen für die Übersicht.
	`CREATE TABLE verlaeufe (
		id      INTEGER PRIMARY KEY AUTOINCREMENT,
		name    TEXT NOT NULL UNIQUE COLLATE NOCASE,
		phasen  TEXT NOT NULL DEFAULT '[]',
		data    TEXT NOT NULL,
		updated INTEGER NOT NULL
	)`,
	// Konten der Lehrkräfte (siehe konten.go). Vorlagen und Verläufe bekommen
	// einen Besitzer (0 = gemeinsame PIN, noch keine Konten) und lassen sich
	// für alle freigeben; Namen sind nur noch je Besitzer eindeutig.
	`CREATE TABLE konten (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT NOT NULL,
		schluessel TEXT NOT NULL UNIQUE,
		pin        TEXT NOT NULL DEFAULT '',
		verwaltung INTEGER NOT NULL DEFAULT 0,
		startpin   INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE neu (
		id       INTEGER PRIMARY KEY AUTOINCREMENT,
		besitzer INTEGER NOT NULL DEFAULT 0,
		geteilt  INTEGER NOT NULL DEFAULT 0,
		name     TEXT NOT NULL COLLATE NOCASE,
		tools    TEXT NOT NULL DEFAULT '[]',
		data     TEXT NOT NULL,
		updated  INTEGER NOT NULL,
		UNIQUE (besitzer, name)
	);
	INSERT INTO neu(id, name, tools, data, updated) SELECT id, name, tools, data, updated FROM vorlagen;
	DROP TABLE vorlagen;
	ALTER TABLE neu RENAME TO vorlagen;
	CREATE TABLE neu (
		id       INTEGER PRIMARY KEY AUTOINCREMENT,
		besitzer INTEGER NOT NULL DEFAULT 0,
		geteilt  INTEGER NOT NULL DEFAULT 0,
		name     TEXT NOT NULL COLLATE NOCASE,
		phasen   TEXT NOT NULL DEFAULT '[]',
		data     TEXT NOT NULL,
		updated  INTEGER NOT NULL,
		UNIQUE (besitzer, name)
	);
	INSERT INTO neu(id, name, phasen, data, updated) SELECT id, name, phasen, data, updated FROM verlaeufe;
	DROP TABLE verlaeufe;
	ALTER TABLE neu RENAME TO verlaeufe;`,
	// Konten aus der Schulapp-Zentrale (siehe zentrale.go): zentrale ist die
	// Kennung des Kontos dort, zentrale_admin seine Rolle Admin. Solche Konten
	// haben keine eigene PIN.
	`ALTER TABLE konten ADD COLUMN zentrale TEXT;
	ALTER TABLE konten ADD COLUMN zentrale_admin INTEGER NOT NULL DEFAULT 0;
	CREATE UNIQUE INDEX konten_zentrale ON konten(zentrale) WHERE zentrale IS NOT NULL;`,
}

// Open öffnet (oder erstellt) die Datenbank unter path. Nur der Benutzer,
// unter dem der Server läuft, darf die Dateien lesen und schreiben.
func Open(path string) (*Store, error) {
	// SQLite legt neue Dateien für alle lesbar an, deshalb entsteht die leere
	// Datei hier. Die Begleitdateien (-wal, -shm) übernehmen ihre Rechte.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err == nil {
		err = f.Close()
	}
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("Datenbank anlegen: %w", err)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("Datenbank vorbereiten: %w", err)
	}
	protect(path)
	return s, nil
}

// protect nimmt anderen Benutzern des Rechners den Zugriff auf eine schon
// vorhandene Datenbank, z. B. aus einer älteren Version. Gelingt das nicht
// (etwa weil die Datei einem anderen Benutzer gehört), läuft der Server mit
// einer Warnung weiter. Windows kennt diese Rechte nicht, dort gelten die
// des Ordners.
func protect(path string) {
	if runtime.GOOS == "windows" {
		return
	}
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		fi, err := os.Stat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil && fi.Mode().Perm()&0o077 != 0 {
			err = os.Chmod(p, 0o600)
		}
		if err != nil {
			log.Printf("Warnung: Zugriffsrechte der Datenbank nicht eingeschränkt: %v", err)
		}
	}
}

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	for i := version; i < len(migrations); i++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("Migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Close schließt die Datenbank.
func (s *Store) Close() error { return s.db.Close() }

// ErrNotFound bedeutet, dass ein Schlüssel nicht existiert.
var ErrNotFound = errors.New("nicht gefunden")

// Setting liest eine Einstellung.
func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

// SetSetting schreibt eine Einstellung.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
