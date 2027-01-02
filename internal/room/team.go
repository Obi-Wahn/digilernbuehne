package room

import (
	"errors"
	"fmt"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Team-Teaching: Wem die Tafel gehört, der lädt andere Lehrkräfte ein. Sie
// bedienen alles mit, können die Tafel aber nicht beenden und niemanden
// einladen. Einladungen liegen nur im Arbeitsspeicher und enden mit der Tafel.

// MaxGuests ist die Höchstzahl eingeladener Lehrkräfte je Tafel.
const MaxGuests = 2

type guest struct {
	id   int64
	name string
}

var (
	errNoAccess = errors.New("Diese Tafel gibt es nicht (mehr). Bitte Code prüfen.")
	// ErrTooManyGuests bedeutet, dass schon MaxGuests Lehrkräfte eingeladen sind.
	ErrTooManyGuests = fmt.Errorf("es sind schon %d Lehrkräfte eingeladen", MaxGuests)
)

// TeamView sagt der Lehrkraft, wer die Tafel mitsteuert.
type TeamView struct {
	// Own: Die Tafel gehört dieser Lehrkraft.
	Own bool `json:"own"`
	// With sind die Namen der anderen Lehrkräfte, die gerade verbunden sind.
	With []string `json:"with,omitempty"`
	// Devices zählt bei gemeinsamer PIN die verbundenen Lehrkraft-Geräte.
	Devices int `json:"devices,omitempty"`
	// Guests sind die Eingeladenen (nur für die Besitzerin oder den Besitzer).
	Guests []GuestView `json:"guests,omitempty"`
}

// GuestView ist eine eingeladene Lehrkraft.
type GuestView struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
}

func (r *Room) maySteerLocked(account int64) bool {
	return r.owner == account || slices.ContainsFunc(r.guests, func(g guest) bool { return g.id == account })
}

// MaySteer meldet, ob das Konto die Tafel bedienen darf: Sie gehört ihm, oder
// es ist eingeladen.
func (r *Room) MaySteer(account int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maySteerLocked(account)
}

// Invite lädt eine Lehrkraft ein. Zweimal einladen schadet nicht.
func (r *Room) Invite(account int64, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return errEnded
	}
	if r.maySteerLocked(account) {
		return nil
	}
	if len(r.guests) >= MaxGuests {
		return ErrTooManyGuests
	}
	r.guests = append(r.guests, guest{account, name})
	r.broadcastLocked(tools.RoleTeacher)
	return nil
}

// Uninvite nimmt eine Einladung zurück und trennt die Geräte der Lehrkraft.
func (r *Room) Uninvite(account int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.guests)
	r.guests = slices.DeleteFunc(r.guests, func(g guest) bool { return g.id == account })
	if len(r.guests) == n {
		return false
	}
	for c := range r.clients {
		if a := c.Actor(); a.Role == tools.RoleTeacher && a.Account == account {
			delete(r.clients, c)
			c.End(mustJSON(map[string]any{"type": "error", "fatal": true, "message": "Du steuerst diese Tafel nicht mehr mit."}))
		}
	}
	r.broadcastLocked(tools.RoleTeacher)
	return true
}

func (r *Room) teamViewLocked(a tools.Actor) *TeamView {
	v := &TeamView{Own: r.owner == a.Account}
	online := map[int64]bool{}
	for c := range r.clients {
		ca := c.Actor()
		if ca.Role != tools.RoleTeacher || ca.Simulated {
			continue
		}
		if r.owner == 0 {
			v.Devices++
		} else if ca.Account != a.Account && !online[ca.Account] {
			v.With = append(v.With, ca.Name)
		}
		online[ca.Account] = true
	}
	slices.Sort(v.With)
	if v.Own {
		for _, g := range r.guests {
			v.Guests = append(v.Guests, GuestView{g.id, g.name, online[g.id]})
		}
	}
	return v
}
