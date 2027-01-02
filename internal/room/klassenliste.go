package room

import (
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// RosterView vergleicht die Klassenliste der Schulapp-Zentrale mit den
// Schülern in der Tafel. Nur die Lehrkraft bekommt sie.
type RosterView struct {
	Total int `json:"total"`
	// Missing sind die Namen aller Kinder, die weder verbunden noch nur
	// gerade offline sind.
	Missing []string `json:"missing"`
}

// SetRoster übernimmt die Klassenliste aus der Zentrale. Die ClientID ist die,
// unter der das Kind in dieser Tafel läuft. Die Liste liegt nur im
// Arbeitsspeicher und ist mit der Tafel weg. nil vergisst sie samt allem, was
// Werkzeuge über Kinder wissen, die nicht in der Tafel sind; nur vergebene
// Plätze im Sitzplan bleiben.
func (r *Room) SetRoster(list []tools.Student) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended || slices.Equal(r.roster, list) {
		return
	}
	old := r.roster
	r.roster = slices.Clone(list)
	for _, in := range r.tools {
		if ra, ok := in.(tools.RosterAware); ok {
			ra.SetRoster(r.roster)
		}
	}
	if len(list) == 0 {
		for _, s := range old {
			if _, away := r.away[s.ClientID]; !away && !r.hasClientLocked(s.ClientID) {
				r.forgetLocked(s.ClientID)
			}
		}
	}
	r.updateStudentsLocked()
	r.announceLocked(nil)
}

// listedLocked meldet, ob ein Kind auf der Klassenliste steht.
func (r *Room) listedLocked(clientID string) bool {
	return slices.ContainsFunc(r.roster, func(s tools.Student) bool { return s.ClientID == clientID })
}

// guestLocked meldet, ob jemand trotz Klassenliste nicht zur Klasse gehört.
func (r *Room) guestLocked(clientID string) bool {
	return len(r.roster) > 0 && !r.listedLocked(clientID)
}

func (r *Room) rosterViewLocked(connected map[string]string) *RosterView {
	if len(r.roster) == 0 {
		return nil
	}
	v := &RosterView{Total: len(r.roster), Missing: []string{}}
	for _, s := range r.roster {
		_, online := connected[s.ClientID]
		_, away := r.away[s.ClientID]
		if !online && !away {
			v.Missing = append(v.Missing, s.Name)
		}
	}
	return v
}
