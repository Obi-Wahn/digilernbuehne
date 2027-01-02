// Package room verwaltet Räume. Ein Raum entspricht einer Tafel: Die Tafel
// eröffnet ihn, Lehrkraft und Schüler treten mit dem Raumcode bei.
//
// Räume leben nur im Arbeitsspeicher. Wird ein Raum längere Zeit von
// niemandem genutzt, wird er samt aller Schülerdaten verworfen.
package room

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Client ist ein verbundenes Gerät. Send und End dürfen nicht blockieren.
type Client interface {
	Actor() tools.Actor
	Send(msg []byte)
	// End schickt msg als letzte Nachricht und trennt danach die Verbindung.
	End(msg []byte)
}

// Message ist eine Nachricht eines Clients an den Raum.
type Message struct {
	Type   string          `json:"type"`           // "action"
	Tool   string          `json:"tool,omitempty"` // leer = Raum selbst
	Action string          `json:"action"`
	Data   json.RawMessage `json:"data,omitempty"`
	// Stand ist der Stand (siehe State.Stands), den der Client beim Auslösen
	// gezeigt hat. 0 heißt: der aktuelle.
	Stand int64 `json:"stand,omitempty"`
}

// Room ist ein einzelner Raum.
type Room struct {
	Code string

	reg *tools.Registry

	mu    sync.Mutex
	tools map[string]tools.Instance
	shown []string // freigegebene Werkzeuge; die letzten liegen oben
	// forStudents: Werkzeuge, die Schüler auch sehen, wenn sie nicht auf der
	// Tafel liegen (z. B. Zufallsauswahl nur für den gezogenen Schüler).
	forStudents []string
	layout      layout
	bg          background
	// standID kennzeichnet den gezeigten Stand, siehe verlauf.go.
	standID int64
	lastID  int64
	flow    *flow   // laufender Unterrichtsverlauf oder nil
	former  *former // Tafel vor dem letzten Laden oder nil
	// deleted ist der gerade gelöschte Verlauf, solange er sich zurückholen lässt.
	deleted *flow
	clients map[Client]struct{}
	// away: Schüler, deren Verbindung abgerissen ist (siehe abwesend.go).
	away map[string]awayStudent
	// roster: Klassenliste der Zentrale (siehe klassenliste.go), leer ohne.
	roster []tools.Student
	// absences: wer laut Lehrkraft heute fehlt, für alle Werkzeuge gemeinsam.
	absences tools.Absences
	// studentTimer verschickt Änderungen der Anordnung gebündelt an die
	// Schülergeräte (beim Ziehen kommen viele Nachrichten).
	studentTimer *time.Timer
	// presenceTimer bündelt den Zustand für alle, wenn viele Schüler
	// gleichzeitig beitreten, gehen oder etwas schicken.
	presenceTimer *time.Timer
	// announced zählt die sofort verschickten Änderungen seit announceStart.
	announced     int
	announceStart time.Time
	lastActive    time.Time
	created       time.Time
	ended         bool
	maxStudents   int
	demo          bool // Demo-Tafel mit erfundener Klasse (internal/demo)
	// owner ist das Konto der Lehrkraft, 0 ohne Konten (gemeinsame PIN).
	owner int64
	// guests sind eingeladene Lehrkräfte (siehe team.go).
	guests []guest
	// klasse ist die Klasse aus der Schulapp-Zentrale, für die die Tafel läuft
	// (leer = ohne Klasse). Kinder dieser Klasse kommen ohne Raumcode hinein.
	klasseID, klasseName string
}

func newRoom(code string, reg *tools.Registry, maxStudents int, now time.Time) *Room {
	return &Room{
		Code:       code,
		reg:        reg,
		tools:      map[string]tools.Instance{},
		layout:     newLayout(),
		bg:         newBackground(),
		clients:    map[Client]struct{}{},
		away:       map[string]awayStudent{},
		absences:   tools.Absences{},
		lastActive: now,
		created:    now,
		standID:    1,
		lastID:     1,

		maxStudents: maxStudents,
	}
}

// Join fügt einen Client hinzu, schickt ihm greeting und danach allen den
// aktuellen Zustand. Ist kein Platz mehr, liefert es ErrFull und schickt nichts.
func (r *Room) Join(c Client, greeting ...[]byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		c.End(endMessage(c.Actor().Role))
		return nil
	}
	// Die Einladung kann gerade erst zurückgenommen worden sein.
	if a := c.Actor(); a.Role == tools.RoleTeacher && !a.Simulated && !r.maySteerLocked(a.Account) {
		c.End(mustJSON(map[string]any{"type": "error", "fatal": true, "message": errNoAccess.Error()}))
		return nil
	}
	if err := r.admitLocked(c.Actor()); err != nil {
		return err
	}
	for _, msg := range greeting {
		c.Send(msg)
	}
	if id := c.Actor().ClientID; c.Actor().Role == tools.RoleStudent && !r.hasClientLocked(id) {
		delete(r.absences, id) // wer sich anmeldet, fehlt nicht
	}
	r.clients[c] = struct{}{}
	delete(r.away, c.Actor().ClientID)
	r.usedLocked(c.Actor())
	r.updateStudentsLocked()
	r.announceLocked(c)
	return nil
}

func (r *Room) touchLocked() { r.lastActive = time.Now() }

// usedLocked merkt sich, dass ein echtes Gerät die Tafel benutzt.
func (r *Room) usedLocked(a tools.Actor) {
	if !a.Simulated {
		r.touchLocked()
	}
}

// inUseLocked meldet, ob ein echtes Gerät verbunden ist.
func (r *Room) inUseLocked() bool {
	for c := range r.clients {
		if !c.Actor().Simulated {
			return true
		}
	}
	return false
}

func (r *Room) hasClientLocked(clientID string) bool {
	for c := range r.clients {
		if c.Actor().ClientID == clientID {
			return true
		}
	}
	return false
}

// Handle verarbeitet eine Nachricht von c. Bei Fehlern erhält nur c eine
// Fehlermeldung.
func (r *Room) Handle(c Client, m Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := c.Actor()
	// Die Einladung kann zurückgenommen worden sein, während die Nachricht kam.
	if a.Role == tools.RoleTeacher && !r.maySteerLocked(a.Account) {
		return
	}
	r.usedLocked(a)

	if r.restingActionLocked(c, a, m) {
		return
	}
	if m.Tool != "" {
		if done := r.streamLocked(c, a, m); done {
			return
		}
	}

	var err error
	layoutOnly := false
	before := boardMark{len(r.shown), r.standID}
	if m.Tool == "" {
		hints, done, ferr := r.handleFlowLocked(a, m)
		if done {
			err = ferr
		} else {
			layoutOnly, err = r.handleRoomLocked(a, m)
		}
		if len(hints) > 0 {
			c.Send(mustJSON(map[string]any{"type": "error", "message": "Phase geöffnet, aber: " + strings.Join(hints, "; ")}))
		}
	} else {
		err = r.handleToolLocked(a, m)
	}
	if err != nil {
		c.Send(mustJSON(map[string]any{"type": "error", "message": err.Error()}))
		return
	}
	if m.Tool == "" {
		if what := r.boardActionLocked(m.Action, before); what != "" {
			r.noticeLocked(a, what)
		}
	}
	if layoutOnly {
		// Tafel und Lehrkraft folgen sofort. Schülergeräte bekommen die
		// Anordnung gebündelt, weil beim Ziehen viele Nachrichten kommen.
		r.broadcastLocked(tools.RoleBoard, tools.RoleTeacher)
		r.scheduleStudentsLocked()
		return
	}
	if a.Role == tools.RoleStudent {
		r.announceLocked(c)
		return
	}
	r.broadcastLocked()
}

// Von einzelnen Geräten ausgelöste Änderungen gehen bis zu announceBurst-mal
// pro Sekunde sofort an alle, weitere gebündelt alle presenceDelay.
const (
	announceBurst = 8
	presenceDelay = 100 * time.Millisecond
)

// announceLocked schickt nach einer Änderung durch ein einzelnes Gerät allen
// den Zustand. Folgen viele solche Änderungen kurz aufeinander (die ganze
// Klasse tritt bei oder stimmt ab), bekommt nur noch c sofort seinen Zustand,
// alle anderen kurz darauf einmal den neuesten. Sonst wüchse die Zahl der
// Nachrichten quadratisch mit der Klasse und langsame Geräte würden getrennt.
func (r *Room) announceLocked(c Client) {
	if now := time.Now(); now.Sub(r.announceStart) >= time.Second {
		r.announceStart, r.announced = now, 0
	}
	if r.presenceTimer == nil && r.announced < announceBurst {
		r.announced++
		r.broadcastLocked()
		return
	}
	if c != nil {
		c.Send(mustJSON(r.stateLocked(c.Actor())))
	}
	if r.presenceTimer != nil {
		return
	}
	r.presenceTimer = time.AfterFunc(presenceDelay, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.presenceTimer = nil
		if !r.ended {
			r.broadcastLocked()
		}
	})
}

// studentDelay ist die Wartezeit, bis Schülergeräte eine geänderte
// Anordnung erhalten.
const studentDelay = 250 * time.Millisecond

// scheduleStudentsLocked schickt den Schülern nach kurzer Pause einmal den
// neuen Zustand, auch wenn sich die Anordnung dazwischen oft ändert.
func (r *Room) scheduleStudentsLocked() {
	if r.studentTimer != nil {
		return
	}
	r.studentTimer = time.AfterFunc(studentDelay, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.studentTimer = nil
		if !r.ended {
			r.broadcastLocked(tools.RoleStudent)
		}
	})
}

// handleRoomLocked verarbeitet Aktionen, die den Raum selbst betreffen.
// layoutOnly meldet, dass sich nur die Anordnung geändert hat.
func (r *Room) handleRoomLocked(a tools.Actor, m Message) (layoutOnly bool, err error) {
	var p struct {
		Tool string  `json:"tool"`
		X    float64 `json:"x"`
		Y    float64 `json:"y"`
		W    float64 `json:"w"`
		H    float64 `json:"h"`
		On   bool    `json:"on"`
		Cols int     `json:"cols"`
		Rows int     `json:"rows"`
		// At ist die Stelle (linke obere Ecke), an der die Lehrkraft ein
		// Werkzeug auf die Bühne gezogen hat.
		At      *[2]float64 `json:"at"`
		Color   string      `json:"color"`
		Pattern string      `json:"pattern"`
		Motif   string      `json:"motif"`
		Scheme  string      `json:"scheme"`
		// ClientID nennt einen Schüler (Aktion forget).
		ClientID string `json:"clientId"`
	}
	if len(m.Data) > 0 {
		if err := json.Unmarshal(m.Data, &p); err != nil {
			return false, errors.New("ungültige Angabe")
		}
	}
	// Die Tafel meldet nur ihre Bildschirmgröße, alles andere darf nur die Lehrkraft.
	if m.Action == "screen" {
		if a.Role != tools.RoleBoard {
			return false, tools.ErrForbidden
		}
		return true, r.layout.setScreen(p.W, p.H)
	}
	if a.Role != tools.RoleTeacher {
		return false, tools.ErrForbidden
	}
	switch m.Action {
	case "show":
		if _, ok := r.reg.Get(p.Tool); !ok {
			return false, errors.New("unbekanntes Werkzeug")
		}
		if err := r.layout.place(p.Tool, r.shown, r.sizeOf, p.At); err != nil {
			return false, err
		}
		if slices.Contains(r.shown, p.Tool) {
			r.toFrontLocked(p.Tool)
		} else {
			r.shown = append(r.shown, p.Tool)
		}
	case "forget":
		// Einen Schüler ohne Verbindung aus der Liste nehmen.
		if _, ok := r.away[p.ClientID]; !ok {
			return false, errors.New("dieser Schüler ist wieder verbunden oder schon entfernt")
		}
		r.forgetLocked(p.ClientID)
		r.updateStudentsLocked()
	case "hide":
		if slices.Contains(r.shown, p.Tool) {
			r.shown = slices.DeleteFunc(r.shown, func(id string) bool { return id == p.Tool })
			r.layout.remove(r.shown)
		}
	case "students":
		// Auf Schülergeräten zeigen, unabhängig von der Tafel.
		t, ok := r.reg.Get(p.Tool)
		if !ok {
			return false, errors.New("unbekanntes Werkzeug")
		}
		if !t.Info().StudentView {
			return false, errors.New("dieses Werkzeug hat keine Schüleransicht")
		}
		r.forStudents = slices.DeleteFunc(r.forStudents, func(id string) bool { return id == p.Tool })
		if p.On {
			r.forStudents = append(r.forStudents, p.Tool)
		}
	case "move":
		// Verschieben oder Größe ändern. Das Werkzeug kommt nach vorn.
		if !slices.Contains(r.shown, p.Tool) {
			return false, errors.New("dieses Werkzeug ist gerade nicht auf der Tafel")
		}
		if err := r.layout.set(p.Tool, Rect{p.X, p.Y, p.W, p.H}); err != nil {
			return false, err
		}
		r.toFrontLocked(p.Tool)
		return true, nil
	case "front":
		if !slices.Contains(r.shown, p.Tool) {
			return false, errors.New("dieses Werkzeug ist gerade nicht auf der Tafel")
		}
		r.toFrontLocked(p.Tool)
		return true, nil
	case "grid":
		return true, r.layout.setGrid(Grid{On: p.On, Cols: p.Cols, Rows: p.Rows})
	case "arrange":
		r.layout.arrange(r.shown, r.sizeOf)
		return true, nil
	case "clear":
		// Alle Werkzeuge von der Tafel nehmen; ihre Inhalte bleiben.
		r.layout.clear(r.shown)
		r.shown = nil
	case "unclear":
		shown, err := r.layout.unclear(r.shown, r.sizeOf)
		if err != nil {
			return false, err
		}
		r.shown = shown
	case "background":
		if err := r.bg.set(p.Color, p.Pattern, p.Motif); err != nil {
			return false, err
		}
		return true, nil
	case "scheme":
		if err := r.bg.setScheme(p.Scheme); err != nil {
			return false, err
		}
		return true, nil
	case "tileColor":
		// Eigene Farbe einer Kachel; gilt auch, solange sie nicht auf der Tafel liegt.
		if _, ok := r.reg.Get(p.Tool); !ok {
			return false, errors.New("unbekanntes Werkzeug")
		}
		return true, r.layout.setColor(p.Tool, p.Color)
	case "noImage":
		r.bg.clearImage()
		return true, nil
	default:
		return false, tools.ErrUnknownAction(m.Action)
	}
	return false, nil
}

// sizeOf liefert die Standardgröße eines Werkzeugs.
func (r *Room) sizeOf(id string) [2]float64 {
	if t, ok := r.reg.Get(id); ok {
		return t.Info().SizeOf()
	}
	return tools.DefaultSize
}

// toFrontLocked legt ein angezeigtes Werkzeug über alle anderen.
func (r *Room) toFrontLocked(id string) {
	if i := slices.Index(r.shown, id); i >= 0 && i != len(r.shown)-1 {
		r.shown = append(slices.Delete(r.shown, i, i+1), id)
	}
}

func (r *Room) handleToolLocked(a tools.Actor, m Message) error {
	in, err := r.usableLocked(a, m.Tool)
	if err != nil {
		return err
	}
	if err := in.Handle(a, m.Action, m.Data); err != nil {
		return err
	}
	if _, ok := in.(tools.AbsenceAware); ok {
		r.updateAbsencesLocked()
	}
	if _, ok := in.(tools.Grouper); ok {
		r.updateGroupsLocked()
	}
	return nil
}

// usableLocked liefert die Instanz eines Werkzeugs, wenn a es bedienen darf.
func (r *Room) usableLocked(a tools.Actor, id string) (tools.Instance, error) {
	// Schüler und Tafel dürfen nur freigegebene Werkzeuge bedienen.
	released := slices.Contains(r.shown, id) ||
		(a.Role == tools.RoleStudent && slices.Contains(r.forStudents, id))
	if a.Role != tools.RoleTeacher && !released {
		return nil, errors.New("dieses Werkzeug ist gerade nicht freigegeben")
	}
	return r.instanceLocked(id)
}

// streamLocked verarbeitet Live-Aktionen von Werkzeugen, die tools.Streamer
// umsetzen. done meldet, dass die Nachricht damit erledigt ist.
func (r *Room) streamLocked(c Client, a tools.Actor, m Message) (done bool) {
	t, ok := r.reg.Get(m.Tool)
	if !ok {
		return false
	}
	in, err := r.usableLocked(a, m.Tool)
	if err != nil {
		return false // Handle meldet den Fehler
	}
	st, isStreamer := in.(tools.Streamer)
	if !isStreamer {
		return false
	}
	out, ok, err := st.Stream(a, m.Action, m.Data)
	if !ok {
		return false
	}
	if err != nil {
		// Ein Teil kann trotzdem gelungen sein (Rückgängig), also weiter.
		c.Send(mustJSON(map[string]any{"type": "error", "message": err.Error()}))
	}
	if out.Sender != nil {
		c.Send(mustJSON(liveMessage{"live", m.Tool, out.Sender}))
	}
	if out.All != nil {
		msg := mustJSON(liveMessage{"live", m.Tool, out.All})
		for other := range r.clients {
			if r.seesToolLocked(other.Actor().Role, t) {
				other.Send(msg)
			}
		}
	}
	if out.State {
		r.broadcastLocked()
	}
	return true
}

type liveMessage struct {
	Type string `json:"type"` // "live"
	Tool string `json:"tool"`
	Data any    `json:"data"`
}

// seesToolLocked meldet, ob Geräte der Rolle role das Werkzeug t gerade
// angezeigt bekommen (wie in stateLocked).
func (r *Room) seesToolLocked(role tools.Role, t tools.Tool) bool {
	id := t.Info().ID
	switch role {
	case tools.RoleTeacher:
		return true
	case tools.RoleBoard:
		return slices.Contains(r.shown, id)
	case tools.RoleStudent:
		return t.Info().StudentView && (slices.Contains(r.shown, id) || slices.Contains(r.forStudents, id))
	}
	return false
}

// studentsLocked liefert die verbundenen Schüler, einmal je ClientID,
// sortiert nach Namen.
func (r *Room) studentsLocked() []tools.Student {
	seen := map[string]string{}
	for c := range r.clients {
		if ca := c.Actor(); ca.Role == tools.RoleStudent {
			seen[ca.ClientID] = ca.Name
		}
	}
	out := make([]tools.Student, 0, len(seen))
	for id, name := range seen {
		out = append(out, tools.Student{ClientID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].ClientID < out[j].ClientID
	})
	return out
}

// updateStudentsLocked teilt Werkzeugen, die es brauchen, mit, wer gerade
// verbunden ist.
func (r *Room) updateStudentsLocked() {
	var list []tools.Student
	for _, in := range r.tools {
		if sa, ok := in.(tools.StudentAware); ok {
			if list == nil {
				list = r.studentsLocked()
			}
			sa.SetStudents(list)
		}
	}
	r.updateAbsencesLocked()
	r.updateGroupsLocked()
}

// updateAbsencesLocked teilt Werkzeugen mit, dass sich „Fehlt heute“ geändert
// haben kann.
func (r *Room) updateAbsencesLocked() {
	for _, in := range r.tools {
		if aa, ok := in.(tools.AbsenceAware); ok {
			aa.SetAbsences(r.absences)
		}
	}
}

func (r *Room) instanceLocked(id string) (tools.Instance, error) {
	if in, ok := r.tools[id]; ok {
		return in, nil
	}
	t, ok := r.reg.Get(id)
	if !ok {
		return nil, errors.New("unbekanntes Werkzeug")
	}
	in := t.New()
	if aa, ok := in.(tools.AbsenceAware); ok {
		aa.SetAbsences(r.absences)
	}
	if ra, ok := in.(tools.RosterAware); ok {
		ra.SetRoster(r.roster)
	}
	if sa, ok := in.(tools.StudentAware); ok {
		sa.SetStudents(r.studentsLocked())
	}
	r.tools[id] = in
	r.updateGroupsLocked()
	return in, nil
}

// State ist das, was ein Client als Zustand erhält.
type State struct {
	Type       string         `json:"type"` // "state"
	ServerTime int64          `json:"serverTime"`
	Room       RoomView       `json:"room"`
	Tools      map[string]any `json:"tools"`
	Available  []tools.Info   `json:"available,omitempty"` // nur Lehrkraft
	// BoardTools ist, was die Tafel gerade zeigt (nur Lehrkraft, für die
	// Vorschau der Bühne).
	BoardTools map[string]any `json:"boardTools,omitempty"`
	// Stands nennt für Werkzeuge, die zu einer Phase gehören, deren Stand.
	// Ändert er sich, bindet der Browser das Werkzeug neu ein, damit keine
	// Eingaben oder Striche der vorigen Phase stehen bleiben.
	Stands map[string]int64 `json:"stands,omitempty"`
}

// RoomView enthält die raumweiten Angaben.
type RoomView struct {
	Code string `json:"code"`
	// Demo: Demo-Tafel, Klasse und Inhalte sind erfunden.
	Demo  bool     `json:"demo,omitempty"`
	Shown []string `json:"shown"`
	// ForStudents: auch ohne Tafel für Schüler freigegeben (nur Lehrkraft).
	// Schüler finden diese Werkzeuge direkt in Shown.
	ForStudents  []string        `json:"forStudents,omitempty"`
	StudentCount int             `json:"studentCount"`
	BoardOnline  bool            `json:"boardOnline"`
	Layout       *LayoutView     `json:"layout,omitempty"`
	Background   *BackgroundView `json:"background,omitempty"`
	Students     []StudentInfo   `json:"students,omitempty"` // nur Lehrkraft
	Away         []AwayInfo      `json:"away,omitempty"`     // nur Lehrkraft
	Roster       *RosterView     `json:"roster,omitempty"`   // nur Lehrkraft
	You          *YouInfo        `json:"you,omitempty"`
	Flow         *FlowView       `json:"flow,omitempty"`       // nur Lehrkraft
	CanRestore   bool            `json:"canRestore,omitempty"` // nur Lehrkraft
	Team         *TeamView       `json:"team,omitempty"`       // nur Lehrkraft
}

// StudentInfo beschreibt einen verbundenen Schüler (nur für die Lehrkraft).
type StudentInfo struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
	// Guest: Es gibt eine Klassenliste, und dieser Schüler steht nicht darauf.
	Guest bool `json:"guest,omitempty"`
}

// YouInfo beschreibt den empfangenden Client selbst.
type YouInfo struct {
	Role tools.Role `json:"role"`
	Name string     `json:"name,omitempty"`
}

// presenceLocked liefert die verbundenen Schüler (Geräte-ID → Name) und ob
// eine Tafel verbunden ist.
func (r *Room) presenceLocked() (students map[string]string, board bool) {
	students = map[string]string{}
	for c := range r.clients {
		ca := c.Actor()
		switch ca.Role {
		case tools.RoleStudent:
			students[ca.ClientID] = ca.Name
		case tools.RoleBoard:
			board = true
		}
	}
	return students, board
}

func (r *Room) stateLocked(a tools.Actor) State {
	students, board := r.presenceLocked()
	st := State{
		Type:       "state",
		ServerTime: time.Now().UnixMilli(),
		Room: RoomView{
			Code:         r.Code,
			Demo:         r.demo,
			Shown:        slices.Clone(r.shown),
			StudentCount: len(students),
			BoardOnline:  board,
			You:          &YouInfo{Role: a.Role, Name: a.Name},
		},
		Tools:  map[string]any{},
		Stands: map[string]int64{},
	}
	if st.Room.Shown == nil {
		st.Room.Shown = []string{}
	}
	// Schüler bekommen dieselbe Anordnung und denselben Hintergrund, damit
	// ihre Ansicht auf breiten Bildschirmen der Tafel gleicht.
	st.Room.Layout = r.layout.view(r.shown)
	st.Room.Background = r.bg.view(r.Code)

	visible := r.shown
	if a.Role == tools.RoleStudent {
		for _, id := range r.forStudents {
			if !slices.Contains(st.Room.Shown, id) {
				st.Room.Shown = append(st.Room.Shown, id)
			}
		}
		visible = st.Room.Shown
	}
	if a.Role == tools.RoleTeacher {
		st.Room.Away = r.awayViewLocked()
		st.Room.Roster = r.rosterViewLocked(students)
		st.Room.ForStudents = slices.Clone(r.forStudents)
		st.Room.Flow = r.flowViewLocked()
		st.Room.CanRestore = r.former != nil
		st.Room.Team = r.teamViewLocked(a)
		st.BoardTools = map[string]any{}
		boardActor := tools.Actor{Role: tools.RoleBoard}
		for _, id := range r.shown {
			if in, err := r.instanceLocked(id); err == nil {
				if v := in.View(boardActor); v != nil {
					st.BoardTools[id] = v
				}
			}
		}
		st.Available = r.reg.Infos()
		visible = nil
		for _, info := range st.Available {
			visible = append(visible, info.ID)
		}
		for id, name := range students {
			st.Room.Students = append(st.Room.Students, StudentInfo{id, name, r.guestLocked(id)})
		}
		sort.Slice(st.Room.Students, func(i, j int) bool {
			return strings.ToLower(st.Room.Students[i].Name) < strings.ToLower(st.Room.Students[j].Name)
		})
	}
	for _, id := range visible {
		if t, ok := r.reg.Get(id); ok && a.Role == tools.RoleStudent && !t.Info().StudentView {
			continue
		}
		in, err := r.instanceLocked(id)
		if err != nil {
			continue
		}
		if v := in.View(a); v != nil {
			st.Tools[id] = v
			if r.reg.PerPhase(id) {
				st.Stands[id] = r.standID
			}
		}
	}
	return st
}

// broadcastLocked schickt allen Clients ihren Zustand, oder nur den
// genannten Rollen.
func (r *Room) broadcastLocked(only ...tools.Role) {
	for c := range r.clients {
		if len(only) > 0 && !slices.Contains(only, c.Actor().Role) {
			continue
		}
		c.Send(mustJSON(r.stateLocked(c.Actor())))
	}
}

// Summary ist die Kurzbeschreibung eines Raums für die Raumliste.
type Summary struct {
	Code         string `json:"code"`
	StudentCount int    `json:"studentCount"`
	BoardOnline  bool   `json:"boardOnline"`
	Created      int64  `json:"created"`
	Demo         bool   `json:"demo,omitempty"`
	Klasse       string `json:"klasse,omitempty"` // Name der Klasse aus der Zentrale
	// Guest: Die Lehrkraft ist eingeladen, die Tafel gehört dem Konto Owner.
	Guest bool   `json:"guest,omitempty"`
	Owner int64  `json:"-"`
	Von   string `json:"von,omitempty"` // Name zu Owner, trägt der Server ein
}

func (r *Room) summary() Summary {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Nur Anwesenheit zählen, ohne den Zustand der Werkzeuge zu berechnen.
	students, board := r.presenceLocked()
	return Summary{Code: r.Code, StudentCount: len(students), BoardOnline: board, Created: r.created.UnixMilli(),
		Demo: r.demo, Klasse: r.klasseName, Owner: r.owner}
}

// Created liefert, wann die Tafel angelegt wurde.
func (r *Room) Created() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.created
}

// SetKlasse ordnet die Tafel einer Klasse aus der Schulapp-Zentrale zu.
func (r *Room) SetKlasse(id, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.klasseID, r.klasseName = id, name
}

// Klasse liefert die Klasse aus der Zentrale (leer = ohne Klasse).
func (r *Room) Klasse() (id, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.klasseID, r.klasseName
}

// ForKlasse liefert die laufenden Tafeln einer Klasse aus der Zentrale,
// älteste zuerst.
func (h *Hub) ForKlasse(id string) []*Room {
	if id == "" {
		return nil
	}
	var out []*Room
	for _, r := range h.roomList() {
		r.mu.Lock()
		passt := r.klasseID == id && !r.ended && !r.demo
		r.mu.Unlock()
		if passt {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].created.Before(out[j].created) })
	return out
}

func (r *Room) idleSince() (time.Time, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastActive, !r.inUseLocked()
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		log.Printf("JSON-Fehler: %v", err)
		return []byte(`{"type":"error","message":"interner Fehler"}`)
	}
	return b
}

// Hub verwaltet alle Räume des Servers.
type Hub struct {
	reg *tools.Registry

	mu    sync.Mutex
	rooms map[string]*Room
	// Höchstzahlen, siehe grenzen.go.
	maxStudents int
	maxRooms    int

	// upMu ordnet Uploads nacheinander und schützt die Speichergrenzen.
	upMu         sync.Mutex
	roomStorage  int
	totalStorage int
}

// NewHub legt einen Hub an.
func NewHub(reg *tools.Registry) *Hub {
	return &Hub{reg: reg, rooms: map[string]*Room{}, maxStudents: DefaultMaxStudents, maxRooms: DefaultMaxRooms,
		roomStorage: DefaultRoomStorage, totalStorage: DefaultTotalStorage}
}

// codeAlphabet vermeidet leicht verwechselbare Zeichen (0/O, 1/I/L).
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// CodeLength ist die Länge eines Raumcodes. Acht Zeichen aus 31 ergeben
// rund 40 Bit Zufall; zusammen mit der Sperre nach falschen Codes (siehe
// Server) lässt sich ein Raum nicht durch Ausprobieren finden. Angezeigt
// wird der Code in zwei Vierergruppen, z. B. „KX7P-M3QA“.
const CodeLength = 8

// Create eröffnet einen Raum mit neuem, zufälligem Code. Laufen schon so
// viele Räume wie erlaubt, liefert es nil.
func (h *Hub) Create() *Room { return h.create(false) }

// CreateDemo ist Create für eine Demo-Tafel. Ihre erfundene Klasse kommt aus
// internal/demo.
func (h *Hub) CreateDemo() *Room { return h.create(true) }

func (h *Hub) create(demo bool) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.rooms) >= h.maxRooms {
		return nil
	}
	for {
		code := randomCode()
		if _, taken := h.rooms[code]; !taken {
			r := newRoom(code, h.reg, h.maxStudents, time.Now())
			r.demo = demo
			h.rooms[code] = r
			return r
		}
	}
}

// Get liefert den Raum mit dem Code code (Groß-/Kleinschreibung egal).
func (h *Hub) Get(code string) (*Room, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.rooms[NormalizeCode(code)]
	return r, ok
}

// List liefert die Tafeln, die das Konto bedienen darf, neueste zuerst.
func (h *Hub) List(account int64) []Summary {
	h.mu.Lock()
	rooms := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	h.mu.Unlock()
	out := make([]Summary, 0, len(rooms))
	for _, r := range rooms {
		if r.MaySteer(account) {
			s := r.summary()
			s.Guest = s.Owner != account
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

// Owner liefert das Konto, dem die Tafel gehört (0 = gemeinsame PIN).
func (r *Room) Owner() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.owner
}

// SetOwner ordnet die Tafel einem Konto zu.
func (r *Room) SetOwner(owner int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.owner = owner
}

// AssignOwner gibt alle Tafeln des Kontos from an das Konto to.
func (h *Hub) AssignOwner(from, to int64) {
	for _, r := range h.roomList() {
		if r.Owner() == from {
			r.SetOwner(to)
		}
	}
}

// EndOwned beendet alle Tafeln eines Kontos und seine Einladungen zu anderen.
func (h *Hub) EndOwned(owner int64) {
	for _, r := range h.roomList() {
		if r.Owner() == owner {
			h.End(r.Code)
		} else {
			r.Uninvite(owner)
		}
	}
}

// End beendet den Raum mit dem Code code: Alle Werkzeugdaten werden
// verworfen, Lehrkraft und Schüler werden getrennt, die Tafel kehrt zur
// wartenden Anzeige zurück. Liefert false, wenn es den Raum nicht gibt.
func (h *Hub) End(code string) bool {
	h.mu.Lock()
	r, ok := h.rooms[NormalizeCode(code)]
	delete(h.rooms, NormalizeCode(code))
	h.mu.Unlock()
	if ok {
		r.end()
	}
	return ok
}

func (r *Room) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = true
	for c := range r.clients {
		c.End(endMessage(c.Actor().Role))
	}
	clear(r.clients)
	clear(r.away)
	clear(r.absences)
	r.roster = nil
	r.guests = nil
	clear(r.tools)
	r.shown = nil
	r.forStudents = nil
	r.flow, r.former, r.deleted = nil, nil, nil
	r.layout = newLayout()
	r.bg = newBackground()
}

// endMessage ist die letzte Nachricht an einen Client eines beendeten Raums.
func endMessage(role tools.Role) []byte {
	if role == tools.RoleBoard {
		return []byte(`{"type":"ended"}`)
	}
	return []byte(`{"type":"error","fatal":true,"message":"Die Tafel wurde beendet."}`)
}

// Cleanup verwirft Räume, in denen seit maxIdle niemand mehr verbunden ist.
func (h *Hub) Cleanup(maxIdle time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for code, r := range h.rooms {
		last, empty := r.idleSince()
		if empty && time.Since(last) > maxIdle {
			delete(h.rooms, code)
			r.end() // auch die erfundene Klasse einer Demo-Tafel geht
		}
	}
}

// NormalizeCode bringt eine Eingabe in die Form eines Raumcodes:
// Großbuchstaben, ohne Bindestriche und Leerzeichen (die Anzeige gruppiert
// den Code, abgetippt wird er mal mit, mal ohne Trennzeichen).
func NormalizeCode(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, s)
}

func randomCode() string {
	var b strings.Builder
	n := big.NewInt(int64(len(codeAlphabet)))
	for range CodeLength {
		i, err := rand.Int(rand.Reader, n)
		if err != nil {
			panic(err)
		}
		b.WriteByte(codeAlphabet[i.Int64()])
	}
	return b.String()
}

// Upload gibt eine hochgeladene Datei an das Werkzeug tool weiter (nur
// Werkzeuge, die tools.Uploader implementieren). stand ist der Stand, zu dem
// die Datei gehört (0 = der gezeigte): Wechselt die Lehrkraft während des
// Hochladens die Phase, landet die Datei trotzdem in der richtigen.
func (r *Room) Upload(tool string, stand int64, u tools.Upload) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return errors.New("diese Tafel ist beendet")
	}
	in, err := r.instanceLocked(tool)
	if err != nil {
		return err
	}
	if stand != 0 && stand != r.standID && r.reg.PerPhase(tool) {
		s := r.restingStandLocked(stand)
		if s == nil || s.tools[tool] == nil {
			return errNoPhase
		}
		in = s.tools[tool]
	}
	up, ok := in.(tools.Uploader)
	if !ok {
		return errors.New("dieses Werkzeug nimmt keine Dateien an")
	}
	if err := up.Upload(u); err != nil {
		return err
	}
	r.lastActive = time.Now()
	r.broadcastLocked()
	return nil
}

// ToolFile liefert eine Datei des Werkzeugs tool, z. B. ein Bild.
func (r *Room) ToolFile(tool, name string) (tools.File, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if up, ok := r.tools[tool].(tools.Uploader); ok {
		if f, ok := up.File(name); ok {
			return f, true
		}
	}
	// Für die Vorschau einer ruhenden Phase. Der Name ist zufällig und steht
	// nur in Ansichten, die die Datei zeigen dürfen.
	for _, s := range r.restingLocked() {
		if up, ok := s.tools[tool].(tools.Uploader); ok {
			if f, ok := up.File(name); ok {
				return f, true
			}
		}
	}
	return tools.File{}, false
}

// rooms liefert alle Räume (ohne Sperre der Räume selbst).
func (h *Hub) roomList() []*Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		out = append(out, r)
	}
	return out
}

// RefreshTool schickt allen Räumen, die das Werkzeug tool benutzen, ihren
// Zustand neu. Werkzeuge, deren Daten sich von außen ändern (z. B. die
// App-Liste der Zentrale), rufen das nach einer Änderung auf.
func (h *Hub) RefreshTool(tool string) {
	for _, r := range h.roomList() {
		r.mu.Lock()
		if _, ok := r.tools[tool]; ok && !r.ended {
			r.broadcastLocked()
		}
		r.mu.Unlock()
	}
}

// UsesTool meldet, ob ein Raum mit verbundenen Geräten das Werkzeug tool
// gerade zeigt oder die Lehrkraft es benutzt.
func (h *Hub) UsesTool(tool string) bool {
	for _, r := range h.roomList() {
		r.mu.Lock()
		_, ok := r.tools[tool]
		used := ok && !r.ended && r.inUseLocked()
		r.mu.Unlock()
		if used {
			return true
		}
	}
	return false
}
