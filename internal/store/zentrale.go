package store

import (
	"database/sql"
	"errors"
	"strings"
)

// Konten aus der Schulapp-Zentrale. Kommt eine Lehrkraft mit einem
// Einmal-Schlüssel der Zentrale, bekommt sie hier ein Konto ohne PIN, das über
// die Kennung der Zentrale (Spalte zentrale) gefunden wird. Der erste Admin der
// Zentrale wird mit einem schon vorhandenen Verwaltungskonto verbunden, damit
// dessen Vorlagen und Verläufe bei ihm bleiben. Die PIN-Anmeldung ändert sich
// dadurch nicht: Die gemeinsame PIN bzw. die PIN der Verwaltung gilt weiter.

// MaxZentraleID ist die größte Länge einer Kennung aus der Zentrale.
const MaxZentraleID = 64

// zentraleSchluessel ist der Vergleichsname eines Kontos aus der Zentrale. Er
// enthält ein Steuerzeichen und kann deshalb mit keinem eingegebenen Namen
// zusammenfallen (CleanAccountName lässt keine zu).
func zentraleSchluessel(id string) string { return "zentrale\x1f" + id }

// ErrZentraleID bedeutet eine leere oder zu lange Kennung.
var ErrZentraleID = errors.New("ungültige Kennung aus der Zentrale")

// zentraleName kürzt einen langen Namen aus der Zentrale, dort dürfen sie länger
// sein als hier. Nur ohne brauchbaren Namen steht die Kennung da.
func zentraleName(name, id string) string {
	name, err := CleanAccountName(kuerzeKontoName(strings.Join(strings.Fields(name), " ")))
	if err != nil {
		name = kuerzeKontoName(id)
	}
	return name
}

func kuerzeKontoName(name string) string {
	if r := []rune(name); len(r) > MaxAccountName {
		return strings.TrimSpace(string(r[:MaxAccountName-1])) + "…"
	}
	return name
}

// ZentraleAccount liefert das Konto zur Kennung id aus der Zentrale und legt es
// beim ersten Mal an. name und admin kommen jedes Mal neu aus der Zentrale.
func (s *Store) ZentraleAccount(id, name string, admin bool) (Account, error) {
	var a Account
	err := s.inTx(func(tx *sql.Tx) error {
		var err error
		a, err = zentraleAccountTx(tx, id, name, admin)
		return err
	})
	return a, err
}

func zentraleAccountTx(tx *sql.Tx, id, name string, admin bool) (Account, error) {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > MaxZentraleID {
		return Account{}, ErrZentraleID
	}
	a, err := scanAccount(tx.QueryRow(accountColumns+`WHERE zentrale = ?`, id))
	if err == nil {
		if a.NurZentrale() {
			a.Name = zentraleName(name, id)
			if _, err := tx.Exec(`UPDATE konten SET name = ? WHERE id = ?`, a.Name, a.ID); err != nil {
				return a, err
			}
		}
		a.ZentraleAdmin = admin
		_, err = tx.Exec(`UPDATE konten SET zentrale_admin = ? WHERE id = ?`, admin, a.ID)
		return a, err
	}
	if !errors.Is(err, ErrNotFound) {
		return a, err
	}
	if admin {
		// Der erste Admin übernimmt die vorhandene Verwaltung (mit ihrer PIN).
		v, err := scanAccount(tx.QueryRow(accountColumns + `WHERE verwaltung = 1 AND zentrale IS NULL`))
		if err == nil {
			_, err = tx.Exec(`UPDATE konten SET zentrale = ?, zentrale_admin = 1 WHERE id = ?`, id, v.ID)
			v.Zentrale, v.ZentraleAdmin = id, true
			return v, err
		}
		if !errors.Is(err, ErrNotFound) {
			return v, err
		}
	}
	var n, pin int
	if err := tx.QueryRow(`SELECT COUNT(*), COUNT(CASE WHEN `+pinKonten+` THEN 1 END) FROM konten`).Scan(&n, &pin); err != nil {
		return Account{}, err
	}
	if n >= MaxAccounts {
		return Account{}, ErrTooManyAccounts
	}
	if pin == 0 {
		// Noch die gemeinsame PIN: Was bisher da ist, bleibt für alle sichtbar,
		// auch für die neuen Konten aus der Zentrale.
		for _, t := range []string{"vorlagen", "verlaeufe"} {
			if _, err := tx.Exec(`UPDATE ` + t + ` SET geteilt = 1 WHERE besitzer = 0`); err != nil {
				return Account{}, err
			}
		}
	}
	a = Account{Name: zentraleName(name, id), Zentrale: id, ZentraleAdmin: admin}
	res, err := tx.Exec(`INSERT INTO konten(name, schluessel, zentrale, zentrale_admin) VALUES(?, ?, ?, ?)`,
		a.Name, zentraleSchluessel(id), id, admin)
	if err != nil {
		return a, err
	}
	a.ID, err = res.LastInsertId()
	return a, err
}

// HandOverZentrale gibt alle Vorlagen und Verläufe des Kontos alt aus der
// Zentrale (auch private) an das Konto neu und löscht alt. Ist alt mit der
// Verwaltung verbunden, bleibt die Verwaltung bestehen, nur die Verbindung
// fällt weg. Liefert das Konto von alt (ID 0, wenn es keins gab) und wie viele
// Vorlagen und Verläufe übergeben wurden.
func (s *Store) HandOverZentrale(alt, neu, neuName string) (from Account, vorlagen, verlaeufe int, err error) {
	err = s.inTx(func(tx *sql.Tx) error {
		from, err = scanAccount(tx.QueryRow(accountColumns+`WHERE zentrale = ?`, strings.TrimSpace(alt)))
		if errors.Is(err, ErrNotFound) {
			from = Account{}
			return nil
		}
		if err != nil {
			return err
		}
		if from.Admin {
			// Die Verwaltung bleibt mit ihrer PIN; ihre Sachen bleiben bei ihr.
			_, err = tx.Exec(`UPDATE konten SET zentrale = NULL, zentrale_admin = 0 WHERE id = ?`, from.ID)
			return err
		}
		to, err := zentraleAccountTx(tx, neu, neuName, true)
		if err != nil {
			return err
		}
		for _, t := range []struct {
			table string
			n     *int
		}{{"vorlagen", &vorlagen}, {"verlaeufe", &verlaeufe}} {
			if err := tx.QueryRow(`SELECT COUNT(*) FROM `+t.table+` WHERE besitzer = ?`, from.ID).Scan(t.n); err != nil {
				return err
			}
			if err := handOver(tx, t.table, from.ID, to.ID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`DELETE FROM konten WHERE id = ?`, from.ID)
		return err
	})
	return from, vorlagen, verlaeufe, err
}
