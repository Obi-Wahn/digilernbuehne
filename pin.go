package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/obi-wahn/digilernbuehne/internal/server"
	"github.com/obi-wahn/digilernbuehne/internal/store"
)

// Exit-Codes der PIN-Befehle. Sie sind Teil der dokumentierten
// Schnittstelle (README, Abschnitt "PIN verwalten") und dürfen sich nicht
// ändern.
const (
	exitOK          = 0
	exitFehler      = 1 // Datenordner oder Datenbank nicht nutzbar
	exitUngueltig   = 2 // falsche Angaben, z. B. PIN zu kurz
	dbDateiname     = "digilernbuehne.db"
	pinStdinMaxLaen = 1024
)

// pinBefehl beschreibt, welche PIN-Aktion auf der Kommandozeile gewählt wurde.
type pinBefehl struct {
	setzen string // -pin
	stdin  bool   // -pin-stdin
	neu    bool   // -neue-pin
	status bool   // -pin-status
	json   bool   // -json
}

func (b pinBefehl) aktiv() bool {
	return b.setzen != "" || b.stdin || b.neu || b.status
}

// pinAntwort ist die maschinenlesbare Ausgabe bei -json.
type pinAntwort struct {
	OK     bool   `json:"ok"`
	Action string `json:"action,omitempty"` // "set", "new", "status"
	PIN    string `json:"pin,omitempty"`    // nur bei "new"
	PINSet *bool  `json:"pin_set,omitempty"`
	// Account ist der Name des Verwaltungskontos, zu dem die PIN gehört. Fehlt,
	// solange keine Lehrer-Konten eingerichtet sind.
	Account   string `json:"account,omitempty"`
	Error     string `json:"error,omitempty"`
	ErrorCode string `json:"error_code,omitempty"` // "usage", "invalid_pin", "storage"
}

type pinFehler struct {
	code     string
	exitCode int
	err      error
}

func (e *pinFehler) Error() string { return e.err.Error() }

func ungueltig(code string, err error) *pinFehler {
	return &pinFehler{code: code, exitCode: exitUngueltig, err: err}
}

func speicherFehler(err error) *pinFehler {
	return &pinFehler{code: "storage", exitCode: exitFehler, err: err}
}

// pinAusfuehren führt den PIN-Befehl aus, schreibt das Ergebnis nach out
// und gibt den Exit-Code zurück. Der Server darf dabei laufen: die neue
// PIN gilt sofort, bestehende Anmeldungen der Lehrkraft verfallen.
func pinAusfuehren(b pinBefehl, dataDir string, in io.Reader, out, errOut io.Writer) int {
	antwort, err := pinAktion(b, dataDir, in)
	if err != nil {
		var pf *pinFehler
		if !errors.As(err, &pf) {
			pf = speicherFehler(err)
		}
		if b.json {
			writeJSON(out, pinAntwort{OK: false, Error: pf.Error(), ErrorCode: pf.code})
		} else {
			fmt.Fprintln(errOut, "Fehler:", pf.Error())
		}
		return pf.exitCode
	}
	if b.json {
		writeJSON(out, antwort)
		return exitOK
	}
	switch antwort.Action {
	case "set":
		fmt.Fprintln(out, "Die PIN wurde geändert.")
	case "new":
		fmt.Fprintln(out, "Neue PIN für die Lehrkraft:", antwort.PIN)
	case "status":
		if *antwort.PINSet {
			fmt.Fprintln(out, "Eine PIN ist gesetzt.")
		} else {
			fmt.Fprintln(out, "Es ist noch keine PIN gesetzt.")
		}
	}
	if antwort.Account != "" {
		fmt.Fprintln(out, "Sie gehört zum Verwaltungskonto:", antwort.Account)
	}
	return exitOK
}

func pinAktion(b pinBefehl, dataDir string, in io.Reader) (pinAntwort, error) {
	n := 0
	for _, an := range []bool{b.setzen != "", b.stdin, b.neu, b.status} {
		if an {
			n++
		}
	}
	if n != 1 {
		return pinAntwort{}, ungueltig("usage", errors.New("bitte genau eine der Optionen -pin, -pin-stdin, -neue-pin oder -pin-status angeben"))
	}

	pin := b.setzen
	if b.stdin {
		var err error
		if pin, err = leseStdinPIN(in); err != nil {
			return pinAntwort{}, err
		}
	}
	if (b.setzen != "" || b.stdin) && (len(pin) < 4 || len(pin) > 64) {
		return pinAntwort{}, ungueltig("invalid_pin", server.ErrInvalidPIN)
	}

	dbPfad := filepath.Join(dataDir, dbDateiname)
	if b.status {
		// Den Status abzufragen soll nichts anlegen.
		if _, err := os.Stat(dbPfad); errors.Is(err, os.ErrNotExist) {
			return pinAntwort{OK: true, Action: "status", PINSet: ptr(false)}, nil
		}
	} else if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return pinAntwort{}, speicherFehler(fmt.Errorf("Datenordner anlegen: %w", err))
	}

	st, err := store.Open(dbPfad)
	if err != nil {
		return pinAntwort{}, speicherFehler(err)
	}
	defer st.Close()
	auth := server.NewAuth(st)
	konto, err := st.AdminAccount()
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return pinAntwort{}, speicherFehler(err)
	}

	switch {
	case b.status:
		ok, err := auth.HasPIN()
		if err != nil {
			return pinAntwort{}, speicherFehler(err)
		}
		return pinAntwort{OK: true, Action: "status", PINSet: ptr(ok), Account: konto.Name}, nil
	case b.neu:
		pin = server.RandomPIN()
		if err := auth.SetPIN(pin); err != nil {
			return pinAntwort{}, speicherFehler(err)
		}
		return pinAntwort{OK: true, Action: "new", PIN: pin, Account: konto.Name}, nil
	default:
		if err := auth.SetPIN(pin); err != nil {
			if errors.Is(err, server.ErrInvalidPIN) {
				return pinAntwort{}, ungueltig("invalid_pin", err)
			}
			return pinAntwort{}, speicherFehler(err)
		}
		return pinAntwort{OK: true, Action: "set", Account: konto.Name}, nil
	}
}

// leseStdinPIN liest die PIN aus der ersten Zeile der Standardeingabe.
// So taucht sie nicht in der Prozessliste auf.
func leseStdinPIN(in io.Reader) (string, error) {
	r := bufio.NewReader(io.LimitReader(in, pinStdinMaxLaen))
	line, err := r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", speicherFehler(fmt.Errorf("PIN von der Standardeingabe lesen: %w", err))
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func ptr[T any](v T) *T { return &v }
