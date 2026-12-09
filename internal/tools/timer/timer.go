// Package timer ist das erste Werkzeug der DigiLernbühne: ein Countdown,
// den die Lehrkraft steuert und der auf der Tafel und bei Schülern läuft.
//
// Der Server speichert nur Endzeitpunkt bzw. Restzeit. Die Geräte rechnen
// die Anzeige selbst hoch, damit nicht jede Sekunde Daten fließen.
package timer

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// MaxDuration begrenzt die einstellbare Dauer.
const MaxDuration = 24 * time.Hour

// Tool ist der Timer.
type Tool struct {
	// Now kann in Tests ersetzt werden.
	Now func() time.Time
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "timer",
		Name:        "Timer",
		Description: "Countdown für Arbeitsphasen, sichtbar auf Tafel und Schülergeräten.",
		StudentView: true,
	}
}

func (t Tool) New() tools.Instance {
	now := t.Now
	if now == nil {
		now = time.Now
	}
	d := 5 * time.Minute
	return &instance{now: now, duration: d, remaining: d}
}

type instance struct {
	now       func() time.Time
	duration  time.Duration
	remaining time.Duration // gültig, solange nicht läuft
	endsAt    time.Time     // gültig, solange läuft
	running   bool
}

type view struct {
	DurationMs  int64 `json:"durationMs"`
	RemainingMs int64 `json:"remainingMs"`
	EndsAt      int64 `json:"endsAt,omitempty"` // Unix-Millisekunden
	Running     bool  `json:"running"`
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	switch action {
	case "set":
		var p struct {
			Seconds int64 `json:"seconds"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Dauer")
		}
		d := time.Duration(p.Seconds) * time.Second
		if d <= 0 || d > MaxDuration {
			return errors.New("die Dauer muss zwischen 1 Sekunde und 24 Stunden liegen")
		}
		in.duration, in.remaining, in.running = d, d, false
	case "start":
		if in.running {
			return nil
		}
		if in.remaining <= 0 {
			in.remaining = in.duration
		}
		in.endsAt = in.now().Add(in.remaining)
		in.running = true
	case "pause":
		if !in.running {
			return nil
		}
		in.remaining = max(in.endsAt.Sub(in.now()), 0)
		in.running = false
	case "reset":
		in.remaining, in.running = in.duration, false
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) View(tools.Actor) any {
	v := view{DurationMs: in.duration.Milliseconds(), Running: in.running}
	if in.running {
		v.EndsAt = in.endsAt.UnixMilli()
		v.RemainingMs = max(in.endsAt.Sub(in.now()), 0).Milliseconds()
	} else {
		v.RemainingMs = in.remaining.Milliseconds()
	}
	return v
}

func (in *instance) Leave(string) {}
