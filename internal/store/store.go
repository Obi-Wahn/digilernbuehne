// Package store kapselt die lokale SQLite-Datenbank.
//
// Bewusst wird hier wenig gespeichert: Einstellungen wie der PIN-Hash der
// Lehrkraft und Unterrichtsvorlagen. Schülerdaten landen nicht in der Datenbank, solange
// eine Lehrkraft das nicht ausdrücklich will (z. B. später für Sitzpläne).
package store

import (
	"database/sql"
	"errors"
	"fmt"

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
}

// Open öffnet (oder erstellt) die Datenbank unter path.
func Open(path string) (*Store, error) {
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
	return s, nil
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
