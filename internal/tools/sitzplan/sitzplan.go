// Package sitzplan ordnet Tische im Raum an und verteilt Schüler auf Plätze.
//
// Der Plan liegt nur im Arbeitsspeicher und ist mit der Tafel weg. Aufheben
// lässt er sich nur als Datei oder PDF auf dem Gerät der Lehrkraft; beides
// entsteht im Browser. Eine Datei kommt über die Aktion „load“ zurück und wird
// dabei vollständig geprüft (datei.go).
//
// Mit der Klassenliste der Schulapp-Zentrale stehen auch Kinder zur Wahl, die
// noch nicht angemeldet sind. Sie werden an ihrer Kennung erkannt, nie am Namen.
//
// Anders als bei anderen Werkzeugen bleibt ein Platz vergeben, wenn ein Gerät
// die Verbindung verliert: Das Kind sitzt ja noch da. Die Ansichten für Tafel
// und Schüler enthalten nur, was dort gebraucht wird: Die Tafel bekommt kurze
// Namen, ein Schülergerät nur den eigenen Platz.
package sitzplan

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Grenzen eines Plans. Der Raum ist immer Width × Height Einheiten groß.
const (
	Width     = 1000
	Height    = 640
	MaxTables = 60
	MaxSeats  = 60
	MaxPeople = 120
	maxName   = 24
	maxUndo   = 20
)

// Tool ist das Sitzplan-Werkzeug.
type Tool struct {
	// Shuffle mischt n Elemente. Kann in Tests ersetzt werden.
	Shuffle func(n int, swap func(i, j int))
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "sitzplan",
		Name:        "Sitzplan",
		Description: "Tische nach Vorlage oder frei anordnen, Namen setzen oder zufällig verteilen und den Plan an der Tafel zeigen.",
		StudentView: true,
		Size:        [2]float64{14.0 / 24, 9.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	sh := t.Shuffle
	if sh == nil {
		sh = rand.Shuffle
	}
	return &instance{shuffle: sh, plan: newPlan(), absences: tools.Absences{}}
}

// person ist jemand auf dem Plan oder in der Liste „Ohne Platz“.
type person struct {
	id   int
	name string
	// client ist das verbundene Gerät, last das zuletzt verbundene. Beide
	// leer heißt: von Hand oder aus einer Datei ergänzt.
	client, last string
	// kid ist die Kennung aus der Klassenliste, leer bei allen anderen.
	kid string
	// keep: bleibt auch ohne Gerät und ohne Platz in der Liste.
	keep bool
	// manual: von Hand ergänzt, hat also gar kein Gerät.
	manual bool
	// absent: „fehlt“ bei Personen ohne Kennung. Für alle anderen steht es in
	// instance.absences. Setzt nur die Lehrkraft, nie eine fehlende Verbindung.
	absent bool
	// alone: ist niemand von den nicht verbundenen Personen gleichen Namens.
	alone bool
}

// key ist die Kennung, unter der das Gerät läuft oder lief, "" ohne Gerät.
func (p *person) key() string {
	switch {
	case p.kid != "":
		return p.kid
	case p.client != "":
		return p.client
	}
	return p.last
}

type seat struct {
	person  int // 0 = frei
	fixed   bool
	blocked bool
}

type table struct {
	id         int
	x, y       int // Mitte
	cols, rows int
	rot        int // Grad
	chair      bool
	seats      []seat
}

// plan ist alles, was „Rückgängig“ zurückholt.
type plan struct {
	tables             []table
	people             []person
	scale              float64
	front, left, right string
}

func newPlan() plan {
	return plan{scale: 1.3, front: "beides", left: "fenster", right: "tuer"}
}

func (p plan) clone() plan {
	p.people = slices.Clone(p.people)
	p.tables = slices.Clone(p.tables)
	for i := range p.tables {
		p.tables[i].seats = slices.Clone(p.tables[i].seats)
	}
	return p
}

type instance struct {
	plan
	shuffle  func(int, func(i, j int))
	students []tools.Student
	roster   []tools.Student
	absences tools.Absences
	undo     []step
	nextID   int
}

// step ist ein Schritt zum Zurücknehmen: der Plan davor und, wenn er „fehlt“
// geändert hat, für wen und was vorher galt.
type step struct {
	plan
	absent string
	was    bool
}

func (in *instance) newID() int {
	in.nextID++
	return in.nextID
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	var p struct {
		ID     int     `json:"id"`
		Person int     `json:"person"`
		As     int     `json:"as"`
		Table  int     `json:"table"`
		Seat   int     `json:"seat"`
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Cols   int     `json:"cols"`
		On     bool    `json:"on"`
		All    bool    `json:"all"`
		Names  string  `json:"names"`
		Front  string  `json:"front"`
		Left   string  `json:"left"`
		Right  string  `json:"right"`
	}
	if len(data) > 0 && action != "layout" && action != "load" {
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
	}
	before := step{plan: in.plan.clone()}
	var err error
	switch action {
	case "layout":
		err = in.layout(data)
	case "load":
		err = in.load(data)
	case "addTable":
		err = in.addTable(p.X, p.Y, p.Cols)
	case "moveTable":
		err = in.withTable(p.ID, func(t *table) { t.x, t.y = clampPos(p.X, p.Y) })
	case "turnTable":
		err = in.withTable(p.ID, (*table).turn)
	case "removeTable":
		err = in.removeTable(p.ID)
	case "seat":
		err = in.seat(p.Person, p.Table, p.Seat)
	case "unseat":
		err = in.withPerson(p.Person, func(q *person) { in.leaveSeat(q.id); q.keep = q.keep || q.client == "" && !in.listed(q.kid) })
	case "fix":
		err = in.withSeat(p.Table, p.Seat, func(s *seat) { s.fixed = p.On && s.person != 0 })
	case "block":
		err = in.block(p.Table, p.Seat, p.On)
	case "absent":
		err = in.withPerson(p.Person, func(q *person) {
			if k := q.key(); k == "" {
				q.absent = p.On
			} else if in.absences[k] != p.On {
				before.absent, before.was = k, in.absences[k]
				in.setAbsent(k, p.On)
			}
		})
	case "addPeople":
		err = in.addPeople(p.Names)
	case "removePerson":
		err = in.removePerson(p.Person)
	case "random":
		err = in.random(p.All)
	case "room":
		err = in.setRoom(p.Front, p.Left, p.Right)
	case "same":
		err = in.same(p.Person, p.As)
	case "notSame":
		err = in.withPerson(p.Person, func(q *person) { q.alone = true })
	case "undo":
		if len(in.undo) == 0 {
			return errors.New("es gibt nichts zurückzunehmen")
		}
		s := in.undo[len(in.undo)-1]
		in.undo = in.undo[:len(in.undo)-1]
		in.plan = s.plan
		in.connectStudents()
		if s.absent != "" {
			in.setAbsent(s.absent, s.was)
		}
		return nil
	case "clear":
		// Wirklich alles löschen, auch die Schritte zum Zurücknehmen: Darin
		// stehen Namen.
		in.plan, in.undo = newPlan(), nil
		in.connectStudents()
		return nil
	default:
		return tools.ErrUnknownAction(action)
	}
	if err != nil {
		in.plan = before.plan
		return err
	}
	if before.absent == "" && reflect.DeepEqual(before.plan, in.plan) {
		return nil // nichts geändert, also auch nichts zurückzunehmen
	}
	in.undo = append(in.undo, before)
	if len(in.undo) > maxUndo {
		in.undo = slices.Delete(in.undo, 0, 1)
	}
	return nil
}

// ---- Tische ----

var (
	errNoTable  = errors.New("diesen Tisch gibt es nicht mehr")
	errNoSeat   = errors.New("diesen Platz gibt es nicht mehr")
	errNoPerson = errors.New("diese Person steht nicht mehr auf der Liste")
	errFull     = errors.New("mehr Tische oder Plätze passen nicht auf den Plan (höchstens 60)")
)

func clampPos(x, y float64) (int, int) {
	return int(min(max(x, 0), Width)), int(min(max(y, 0), Height))
}

func (in *instance) tableByID(id int) *table {
	for i := range in.tables {
		if in.tables[i].id == id {
			return &in.tables[i]
		}
	}
	return nil
}

func (in *instance) withTable(id int, fn func(*table)) error {
	t := in.tableByID(id)
	if t == nil {
		return errNoTable
	}
	fn(t)
	return nil
}

func (in *instance) withSeat(tableID, i int, fn func(*seat)) error {
	t := in.tableByID(tableID)
	if t == nil || i < 0 || i >= len(t.seats) {
		return errNoSeat
	}
	fn(&t.seats[i])
	return nil
}

// turn dreht den Tisch um 45 Grad weiter. Nach einer Vierteldrehung liegen
// die Plätze übereinander statt nebeneinander, so bleibt die Schrift gerade.
func (t *table) turn() {
	if t.rot == 0 {
		t.rot = 45
		return
	}
	t.rot = 0
	t.cols, t.rows = t.rows, t.cols
}

func (in *instance) seatCount() int {
	n := 0
	for _, t := range in.tables {
		n += len(t.seats)
	}
	return n
}

func (in *instance) addTable(x, y float64, cols int) error {
	if cols != 1 && cols != 2 {
		return errors.New("neue Tische haben einen oder zwei Plätze")
	}
	if len(in.tables) >= MaxTables || in.seatCount()+cols > MaxSeats {
		return errFull
	}
	t := table{id: in.newID(), cols: cols, rows: 1, seats: make([]seat, cols)}
	t.x, t.y = clampPos(x, y)
	in.tables = append(in.tables, t)
	return nil
}

// removeTable entfernt einen Tisch. Wer dort saß, ist danach ohne Platz.
func (in *instance) removeTable(id int) error {
	i := slices.IndexFunc(in.tables, func(t table) bool { return t.id == id })
	if i < 0 {
		return errNoTable
	}
	for _, s := range in.tables[i].seats {
		in.keepUnseated(s.person)
	}
	in.tables = slices.Delete(in.tables, i, i+1)
	return nil
}

// keepUnseated sorgt dafür, dass jemand ohne Verbindung in der Liste bleibt,
// wenn er seinen Platz verliert.
func (in *instance) keepUnseated(id int) {
	if p := in.personByID(id); p != nil && p.client == "" && !in.listed(p.kid) {
		p.keep = true
	}
}

func (in *instance) setRoom(front, left, right string) error {
	sides := []string{"fenster", "tuer", ""}
	if !slices.Contains([]string{"tafel", "bildschirm", "beides", ""}, front) ||
		!slices.Contains(sides, left) || !slices.Contains(sides, right) {
		return errors.New("unbekannte Angabe zum Raum")
	}
	in.front, in.left, in.right = front, left, right
	return nil
}

// ---- Personen ----

func (in *instance) personByID(id int) *person {
	if id == 0 {
		return nil
	}
	for i := range in.people {
		if in.people[i].id == id {
			return &in.people[i]
		}
	}
	return nil
}

func (in *instance) withPerson(id int, fn func(*person)) error {
	p := in.personByID(id)
	if p == nil {
		return errNoPerson
	}
	fn(p)
	return nil
}

func (in *instance) seatOf(personID int) *seat {
	for i := range in.tables {
		for j := range in.tables[i].seats {
			if in.tables[i].seats[j].person == personID {
				return &in.tables[i].seats[j]
			}
		}
	}
	return nil
}

func (in *instance) leaveSeat(personID int) {
	if s := in.seatOf(personID); s != nil {
		s.person, s.fixed = 0, false
	}
}

// seat setzt eine Person auf einen Platz. Sitzt dort schon jemand, tauschen
// die beiden.
func (in *instance) seat(personID, tableID, i int) error {
	if in.personByID(personID) == nil {
		return errNoPerson
	}
	return in.withSeat(tableID, i, func(s *seat) {
		if s.person == personID {
			return
		}
		other := s.person
		if old := in.seatOf(personID); old != nil {
			old.person, old.fixed = other, false
		} else {
			in.keepUnseated(other)
		}
		*s = seat{person: personID}
	})
}

// block hält einen Platz frei. Wer dort sitzt, ist danach ohne Platz.
func (in *instance) block(tableID, i int, on bool) error {
	return in.withSeat(tableID, i, func(s *seat) {
		if on {
			in.keepUnseated(s.person)
			*s = seat{blocked: true}
		} else {
			s.blocked = false
		}
	})
}

// cleanName entfernt Steuerzeichen und überflüssige Leerzeichen und kürzt auf
// maxName Zeichen, wie beim Beitreten.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxName {
		s = strings.TrimSpace(string(r[:maxName]))
	}
	return s
}

// addPeople ergänzt Schüler ohne Gerät, mehrere getrennt durch Komma,
// Strichpunkt oder Zeilenumbruch.
func (in *instance) addPeople(names string) error {
	added := false
	for _, n := range strings.FieldsFunc(names, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		n = cleanName(n)
		if n == "" {
			continue
		}
		if len(in.people) >= MaxPeople {
			return errors.New("mehr Namen passen nicht auf die Liste")
		}
		// Wer schon da oder auf der Klassenliste ist und gleich heißt, ist
		// jemand anderes.
		for i := range in.people {
			if q := &in.people[i]; (q.client != "" || q.kid != "") && sameName(q.name, n) {
				q.alone = true
			}
		}
		in.people = append(in.people, person{id: in.newID(), name: n, keep: true, manual: true})
		added = true
	}
	if !added {
		return errors.New("bitte einen Namen eingeben")
	}
	in.match()
	return nil
}

func (in *instance) removePerson(id int) error {
	p := in.personByID(id)
	if p == nil {
		return errNoPerson
	}
	if p.client != "" {
		return errors.New("wer verbunden ist, bleibt auf der Liste")
	}
	if in.listed(p.kid) {
		return errors.New("wer zur Klasse gehört, bleibt auf der Liste. Ist das Kind nicht da, setze es auf „fehlt“")
	}
	in.leaveSeat(id)
	in.people = slices.DeleteFunc(in.people, func(q person) bool { return q.id == id })
	return nil
}

// ---- Zufall ----

// random verteilt Schüler zufällig: alle neu oder nur die ohne Platz. Freie
// Plätze heißt nicht freigehalten; festgehaltene Plätze bleiben, wie sie sind.
func (in *instance) random(all bool) error {
	if len(in.tables) == 0 {
		return errors.New("bitte zuerst Tische aufstellen")
	}
	var who []int
	var free []*seat
	seated := map[int]bool{}
	for i := range in.tables {
		for j := range in.tables[i].seats {
			s := &in.tables[i].seats[j]
			switch {
			case s.blocked:
			case s.person == 0:
				free = append(free, s)
			case all && !s.fixed:
				who = append(who, s.person)
				free = append(free, s)
				seated[s.person] = true
				s.person = 0
			default:
				seated[s.person] = true
			}
		}
	}
	for _, p := range in.people {
		if !seated[p.id] && !in.isAbsent(&p) {
			who = append(who, p.id)
		}
	}
	if len(who) == 0 {
		return errors.New("es gibt niemanden zu verteilen")
	}
	if len(free) == 0 {
		return errors.New("es ist kein Platz frei")
	}
	in.shuffle(len(who), func(i, j int) { who[i], who[j] = who[j], who[i] })
	in.shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	for i, id := range who {
		if i < len(free) {
			free[i].person = id
		} else {
			in.keepUnseated(id)
		}
	}
	return nil
}

// ---- Fehlende ----

// SetAbsences übernimmt die gemeinsame Angabe des Raums.
func (in *instance) SetAbsences(a tools.Absences) { in.absences = a }

func (in *instance) setAbsent(key string, on bool) {
	if on {
		in.absences[key] = true
	} else {
		delete(in.absences, key)
	}
}

func (in *instance) isAbsent(p *person) bool {
	if k := p.key(); k != "" {
		return in.absences[k]
	}
	return p.absent
}

// ---- Klassenliste und verbundene Schüler ----

// SetRoster übernimmt die Klassenliste. Namen ändern sich mit, Plätze bleiben.
// Wer nicht mehr darauf steht, behält nur einen vergebenen Platz.
func (in *instance) SetRoster(list []tools.Student) {
	in.roster = list
	in.connectStudents()
}

func (in *instance) listed(kid string) bool {
	return kid != "" && slices.ContainsFunc(in.roster, func(s tools.Student) bool { return s.ClientID == kid })
}

func (in *instance) SetStudents(list []tools.Student) {
	in.students = list
	in.connectStudents()
}

// Leave löscht nichts: Nach dem Verlassen ruft der Raum SetStudents auf. Wer
// einen Platz hat, behält ihn, alle anderen verschwinden dort.
func (in *instance) Leave(string) {}

// connectRoster sorgt dafür, dass jedes Kind der Klassenliste genau einmal
// vorkommt und so heißt wie dort.
func (in *instance) connectRoster() {
	names := make(map[string]string, len(in.roster))
	for _, s := range in.roster {
		names[s.ClientID] = s.Name
	}
	for i := range in.people {
		p := &in.people[i]
		if name, ok := names[p.key()]; ok {
			p.kid, p.name = p.key(), name
			delete(names, p.kid)
		}
	}
	for _, s := range in.roster {
		if _, missing := names[s.ClientID]; missing {
			delete(names, s.ClientID)
			in.people = append(in.people, person{id: in.newID(), name: s.Name, kid: s.ClientID})
		}
	}
}

// connectStudents gleicht die Liste mit der Klassenliste und den verbundenen
// Geräten ab.
func (in *instance) connectStudents() {
	in.connectRoster()
	online := map[string]string{}
	for _, s := range in.students {
		online[s.ClientID] = s.Name
	}
	known := map[string]bool{}
	for i := range in.people {
		p := &in.people[i]
		id := p.client
		if id == "" {
			id = p.last
		}
		if id == "" {
			id = p.kid
		}
		if _, ok := online[id]; ok && id != "" && !known[id] {
			known[id] = true
			if p.client == "" { // neu oder wieder da
				delete(in.absences, id)
			}
			p.client, p.last = id, ""
			continue
		}
		if p.client != "" {
			p.last, p.client = p.client, ""
		}
	}
	in.people = slices.DeleteFunc(in.people, func(p person) bool {
		return p.client == "" && !p.keep && !in.listed(p.kid) && in.seatOf(p.id) == nil
	})
	for _, s := range in.students {
		if !known[s.ClientID] {
			known[s.ClientID] = true
			in.people = append(in.people, person{id: in.newID(), name: s.Name, client: s.ClientID})
		}
	}
	in.match()
}

func sameName(a, b string) bool { return strings.EqualFold(a, b) }

// shortName meldet, ob einer der beiden Namen nur der Anfang des anderen ist,
// z. B. „Mila“ und „Mila Marder“.
func shortName(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a != b && (strings.HasPrefix(a, b+" ") || strings.HasPrefix(b, a+" "))
}

// candidates liefert, wer p auf dem Plan sein könnte: nicht verbundene
// Personen mit gleichem Namen, sonst mit passendem Anfang. Kinder der
// Klassenliste erkennt der Plan an der Kennung, für sie kommt deshalb niemand
// anderes infrage. Sie selbst können aus einer geladenen Datei stammen.
func (in *instance) candidates(p *person) []int {
	if p.client == "" && !in.listed(p.kid) || p.alone || in.seatOf(p.id) != nil {
		return nil
	}
	var same, short []int
	for _, q := range in.people {
		switch {
		case q.client != "" || q.kid != "" || q.id == p.id:
		case p.client == "" && q.last != "": // ein Gast, der gerade offline ist
		case sameName(p.name, q.name):
			same = append(same, q.id)
		case shortName(p.name, q.name):
			short = append(short, q.id)
		}
	}
	if len(same) > 0 {
		return same
	}
	return short
}

// match ordnet frisch Verbundene den Personen auf dem Plan zu, wenn es nur
// eine Möglichkeit gibt. Sonst fragt die Ansicht der Lehrkraft nach. Gleiche
// Namen gehen vor Namensanfängen.
func (in *instance) match() {
	for _, exact := range []bool{true, false} {
		claims := map[int][]int{} // Person auf dem Plan -> wer es sein könnte
		choice := map[int]int{}   // Verbundene -> einzige Möglichkeit
		for i := range in.people {
			p := &in.people[i]
			c := in.candidates(p)
			if len(c) > 0 && exact && !sameName(p.name, in.personByID(c[0]).name) {
				continue
			}
			for _, id := range c {
				claims[id] = append(claims[id], p.id)
			}
			if len(c) == 1 {
				choice[p.id] = c[0]
			}
		}
		for id, as := range choice {
			if len(claims[as]) == 1 {
				in.merge(id, as)
			}
		}
	}
}

// merge verbindet das Gerät oder Kind von id mit der Person as auf dem Plan.
func (in *instance) merge(id, as int) {
	p, q := in.personByID(id), in.personByID(as)
	if p.kid != "" {
		q.kid, q.name = p.kid, p.name
		if p.client == "" && q.absent {
			in.setAbsent(p.kid, true)
		}
	}
	q.client, q.last, q.absent, q.manual = p.client, p.last, false, false
	in.people = slices.DeleteFunc(in.people, func(x person) bool { return x.id == id })
}

// same ist die Antwort der Lehrkraft auf die Nachfrage, wer jemand ist.
func (in *instance) same(id, as int) error {
	p := in.personByID(id)
	if p == nil || !slices.Contains(in.candidates(p), as) {
		return errors.New("diese Zuordnung passt nicht mehr")
	}
	in.merge(id, as)
	in.match()
	return nil
}
