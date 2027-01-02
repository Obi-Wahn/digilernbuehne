package room

import (
	"fmt"
	"strings"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Notice sagt den anderen Lehrkräften, was a gerade mit der ganzen Tafel
// gemacht hat, z. B. „hat die Tafel geleert“.
func (r *Room) Notice(a tools.Actor, what string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.noticeLocked(a, what)
}

func (r *Room) noticeLocked(a tools.Actor, what string) {
	who := a.Name
	if who == "" {
		who = "Ein anderes Lehrkraft-Gerät"
	}
	msg := mustJSON(map[string]any{"type": "notice", "message": who + " " + what + "."})
	for c := range r.clients {
		ca := c.Actor()
		if ca.Role != tools.RoleTeacher || ca.ClientID == a.ClientID || (a.Account != 0 && ca.Account == a.Account) {
			continue
		}
		c.Send(msg)
	}
}

// boardActionLocked beschreibt für noticeLocked, was eine Raum-Aktion an der ganzen
// Tafel geändert hat. Leer heißt: nichts, was andere überrascht.
func (r *Room) boardActionLocked(action string, before boardMark) string {
	switch {
	case action == "clear" && before.shown > 0:
		return "hat die Tafel geleert"
	case action == "restore":
		return "hat die vorherige Tafel zurückgeholt"
	case action == "flowEnd":
		return "hat den Verlauf gelöscht"
	case strings.HasPrefix(action, "phase") && r.flow != nil && r.standID != before.stand:
		return fmt.Sprintf("hat zu „%s“ gewechselt", r.flow.phases[r.flow.cur].name)
	}
	return ""
}

// boardMark ist, woran boardActionLocked eine Änderung erkennt.
type boardMark struct {
	shown int
	stand int64
}
