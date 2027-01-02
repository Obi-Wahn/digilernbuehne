// Package demo richtet eine Demo-Tafel zum Ausprobieren und Vorführen ein:
// alle mitgelieferten Unterrichtsvorlagen als ausgefüllte Phasen und eine
// erfundene Klasse, die mitmacht.
//
// Die erfundenen Schüler treten der Tafel wie echte Geräte bei und benutzen
// dieselben Aktionen, nur ohne Netzwerk. Werkzeuge müssen deshalb nichts von
// der Demo wissen. Namen und Inhalte sind ausgedacht (inhalt.go). Alles liegt
// wie bei jeder Tafel nur im Arbeitsspeicher; mit „Tafel beenden“ ist die Demo
// samt Klasse weg.
package demo

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Start legt eine Demo-Tafel an. Sind schon zu viele Tafeln offen, ist rm nil.
// hints nennt, was sich nicht ausfüllen ließ (z. B. das Bild, wenn der
// Speicher für Dateien voll ist).
func Start(h *room.Hub) (rm *room.Room, hints []string) {
	k, hints := start(h)
	if k == nil {
		return nil, nil
	}
	for _, m := range hints {
		log.Printf("Demo-Tafel: %s", m)
	}
	go k.lauf()
	return k.rm, hints
}

// start richtet die Tafel ein, ohne dass die Klasse schon von selbst handelt.
func start(h *room.Hub) (*klasse, []string) {
	rm := h.CreateDemo()
	if rm == nil {
		return nil, nil
	}
	phases := phasen()
	f := room.Flow{Version: room.FlowVersion}
	for _, p := range phases {
		f.Phases = append(f.Phases, room.FlowPhase{Name: p.name, Template: p.vorlage})
	}
	hints, err := rm.StartFlow("", f, false)
	if err != nil {
		h.End(rm.Code)
		return nil, []string{err.Error()}
	}
	k := neueKlasse(rm)
	r := &regie{hub: h, klasse: k, lk: &geraet{actor: tools.Actor{Role: tools.RoleTeacher, Simulated: true}}, hints: hints}
	rm.Join(r.lk)
	defer rm.Leave(r.lk)

	// Jede Phase einmal öffnen und ausfüllen, danach zurück zur ersten.
	ids := r.phasen()
	for i, p := range phases {
		if i >= len(ids) {
			break
		}
		r.tu("", "phase", daten{"id": ids[i]})
		if p.spiele != nil {
			p.spiele(r)
		}
	}
	if len(ids) > 0 {
		r.tu("", "phase", daten{"id": ids[0]})
	}
	for _, s := range k.schueler {
		r.pruefe(s)
	}
	return k, r.hints
}

type daten map[string]any

func nachricht(tool, action string, d any) room.Message {
	m := room.Message{Type: "action", Tool: tool, Action: action}
	if d != nil {
		m.Data, _ = json.Marshal(d)
	}
	return m
}

// regie spielt beim Einrichten die Lehrkraft und lässt Schüler handeln.
type regie struct {
	hub    *room.Hub
	klasse *klasse
	lk     *geraet
	hints  []string
}

// pruefe übernimmt Fehlermeldungen, die g bekommen hat.
func (r *regie) pruefe(g *geraet) { r.hints = append(r.hints, g.holeFehler()...) }

// tu löst eine Aktion der Lehrkraft aus.
func (r *regie) tu(tool, action string, d any) {
	r.klasse.rm.Handle(r.lk, nachricht(tool, action, d))
	r.pruefe(r.lk)
}

// schueler löst eine Aktion des i-ten Schülers aus.
func (r *regie) schueler(i int, tool, action string, d any) {
	r.klasse.rm.Handle(r.klasse.schueler[i], nachricht(tool, action, d))
}

func (r *regie) ladeHoch(tool string, u tools.Upload) {
	if err := r.hub.Upload(r.klasse.rm, tool, 0, u); err != nil {
		r.hints = append(r.hints, fmt.Sprintf("%s: %v", u.Name, err))
	}
}

// phasen liefert die Kennungen der Phasen aus dem Zustand der Lehrkraft.
func (r *regie) phasen() []int64 {
	var st struct {
		Room struct {
			Flow struct {
				Phases []struct {
					ID int64 `json:"id"`
				} `json:"phases"`
			} `json:"flow"`
		} `json:"room"`
	}
	json.Unmarshal(r.lk.holeZustand(), &st)
	var ids []int64
	for _, p := range st.Room.Flow.Phases {
		ids = append(ids, p.ID)
	}
	return ids
}

// takt ist, wie oft die Klasse nachsieht, ob etwas zu tun ist.
const takt = 250 * time.Millisecond

// lauf lässt die Klasse mitmachen, bis die Tafel beendet ist.
func (k *klasse) lauf() {
	t := time.NewTicker(takt)
	defer t.Stop()
	for {
		select {
		case <-k.ende:
			return
		case now := <-t.C:
			k.schritt(now)
		}
	}
}
