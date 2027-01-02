package room

import (
	"errors"
	"fmt"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Hochgeladene Dateien (Bilder, Dateien zum Herunterladen, Hintergründe)
// liegen im Arbeitsspeicher. Damit viele Tafeln mit vielen Dateien einen
// kleinen Server (z. B. einen Raspberry Pi) nicht lahmlegen, gibt es neben
// den Grenzen der Werkzeuge eine Grenze pro Tafel und eine für den ganzen
// Server. Beide lassen sich beim Start einstellen.
const (
	DefaultRoomStorage  = 100 << 20
	DefaultTotalStorage = 300 << 20
)

// ErrStorageFull bedeutet, dass eine Speichergrenze für Dateien erreicht
// ist. Die Fehlermeldung nennt, welche.
var ErrStorageFull = errors.New("Speicher für Dateien voll")

type storageError struct{ msg string }

func (e storageError) Error() string        { return e.msg }
func (e storageError) Is(target error) bool { return target == ErrStorageFull }

// SetStorageLimits setzt die Speichergrenzen in Bytes: pro Tafel und für
// alle Tafeln zusammen. Werte ≤ 0 lassen die Grenze unverändert.
func (h *Hub) SetStorageLimits(perRoom, total int) {
	h.upMu.Lock()
	defer h.upMu.Unlock()
	if perRoom > 0 {
		h.roomStorage = perRoom
	}
	if total > 0 {
		h.totalStorage = total
	}
}

// StorageLimits liefert die Speichergrenzen in Bytes (pro Tafel, gesamt).
func (h *Hub) StorageLimits() (perRoom, total int) {
	h.upMu.Lock()
	defer h.upMu.Unlock()
	return h.roomStorage, h.totalStorage
}

// StoredBytes liefert, wie viel Speicher die Dateien aller Tafeln belegen.
func (h *Hub) StoredBytes() int {
	n := 0
	for _, r := range h.roomList() {
		n += r.StoredBytes()
	}
	return n
}

// StoredBytes liefert, wie viel Speicher die Dateien dieser Tafel belegen.
func (r *Room) StoredBytes() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.storedLocked()
}

func (r *Room) storedLocked() int {
	n := storedIn(r.tools)
	for _, s := range r.restingLocked() {
		n += storedIn(s.tools)
	}
	// Phasen können sich ein Hintergrundbild teilen, es zählt dann einmal.
	seen := map[int64]bool{}
	for _, b := range r.backgroundsLocked() {
		if b.image != nil && !seen[b.version] {
			seen[b.version] = true
			n += len(b.image)
		}
	}
	return n
}

// backgroundsLocked liefert den gezeigten Hintergrund und die aller Phasen,
// auch der noch nie geöffneten.
func (r *Room) backgroundsLocked() []*background {
	out := []*background{&r.bg}
	for _, s := range r.restingLocked() {
		out = append(out, &s.bg)
	}
	flows := []*flow{r.flow, r.deleted}
	if r.former != nil {
		flows = append(flows, r.former.flow)
	}
	for _, f := range flows {
		if f == nil {
			continue
		}
		for _, p := range f.phases {
			if p.bg != nil {
				out = append(out, p.bg)
			}
		}
	}
	return out
}

func storedIn(instances map[string]tools.Instance) int {
	n := 0
	for _, in := range instances {
		if up, ok := in.(tools.Uploader); ok {
			n += up.Size()
		}
	}
	return n
}

// trim gibt Dateien frei, die Werkzeuge nur noch für Rückgängig aufheben,
// auch in ruhenden Phasen und in einem gerade gelöschten Verlauf. Enthält die Tafel vor dem letzten Laden Dateien,
// lässt sie sich danach nicht mehr zurückholen.
func (r *Room) trim() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deleted = nil
	if f := r.former; f != nil {
		with := r.storedLocked()
		if r.former = nil; r.storedLocked() == with {
			r.former = f // ohne Dateien, bringt keinen Platz
		} else {
			r.broadcastLocked(tools.RoleTeacher)
		}
	}
	trimIn(r.tools)
	for _, s := range r.restingLocked() {
		trimIn(s.tools)
	}
}

func trimIn(instances map[string]tools.Instance) {
	for _, in := range instances {
		if t, ok := in.(tools.Trimmer); ok {
			t.Trim()
		}
	}
}

func mb(n int) int { return (n + 1<<20 - 1) >> 20 }

// checkStorageLocked prüft, ob add weitere Bytes in r passen, wenn dabei
// replaced Bytes wegfallen. Aufrufer hält h.upMu.
func (h *Hub) checkStorageLocked(r *Room, add, replaced int) error {
	if r.StoredBytes()-replaced+add > h.roomStorage || h.StoredBytes()-replaced+add > h.totalStorage {
		r.trim()
	}
	if r.StoredBytes()-replaced+add > h.roomStorage {
		return storageError{fmt.Sprintf(
			"Für diese Tafel sind zusammen höchstens %d MB an Bildern und Dateien möglich. Bitte erst etwas löschen.",
			mb(h.roomStorage))}
	}
	if h.StoredBytes()-replaced+add > h.totalStorage {
		return storageError{fmt.Sprintf(
			"Der Speicher des Servers für Bilder und Dateien ist voll (höchstens %d MB für alle Tafeln). "+
				"Bitte nicht mehr benötigte Dateien löschen oder alte Tafeln beenden.",
			mb(h.totalStorage))}
	}
	return nil
}

// Upload gibt eine hochgeladene Datei an das Werkzeug tool in r weiter,
// sofern die Speichergrenzen es erlauben (stand siehe Room.Upload).
func (h *Hub) Upload(r *Room, tool string, stand int64, u tools.Upload) error {
	// Hochladen ist selten; nacheinander abarbeiten, damit zwei
	// gleichzeitige Uploads die Grenzen nicht gemeinsam überschreiten.
	h.upMu.Lock()
	defer h.upMu.Unlock()
	if err := h.checkStorageLocked(r, len(u.Data), 0); err != nil {
		return err
	}
	return r.Upload(tool, stand, u)
}

// SetBackgroundImage setzt das Hintergrundbild von r, sofern die
// Speichergrenzen es erlauben. Ein bisheriges Bild wird ersetzt.
func (h *Hub) SetBackgroundImage(r *Room, data []byte) error {
	h.upMu.Lock()
	defer h.upMu.Unlock()
	r.mu.Lock()
	// Nutzt eine andere Phase das bisherige Bild auch, wird kein Platz frei.
	old, bg := r.storedLocked(), r.bg
	r.bg.clearImage()
	old -= r.storedLocked()
	r.bg = bg
	r.mu.Unlock()
	if err := h.checkStorageLocked(r, len(data), old); err != nil {
		return err
	}
	return r.SetBackgroundImage(data)
}
