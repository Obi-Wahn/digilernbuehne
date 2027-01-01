package room

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Reißt die Verbindung eines Schülers ab (WLAN weg, Handy gesperrt, Seite neu
// geladen), soll seine Meldung, sein Ort oder seine Gruppe nicht verloren
// gehen. Der Raum merkt sich ihn deshalb als abwesend, bis er wiederkommt, die
// Lehrkraft ihn entfernt oder die Tafel endet. Alles liegt nur im
// Arbeitsspeicher. Welche Werkzeuge etwas behalten, regelt tools.Keeper.

// maxAway begrenzt die Zahl der Abwesenden. Darüber wird vergessen, wer am
// längsten weg ist.
const maxAway = 60

type awayStudent struct {
	name  string
	since time.Time
}

// AwayInfo beschreibt einen Schüler ohne Verbindung (nur für die Lehrkraft).
type AwayInfo struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
	Since    int64  `json:"since"`
	// Listed: steht in der Klassenliste der Zentrale.
	Listed bool `json:"listed,omitempty"`
}

// Leave entfernt einen Client, dessen Verbindung abgerissen ist. Hat ein
// Schüler keine weitere Verbindung im Raum, behalten nur Werkzeuge mit
// tools.Keeper seine Daten.
func (r *Room) Leave(c Client) { r.leave(c, true) }

// Dismiss entfernt einen Client, der die Tafel verlässt oder abgemeldet wird.
// Hat der Schüler keine weitere Verbindung im Raum, werden seine Daten in
// allen Werkzeugen gelöscht. Nur der Sitzplan behält vergebene Plätze.
func (r *Room) Dismiss(c Client) { r.leave(c, false) }

func (r *Room) leave(c Client, keep bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.clients, c)
	a := c.Actor()
	r.usedLocked(a)
	if a.Role == tools.RoleStudent && !r.hasClientLocked(a.ClientID) && !r.ended {
		if keep {
			r.awayLocked(a)
		} else {
			r.forgetLocked(a.ClientID)
		}
	}
	r.updateStudentsLocked()
	r.announceLocked(nil)
}

func (r *Room) awayLocked(a tools.Actor) {
	r.leaveToolsLocked(a.ClientID, false)
	r.away[a.ClientID] = awayStudent{a.Name, time.Now()}
	if len(r.away) <= maxAway {
		return
	}
	oldest := ""
	for id, s := range r.away {
		if oldest == "" || s.since.Before(r.away[oldest].since) {
			oldest = id
		}
	}
	r.forgetLocked(oldest)
}

// forgetLocked löscht alles, was Werkzeuge über den Schüler wissen.
func (r *Room) forgetLocked(clientID string) {
	delete(r.away, clientID)
	r.leaveToolsLocked(clientID, true)
}

// leaveToolsLocked ruft Leave in allen Werkzeugen auf, auch in ruhenden
// Phasen. Ohne all bleiben Werkzeuge mit tools.Keeper außen vor.
func (r *Room) leaveToolsLocked(clientID string, all bool) {
	leave := func(ts map[string]tools.Instance) {
		for _, in := range ts {
			if _, keeps := in.(tools.Keeper); all || !keeps {
				in.Leave(clientID)
			}
		}
	}
	leave(r.tools)
	for _, s := range r.restingLocked() {
		leave(s.tools)
	}
}

func (r *Room) awayViewLocked() []AwayInfo {
	out := make([]AwayInfo, 0, len(r.away))
	for id, s := range r.away {
		listed := slices.ContainsFunc(r.roster, func(k tools.Student) bool { return k.ClientID == id })
		out = append(out, AwayInfo{id, s.name, s.since.UnixMilli(), listed})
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

// updateGroupsLocked reicht die Gruppen an Werkzeuge weiter, die sie brauchen.
func (r *Room) updateGroupsLocked() {
	for _, in := range r.tools {
		g, ok := in.(tools.Grouper)
		if !ok {
			continue
		}
		for _, other := range r.tools {
			if ga, ok := other.(tools.GroupAware); ok {
				ga.SetGroups(g.Groups())
			}
		}
	}
}

// ForgetAway vergisst alle Schüler ohne Verbindung, deren Kennung mit prefix
// beginnt.
func (r *Room) ForgetAway(prefix string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.away)
	for id := range r.away {
		if strings.HasPrefix(id, prefix) {
			r.forgetLocked(id)
		}
	}
	if len(r.away) != n {
		r.updateStudentsLocked()
		r.announceLocked(nil)
	}
}
