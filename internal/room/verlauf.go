package room

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Ein Unterrichtsverlauf reiht Phasen aneinander (z. B. Einstieg, Stillarbeit,
// Abschluss). Jede Phase ist eine eigene Unterrichtsvorlage. Im Unterricht
// wechselt die Lehrkraft zwischen den Phasen, und jede behält ihren Stand:
// Tafelbild, Ergebnisse, Restzeit. Werkzeuge ohne Vorlage (Bild, Mitteilung,
// Meldungen, Gruppen) gehören der ganzen Tafel und sind in allen Phasen gleich.
//
// Der Stand ruhender Phasen liegt nur im Arbeitsspeicher und ist mit „Tafel
// beenden“ gelöscht. Dauerhaft gespeichert wird nur der Aufbau (Flow).

const (
	// MaxPhases ist die Höchstzahl der Phasen eines Verlaufs.
	MaxPhases = 12
	// MaxPhaseName begrenzt den Namen einer Phase in Zeichen.
	MaxPhaseName = 60
	// MaxFlowSize ist der größte Aufbau aller Phasen zusammen in Bytes.
	MaxFlowSize = 8 << 20
	// FlowVersion ist die Version des Verlaufsformats.
	FlowVersion = 1
	// undeleteTime ist die Zeit, in der sich ein gelöschter Verlauf zurückholen
	// lässt, etwas länger als der Knopf „Rückgängig“ zu sehen ist.
	undeleteTime = 15 * time.Second
)

// Flow ist ein vorbereiteter Unterrichtsverlauf ohne Daten von Schülern.
type Flow struct {
	Version int         `json:"version"`
	Phases  []FlowPhase `json:"phasen"`
}

// FlowPhase ist eine Phase in einem gespeicherten Verlauf.
type FlowPhase struct {
	Name     string   `json:"name"`
	Template Template `json:"vorlage"`
}

// Names liefert die Namen der Phasen in ihrer Reihenfolge.
func (f Flow) Names() []string {
	out := make([]string, 0, len(f.Phases))
	for _, p := range f.Phases {
		out = append(out, p.Name)
	}
	return out
}

// Check prüft Version, Zahl der Phasen und Größe und bereinigt die Namen.
func (f *Flow) Check() error {
	if f.Version < 1 || f.Version > FlowVersion {
		return errors.New("dieser Verlauf stammt aus einer neueren Version der DigiLernbühne")
	}
	if len(f.Phases) == 0 {
		return errors.New("der Verlauf hat keine Phasen")
	}
	if len(f.Phases) > MaxPhases {
		return errTooManyPhases
	}
	size := 0
	for i := range f.Phases {
		p := &f.Phases[i]
		if err := p.Template.Check(); err != nil {
			return err
		}
		name, err := cleanPhaseName(p.Name)
		if err != nil {
			return err
		}
		p.Name = name
		size += p.Template.size()
	}
	if size > MaxFlowSize {
		return errFlowTooBig
	}
	return nil
}

var (
	errTooManyPhases = fmt.Errorf("ein Verlauf hat höchstens %d Phasen", MaxPhases)
	errFlowTooBig    = errors.New("der Verlauf ist zu groß (z. B. sehr viel auf den Whiteboards)")
	errNoPhase       = errors.New("diese Phase gibt es nicht (mehr)")
	errEnded         = errors.New("diese Tafel ist beendet")
)

// Check meldet, ob diese Version der DigiLernbühne die Vorlage versteht.
func (t *Template) Check() error {
	if t.Version < 1 || t.Version > TemplateVersion {
		return errors.New("diese Vorlage stammt aus einer neueren Version der DigiLernbühne")
	}
	return nil
}

// size ist der Platz der Vorlage als JSON.
func (t *Template) size() int {
	b, _ := json.Marshal(t)
	return len(b)
}

func cleanPhaseName(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", errors.New("bitte einen Namen für die Phase eingeben")
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxPhaseName {
		return "", fmt.Errorf("der Name der Phase ist zu lang (höchstens %d Zeichen)", MaxPhaseName)
	}
	return s, nil
}

// stand ist alles, was zu einer Phase gehört. Der Stand der gerade gezeigten
// Phase steckt im Raum selbst, die anderen ruhen als stand.
type stand struct {
	id          int64
	tools       map[string]tools.Instance // nur Werkzeuge mit tools.Templater
	shown       []string
	forStudents []string
	layout      layout
	bg          background
}

type phase struct {
	id   int64
	name string
	// tmpl ist der Aufbau, solange die Phase noch nie offen war.
	tmpl *Template
	// bg ist der Hintergrund samt eigenem Bild, den die Phase beim ersten
	// Öffnen bekommt. nil = der aus tmpl.
	bg *background
	// stand ist der ruhende Stand. Er ist nil, solange die Phase noch nie
	// offen war und während sie gezeigt wird.
	stand *stand
}

// flow ist der laufende Verlauf eines Raums.
type flow struct {
	name   string
	phases []*phase
	cur    int
}

func (f *flow) index(id int64) int {
	return slices.IndexFunc(f.phases, func(p *phase) bool { return p.id == id })
}

// size ist der Platz der noch nicht geöffneten Phasen.
func (f *flow) size() int {
	n := 0
	for _, p := range f.phases {
		if p.tmpl != nil {
			n += p.tmpl.size()
		}
	}
	return n
}

// former ist die Tafel, wie sie vor dem Laden einer Vorlage oder eines
// Verlaufs war. Zurückholen tauscht sie mit der jetzigen, geht also auch
// wieder rückwärts.
type former struct {
	stand *stand
	flow  *flow
}

func (r *Room) nextID() int64 {
	r.lastID++
	return r.lastID
}

// parkLocked nimmt den Stand der gezeigten Phase aus dem Raum. Danach muss
// sofort activateLocked folgen.
func (r *Room) parkLocked() *stand {
	r.deleted = nil // passt nicht mehr zur Tafel
	s := &stand{id: r.standID, tools: map[string]tools.Instance{}, shown: r.shown, forStudents: r.forStudents, layout: r.layout, bg: r.bg}
	for id, in := range r.tools {
		if _, ok := in.(tools.Templater); !ok {
			continue
		}
		if re, ok := in.(tools.Rester); ok {
			re.Rest()
		}
		s.tools[id] = in
		delete(r.tools, id)
	}
	return s
}

// activateLocked zeigt den Stand s. Größe und Seitenverhältnis der Tafel
// gehören zum Gerät und bleiben.
func (r *Room) activateLocked(s *stand) {
	s.layout.aspect, s.layout.screen = r.layout.aspect, r.layout.screen
	maps.Copy(r.tools, s.tools)
	r.standID, r.shown, r.forStudents, r.layout, r.bg = s.id, s.shown, s.forStudents, s.layout, s.bg
	r.updateStudentsLocked()
}

// rememberLocked nimmt die jetzige Tafel samt Verlauf weg und merkt sie sich
// zum Zurückholen. Eine ganz frische Tafel ist nichts wert.
func (r *Room) rememberLocked() {
	fresh := len(r.tools) == 0 && len(r.shown) == 0 && r.flow == nil
	s := r.parkLocked()
	if fresh {
		return
	}
	r.former = &former{s, r.flow}
}

// restingLocked liefert alle ruhenden Stände.
func (r *Room) restingLocked() []*stand {
	var out []*stand
	add := func(f *flow) {
		if f == nil {
			return
		}
		for _, p := range f.phases {
			if p.stand != nil {
				out = append(out, p.stand)
			}
		}
	}
	add(r.flow)
	add(r.deleted)
	if r.former != nil {
		out = append(out, r.former.stand)
		add(r.former.flow)
	}
	return out
}

func (r *Room) restingStandLocked(id int64) *stand {
	for _, s := range r.restingLocked() {
		if s.id == id {
			return s
		}
	}
	return nil
}

// openPhaseLocked wechselt zur Phase an Stelle i. hints nennt, was beim ersten
// Öffnen nicht übernommen werden konnte.
func (r *Room) openPhaseLocked(i int) (hints []string) {
	f := r.flow
	if i == f.cur {
		return nil
	}
	f.phases[f.cur].stand = r.parkLocked()
	f.cur = i
	return r.showPhaseLocked()
}

// showPhaseLocked zeigt die Phase f.cur; der bisherige Stand ist schon weggelegt.
func (r *Room) showPhaseLocked() (hints []string) {
	p := r.flow.phases[r.flow.cur]
	s := p.stand
	if s == nil {
		s, hints = r.newStandLocked(*p.tmpl, p.bg)
	}
	p.stand, p.tmpl, p.bg = nil, nil, nil
	r.activateLocked(s)
	return hints
}

// StartFlow ersetzt die Tafel durch den Verlauf f und zeigt die erste Phase.
// Mit keepLook bekommen alle Phasen das Aussehen der jetzigen Tafel, sonst
// behält jede ihr gespeichertes.
func (r *Room) StartFlow(name string, f Flow, keepLook bool) (hints []string, err error) {
	if err := f.Check(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return nil, errEnded
	}
	r.touchLocked()
	nf := &flow{name: name}
	for _, fp := range f.Phases {
		p := &phase{id: r.nextID(), name: fp.Name}
		if keepLook {
			fp.Template, p.bg = r.withLookLocked(fp.Template)
		}
		p.tmpl = &fp.Template
		nf.phases = append(nf.phases, p)
	}
	r.rememberLocked()
	r.flow = nf
	hints = r.showPhaseLocked()
	r.broadcastLocked()
	return hints, nil
}

// AddPhase hängt die Vorlage t als Phase an den Verlauf der Tafel an. Ohne
// Verlauf beginnt einer: Die jetzige Tafel ist dann die erste Phase, oder die
// Vorlage selbst, wenn auf der Tafel noch nichts liegt. Die Phase bekommt das
// Aussehen der gezeigten Tafel.
func (r *Room) AddPhase(name string, t Template) (hints []string, err error) {
	if err := t.Check(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return nil, errEnded
	}
	r.touchLocked()
	hints, err = r.addPhaseLocked(name, t)
	if err == nil {
		r.broadcastLocked()
	}
	return hints, err
}

func (r *Room) addPhaseLocked(name string, t Template) (hints []string, err error) {
	name, err = cleanPhaseName(name)
	if err != nil {
		return nil, err
	}
	t, bg := r.withLookLocked(t)
	p := &phase{id: r.nextID(), name: name, tmpl: &t, bg: bg}
	if r.flow == nil && len(r.shown) == 0 && len(r.forStudents) == 0 {
		r.rememberLocked()
		r.flow = &flow{phases: []*phase{p}}
		return r.showPhaseLocked(), nil
	}
	if r.flow == nil {
		r.flow = &flow{phases: []*phase{{id: r.nextID(), name: "Phase 1"}}}
	}
	r.deleted = nil
	f := r.flow
	if len(f.phases) >= MaxPhases {
		return nil, errTooManyPhases
	}
	if f.size()+t.size() > MaxFlowSize {
		return nil, errFlowTooBig
	}
	f.phases = append(f.phases, p)
	return nil, nil
}

// handleFlowLocked verarbeitet die Raum-Aktionen des Verlaufs (nur
// Lehrkraft). done ist false, wenn m keine davon ist.
func (r *Room) handleFlowLocked(a tools.Actor, m Message) (hints []string, done bool, err error) {
	switch m.Action {
	case "phase", "phaseNew", "phaseRename", "phaseMove", "phaseRemove", "flowEnd", "flowBack", "restore":
	default:
		return nil, false, nil
	}
	if a.Role != tools.RoleTeacher {
		return nil, true, tools.ErrForbidden
	}
	var p struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Dir  int    `json:"dir"`
	}
	if len(m.Data) > 0 {
		if err := json.Unmarshal(m.Data, &p); err != nil {
			return nil, true, errors.New("ungültige Angabe")
		}
	}

	switch m.Action {
	case "restore":
		old := r.former
		if old == nil {
			return nil, true, errors.New("es gibt keine vorherige Tafel")
		}
		r.former = &former{r.parkLocked(), r.flow}
		r.flow = old.flow
		r.activateLocked(old.stand)
		return nil, true, nil
	case "flowBack":
		if r.deleted == nil {
			return nil, true, errors.New("der gelöschte Verlauf lässt sich nicht mehr zurückholen")
		}
		r.flow, r.deleted = r.deleted, nil
		return nil, true, nil
	case "phaseNew":
		// Leere Phase mit dem Aussehen der jetzigen, gleich offen zum Einrichten.
		n := 2
		if r.flow != nil {
			n = len(r.flow.phases) + 1
		}
		if p.Name == "" {
			p.Name = fmt.Sprintf("Phase %d", n)
		}
		if p.Name, err = cleanPhaseName(p.Name); err != nil {
			return nil, true, err
		}
		t := Template{Version: TemplateVersion, Grid: r.layout.grid}
		if r.flow == nil {
			// Auch eine leere Tafel ist hier die erste Phase.
			r.flow = &flow{phases: []*phase{{id: r.nextID(), name: "Phase 1"}}}
		}
		if _, err := r.addPhaseLocked(p.Name, t); err != nil {
			return nil, true, err
		}
		return r.openPhaseLocked(len(r.flow.phases) - 1), true, nil
	}

	f := r.flow
	if f == nil {
		return nil, true, errors.New("auf dieser Tafel läuft kein Verlauf")
	}
	if m.Action == "flowEnd" {
		// Die gezeigte Phase bleibt als normale Tafel stehen.
		r.flow, r.deleted = nil, f
		time.AfterFunc(undeleteTime, func() { r.forgetDeleted(f) })
		return nil, true, nil
	}
	i := f.index(p.ID)
	if i < 0 {
		return nil, true, errNoPhase
	}
	switch m.Action {
	case "phase":
		hints = r.openPhaseLocked(i)
	case "phaseRename":
		name, err := cleanPhaseName(p.Name)
		if err != nil {
			return nil, true, err
		}
		f.phases[i].name = name
	case "phaseMove":
		j := i + p.Dir
		if (p.Dir != 1 && p.Dir != -1) || j < 0 || j >= len(f.phases) {
			return nil, true, errors.New("die Phase lässt sich nicht weiter verschieben")
		}
		f.phases[i], f.phases[j] = f.phases[j], f.phases[i]
		switch f.cur {
		case i:
			f.cur = j
		case j:
			f.cur = i
		}
	case "phaseRemove":
		if len(f.phases) == 1 {
			return nil, true, errors.New("die letzte Phase lässt sich nicht entfernen, bitte den Verlauf löschen")
		}
		if i == f.cur {
			next := i + 1
			if next == len(f.phases) {
				next = i - 1
			}
			hints = r.openPhaseLocked(next)
		}
		f.phases = slices.Delete(f.phases, i, i+1)
		if f.cur > i {
			f.cur--
		}
	}
	return hints, true, nil
}

// forgetDeleted verwirft den gelöschten Verlauf f endgültig, wenn er nicht
// inzwischen zurückgeholt wurde.
func (r *Room) forgetDeleted(f *flow) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.deleted == f {
		r.deleted = nil
	}
}

// Flow liefert Name und Aufbau des laufenden Verlaufs zum Speichern, ohne
// Daten von Schülern und ohne hochgeladene Dateien.
func (r *Room) Flow() (name string, out Flow, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return "", Flow{}, errEnded
	}
	if r.flow == nil {
		return "", Flow{}, errors.New("auf dieser Tafel läuft kein Verlauf")
	}
	out.Version = FlowVersion
	for i, p := range r.flow.phases {
		var t Template
		switch {
		case i == r.flow.cur:
			t, err = templateOf(r.tools, r.shown, r.forStudents, &r.layout, &r.bg)
		case p.stand != nil:
			s := p.stand
			t, err = templateOf(s.tools, s.shown, s.forStudents, &s.layout, &s.bg)
		default:
			t = *p.tmpl
		}
		if err != nil {
			return "", Flow{}, err
		}
		out.Phases = append(out.Phases, FlowPhase{p.name, t})
	}
	return r.flow.name, out, nil
}

// SetFlowName merkt sich, unter welchem Namen der laufende Verlauf gespeichert ist.
func (r *Room) SetFlowName(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.flow != nil {
		r.flow.name = name
		r.broadcastLocked(tools.RoleTeacher)
	}
}

// restingActionLocked verarbeitet eine Aktion, die noch einer inzwischen
// ruhenden Phase gilt, z. B. eine Eingabe kurz vor dem Wechsel. Sie darf nicht
// in der neuen Phase landen. Von der Lehrkraft wird sie nachgetragen, von
// anderen Geräten verworfen. done ist false, wenn m die gezeigte Phase meint.
func (r *Room) restingActionLocked(c Client, a tools.Actor, m Message) (done bool) {
	if m.Tool == "" || m.Stand == 0 || m.Stand == r.standID || !r.reg.PerPhase(m.Tool) {
		return false
	}
	if a.Role != tools.RoleTeacher {
		return true
	}
	s := r.restingStandLocked(m.Stand)
	if s == nil || s.tools[m.Tool] == nil {
		return true
	}
	in := s.tools[m.Tool]
	ok, err := false, error(nil)
	if st, isStreamer := in.(tools.Streamer); isStreamer {
		_, ok, err = st.Stream(a, m.Action, m.Data)
	}
	if !ok {
		err = in.Handle(a, m.Action, m.Data)
	}
	if err != nil {
		c.Send(mustJSON(map[string]any{"type": "error", "message": err.Error()}))
	}
	return true
}

// FlowView ist der laufende Verlauf im Zustand der Lehrkraft.
type FlowView struct {
	Name    string      `json:"name,omitempty"`
	Current int64       `json:"current"`
	Phases  []PhaseView `json:"phases"`
}

// PhaseView ist eine Phase im Zustand der Lehrkraft.
type PhaseView struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Opened: Die Phase war schon offen und hat einen Stand.
	Opened bool `json:"opened"`
	// Tools sind die Werkzeuge auf der Tafel dieser Phase.
	Tools []string `json:"tools"`
}

// PhasePreview ist die Tafel einer ruhenden Phase, wie die Tafel sie zeigen
// würde. Nur die Lehrkraft bekommt sie, zum Vorbereiten.
type PhasePreview struct {
	Shown      []string         `json:"shown"`
	Layout     *LayoutView      `json:"layout"`
	Background *BackgroundView  `json:"background"`
	BoardTools map[string]any   `json:"boardTools"`
	Stands     map[string]int64 `json:"stands"`
}

// PreviewPhase zeigt die Phase id, ohne zu ihr zu wechseln. Eine noch nie
// geöffnete Phase bleibt dabei ungeöffnet.
func (r *Room) PreviewPhase(id int64) (*PhasePreview, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return nil, errEnded
	}
	if r.flow == nil {
		return nil, errNoPhase
	}
	i := r.flow.index(id)
	if i < 0 {
		return nil, errNoPhase
	}
	p := r.flow.phases[i]
	s := p.stand
	switch {
	case i == r.flow.cur:
		s = &stand{id: r.standID, tools: r.tools, shown: r.shown, layout: r.layout, bg: r.bg}
	case s == nil:
		s, _ = r.newStandLocked(*p.tmpl, p.bg)
	}
	l := s.layout
	l.aspect, l.screen = r.layout.aspect, r.layout.screen
	out := &PhasePreview{
		Shown:      append([]string{}, s.shown...),
		Layout:     l.view(s.shown),
		Background: s.bg.view(r.Code),
		BoardTools: map[string]any{},
		Stands:     map[string]int64{},
	}
	for _, id := range s.shown {
		in, err := s.tools[id], error(nil)
		if r.reg.PerPhase(id) {
			out.Stands[id] = s.id
			if in == nil {
				t, _ := r.reg.Get(id)
				in = t.New()
			}
		} else if in, err = r.instanceLocked(id); err != nil {
			continue
		}
		if v := in.View(tools.Actor{Role: tools.RoleBoard}); v != nil {
			out.BoardTools[id] = v
		}
	}
	return out, nil
}

// flowViewLocked beschreibt den laufenden Verlauf (nil ohne Verlauf).
func (r *Room) flowViewLocked() *FlowView {
	f := r.flow
	if f == nil {
		return nil
	}
	v := &FlowView{Name: f.name, Current: f.phases[f.cur].id}
	for i, p := range f.phases {
		var shown []string
		switch {
		case i == f.cur:
			shown = r.shown
		case p.stand != nil:
			shown = p.stand.shown
		default:
			shown = renameTools(*p.tmpl).Shown
		}
		known := []string{}
		for _, id := range shown {
			if _, ok := r.reg.Get(id); ok {
				known = append(known, id)
			}
		}
		v.Phases = append(v.Phases, PhaseView{p.id, p.name, p.tmpl == nil, known})
	}
	return v
}
