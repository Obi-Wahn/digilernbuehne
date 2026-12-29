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
	Own     bool     `json:"own"`     // gehört dem fragenden Konto
	Shared  bool     `json:"shared"`  // für alle Konten freigegeben
	Owner   string   `json:"owner"`   // Name des Besitzers, leer ohne Konten
}

// Collection ist die Sammlung der Vorlagen oder der Verläufe aus Sicht eines
// Kontos: Es sieht und lädt eigene und freigegebene Einträge, ändert aber nur
// eigene. Ohne Konten ist der Besitzer 0, dann gehört alles allen.
type Collection struct {
	db *sql.DB
	// table und column stehen fest im Code und kommen nie aus einer Anfrage.
	table, column string
	maxSize       int
	owner         int64
}

// Templates ist die Sammlung der Unterrichtsvorlagen für das Konto owner.
func (s *Store) Templates(owner int64) Collection {
	return Collection{s.db, "vorlagen", "tools", MaxTemplate, owner}
}

// Flows ist die Sammlung der Unterrichtsverläufe für das Konto owner.
func (s *Store) Flows(owner int64) Collection {
	return Collection{s.db, "verlaeufe", "phasen", MaxFlow, owner}
}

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

// All liefert alle eigenen und freigegebenen Einträge, nach Namen sortiert.
func (c Collection) All() ([]Entry, error) {
	rows, err := c.db.Query(c.q(`SELECT t.id, t.name, t.{c}, t.updated, t.besitzer = ?, t.geteilt, COALESCE(k.name, '')
		FROM {t} t LEFT JOIN konten k ON k.id = t.besitzer
		WHERE t.besitzer = ? OR t.geteilt ORDER BY t.name COLLATE NOCASE, t.id`), c.owner, c.owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var list string
		if err := rows.Scan(&e.ID, &e.Name, &list, &e.Updated, &e.Own, &e.Shared, &e.Owner); err != nil {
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
	err = c.db.QueryRow(c.q(`SELECT name, data FROM {t} WHERE id = ? AND (besitzer = ? OR geteilt)`), id, c.owner).Scan(&name, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return name, data, err
}

// Save speichert einen eigenen Eintrag. Gibt es den Namen schon, wird er nur mit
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
	var shared bool
	err = tx.QueryRow(c.q(`SELECT id, geteilt FROM {t} WHERE besitzer = ? AND name = ?`), c.owner, name).Scan(&id, &shared)
	switch {
	case err == nil:
		if !replace {
			return Entry{}, ErrExists
		}
		_, err = tx.Exec(c.q(`UPDATE {t} SET name = ?, {c} = ?, data = ?, updated = ? WHERE id = ?`), name, string(ls), data, now, id)
	case errors.Is(err, sql.ErrNoRows):
		var n int
		if err = tx.QueryRow(c.q(`SELECT COUNT(*) FROM {t} WHERE besitzer = ?`), c.owner).Scan(&n); err != nil {
			return Entry{}, err
		}
		if n >= MaxEntries {
			return Entry{}, errors.New("es ist schon zu viel gespeichert, bitte Altes löschen")
		}
		var res sql.Result
		res, err = tx.Exec(c.q(`INSERT INTO {t}(besitzer, name, {c}, data, updated) VALUES(?, ?, ?, ?, ?)`), c.owner, name, string(ls), data, now)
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
	return Entry{ID: id, Name: name, List: list, Updated: now, Own: true, Shared: shared}, nil
}

// FreeName liefert name oder, falls vergeben, „name (2)“, „name (3)“ …
func (c Collection) FreeName(name string) (string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", err
	}
	return freeName(c.db, c.table, c.owner, name)
}

func freeName(db interface {
	QueryRow(string, ...any) *sql.Row
}, table string, owner int64, name string) (string, error) {
	try := name
	for i := 2; i < 1000; i++ {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE besitzer = ? AND name = ?`, owner, try).Scan(&n); err != nil {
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

// Rename gibt einem eigenen Eintrag einen neuen Namen.
func (c Collection) Rename(id int64, name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	var other int64
	err = c.db.QueryRow(c.q(`SELECT id FROM {t} WHERE besitzer = ? AND name = ?`), c.owner, name).Scan(&other)
	if err == nil && other != id {
		return ErrExists
	}
	return changed(c.db.Exec(c.q(`UPDATE {t} SET name = ? WHERE id = ? AND besitzer = ?`), name, id, c.owner))
}

// Share gibt einen eigenen Eintrag für alle Konten frei oder nimmt das zurück.
func (c Collection) Share(id int64, on bool) error {
	return changed(c.db.Exec(c.q(`UPDATE {t} SET geteilt = ? WHERE id = ? AND besitzer = ?`), on, id, c.owner))
}

// Delete löscht einen eigenen Eintrag.
func (c Collection) Delete(id int64) error {
	return changed(c.db.Exec(c.q(`DELETE FROM {t} WHERE id = ? AND besitzer = ?`), id, c.owner))
}
