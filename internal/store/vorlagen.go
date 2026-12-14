package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Grenzen für Unterrichtsvorlagen.
const (
	MaxTemplateName = 60
	MaxTemplates    = 300
	// MaxTemplateSize ist die größte Vorlage in Bytes (Whiteboard-Striche
	// können einiges ausmachen).
	MaxTemplateSize = 4 << 20
)

// ErrTemplateExists bedeutet, dass es schon eine Vorlage mit diesem Namen gibt.
var ErrTemplateExists = errors.New("es gibt schon eine Vorlage mit diesem Namen")

// TemplateInfo beschreibt eine gespeicherte Vorlage für die Übersicht.
type TemplateInfo struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Tools   []string `json:"tools"`   // IDs der Werkzeuge auf der Tafel
	Updated int64    `json:"updated"` // Unix-Millisekunden
}

// CleanTemplateName prüft den Namen einer Vorlage und fasst Leerraum zusammen.
func CleanTemplateName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", errors.New("bitte einen Namen für die Vorlage eingeben")
	}
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxTemplateName {
		return "", errors.New("der Name ist zu lang (höchstens 60 Zeichen)")
	}
	return name, nil
}

// Templates liefert alle Vorlagen, nach Namen sortiert.
func (s *Store) Templates() ([]TemplateInfo, error) {
	rows, err := s.db.Query(`SELECT id, name, tools, updated FROM vorlagen ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateInfo{}
	for rows.Next() {
		var t TemplateInfo
		var ts string
		if err := rows.Scan(&t.ID, &t.Name, &ts, &t.Updated); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(ts), &t.Tools) != nil || t.Tools == nil {
			t.Tools = []string{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Template liefert Name und Inhalt einer Vorlage.
func (s *Store) Template(id int64) (name string, data []byte, err error) {
	err = s.db.QueryRow(`SELECT name, data FROM vorlagen WHERE id = ?`, id).Scan(&name, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return name, data, err
}

// SaveTemplate speichert eine Vorlage. Gibt es den Namen schon, wird sie
// nur mit replace überschrieben, sonst kommt ErrTemplateExists.
func (s *Store) SaveTemplate(name string, toolIDs []string, data []byte, replace bool) (TemplateInfo, error) {
	name, err := CleanTemplateName(name)
	if err != nil {
		return TemplateInfo{}, err
	}
	if len(data) > MaxTemplateSize {
		return TemplateInfo{}, errors.New("die Vorlage ist zu groß")
	}
	if toolIDs == nil {
		toolIDs = []string{}
	}
	ts, _ := json.Marshal(toolIDs)
	now := time.Now().UnixMilli()

	tx, err := s.db.Begin()
	if err != nil {
		return TemplateInfo{}, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRow(`SELECT id FROM vorlagen WHERE name = ?`, name).Scan(&id)
	switch {
	case err == nil:
		if !replace {
			return TemplateInfo{}, ErrTemplateExists
		}
		_, err = tx.Exec(`UPDATE vorlagen SET name = ?, tools = ?, data = ?, updated = ? WHERE id = ?`, name, string(ts), data, now, id)
	case errors.Is(err, sql.ErrNoRows):
		var n int
		if err = tx.QueryRow(`SELECT COUNT(*) FROM vorlagen`).Scan(&n); err != nil {
			return TemplateInfo{}, err
		}
		if n >= MaxTemplates {
			return TemplateInfo{}, errors.New("es sind schon zu viele Vorlagen gespeichert, bitte alte löschen")
		}
		var res sql.Result
		res, err = tx.Exec(`INSERT INTO vorlagen(name, tools, data, updated) VALUES(?, ?, ?, ?)`, name, string(ts), data, now)
		if err == nil {
			id, err = res.LastInsertId()
		}
	}
	if err != nil {
		return TemplateInfo{}, err
	}
	if err := tx.Commit(); err != nil {
		return TemplateInfo{}, err
	}
	return TemplateInfo{ID: id, Name: name, Tools: toolIDs, Updated: now}, nil
}

// FreeTemplateName liefert name oder, falls vergeben, „name (2)“, „name (3)“ …
func (s *Store) FreeTemplateName(name string) (string, error) {
	name, err := CleanTemplateName(name)
	if err != nil {
		return "", err
	}
	try := name
	for i := 2; i < 1000; i++ {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM vorlagen WHERE name = ?`, try).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return try, nil
		}
		suffix := " (" + strconv.Itoa(i) + ")"
		base := []rune(name)
		if len(base)+utf8.RuneCountInString(suffix) > MaxTemplateName {
			base = base[:MaxTemplateName-utf8.RuneCountInString(suffix)]
		}
		try = strings.TrimSpace(string(base)) + suffix
	}
	return "", ErrTemplateExists
}

// RenameTemplate gibt einer Vorlage einen neuen Namen.
func (s *Store) RenameTemplate(id int64, name string) error {
	name, err := CleanTemplateName(name)
	if err != nil {
		return err
	}
	var other int64
	err = s.db.QueryRow(`SELECT id FROM vorlagen WHERE name = ?`, name).Scan(&other)
	if err == nil && other != id {
		return ErrTemplateExists
	}
	res, err := s.db.Exec(`UPDATE vorlagen SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteTemplate löscht eine Vorlage.
func (s *Store) DeleteTemplate(id int64) error {
	res, err := s.db.Exec(`DELETE FROM vorlagen WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
