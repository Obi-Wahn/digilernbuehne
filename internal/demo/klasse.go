package demo

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// geraet ist ein ausgedachtes Gerät an der Tafel (room.Client). Es merkt sich
// nur den neuesten Zustand.
type geraet struct {
	actor tools.Actor
	ende  func() // wird aufgerufen, wenn die Tafel endet; kann nil sein

	mu      sync.Mutex
	zustand []byte
	fehler  []string
}

func (g *geraet) Actor() tools.Actor { return g.actor }

func (g *geraet) Send(msg []byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case bytes.HasPrefix(msg, []byte(`{"type":"state"`)):
		g.zustand = msg
	case bytes.HasPrefix(msg, []byte(`{"type":"live"`)):
		// Striche am Whiteboard sieht sich hier niemand an.
	default:
		var m struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}
		// Begrenzt, weil im laufenden Betrieb niemand die Fehler abholt.
		if json.Unmarshal(msg, &m) == nil && m.Type == "error" && len(g.fehler) < 10 {
			g.fehler = append(g.fehler, m.Message)
		}
	}
}

func (g *geraet) End([]byte) {
	if g.ende != nil {
		g.ende()
	}
}

// holeZustand liefert den neuesten Zustand, nil wenn er schon abgeholt ist.
func (g *geraet) holeZustand() []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	z := g.zustand
	g.zustand = nil
	return z
}

func (g *geraet) holeFehler() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	f := g.fehler
	g.fehler = nil
	return f
}

// klasse sind die erfundenen Schüler einer Demo-Tafel. Nach dem Einrichten
// benutzt sie nur noch eine Goroutine (lauf).
type klasse struct {
	rm       *room.Room
	schueler []*geraet
	koepfe   []kopf
	ende     chan struct{}
	// meldung ist, wann sich als Nächstes jemand meldet oder eine Meldung
	// zurücknimmt.
	meldung time.Time
}

// kopf ist, was ein Schüler gerade weiß und vorhat.
type kopf struct {
	sicht sicht
	// vorhaben ist die Kennung der geplanten Aktion, "" = nichts vor.
	vorhaben string
	faellig  time.Time
	mischung uint64 // damit jeder andere Wörter wählt
}

// sicht ist der Teil des Schülerzustands, auf den die Klasse reagiert.
// Werkzeuge, die Schüler gerade nicht sehen, sind nil.
type sicht struct {
	Stands map[string]int64 `json:"stands"`
	Tools  struct {
		Meldungen *struct {
			Status string `json:"status"`
		} `json:"meldungen"`
		Nachricht *struct {
			Messages []struct {
				ID   int  `json:"id"`
				Read bool `json:"read"`
			} `json:"messages"`
		} `json:"nachricht"`
		Abstimmung *struct {
			Options []string `json:"options"`
			Open    bool     `json:"open"`
			Mine    int      `json:"mine"`
			Done    bool     `json:"done"`
		} `json:"abstimmung"`
		Wortwolke *struct {
			Prompt string `json:"prompt"`
			Open   bool   `json:"open"`
			Limit  int    `json:"limit"`
			Used   int    `json:"used"`
			Mine   []struct {
				Text string `json:"text"`
			} `json:"mine"`
		} `json:"wortwolke"`
	} `json:"tools"`
}

func neueKlasse(rm *room.Room) *klasse {
	k := &klasse{rm: rm, ende: make(chan struct{})}
	stopp := sync.OnceFunc(func() { close(k.ende) })
	for _, name := range namen {
		id := make([]byte, 12)
		rand.Read(id)
		s := &geraet{ende: stopp, actor: tools.Actor{Role: tools.RoleStudent, ClientID: hex.EncodeToString(id), Name: name, Simulated: true}}
		k.schueler = append(k.schueler, s)
		k.koepfe = append(k.koepfe, kopf{mischung: mrand.Uint64()})
		rm.Join(s)
	}
	return k
}

// aktion ist, was ein Schüler als Nächstes tun möchte.
type aktion struct {
	kennung     string // gleich, solange es dieselbe Absicht ist
	tool, name  string
	daten       daten
	fruehestens time.Duration
	spaetestens time.Duration
}

// schritt lässt alle Schüler auf den neuesten Zustand reagieren: Mitteilungen
// lesen, abstimmen, Wörter schicken und sich ab und zu melden. Jede Reaktion
// kommt nach einer zufälligen Pause, damit nicht alle gleichzeitig handeln.
func (k *klasse) schritt(now time.Time) {
	for i, s := range k.schueler {
		kf := &k.koepfe[i]
		if z := s.holeZustand(); z != nil {
			var neu sicht
			if json.Unmarshal(z, &neu) == nil {
				kf.sicht = neu
			}
		}
		a := kf.absicht()
		switch {
		case a == nil:
			kf.vorhaben = ""
		case a.kennung != kf.vorhaben:
			kf.vorhaben = a.kennung
			kf.faellig = now.Add(zwischen(a.fruehestens, a.spaetestens))
		case !now.Before(kf.faellig):
			// Klappt es nicht, später noch einmal versuchen.
			kf.faellig = now.Add(10 * time.Second)
			k.sende(i, a.tool, a.name, a.daten)
		}
	}
	if k.meldung.IsZero() {
		k.meldung = now.Add(zwischen(meldungMin, meldungMax))
	} else if !now.Before(k.meldung) {
		k.meldung = now.Add(zwischen(meldungMin, meldungMax))
		k.melde()
	}
}

func (k *klasse) sende(i int, tool, action string, d daten) {
	m := nachricht(tool, action, d)
	m.Stand = k.koepfe[i].sicht.Stands[tool]
	k.rm.Handle(k.schueler[i], m)
}

func zwischen(von, bis time.Duration) time.Duration {
	return von + time.Duration(mrand.Int64N(int64(bis-von)+1))
}

// absicht ist, worauf der Schüler als Nächstes reagiert, nil = nichts zu tun.
func (kf *kopf) absicht() *aktion {
	t := &kf.sicht.Tools
	if t.Nachricht != nil {
		for _, m := range t.Nachricht.Messages {
			if !m.Read {
				return &aktion{fmt.Sprint("nachricht", m.ID), "nachricht", "read", daten{"id": m.ID}, 2 * time.Second, 15 * time.Second}
			}
		}
	}
	if a := t.Abstimmung; a != nil && a.Open && a.Mine < 0 && !a.Done && len(a.Options) > 0 {
		return &aktion{fmt.Sprint("abstimmung", kf.sicht.Stands["abstimmung"]), "abstimmung", "vote", daten{"option": waehle(len(a.Options))}, time.Second, 14 * time.Second}
	}
	if w := t.Wortwolke; w != nil && w.Open {
		limit := w.Limit
		if limit == 0 || limit > maxWoerter {
			limit = maxWoerter
		}
		if w.Used < limit {
			var schon []string
			for _, m := range w.Mine {
				schon = append(schon, m.Text)
			}
			if wort := kf.wort(w.Prompt, schon); wort != "" {
				return &aktion{fmt.Sprint("wort", kf.sicht.Stands["wortwolke"], "/", w.Used), "wortwolke", "submit", daten{"text": wort}, 2 * time.Second, 20 * time.Second}
			}
		}
	}
	return nil
}

// maxWoerter ist, wie viele Wörter ein Schüler höchstens schickt, auch wenn
// mehr erlaubt sind.
const maxWoerter = 3

// waehle zieht eine von n Antworten, die vorderen etwas häufiger. So sieht ein
// Ergebnis nicht wie gewürfelt aus.
func waehle(n int) int {
	summe := 0
	for i := range n {
		summe += n + 1 - i
	}
	z := mrand.IntN(summe)
	for i := range n {
		if z -= n + 1 - i; z < 0 {
			return i
		}
	}
	return 0
}

// wort sucht ein Wort passend zur Frage, das der Schüler noch nicht geschickt
// hat. Wörter vorn in der Liste kommen öfter vor und stehen dadurch größer in
// der Wolke.
func (kf *kopf) wort(frage string, schon []string) string {
	liste, ok := woerter[frage]
	if !ok {
		liste = woerterSonst
	}
	r := mrand.New(mrand.NewPCG(kf.mischung, uint64(len(schon))))
	for range 20 {
		x := r.Float64()
		w := liste[int(x*x*float64(len(liste)))]
		if !slices.Contains(schon, w) {
			return w
		}
	}
	return ""
}

const (
	meldungMin = 12 * time.Second
	meldungMax = 30 * time.Second
	// maxHilfe ist, wie viele gleichzeitig von selbst Hilfe melden.
	maxHilfe = 3
)

// melde lässt einen zufälligen Schüler etwas an seiner Meldung ändern, wenn
// die Klasse das Werkzeug gerade sieht.
func (k *klasse) melde() {
	hilfe, fertig := 0, 0
	for _, kf := range k.koepfe {
		m := kf.sicht.Tools.Meldungen
		if m == nil {
			return
		}
		switch m.Status {
		case "hilfe":
			hilfe++
		case "fertig":
			fertig++
		}
	}
	i := mrand.IntN(len(k.schueler))
	switch k.koepfe[i].sicht.Tools.Meldungen.Status {
	case "hilfe":
		k.sende(i, "meldungen", "set", daten{"status": ""})
	case "":
		if hilfe < maxHilfe && mrand.IntN(3) == 0 {
			k.sende(i, "meldungen", "set", daten{"status": "hilfe"})
		} else if fertig < len(k.schueler)*2/3 {
			k.sende(i, "meldungen", "set", daten{"status": "fertig"})
		}
	}
}
