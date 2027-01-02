// Package abstimmung lässt die Klasse anonym abstimmen: Die Lehrkraft stellt
// eine Frage mit Antworten, Schüler stimmen auf ihren Geräten ab, die Tafel
// zeigt das Ergebnis als Balken.
//
// Anonym heißt: Niemand sieht, wer wie abgestimmt hat, auch die Lehrkraft
// nicht. Der Server merkt sich nur, welches Gerät (zufällige Kennung, kein
// Name) welche Antwort gewählt hat, damit jede Person einmal abstimmt und
// ihre Stimme ändern kann. Verlässt ein Schüler den Raum, bleibt seine Stimme
// in der Zählung, die Verbindung zur Antwort wird aber gelöscht. Alles liegt
// nur im Arbeitsspeicher.
package abstimmung

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	maxQuestionLen = 200
	maxOptionLen   = 60
	minOptions     = 2
	maxOptions     = 8
)

// Tool ist das Werkzeug „Abstimmung“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "abstimmung",
		Name:        "Abstimmung",
		Description: "Anonyme Abstimmung: Schüler stimmen auf ihren Geräten ab, die Tafel zeigt Balken.",
		StudentView: true,
		Size:        [2]float64{8.0 / 24, 6.0 / 12},
	}
}

func (Tool) New() tools.Instance { return newInstance() }

func newInstance() *instance {
	return &instance{votes: map[string]int{}, done: map[string]bool{}}
}

type instance struct {
	question string
	options  []string
	open     bool // Stimmen werden angenommen
	reveal   bool // Ergebnis auf Tafel und Schülergeräten sichtbar

	votes map[string]int  // ClientID -> gewählte Antwort, solange verbunden
	kept  []int           // Stimmen von Schülern, die den Raum verlassen haben
	done  map[string]bool // Geräte, die abgestimmt und den Raum verlassen haben

	// before ist das Ergebnis der vorigen Runde derselben Frage („Noch einmal
	// abstimmen“), nur Anzahlen. nil = es gab keine.
	before []int

	students int // Zahl der verbundenen Schüler (nur die Zahl, keine Namen)

	// Vorbereitete Frage aus einer Unterrichtsvorlage oder gerade eingetippt:
	// Sie steht nur im Formular der Lehrkraft, gestartet wird erst im Unterricht.
	draftQuestion string
	draftOptions  []string
}

func (in *instance) SetStudents(list []tools.Student) { in.students = len(list) }

// CleanOptions bereinigt die Antworten: Leerraum zusammenfassen, leere
// Zeilen weglassen, Länge und Anzahl prüfen.
func CleanOptions(raw []string) ([]string, error) {
	var out []string
	for _, o := range raw {
		o = strings.Join(strings.Fields(o), " ")
		if o == "" {
			continue
		}
		if len([]rune(o)) > maxOptionLen {
			return nil, errors.New("Eine Antwort ist zu lang (höchstens 60 Zeichen).")
		}
		out = append(out, o)
	}
	if len(out) < minOptions {
		return nil, errors.New("Bitte mindestens zwei Antworten eingeben.")
	}
	if len(out) > maxOptions {
		return nil, errors.New("Es sind höchstens 8 Antworten möglich.")
	}
	return out, nil
}

func (in *instance) clearVotes() {
	in.votes = map[string]int{}
	in.done = map[string]bool{}
	in.kept = make([]int, len(in.options))
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	var p struct {
		Question string   `json:"question"`
		Options  []string `json:"options"`
		Option   int      `json:"option"`
		On       bool     `json:"on"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
	}
	if a.Role == tools.RoleStudent {
		if action != "vote" {
			return tools.ErrUnknownAction(action)
		}
		return in.vote(a.ClientID, p.Option)
	}
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	switch action {
	case "start":
		q := strings.Join(strings.Fields(p.Question), " ")
		if len([]rune(q)) > maxQuestionLen {
			return errors.New("Die Frage ist zu lang (höchstens 200 Zeichen).")
		}
		opts, err := CleanOptions(p.Options)
		if err != nil {
			return err
		}
		in.question, in.options = q, opts
		in.clearVotes()
		in.before = nil
		in.open, in.reveal = true, false
	case "again":
		// Gleiche Frage noch einmal, z. B. nach einer Debatte. Das bisherige
		// Ergebnis bleibt zum Vergleich.
		c, total := in.counts()
		if total == 0 {
			return errors.New("Es gibt noch keine Stimmen zum Vergleichen.")
		}
		in.clearVotes()
		in.before = c
		in.open, in.reveal = true, false
	case "draft":
		// Kommt beim Tippen, deshalb ohne Fehlermeldung. Was zu lang ist,
		// meldet „start“.
		if len([]rune(p.Question)) > maxQuestionLen || len(p.Options) > 4*maxOptions {
			return nil
		}
		for _, o := range p.Options {
			if len([]rune(o)) > 4*maxOptionLen {
				return nil
			}
		}
		in.draftQuestion, in.draftOptions = p.Question, p.Options
	case "close":
		if len(in.options) == 0 {
			return nil
		}
		in.open, in.reveal = false, true
	case "open":
		if len(in.options) == 0 {
			return nil
		}
		in.open = true
	case "reveal":
		in.reveal = p.On
	case "reset":
		in.clearVotes()
		in.before = nil
		in.open, in.reveal = len(in.options) > 0, false
	case "clear":
		*in = instance{students: in.students, votes: map[string]int{}, done: map[string]bool{}}
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) vote(clientID string, option int) error {
	if len(in.options) == 0 {
		return errors.New("Gerade läuft keine Abstimmung.")
	}
	if !in.open {
		return errors.New("Die Abstimmung ist beendet.")
	}
	if in.done[clientID] {
		return errors.New("Von diesem Gerät wurde schon abgestimmt.")
	}
	if option == -1 {
		delete(in.votes, clientID)
		return nil
	}
	if option < 0 || option >= len(in.options) {
		return errors.New("Diese Antwort gibt es nicht.")
	}
	in.votes[clientID] = option
	return nil
}

// counts zählt die Stimmen je Antwort.
func (in *instance) counts() ([]int, int) {
	c := make([]int, len(in.options))
	total := 0
	for i, n := range in.kept {
		if i < len(c) {
			c[i] += n
			total += n
		}
	}
	for _, o := range in.votes {
		c[o]++
		total++
	}
	return c, total
}

func (in *instance) View(a tools.Actor) any {
	counts, total := in.counts()
	v := map[string]any{
		"question": in.question,
		"options":  append([]string{}, in.options...),
		"open":     in.open,
		"reveal":   in.reveal,
		"total":    total,
	}
	switch a.Role {
	case tools.RoleTeacher:
		v["counts"] = counts
		v["students"] = in.students
		if in.draftQuestion != "" || len(in.draftOptions) > 0 {
			v["draft"] = map[string]any{"question": in.draftQuestion, "options": append([]string{}, in.draftOptions...)}
		}
	case tools.RoleStudent:
		mine := -1
		if o, ok := in.votes[a.ClientID]; ok {
			mine = o
		}
		v["mine"] = mine
		v["done"] = in.done[a.ClientID]
		if in.reveal {
			v["counts"] = counts
		}
	default:
		if in.reveal {
			v["counts"] = counts
		}
	}
	// Das frühere Ergebnis erscheint nur zusammen mit dem neuen, damit es
	// während der zweiten Runde niemanden beeinflusst.
	if _, shown := v["counts"]; shown && in.before != nil {
		v["before"] = in.before
	}
	return v
}

// Leave behält die Stimme in der Zählung, vergisst aber, von welchem Gerät
// sie kam. Das Gerät kann danach nicht noch einmal abstimmen.
func (in *instance) Leave(clientID string) {
	o, ok := in.votes[clientID]
	if !ok {
		return
	}
	delete(in.votes, clientID)
	if o < len(in.kept) {
		in.kept[o]++
	}
	in.done[clientID] = true
}
