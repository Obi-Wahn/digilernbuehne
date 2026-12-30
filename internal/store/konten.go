package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Konten der Lehrkräfte. Gespeichert werden nur Name oder Kürzel, der PIN-Hash
// und die Rolle. Solange es kein Konto gibt, melden sich alle mit der
// gemeinsamen PIN an; Vorlagen und Verläufe haben dann den Besitzer 0.
//
// Der PIN-Hash der Verwaltung bleibt in den Einstellungen (AdminPINKey), wo
// vorher die gemeinsame PIN stand. So setzen die PIN-Befehle auf der
// Kommandozeile unverändert die richtige PIN.

const (
	// AdminPINKey ist die Einstellung mit dem PIN-Hash der Verwaltung bzw.,
	// solange es keine Konten gibt, der gemeinsamen PIN.
	AdminPINKey = "teacher_pin_hash"
	// MaxAccounts begrenzt die Zahl der Konten.
	MaxAccounts = 200
	// MaxAccountName ist die größte Länge eines Kontonamens in Zeichen.
	MaxAccountName = 24
)

var (
	// ErrAccountExists bedeutet, dass der Name schon vergeben ist.
	ErrAccountExists = errors.New("ein Konto mit diesem Namen gibt es schon")
	// ErrAccountsActive bedeutet, dass schon Konten eingerichtet sind.
	ErrAccountsActive = errors.New("es sind schon Konten eingerichtet")
	// ErrTooManyAccounts bedeutet, dass die Höchstzahl erreicht ist.
	ErrTooManyAccounts = fmt.Errorf("es gibt schon %d Konten, mehr sind nicht möglich", MaxAccounts)
)

// Account ist das Konto einer Lehrkraft.
type Account struct {
	ID       int64
	Name     string
	Admin    bool
	StartPIN bool   // die PIN ist vorläufig und muss ersetzt werden
	PINHash  string // bcrypt
	// Zentrale ist die Kennung des Kontos in der Schulapp-Zentrale, sonst leer.
	Zentrale string
	// ZentraleAdmin: Das Konto hat in der Zentrale die Rolle Admin.
	ZentraleAdmin bool
}

// NurZentrale meldet ein Konto, das nur über die Zentrale ankommt (ohne PIN).
func (a Account) NurZentrale() bool { return a.Zentrale != "" && !a.Admin }

// CleanAccountName prüft einen Kontonamen und fasst Leerraum zusammen.
func CleanAccountName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", errors.New("bitte einen Namen oder ein Kürzel eingeben")
	}
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxAccountName {
		return "", fmt.Errorf("der Name ist zu lang (höchstens %d Zeichen)", MaxAccountName)
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return "", errors.New("der Name enthält ungültige Zeichen")
		}
	}
	return name, nil
}

// AccountKey ist der Name zum Vergleichen: Groß- und Kleinschreibung zählt
// nicht, auch nicht bei Umlauten (das kann NOCASE von SQLite nicht).
func AccountKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

const accountColumns = `SELECT id, name, verwaltung, startpin,
	CASE WHEN verwaltung THEN COALESCE((SELECT value FROM settings WHERE key = '` + AdminPINKey + `'), '') ELSE pin END,
	COALESCE(zentrale, ''), zentrale_admin
	FROM konten `

// pinKonten sind die Konten, die sich mit PIN anmelden: alle außer denen, die
// nur über die Zentrale ankommen.
const pinKonten = `(zentrale IS NULL OR verwaltung = 1)`

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var a Account
	err := row.Scan(&a.ID, &a.Name, &a.Admin, &a.StartPIN, &a.PINHash, &a.Zentrale, &a.ZentraleAdmin)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return a, err
}

// HasAccounts meldet, ob Lehrer-Konten mit PIN eingerichtet sind. Konten, die
// nur über die Schulapp-Zentrale ankommen, zählen nicht: Mit ihnen gilt die
// gemeinsame PIN weiter.
func (s *Store) HasAccounts() (bool, error) {
	var ok bool
	err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM konten WHERE ` + pinKonten + `)`).Scan(&ok)
	return ok, err
}

// Account liefert das Konto id.
func (s *Store) Account(id int64) (Account, error) {
	return scanAccount(s.db.QueryRow(accountColumns+`WHERE id = ?`, id))
}

// AccountByName sucht ein Konto nach seinem Namen.
func (s *Store) AccountByName(name string) (Account, error) {
	return scanAccount(s.db.QueryRow(accountColumns+`WHERE schluessel = ? AND `+pinKonten, AccountKey(name)))
}

// AdminAccount liefert das Verwaltungskonto.
func (s *Store) AdminAccount() (Account, error) {
	return scanAccount(s.db.QueryRow(accountColumns + `WHERE verwaltung = 1`))
}

// Accounts liefert alle Konten, die Verwaltung zuerst, sonst nach Namen.
func (s *Store) Accounts() ([]Account, error) {
	rows, err := s.db.Query(accountColumns + `ORDER BY verwaltung DESC, schluessel`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) inTx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// SetupAccounts legt das Verwaltungskonto mit neuer PIN an. Die bisherige
// gemeinsame PIN gilt danach nicht mehr. Vorhandene Vorlagen und Verläufe
// gehören der Verwaltung und sind für alle freigegeben.
func (s *Store) SetupAccounts(name, pinHash string) (Account, error) {
	name, err := CleanAccountName(name)
	if err != nil {
		return Account{}, err
	}
	a := Account{Name: name, Admin: true, PINHash: pinHash}
	err = s.inTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM konten WHERE ` + pinKonten).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrAccountsActive
		}
		res, err := tx.Exec(`INSERT INTO konten(name, schluessel, verwaltung) VALUES(?, ?, 1)`, name, AccountKey(name))
		if err != nil {
			return err
		}
		if a.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, AdminPINKey, pinHash); err != nil {
			return err
		}
		for _, t := range []string{"vorlagen", "verlaeufe"} {
			if _, err := tx.Exec(`UPDATE `+t+` SET besitzer = ?, geteilt = 1 WHERE besitzer = 0`, a.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return a, err
}

// AddAccount legt ein Konto mit einer Start-PIN an.
func (s *Store) AddAccount(name, pinHash string) (Account, error) {
	name, err := CleanAccountName(name)
	if err != nil {
		return Account{}, err
	}
	a := Account{Name: name, StartPIN: true, PINHash: pinHash}
	err = s.inTx(func(tx *sql.Tx) error {
		var n, same int
		if err := tx.QueryRow(`SELECT COUNT(*), COUNT(CASE WHEN schluessel = ? THEN 1 END) FROM konten`, AccountKey(name)).Scan(&n, &same); err != nil {
			return err
		}
		if same > 0 {
			return ErrAccountExists
		}
		if n >= MaxAccounts {
			return ErrTooManyAccounts
		}
		res, err := tx.Exec(`INSERT INTO konten(name, schluessel, pin, startpin) VALUES(?, ?, ?, 1)`, name, AccountKey(name), pinHash)
		if err != nil {
			return err
		}
		a.ID, err = res.LastInsertId()
		return err
	})
	return a, err
}

// RenameAccount gibt einem Konto einen neuen Namen.
func (s *Store) RenameAccount(id int64, name string) error {
	name, err := CleanAccountName(name)
	if err != nil {
		return err
	}
	return s.inTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM konten WHERE schluessel = ? AND id <> ?`, AccountKey(name), id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrAccountExists
		}
		return changed(tx.Exec(`UPDATE konten SET name = ?, schluessel = ? WHERE id = ?`, name, AccountKey(name), id))
	})
}

// changed macht aus „keine Zeile geändert“ ErrNotFound.
func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetAccountPIN setzt die PIN eines Kontos. start kennzeichnet eine
// vorläufige PIN. oldHash ist der Hash, der gerade noch gelten muss, oder leer;
// so überschreibt niemand eine PIN, die inzwischen zurückgesetzt wurde.
func (s *Store) SetAccountPIN(id int64, pinHash string, start bool, oldHash string) error {
	return s.inTx(func(tx *sql.Tx) error {
		a, err := scanAccount(tx.QueryRow(accountColumns+`WHERE id = ?`, id))
		if err != nil {
			return err
		}
		if oldHash != "" && a.PINHash != oldHash {
			return ErrNotFound
		}
		if a.Admin {
			return changed(tx.Exec(`UPDATE settings SET value = ? WHERE key = ?`, pinHash, AdminPINKey))
		}
		return changed(tx.Exec(`UPDATE konten SET pin = ?, startpin = ? WHERE id = ?`, pinHash, start, id))
	})
}

// DeleteAccount löscht ein Konto samt seinen privaten Vorlagen und Verläufen.
// Freigegebene übernimmt die Verwaltung. Das Verwaltungskonto selbst lässt
// sich nicht löschen.
func (s *Store) DeleteAccount(id int64) error {
	return s.inTx(func(tx *sql.Tx) error {
		a, err := scanAccount(tx.QueryRow(accountColumns+`WHERE id = ?`, id))
		if err != nil {
			return err
		}
		if a.Admin {
			return errors.New("das Verwaltungskonto lässt sich nicht löschen")
		}
		var admin int64
		if err := tx.QueryRow(`SELECT id FROM konten WHERE verwaltung = 1`).Scan(&admin); err != nil {
			return err
		}
		for _, t := range []string{"vorlagen", "verlaeufe"} {
			if _, err := tx.Exec(`DELETE FROM `+t+` WHERE besitzer = ? AND geteilt = 0`, id); err != nil {
				return err
			}
			if err := handOver(tx, t, id, admin); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`DELETE FROM konten WHERE id = ?`, id)
		return err
	})
}

// handOver gibt alle Einträge einer Tabelle an einen anderen Besitzer. Hat er
// schon einen gleichen Namen, bekommt der Eintrag einen freien („Name (2)“).
func handOver(tx *sql.Tx, table string, from, to int64) error {
	rows, err := tx.Query(`SELECT id, name FROM `+table+` WHERE besitzer = ?`, from)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return err
		}
		names[id] = name
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for id, name := range names {
		free, err := freeName(tx, table, to, name)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE `+table+` SET besitzer = ?, name = ? WHERE id = ?`, to, free, id); err != nil {
			return err
		}
	}
	return nil
}
