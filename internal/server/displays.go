package server

import (
	"crypto/rand"
	"errors"
	"math/big"
	"sort"
	"strings"
	"sync"
	"time"
)

// Eine Anzeige ist ein Tafel-Gerät, das noch keinem Raum zugeordnet ist. Es
// zeigt Datum und Uhrzeit und einen kurzen Anzeigecode, bis die Lehrkraft
// ihm eine Tafel zuweist. Anzeigen leben nur im Arbeitsspeicher.

const (
	displayAlphabet   = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	displayCodeLength = 3
)

// ErrNoDisplay bedeutet, dass keine wartende Anzeige mit diesem Code existiert.
var ErrNoDisplay = errors.New("diese Anzeige wartet nicht (mehr)")

type waitingDisplay struct {
	code   string
	since  time.Time
	assign chan string // erhält genau einen Raumcode
}

// DisplayInfo beschreibt eine wartende Anzeige für die Lehrkraft.
type DisplayInfo struct {
	Code  string `json:"code"`
	Since int64  `json:"since"`
}

type displays struct {
	mu sync.Mutex
	m  map[string]*waitingDisplay
}

func newDisplays() *displays {
	return &displays{m: map[string]*waitingDisplay{}}
}

// add meldet eine wartende Anzeige an. Ist preferred noch frei und gültig
// (z. B. nach einem Neuladen), behält die Anzeige ihren Code.
func (d *displays) add(preferred string) *waitingDisplay {
	d.mu.Lock()
	defer d.mu.Unlock()
	code := strings.ToUpper(strings.TrimSpace(preferred))
	if !validDisplayCode(code) || d.m[code] != nil {
		for {
			code = randomDisplayCode()
			if d.m[code] == nil {
				break
			}
		}
	}
	w := &waitingDisplay{code: code, since: time.Now(), assign: make(chan string, 1)}
	d.m[code] = w
	return w
}

// remove meldet die Anzeige ab (Verbindung getrennt oder Tafel zugewiesen).
func (d *displays) remove(w *waitingDisplay) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.m[w.code] == w {
		delete(d.m, w.code)
	}
}

// assign schickt der wartenden Anzeige code den Raum roomCode.
func (d *displays) assign(code, roomCode string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := d.m[strings.ToUpper(strings.TrimSpace(code))]
	if w == nil {
		return ErrNoDisplay
	}
	delete(d.m, w.code)
	w.assign <- roomCode
	return nil
}

// list liefert alle wartenden Anzeigen, älteste zuerst.
func (d *displays) list() []DisplayInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]DisplayInfo, 0, len(d.m))
	for _, w := range d.m {
		out = append(out, DisplayInfo{w.code, w.since.UnixMilli()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since < out[j].Since })
	return out
}

func validDisplayCode(s string) bool {
	if len(s) != displayCodeLength {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune(displayAlphabet, r) {
			return false
		}
	}
	return true
}

func randomDisplayCode() string {
	var b strings.Builder
	n := big.NewInt(int64(len(displayAlphabet)))
	for range displayCodeLength {
		i, err := rand.Int(rand.Reader, n)
		if err != nil {
			panic(err)
		}
		b.WriteByte(displayAlphabet[i.Int64()])
	}
	return b.String()
}
