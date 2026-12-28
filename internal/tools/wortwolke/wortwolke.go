// Package wortwolke sammelt Wörter der Klasse und zeigt sie als Wortwolke.
// Schüler schicken Wörter von ihren Geräten, die Lehrkraft sieht sie zuerst
// und gibt sie frei. Nur freigegebene Wörter erscheinen auf der Tafel; je
// öfter ein Wort genannt wurde, desto größer steht es da.
//
// Gleiche Wörter werden ohne Rücksicht auf Groß- und Kleinschreibung
// zusammengezählt. Wird ein schon freigegebenes Wort erneut eingeschickt,
// zählt es sofort mit; ein abgelehntes bleibt abgelehnt.
//
// Niemand sieht, wer welches Wort geschickt hat, auch die Lehrkraft nicht.
// Jedes Gerät sieht nur seine eigenen Wörter. Alles liegt nur im
// Arbeitsspeicher; verlässt ein Schüler den Raum, wird die Verbindung
// zwischen Gerät und Wörtern gelöscht. Damit Limit und Duplikatprüfung auch
// nach einem Neuverbinden gelten, bleiben nur Prüfwerte zurück. Aus ihnen
// lässt sich ohne die Kennung des Geräts nicht ablesen, wer was schickte.
package wortwolke

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	maxWordLen   = 30
	maxPromptLen = 150
	maxWords     = 300 // verschiedene Wörter insgesamt
	defaultLimit = 3
)

// Erlaubte Werte für „Wörter pro Person“; 0 heißt unbegrenzt.
var limits = map[int]bool{1: true, 3: true, 5: true, 10: true, 0: true}

// Status eines Worts.
const (
	Pending  = "wartet"
	Approved = "frei"
	Rejected = "abgelehnt"
)

// Tool ist das Werkzeug „Wortwolke“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "wortwolke",
		Name:        "Wortwolke",
		Description: "Schüler schicken Wörter, die Lehrkraft gibt sie frei, die Tafel zeigt sie als Wolke.",
		StudentView: true,
		Size:        [2]float64{10.0 / 24, 6.0 / 12},
	}
}

func (Tool) New() tools.Instance { return newInstance() }

func newInstance() *instance {
	return &instance{
		words: map[string]*word{}, mine: map[string][]string{}, used: map[mark]int{}, sent: map[mark]bool{},
		limit: defaultLimit, open: true,
	}
}

type word struct {
	text   string // erste eingeschickte Schreibweise
	count  int
	status string
	order  int // Reihenfolge des ersten Eintreffens
}

type instance struct {
	prompt string
	limit  int  // Wörter pro Gerät, 0 = unbegrenzt
	open   bool // Einsendungen möglich
	words  map[string]*word
	next   int

	mine map[string][]string // ClientID -> eigene Wörter (Schlüssel), solange verbunden

	// Diese beiden überdauern das Verlassen des Raums, deshalb ohne ClientID.
	used map[mark]int  // Prüfwert des Geräts -> Zahl eingeschickter Wörter
	sent map[mark]bool // Prüfwerte aus Gerät und Wort: schon geschickt
}

// mark ist ein Prüfwert aus der zufälligen Kennung eines Geräts und
// wahlweise einem Wort. Kommt das Gerät wieder, entsteht derselbe Wert.
type mark [sha256.Size]byte

func deviceMark(clientID string) mark { return sha256.Sum256([]byte(clientID)) }

// wordMark trennt mit einem Nullbyte, das weder in Kennungen noch in
// bereinigten Wörtern vorkommt.
func wordMark(clientID, key string) mark {
	return sha256.Sum256([]byte(clientID + "\x00" + key))
}

// Clean bereinigt ein eingeschicktes Wort und liefert Anzeigetext und
// Schlüssel zum Zusammenzählen.
func Clean(raw string) (text, key string, err error) {
	text = strings.Join(strings.FieldsFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
	text = strings.Trim(text, ".,;:!?\"'„“”‚‘’»«()[]{}")
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "", errors.New("Bitte ein Wort eingeben.")
	}
	if len([]rune(text)) > maxWordLen {
		return "", "", errors.New("Das ist zu lang (höchstens 30 Zeichen).")
	}
	if !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return "", "", errors.New("Bitte ein Wort mit Buchstaben oder Ziffern eingeben.")
	}
	return text, strings.ToLower(text), nil
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	var p struct {
		Text  string `json:"text"`
		Key   string `json:"key"`
		Limit int    `json:"limit"`
		On    bool   `json:"on"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
	}
	if a.Role == tools.RoleStudent {
		if action != "submit" {
			return tools.ErrUnknownAction(action)
		}
		return in.submit(a.ClientID, p.Text)
	}
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	switch action {
	case "prompt":
		q := strings.Join(strings.Fields(p.Text), " ")
		if len([]rune(q)) > maxPromptLen {
			return errors.New("Die Frage ist zu lang (höchstens 150 Zeichen).")
		}
		in.prompt = q
	case "limit":
		if !limits[p.Limit] {
			return errors.New("ungültige Anzahl")
		}
		in.limit = p.Limit
	case "open":
		in.open = p.On
	case "approve", "reject":
		w := in.words[p.Key]
		if w == nil {
			return nil
		}
		if action == "approve" {
			w.status = Approved
		} else {
			w.status = Rejected
		}
	case "approveAll":
		for _, w := range in.words {
			if w.status == Pending {
				w.status = Approved
			}
		}
	case "clear":
		*in = instance{
			prompt: in.prompt, limit: in.limit, open: in.open,
			words: map[string]*word{}, mine: map[string][]string{}, used: map[mark]int{}, sent: map[mark]bool{},
		}
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) submit(clientID, raw string) error {
	if !in.open {
		return errors.New("Gerade können keine Wörter geschickt werden.")
	}
	device := deviceMark(clientID)
	if in.limit > 0 && in.used[device] >= in.limit {
		return errors.New("Du hast schon alle deine Wörter geschickt.")
	}
	text, key, err := Clean(raw)
	if err != nil {
		return err
	}
	sent := wordMark(clientID, key)
	if in.sent[sent] {
		return errors.New("Dieses Wort hast du schon geschickt.")
	}
	w := in.words[key]
	if w == nil {
		if len(in.words) >= maxWords {
			return errors.New("Die Wortwolke ist voll.")
		}
		w = &word{text: text, status: Pending, order: in.next}
		in.next++
		in.words[key] = w
	}
	w.count++
	in.used[device]++
	in.sent[sent] = true
	in.mine[clientID] = append(in.mine[clientID], key)
	return nil
}

// list liefert die Wörter mit einem Status, die häufigsten zuerst.
func (in *instance) list(status string) []*word {
	var out []*word
	for _, w := range in.words {
		if w.status == status {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].count != out[j].count {
			return out[i].count > out[j].count
		}
		return out[i].order < out[j].order
	})
	return out
}

func items(ws []*word, withKey bool) []map[string]any {
	out := make([]map[string]any, 0, len(ws))
	for _, w := range ws {
		m := map[string]any{"text": w.text, "count": w.count}
		if withKey {
			m["key"] = strings.ToLower(w.text)
		}
		out = append(out, m)
	}
	return out
}

func (in *instance) View(a tools.Actor) any {
	v := map[string]any{"prompt": in.prompt, "open": in.open}
	switch a.Role {
	case tools.RoleTeacher:
		v["limit"] = in.limit
		v["pending"] = items(in.list(Pending), true)
		v["approved"] = items(in.list(Approved), true)
		v["rejected"] = items(in.list(Rejected), true)
	case tools.RoleStudent:
		v["limit"] = in.limit
		v["used"] = in.used[deviceMark(a.ClientID)]
		mine := []map[string]any{}
		for _, k := range in.mine[a.ClientID] {
			if w := in.words[k]; w != nil {
				mine = append(mine, map[string]any{"text": w.text, "status": w.status})
			}
		}
		v["mine"] = mine
	default:
		v["words"] = items(in.list(Approved), false)
	}
	return v
}

// Leave vergisst, welche Wörter von diesem Gerät kamen. Die Prüfwerte in
// used und sent bleiben, damit das Limit auch nach einem Neuverbinden gilt
// und dasselbe Wort nicht doppelt zählt.
func (in *instance) Leave(clientID string) {
	delete(in.mine, clientID)
}
