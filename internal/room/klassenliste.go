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
// Arbeitsspeicher und ist mit der Tafel weg; nil vergisst sie.
func (r *Room) SetRoster(list []tools.Student) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended || slices.Equal(r.roster, list) {
		return
	}
	r.roster = slices.Clone(list)
	r.announceLocked(nil)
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
