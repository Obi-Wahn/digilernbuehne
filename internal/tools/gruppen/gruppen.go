// Package gruppen teilt die Klasse in Gruppen ein: zufällig oder so, dass die
// Schüler selbst wählen. Die Lehrkraft kann jederzeit umsetzen und jeder Gruppe
// ein Thema geben. Jedes Kind sieht seine Gruppe auf dem eigenen Gerät.
//
// Mit der Klassenliste der Schulapp-Zentrale lassen sich auch Kinder einteilen,
// die noch nicht angemeldet sind.
//
// Gruppen liegen nur im Arbeitsspeicher. Wer den Raum verlässt, wird aus
// seiner Gruppe entfernt; reißt nur die Verbindung ab oder steht das Kind auf
// der Klassenliste, bleibt es darin.
package gruppen

import (
	"cmp"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	// MaxGroups begrenzt die Anzahl der Gruppen.
	MaxGroups = 16
	// MaxTopicRunes begrenzt die Länge eines Themas.
	MaxTopicRunes = 40
	maxSize       = 50
	maxUndo       = 20
)

// Tool ist das Gruppen-Werkzeug.
type Tool struct {
	// Shuffle mischt n Elemente. Kann in Tests ersetzt werden.
	Shuffle func(n int, swap func(i, j int))
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "gruppen",
		Name:        "Gruppen bilden",
		Description: "Verteilt die Klasse zufällig auf Gruppen oder lässt die Schüler selbst wählen, auf Wunsch mit Themen. Jedes Kind sieht seine Gruppe auf dem eigenen Gerät.",
		StudentView: true,
		Size:        [2]float64{10.0 / 24, 6.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	sh := t.Shuffle
	if sh == nil {
		sh = rand.Shuffle
	}
	return &instance{shuffle: sh, absences: tools.Absences{}}
}

// stand ist alles, was „Rückgängig“ zurückholt.
type stand struct {
	groups [][]tools.Student
	topics [MaxGroups]string
	// max ist die Höchstzahl je Gruppe, wenn die Schüler selbst wählen, sonst 0.
	max int
	// onlineOnly: Eingeteilt wird nur, wer gerade verbunden ist.
	onlineOnly bool
	// run zählt die Einteilungen. Daran erkennt „Rückgängig“, ob ein Schritt
	// noch zur laufenden Auswahl gehört.
	run int
}

func (s stand) clone() stand {
	s.groups = slices.Clone(s.groups)
	for i := range s.groups {
		s.groups[i] = slices.Clone(s.groups[i])
	}
	return s
}

// step ist ein Schritt zum Zurücknehmen: der Stand davor und, wenn er „fehlt“
// geändert hat, für wen und was vorher galt.
type step struct {
	stand
	absent string
	was    bool
}

type instance struct {
	stand
	shuffle  func(int, func(i, j int))
	students []tools.Student
	roster   []tools.Student
	absences tools.Absences
	// choosing: Die Schüler wählen gerade selbst.
	choosing bool
	undo     []step
	lastRun  int
	seq      int
}

// KeepsAway: siehe tools.Keeper.
func (in *instance) KeepsAway() {}

// Groups liefert die Gruppen für andere Werkzeuge (z. B. Meldungen).
func (in *instance) Groups() [][]tools.Student { return in.groups }

func (in *instance) SetStudents(list []tools.Student) {
	in.students = list
}

// SetRoster übernimmt die Klassenliste. Geänderte Namen gelten sofort, die
// Gruppen bleiben, auch für Kinder, die nicht mehr auf der Liste stehen.
func (in *instance) SetRoster(list []tools.Student) {
	in.roster = list
	for _, s := range list {
		in.everywhere(func(st *stand) {
			if g, i := st.find(s.ClientID); g >= 0 {
				st.groups[g][i].Name = s.Name
			}
		})
	}
}

// SetAbsences übernimmt die gemeinsame Angabe des Raums. Wer fehlt, ist in
// keiner Gruppe mehr.
func (in *instance) SetAbsences(a tools.Absences) {
	in.absences = a
	for id := range a {
		in.stand.put(tools.Student{ClientID: id}, -1)
	}
}

// everywhere ändert den Stand und alle Schritte zum Zurücknehmen.
func (in *instance) everywhere(fn func(*stand)) {
	fn(&in.stand)
	for i := range in.undo {
		fn(&in.undo[i].stand)
	}
}

// find liefert Gruppe und Stelle eines Schülers oder -1.
func (s *stand) find(clientID string) (group, i int) {
	for g := range s.groups {
		if i := slices.IndexFunc(s.groups[g], func(k tools.Student) bool { return k.ClientID == clientID }); i >= 0 {
			return g, i
		}
	}
	return -1, -1
}

// put setzt einen Schüler in die Gruppe to (ab 0), mit -1 in keine.
func (s *stand) put(k tools.Student, to int) {
	g, i := s.find(k.ClientID)
	if g == to {
		return
	}
	if g >= 0 {
		s.groups[g] = slices.Delete(s.groups[g], i, i+1)
	}
	if to >= 0 && to < len(s.groups) {
		s.groups[to] = append(s.groups[to], k)
	}
}

// known liefert alle, die sich einteilen lassen, nach Namen sortiert:
// Verbundene und, wenn nicht anders gewünscht, die Klassenliste. Darin sind
// auch die Fehlenden.
func (in *instance) known(onlineOnly bool) []tools.Student {
	out := slices.Clone(in.students)
	if onlineOnly || len(in.roster) == 0 {
		return out
	}
	online := in.online()
	for _, s := range in.roster {
		if !online[s.ClientID] {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b tools.Student) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ClientID, b.ClientID))
	})
	return out
}

func (in *instance) online() map[string]bool {
	out := make(map[string]bool, len(in.students))
	for _, s := range in.students {
		out[s.ClientID] = true
	}
	return out
}

// pool sind alle, die eine Gruppe brauchen: known ohne die Fehlenden.
func (in *instance) pool(onlineOnly bool) []tools.Student {
	return slices.DeleteFunc(in.known(onlineOnly), func(s tools.Student) bool { return in.absences[s.ClientID] })
}

func (in *instance) unassigned() []tools.Student {
	return slices.DeleteFunc(in.pool(in.onlineOnly), func(s tools.Student) bool { return in.groupOf(s.ClientID) >= 0 })
}

func (in *instance) groupOf(clientID string) int {
	g, _ := in.find(clientID)
	return g
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	switch a.Role {
	case tools.RoleTeacher:
		return in.handleTeacher(action, data)
	case tools.RoleStudent:
		return in.handleStudent(a, action, data)
	}
	return tools.ErrForbidden
}

func (in *instance) handleTeacher(action string, data json.RawMessage) error {
	var p struct {
		By       string   `json:"by"` // "anzahl" oder "groesse"
		N        int      `json:"n"`
		Online   bool     `json:"online"` // nur Verbundene einteilen
		Max      int      `json:"max"`
		ClientID string   `json:"clientId"`
		Group    int      `json:"group"` // ab 1, 0 = keine
		On       bool     `json:"on"`
		Topics   []string `json:"topics"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
	}
	before := step{stand: in.stand.clone()}
	var err error
	switch action {
	case "make":
		err = in.make(p.By, p.N, p.Online)
	case "addLate":
		err = in.addLate()
	case "move":
		err = in.move(&before, p.ClientID, p.Group)
	case "absent":
		err = in.markAbsent(&before, p.ClientID, p.On)
	case "topics":
		err = in.setTopics(p.Topics)
	case "choose":
		err = in.choose(p.N, p.Max)
	case "resize":
		err = in.resize(p.N, p.Max)
	case "clear":
		in.stand = stand{run: in.newRun()}
		in.choosing = false
	// Sperren und Öffnen lassen sich selbst umkehren und zählen nicht als Schritt.
	case "lock":
		in.choosing = false
		in.seq++
		return nil
	case "open":
		if in.max == 0 || len(in.groups) == 0 {
			return errors.New("es gibt keine Auswahl zum Öffnen")
		}
		in.choosing = true
		in.seq++
		return nil
	case "undo":
		return in.takeBack()
	default:
		return tools.ErrUnknownAction(action)
	}
	if err != nil {
		in.stand = before.stand
		return err
	}
	in.seq++
	in.undo = append(in.undo, before)
	if len(in.undo) > maxUndo {
		in.undo = slices.Delete(in.undo, 0, 1)
	}
	return nil
}

func (in *instance) newRun() int {
	in.lastRun++
	return in.lastRun
}

func (in *instance) takeBack() error {
	if len(in.undo) == 0 {
		return errors.New("es gibt nichts zurückzunehmen")
	}
	s := in.undo[len(in.undo)-1]
	in.undo = in.undo[:len(in.undo)-1]
	if s.run != in.run {
		in.choosing = false // eine frühere Auswahl öffnet nur die Lehrkraft wieder
	}
	in.stand = s.stand
	if s.absent != "" {
		in.setAbsent(s.absent, s.was)
	}
	in.SetAbsences(in.absences)
	in.seq++
	return nil
}

func (in *instance) setAbsent(id string, on bool) {
	if on {
		in.absences[id] = true
	} else {
		delete(in.absences, id)
	}
}

func (in *instance) make(by string, n int, onlineOnly bool) error {
	list := in.pool(onlineOnly)
	if len(list) == 0 {
		return errors.New("es ist noch kein Schüler da, der sich einteilen lässt")
	}
	if n < 1 || n > maxSize {
		return errors.New("bitte eine Zahl zwischen 1 und 50 angeben")
	}
	count := n
	switch by {
	case "anzahl":
	case "groesse":
		// Lieber etwas größere Gruppen als eine Restgruppe mit einer Person.
		count = max(1, len(list)/n)
	default:
		return errors.New("unbekannte Art der Einteilung")
	}
	count = min(count, len(list), MaxGroups)

	in.shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	groups := make([][]tools.Student, count)
	for i, s := range list {
		groups[i%count] = append(groups[i%count], s)
	}
	in.stand = stand{groups: groups, topics: in.topics, onlineOnly: onlineOnly, run: in.newRun()}
	in.choosing = false
	return nil
}

// addLate verteilt alle ohne Gruppe auf die jeweils kleinste Gruppe. Bei einer
// Auswahl bleibt ohne Gruppe, wer in keine mehr passt.
func (in *instance) addLate() error {
	rest := in.unassigned()
	if len(in.groups) == 0 || len(rest) == 0 {
		return errors.New("es gibt niemanden zu verteilen")
	}
	placed := false
	for _, s := range rest {
		smallest := 0
		for i, g := range in.groups {
			if len(g) < len(in.groups[smallest]) {
				smallest = i
			}
		}
		if in.max > 0 && len(in.groups[smallest]) >= in.max {
			break
		}
		in.put(s, smallest)
		placed = true
	}
	if !placed {
		return errors.New("alle Gruppen sind voll. Erhöhe die Höchstzahl oder setze Einzelne von Hand in eine Gruppe")
	}
	return nil
}

var errGone = errors.New("dieser Schüler ist nicht mehr in der Liste")

// student liefert, wen die Lehrkraft meint: jemanden aus der Liste oder aus
// einer Gruppe.
func (in *instance) student(id string) (tools.Student, error) {
	for _, s := range in.known(false) {
		if s.ClientID == id {
			return s, nil
		}
	}
	if g, i := in.find(id); g >= 0 {
		return in.groups[g][i], nil
	}
	return tools.Student{}, errGone
}

// move setzt einen Schüler in eine andere Gruppe. Die Lehrkraft darf dabei die
// Höchstzahl überschreiten.
func (in *instance) move(before *step, id string, group int) error {
	s, err := in.student(id)
	if err != nil {
		return err
	}
	if group < 0 || group > len(in.groups) {
		return errors.New("diese Gruppe gibt es nicht mehr")
	}
	if group > 0 && in.absences[id] {
		before.absent, before.was = id, true
		in.setAbsent(id, false)
	}
	in.put(s, group-1)
	return nil
}

func (in *instance) markAbsent(before *step, id string, on bool) error {
	if _, err := in.student(id); err != nil {
		return err
	}
	before.absent, before.was = id, in.absences[id]
	in.setAbsent(id, on)
	in.SetAbsences(in.absences)
	return nil
}

func cleanTopic(s string) (string, error) {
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
	if utf8.RuneCountInString(s) > MaxTopicRunes {
		return "", errors.New("ein Thema hat höchstens 40 Zeichen")
	}
	return s, nil
}

func (in *instance) setTopics(list []string) error {
	if len(list) > MaxGroups {
		return errors.New("höchstens 16 Themen")
	}
	// Themen von Gruppen, die es gerade nicht gibt, bleiben stehen.
	for i, s := range list {
		t, err := cleanTopic(s)
		if err != nil {
			return err
		}
		in.topics[i] = t
	}
	return nil
}

// ---- Schüler wählen selbst ----

func checkSizes(n, size int) error {
	if n < 1 || n > MaxGroups {
		return errors.New("bitte 1 bis 16 Gruppen angeben")
	}
	if size < 1 || size > maxSize {
		return errors.New("bitte eine Höchstzahl zwischen 1 und 50 angeben")
	}
	return nil
}

// choose beginnt eine Auswahl mit leeren Gruppen.
func (in *instance) choose(n, size int) error {
	if err := checkSizes(n, size); err != nil {
		return err
	}
	in.stand = stand{groups: make([][]tools.Student, n), topics: in.topics, max: size, run: in.newRun()}
	in.choosing = true
	return nil
}

// resize ändert Anzahl und Höchstzahl einer Auswahl. Wer schon gewählt hat,
// bleibt in seiner Gruppe, solange es sie noch gibt.
func (in *instance) resize(n, size int) error {
	if in.max == 0 || len(in.groups) == 0 {
		return errors.New("dafür muss es eine Auswahl geben")
	}
	if err := checkSizes(n, size); err != nil {
		return err
	}
	for len(in.groups) < n {
		in.groups = append(in.groups, nil)
	}
	in.groups, in.max = in.groups[:n:n], size
	return nil
}

func (in *instance) handleStudent(a tools.Actor, action string, data json.RawMessage) error {
	if action != "join" && action != "quit" {
		return tools.ErrForbidden
	}
	if !in.choosing {
		return errors.New("die Gruppen sind gesperrt")
	}
	to := -1
	if action == "join" {
		var p struct {
			Group int `json:"group"`
		}
		if err := json.Unmarshal(data, &p); err != nil || p.Group < 1 || p.Group > len(in.groups) {
			return errors.New("diese Gruppe gibt es nicht mehr")
		}
		to = p.Group - 1
		if in.groupOf(a.ClientID) == to {
			return nil
		}
		if len(in.groups[to]) >= in.max {
			return errors.New("diese Gruppe ist gerade voll geworden. Bitte wähle eine andere")
		}
	}
	s := tools.Student{ClientID: a.ClientID, Name: a.Name}
	delete(in.absences, a.ClientID) // wer wählt, ist da
	// Was Schüler wählen, nimmt „Rückgängig“ der Lehrkraft nicht zurück.
	in.everywhere(func(st *stand) {
		if st.run == in.run && to < len(st.groups) {
			st.put(s, to)
		}
	})
	in.seq++
	return nil
}

// ---- Ansichten ----

type groupView struct {
	Nr      int      `json:"nr"`
	Topic   string   `json:"topic,omitempty"`
	Members []string `json:"members"`
	// Nur Lehrkraft:
	Kids []kidView `json:"kids,omitempty"`
}

// kidView ist ein Schüler in der Ansicht der Lehrkraft.
type kidView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online,omitempty"`
	// Guest: Es gibt eine Klassenliste, und dieser Schüler steht nicht darauf.
	Guest bool `json:"guest,omitempty"`
}

// choiceView ist eine Gruppe, wie sie ein Schüler beim Wählen sieht.
type choiceView struct {
	Nr    int    `json:"nr"`
	Topic string `json:"topic,omitempty"`
	N     int    `json:"n"`
	// Members sind die anderen in der Gruppe. Fehlt, wenn der Schüler die Namen
	// nicht sehen darf.
	Members []string `json:"members,omitempty"`
}

func names(list []tools.Student) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.Name
	}
	return out
}

func (in *instance) listed(clientID string) bool {
	return slices.ContainsFunc(in.roster, func(s tools.Student) bool { return s.ClientID == clientID })
}

func (in *instance) View(a tools.Actor) any {
	switch a.Role {
	case tools.RoleTeacher:
		return in.teacherView()
	case tools.RoleBoard:
		groups := make([]groupView, len(in.groups))
		for i, g := range in.groups {
			groups[i] = groupView{Nr: i + 1, Topic: in.topics[i], Members: names(g)}
		}
		v := map[string]any{"groups": groups, "seq": in.seq, "total": len(in.students)}
		if in.choosing {
			v["choosing"], v["max"], v["open"] = true, in.max, len(in.unassigned())
		}
		return v
	case tools.RoleStudent:
		return in.studentView(a)
	}
	return nil
}

func (in *instance) teacherView() map[string]any {
	online := in.online()
	kids := func(list []tools.Student) []kidView {
		out := make([]kidView, len(list))
		for i, s := range list {
			out[i] = kidView{s.ClientID, s.Name, online[s.ClientID], len(in.roster) > 0 && !in.listed(s.ClientID)}
		}
		return out
	}
	groups := make([]groupView, len(in.groups))
	// Für die Klassenliste der Lehrkraft: Gerät -> Gruppennummer.
	groupOf := map[string]int{}
	for i, g := range in.groups {
		groups[i] = groupView{i + 1, in.topics[i], names(g), kids(g)}
		for _, s := range g {
			groupOf[s.ClientID] = i + 1
		}
	}
	rest := in.unassigned()
	topics := in.topics
	absent := slices.DeleteFunc(in.known(false), func(s tools.Student) bool { return !in.absences[s.ClientID] })
	return map[string]any{
		"groups": groups, "seq": in.seq, "total": len(in.students), "groupOf": groupOf,
		"unassigned": names(rest), "without": kids(rest), "absent": kids(absent),
		"topics": topics[:], "roster": len(in.roster), "everyone": len(in.pool(false)),
		"max": in.max, "choosing": in.choosing, "undo": len(in.undo) > 0,
	}
}

func (in *instance) studentView(a tools.Actor) map[string]any {
	// Gäste mit Raumcode sehen beim Wählen keine Namen der Klasse. Sonst
	// könnten sie in jeder Gruppe einmal nachsehen.
	show := !in.choosing || len(in.roster) == 0 || in.listed(a.ClientID)
	nr := in.groupOf(a.ClientID) + 1
	v := map[string]any{"nr": nr, "seq": in.seq}
	if nr > 0 {
		if show {
			v["members"] = names(in.groups[nr-1])
		}
		if t := in.topics[nr-1]; t != "" {
			v["topic"] = t
		}
	}
	if !in.choosing {
		return v
	}
	choices := make([]choiceView, len(in.groups))
	for i, g := range in.groups {
		choices[i] = choiceView{Nr: i + 1, Topic: in.topics[i], N: len(g)}
		if show {
			choices[i].Members = names(slices.DeleteFunc(slices.Clone(g), func(s tools.Student) bool { return s.ClientID == a.ClientID }))
		}
	}
	v["choosing"], v["max"], v["groups"] = true, in.max, choices
	return v
}

// Leave vergisst einen Schüler. Wer auf der Klassenliste steht, gehört weiter
// zu seiner Gruppe.
func (in *instance) Leave(clientID string) {
	if in.listed(clientID) {
		return
	}
	in.everywhere(func(st *stand) { st.put(tools.Student{ClientID: clientID}, -1) })
}
