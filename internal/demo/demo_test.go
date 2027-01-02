package demo

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/mitgeliefert"
	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/abstimmung"
	"github.com/obi-wahn/digilernbuehne/internal/tools/arbeitsform"
	"github.com/obi-wahn/digilernbuehne/internal/tools/aufgabe"
	"github.com/obi-wahn/digilernbuehne/internal/tools/beitreten"
	"github.com/obi-wahn/digilernbuehne/internal/tools/bild"
	"github.com/obi-wahn/digilernbuehne/internal/tools/gruppen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/links"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	mitteilung "github.com/obi-wahn/digilernbuehne/internal/tools/nachricht"
	"github.com/obi-wahn/digilernbuehne/internal/tools/sitzplan"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
	"github.com/obi-wahn/digilernbuehne/internal/tools/uhr"
	"github.com/obi-wahn/digilernbuehne/internal/tools/whiteboard"
	"github.com/obi-wahn/digilernbuehne/internal/tools/wortwolke"
	"github.com/obi-wahn/digilernbuehne/internal/tools/wuerfel"
	"github.com/obi-wahn/digilernbuehne/internal/tools/zufall"
)

func testHub() *room.Hub {
	return room.NewHub(tools.NewRegistry(
		timer.Tool{}, meldungen.Tool{}, mitteilung.Tool{}, zufall.Tool{}, gruppen.Tool{}, arbeitsform.Tool{},
		uhr.Tool{}, wuerfel.Tool{}, aufgabe.Tool{}, beitreten.Tool{}, links.Tool{}, abstimmung.Tool{},
		wortwolke.Tool{}, bild.Tool{}, whiteboard.Tool{}, sitzplan.Tool{},
	))
}

// lehrkraftSicht ist, was die Tests vom Zustand der Lehrkraft brauchen.
type lehrkraftSicht struct {
	Room struct {
		Demo         bool `json:"demo"`
		StudentCount int  `json:"studentCount"`
		Flow         struct {
			Phases []struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"phases"`
		} `json:"flow"`
	} `json:"room"`
	Tools struct {
		Abstimmung struct {
			Total int `json:"total"`
		} `json:"abstimmung"`
		Wortwolke struct {
			Pending  []struct{ Count int } `json:"pending"`
			Approved []struct{ Count int } `json:"approved"`
		} `json:"wortwolke"`
		Gruppen struct {
			Groups []struct {
				Members []string `json:"members"`
			} `json:"groups"`
		} `json:"gruppen"`
		Meldungen struct {
			Entries []struct {
				Status string `json:"status"`
			} `json:"entries"`
		} `json:"meldungen"`
		Sitzplan struct {
			People []struct {
				Seated bool `json:"seated"`
			} `json:"people"`
		} `json:"sitzplan"`
		Nachricht struct {
			Messages []struct {
				ReadBy []string `json:"readBy"`
			} `json:"messages"`
		} `json:"nachricht"`
	} `json:"tools"`
}

type probe struct {
	t   *testing.T
	k   *klasse
	lk  *geraet
	now time.Time
	st  lehrkraftSicht
}

func neueProbe(t *testing.T, h *room.Hub) *probe {
	t.Helper()
	k, hints := start(h)
	if k == nil || len(hints) > 0 {
		t.Fatal(k, hints)
	}
	p := &probe{t: t, k: k, lk: &geraet{actor: tools.Teacher}, now: time.Now()}
	k.rm.Join(p.lk)
	p.lies()
	return p
}

func (p *probe) lies() {
	if b := p.lk.holeZustand(); b != nil {
		p.st = lehrkraftSicht{}
		if err := json.Unmarshal(b, &p.st); err != nil {
			p.t.Fatal(err)
		}
	}
}

func (p *probe) tu(tool, action string, d any) {
	p.t.Helper()
	p.k.rm.Handle(p.lk, nachricht(tool, action, d))
	if f := p.lk.holeFehler(); len(f) > 0 {
		p.t.Fatal(action, f)
	}
	p.lies()
}

// warte lässt die Klasse d lang handeln, ohne dass Zeit vergeht.
func (p *probe) warte(d time.Duration) {
	for ende := p.now.Add(d); p.now.Before(ende); p.now = p.now.Add(takt) {
		p.k.schritt(p.now)
	}
	// Bei Andrang schickt der Raum den Zustand gebündelt; so kommt der neueste.
	p.k.rm.Leave(p.lk)
	p.k.rm.Join(p.lk)
	time.Sleep(150 * time.Millisecond)
	p.lies()
}

func (p *probe) phase(name string) {
	p.t.Helper()
	for _, ph := range p.st.Room.Flow.Phases {
		if ph.Name == name {
			p.tu("", "phase", daten{"id": ph.ID})
			return
		}
	}
	p.t.Fatalf("Phase %s fehlt", name)
}

func TestDemoIstAusgefuellt(t *testing.T) {
	p := neueProbe(t, testHub())
	if !p.st.Room.Demo || p.st.Room.StudentCount != len(namen) {
		t.Error("nicht als Demo erkennbar oder Klasse fehlt:", p.st.Room)
	}
	gezeigt := 0
	for _, e := range mitgeliefert.Templates() {
		if _, ok := ausgefuellt[e.Key]; ok {
			gezeigt++
			p.phase(e.Name)
		}
	}
	if gezeigt != len(ausgefuellt) {
		t.Errorf("%d von %d ausgefüllten Vorlagen gibt es noch", gezeigt, len(ausgefuellt))
	}
	p.phase("Stundeneinstieg")
	if w := p.st.Tools.Wortwolke; len(w.Approved) == 0 {
		t.Error("keine Wörter in der Wolke")
	}
	p.phase("Abschlussrunde")
	if n := p.st.Tools.Abstimmung.Total; n < 10 || n >= len(namen) {
		t.Errorf("%d Stimmen, erwartet viele, aber nicht alle", n)
	}
	m := p.st.Tools
	if len(m.Gruppen.Groups) != 6 || len(m.Gruppen.Groups[0].Members) != 4 || len(m.Meldungen.Entries) != 7 || len(m.Nachricht.Messages) != 2 {
		t.Errorf("Gruppen, Meldungen oder Mitteilungen fehlen: %+v", m)
	}
	if len(m.Sitzplan.People) != len(namen) {
		t.Errorf("%d Personen auf dem Sitzplan", len(m.Sitzplan.People))
	}
	for _, q := range m.Sitzplan.People {
		if !q.Seated {
			t.Error("nicht alle haben einen Platz")
		}
	}
}

func TestKlasseReagiert(t *testing.T) {
	p := neueProbe(t, testHub())
	n := len(namen)

	p.phase("Abschlussrunde")
	p.warte(20 * time.Second)
	if got := p.st.Tools.Abstimmung.Total; got != n {
		t.Errorf("%d von %d haben abgestimmt", got, n)
	}
	// Eine eigene Frage der Lehrkraft.
	p.tu("abstimmung", "start", daten{"question": "Pause?", "options": []string{"Ja", "Nein"}})
	p.warte(20 * time.Second)
	if got := p.st.Tools.Abstimmung.Total; got != n {
		t.Errorf("neue Frage: %d von %d haben abgestimmt", got, n)
	}

	p.tu("wortwolke", "clear", nil)
	p.tu("wortwolke", "prompt", daten{"text": "Wie geht es dir?"})
	p.warte(70 * time.Second)
	woerter := 0
	for _, w := range p.st.Tools.Wortwolke.Pending {
		woerter += w.Count
	}
	if woerter != 3*n {
		t.Errorf("%d Wörter statt %d", woerter, 3*n)
	}

	p.phase("Weitere Werkzeuge")
	p.tu("nachricht", "send", daten{"text": "Hallo"})
	p.warte(60 * time.Second)
	if got := len(p.st.Tools.Nachricht.Messages[0].ReadBy); got != n {
		t.Errorf("%d von %d haben gelesen", got, n)
	}

	p.phase("Stillarbeit")
	p.tu("meldungen", "clearAll", nil)
	p.warte(5 * time.Minute)
	hilfe := 0
	for _, e := range p.st.Tools.Meldungen.Entries {
		if e.Status == "hilfe" {
			hilfe++
		}
	}
	if len(p.st.Tools.Meldungen.Entries) == 0 || hilfe > maxHilfe {
		t.Errorf("Meldungen: %+v", p.st.Tools.Meldungen.Entries)
	}
	for _, s := range p.k.schueler {
		if f := s.holeFehler(); len(f) > 0 {
			t.Errorf("%s: %v", s.actor.Name, f)
		}
	}
}

func TestDemoEndet(t *testing.T) {
	geendet := func(k *klasse) bool {
		select {
		case <-k.ende:
			return true
		default:
			return false
		}
	}
	h := testHub()
	h.SetLimits(1, 2)
	k, _ := start(h)
	if !h.End(k.rm.Code) || !geendet(k) {
		t.Error("die Klasse muss mit der Tafel gehen")
	}

	// Ohne echte Geräte wird auch eine Demo-Tafel verworfen.
	k, _ = start(h)
	echt := &geraet{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "echtes-geraet", Name: "Test"}}
	if err := k.rm.Join(echt); err != nil {
		t.Error("die erfundene Klasse darf keine Plätze belegen:", err)
	}
	h.Cleanup(0)
	if geendet(k) {
		t.Error("Tafel mit echtem Gerät darf nicht verworfen werden")
	}
	k.rm.Leave(echt)
	k.schritt(time.Now())
	h.Cleanup(0)
	if _, ok := h.Get(k.rm.Code); ok || !geendet(k) {
		t.Error("verlassene Demo-Tafel läuft weiter")
	}

	// Kein Platz für weitere Tafeln.
	h.Create()
	h.Create()
	if rm, _ := Start(h); rm != nil {
		t.Error("Höchstzahl der Tafeln gilt auch für die Demo")
	}
}
