package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Unterrichtsvorlagen und Unterrichtsverläufe liegen gleich in der Datenbank:
// Name, Inhalt als JSON und eine kurze Liste für die Übersicht. Eine
// Sammlung verwaltet eine der beiden Tabellen.

// Grenzen für Vorlagen und Verläufe.
const (
	MaxName     = 60
	MaxEntries  = 300
	MaxTemplate = 4 << 20 // Bytes; Whiteboard-Striche können einiges ausmachen
	MaxFlow     = 9 << 20 // Bytes; etwas mehr als room.MaxFlowSize für die Hülle
)

// ErrExists bedeutet, dass der Name schon vergeben ist.
var ErrExists = errors.New("diesen Namen gibt es schon")

// Entry beschreibt einen gespeicherten Eintrag für die Übersicht.
type Entry struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	List    []string `json:"list"`    // Vorlage: IDs der Werkzeuge; Verlauf: Namen der Phasen
	Updated int64    `json:"updated"` // Unix-Millisekunden
}

// Collection ist die Sammlung der Vorlagen oder der Verläufe.
type Collection struct {
	db *sql.DB
	// table und column stehen fest im Code und kommen nie aus einer Anfrage.
	table, column string
	maxSize       int
}

// Templates ist die Sammlung der Unterrichtsvorlagen.
func (s *Store) Templates() Collection { return Collection{s.db, "vorlagen", "tools", MaxTemplate} }

// Flows ist die Sammlung der Unterrichtsverläufe.
func (s *Store) Flows() Collection { return Collection{s.db, "verlaeufe", "phasen", MaxFlow} }

// MaxSize ist die größte erlaubte Länge eines Inhalts in Bytes.
func (c Collection) MaxSize() int { return c.maxSize }

// q setzt Tabelle und Spalte in eine Abfrage ein.
func (c Collection) q(query string) string {
	return strings.NewReplacer("{t}", c.table, "{c}", c.column).Replace(query)
}

// CleanName prüft einen Namen und fasst Leerraum zusammen.
func CleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", errors.New("bitte einen Namen eingeben")
	}
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxName {
		return "", fmt.Errorf("der Name ist zu lang (höchstens %d Zeichen)", MaxName)
	}
	return name, nil
}

// All liefert alle Einträge, nach Namen sortiert.
func (c Collection) All() ([]Entry, error) {
	rows, err := c.db.Query(c.q(`SELECT id, name, {c}, updated FROM {t} ORDER BY name COLLATE NOCASE`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var list string
		if err := rows.Scan(&e.ID, &e.Name, &list, &e.Updated); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(list), &e.List) != nil || e.List == nil {
			e.List = []string{}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Get liefert Name und Inhalt eines Eintrags.
func (c Collection) Get(id int64) (name string, data []byte, err error) {
	err = c.db.QueryRow(c.q(`SELECT name, data FROM {t} WHERE id = ?`), id).Scan(&name, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return name, data, err
}

// Save speichert einen Eintrag. Gibt es den Namen schon, wird er nur mit
// replace überschrieben, sonst kommt ErrExists.
func (c Collection) Save(name string, list []string, data []byte, replace bool) (Entry, error) {
	name, err := CleanName(name)
	if err != nil {
		return Entry{}, err
	}
	if len(data) > c.maxSize {
		return Entry{}, errors.New("der Inhalt ist zu groß")
	}
	if list == nil {
		list = []string{}
	}
	ls, _ := json.Marshal(list)
	now := time.Now().UnixMilli()

	tx, err := c.db.Begin()
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRow(c.q(`SELECT id FROM {t} WHERE name = ?`), name).Scan(&id)
	switch {
	case err == nil:
		if !replace {
			return Entry{}, ErrExists
		}
		_, err = tx.Exec(c.q(`UPDATE {t} SET name = ?, {c} = ?, data = ?, updated = ? WHERE id = ?`), name, string(ls), data, now, id)
	case errors.Is(err, sql.ErrNoRows):
		var n int
		if err = tx.QueryRow(c.q(`SELECT COUNT(*) FROM {t}`)).Scan(&n); err != nil {
			return Entry{}, err
		}
		if n >= MaxEntries {
			return Entry{}, errors.New("es ist schon zu viel gespeichert, bitte Altes löschen")
		}
		var res sql.Result
		res, err = tx.Exec(c.q(`INSERT INTO {t}(name, {c}, data, updated) VALUES(?, ?, ?, ?)`), name, string(ls), data, now)
		if err == nil {
			id, err = res.LastInsertId()
		}
	}
	if err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return Entry{ID: id, Name: name, List: list, Updated: now}, nil
}

// FreeName liefert name oder, falls vergeben, „name (2)“, „name (3)“ …
func (c Collection) FreeName(name string) (string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", err
	}
	try := name
	for i := 2; i < 1000; i++ {
		var n int
		if err := c.db.QueryRow(c.q(`SELECT COUNT(*) FROM {t} WHERE name = ?`), try).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return try, nil
		}
		suffix := " (" + strconv.Itoa(i) + ")"
		base := []rune(name)
		if len(base)+utf8.RuneCountInString(suffix) > MaxName {
			base = base[:MaxName-utf8.RuneCountInString(suffix)]
		}
		try = strings.TrimSpace(string(base)) + suffix
	}
	return "", ErrExists
}

// Rename gibt einem Eintrag einen neuen Namen.
func (c Collection) Rename(id int64, name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	var other int64
	err = c.db.QueryRow(c.q(`SELECT id FROM {t} WHERE name = ?`), name).Scan(&other)
	if err == nil && other != id {
		return ErrExists
	}
	res, err := c.db.Exec(c.q(`UPDATE {t} SET name = ? WHERE id = ?`), name, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete löscht einen Eintrag.
func (c Collection) Delete(id int64) error {
	res, err := c.db.Exec(c.q(`DELETE FROM {t} WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
