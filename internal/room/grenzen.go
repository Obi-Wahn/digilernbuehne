package room

import (
	"errors"
	"fmt"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Höchstzahlen, damit ein kleiner Server (z. B. ein Raspberry Pi) auch bei
// vielen Geräten ansprechbar bleibt. Schüler je Tafel und Tafeln lassen sich
// beim Start einstellen.
const (
	// DefaultMaxStudents reicht für zwei Klassen an einer Tafel.
	DefaultMaxStudents = 60
	DefaultMaxRooms    = 50

	// maxPerStudent ist die Zahl der Verbindungen mit derselben Geräte-ID
	// (mehrere Tabs oder alte Verbindungen nach einem WLAN-Abbruch).
	maxPerStudent = 5
	// maxBoards ist die Zahl der Anzeigen, die eine Tafel zeigen.
	maxBoards = 10
)

// ErrFull bedeutet, dass an einer Tafel kein Platz für ein weiteres Gerät ist.
var ErrFull = errors.New("Tafel voll")

type fullError struct{ msg string }

func (e fullError) Error() string        { return e.msg }
func (e fullError) Is(target error) bool { return target == ErrFull }

// SetLimits setzt die Höchstzahl der Schüler je Tafel und der gleichzeitigen
// Tafeln. Werte ≤ 0 lassen die Grenze unverändert. Sie gilt für Tafeln, die
// danach angelegt werden.
func (h *Hub) SetLimits(students, rooms int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if students > 0 {
		h.maxStudents = students
	}
	if rooms > 0 {
		h.maxRooms = rooms
	}
}

// studentIDsLocked liefert die Geräte-IDs der echten Schüler mit der Zahl
// ihrer Verbindungen.
func (r *Room) studentIDsLocked() map[string]int {
	ids := map[string]int{}
	for c := range r.clients {
		if a := c.Actor(); a.Role == tools.RoleStudent && !a.Simulated {
			ids[a.ClientID]++
		}
	}
	return ids
}

// Usage sagt, wie weit die Höchstwerte ausgeschöpft sind. Die Angaben
// „Fullest“ gehören zur jeweils vollsten Tafel, ohne sie zu nennen.
type Usage struct {
	Rooms, MaxRooms              int
	FullestStudents, MaxStudents int
	// Speicher für Bilder und Dateien in Bytes.
	Stored, MaxStored         int
	FullestStored, MaxPerRoom int
}

// Usage liefert die Zahlen für die Statusanzeige.
func (h *Hub) Usage() Usage {
	var u Usage
	u.MaxPerRoom, u.MaxStored = h.StorageLimits()
	h.mu.Lock()
	u.MaxRooms, u.MaxStudents = h.maxRooms, h.maxStudents
	h.mu.Unlock()
	rooms := h.roomList()
	u.Rooms = len(rooms)
	for _, r := range rooms {
		r.mu.Lock()
		stored, students := r.storedLocked(), len(r.studentIDsLocked())
		r.mu.Unlock()
		u.Stored += stored
		u.FullestStored = max(u.FullestStored, stored)
		u.FullestStudents = max(u.FullestStudents, students)
	}
	return u
}

// admitLocked prüft, ob a noch Platz hat. Schüler zählen je Geräte-ID, damit
// ein zweiter Tab oder ein Neuverbinden keinen weiteren Platz belegt.
// Lehrkräfte sind angemeldet und werden nie abgewiesen. Die erfundene Klasse
// einer Demo-Tafel belegt keine Plätze.
func (r *Room) admitLocked(a tools.Actor) error {
	if a.Simulated {
		return nil
	}
	switch a.Role {
	case tools.RoleStudent:
		ids := r.studentIDsLocked()
		same := ids[a.ClientID]
		if same >= maxPerStudent {
			return fullError{"Diese Tafel ist auf deinem Gerät schon zu oft geöffnet. Bitte andere Tabs schließen."}
		}
		if same == 0 && len(ids) >= r.maxStudents {
			return fullError{fmt.Sprintf("Diese Tafel ist voll (höchstens %d Schüler). Bitte sag deiner Lehrkraft Bescheid.", r.maxStudents)}
		}
	case tools.RoleBoard:
		n := 0
		for c := range r.clients {
			if c.Actor().Role == tools.RoleBoard {
				n++
			}
		}
		if n >= maxBoards {
			return fullError{fmt.Sprintf("Diese Tafel ist schon auf %d Anzeigen geöffnet.", maxBoards)}
		}
	}
	return nil
}
