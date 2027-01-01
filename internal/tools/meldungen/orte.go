package meldungen

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Orte: Arbeiten die Schüler im Schulgebäude verteilt, tippen sie an, wo sie
// sind. Sind Gruppen gebildet, gilt eine Angabe für die ganze Gruppe. Ruft die
// Lehrkraft alle zurück, meldet sich jedes Gerät einzeln zurück.
//
//   - Lehrkraft: Ort jedes Schülers;
//   - Tafel: nur Anzahlen je Ort und nur, wenn die Lehrkraft es einschaltet.
//     Selbst eingetippte Orte heißen dort „anderer Ort“;
//   - Schüler: der eigene Ort und die eigene Gruppe.

const (
	// Home ist der Ort, an den alle zurückkommen. Er gehört immer dazu.
	Home = "Klassenraum"
	// OtherPlace fasst auf der Tafel selbst eingetippte Orte zusammen.
	OtherPlace = "anderer Ort"
	// MaxPlaces und MaxPlaceRunes begrenzen die Orte der Lehrkraft und die
	// Länge eines Ortes.
	MaxPlaces     = 20
	MaxPlaceRunes = 30
)

type orte struct {
	ask      bool              // nach dem Ort fragen
	own      bool              // Schüler dürfen einen anderen Ort eintippen
	board    bool              // Anzahlen je Ort auf der Tafel zeigen
	places   []string          // vorgegebene Orte ohne Home
	at       map[string]string // ClientID -> Ort
	recall   time.Time         // wann die Lehrkraft alle zurückgerufen hat
	students []tools.Student
	groups   [][]tools.Student
}

func newOrte() orte { return orte{own: true, at: map[string]string{}} }

// reset vergisst, wo die Schüler sind; die Einstellungen bleiben.
func (o *orte) reset() {
	clear(o.at)
	o.recall = time.Time{}
}

func (in *instance) SetStudents(list []tools.Student)   { in.orte.students = list }
func (in *instance) SetGroups(groups [][]tools.Student) { in.orte.groups = groups }

// cleanPlace entfernt Steuerzeichen und überflüssige Leerzeichen.
func cleanPlace(s string) (string, error) {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", errors.New("bitte einen Ort angeben")
	}
	if utf8.RuneCountInString(s) > MaxPlaceRunes {
		return "", errors.New("der Ort ist zu lang (höchstens 30 Zeichen)")
	}
	return s, nil
}

// known liefert den vorgegebenen Ort zu s, unabhängig von Groß- und
// Kleinschreibung.
func (o *orte) known(s string) (string, bool) {
	for _, p := range append([]string{Home}, o.places...) {
		if strings.EqualFold(p, s) {
			return p, true
		}
	}
	return "", false
}

// group liefert Nummer und Mitglieder der Gruppe eines Geräts, 0 ohne Gruppe.
func (o *orte) group(clientID string) (int, []tools.Student) {
	for i, g := range o.groups {
		if slices.ContainsFunc(g, func(s tools.Student) bool { return s.ClientID == clientID }) {
			return i + 1, g
		}
	}
	return 0, nil
}

func (in *instance) handleOrtStudent(a tools.Actor, action string, data json.RawMessage) error {
	o := &in.orte
	if !o.ask {
		return errors.New("gerade wird nicht nach dem Ort gefragt")
	}
	if action == "back" {
		if o.recall.IsZero() {
			return errors.New("der Rückruf ist schon beendet")
		}
		in.back(a.ClientID)
		return nil
	}
	var p struct {
		Place string `json:"place"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return errors.New("ungültiger Ort")
	}
	place, err := cleanPlace(p.Place)
	if err != nil {
		return err
	}
	if known, ok := o.known(place); ok {
		place = known
	} else if !o.own {
		return errors.New("bitte einen der vorgegebenen Orte wählen")
	}
	o.at[a.ClientID] = place
	// Beim Rückruf zählt jedes Gerät einzeln, sonst gälte die ganze Gruppe
	// als zurück, sobald ein Kind da ist.
	if o.recall.IsZero() {
		_, g := o.group(a.ClientID)
		for _, s := range g {
			o.at[s.ClientID] = place
		}
	}
	return nil
}

// back vermerkt, dass ein Schüler wieder im Klassenraum ist.
func (in *instance) back(clientID string) {
	in.orte.at[clientID] = Home
	delete(in.entries, clientID)
}

func (in *instance) handleOrtTeacher(action string, data json.RawMessage) error {
	o := &in.orte
	switch action {
	case "places":
		var p struct {
			Ask    bool     `json:"ask"`
			Own    bool     `json:"own"`
			Board  bool     `json:"board"`
			Places []string `json:"places"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
		if len(p.Places) > MaxPlaces {
			return errors.New("höchstens 20 Orte")
		}
		next := orte{}
		for _, s := range p.Places {
			s, err := cleanPlace(s)
			if err != nil {
				return err
			}
			if _, ok := next.known(s); ok {
				return errors.New("diesen Ort gibt es schon")
			}
			next.places = append(next.places, s)
		}
		o.ask, o.own, o.board, o.places = p.Ask, p.Own, p.Board, next.places
		if !o.ask {
			o.reset()
		}
	case "recall":
		if !o.ask {
			return errors.New("dafür muss „Nach dem Ort fragen“ an sein")
		}
		o.recall = in.now()
	case "recallEnd":
		o.recall = time.Time{}
	case "present":
		// Die Lehrkraft sieht, dass jemand wieder da ist.
		var p struct {
			ClientID string `json:"clientId"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
		_, placed := o.at[p.ClientID]
		_, reported := in.entries[p.ClientID]
		_, grouped := o.group(p.ClientID)
		online := slices.ContainsFunc(o.students, func(s tools.Student) bool { return s.ClientID == p.ClientID })
		if !o.ask || !placed && !reported && grouped == nil && !online {
			return errors.New("dieser Schüler ist nicht mehr in der Liste")
		}
		in.back(p.ClientID)
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (o *orte) placesView() []string { return append([]string{}, o.places...) }

func (o *orte) teacherView(v map[string]any) {
	at := make(map[string]string, len(o.at))
	for id, p := range o.at {
		at[id] = p
	}
	v["ask"], v["own"], v["board"] = o.ask, o.own, o.board
	v["home"], v["places"], v["at"] = Home, o.placesView(), at
	if !o.recall.IsZero() {
		v["recall"] = o.recall.UnixMilli()
	}
}

type placeCount struct {
	Place string `json:"place"`
	N     int    `json:"n"`
}

func (o *orte) boardView(v map[string]any) {
	if !o.ask || !o.board {
		return
	}
	n := map[string]int{}
	for _, p := range o.at {
		if _, ok := o.known(p); !ok {
			p = OtherPlace
		}
		n[p]++
	}
	list := []placeCount{}
	for _, p := range append(append([]string{Home}, o.places...), OtherPlace) {
		if n[p] > 0 {
			list = append(list, placeCount{p, n[p]})
			delete(n, p) // die Lehrkraft kann selbst „anderer Ort“ vorgeben
		}
	}
	v["places"] = list
}

func (o *orte) studentView(v map[string]any, clientID string) {
	if !o.ask {
		return
	}
	v["ask"], v["own"], v["home"], v["places"] = true, o.own, Home, o.placesView()
	v["place"], v["recall"] = o.at[clientID], !o.recall.IsZero()
	if nr, g := o.group(clientID); nr > 0 {
		names := make([]string, len(g))
		for i, s := range g {
			names[i] = s.Name
		}
		v["nr"], v["members"] = nr, names
	}
}
