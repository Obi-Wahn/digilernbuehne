// Package timer ist der Timer der DigiLernbühne. Er kennt drei Arten:
//
//   - Countdown: läuft von einer eingestellten Dauer rückwärts;
//   - Stoppuhr: zählt vorwärts;
//   - „Bis Uhrzeit“: zählt bis zu einem Zeitpunkt herunter, z. B. bis zur Pause.
//
// Der Countdown kann zwei weitere, längere Zeiten mitzeigen (Zeit B und C),
// z. B. für Prüfungen. Alle beginnen gemeinsam. Die Namen sind fest und
// neutral, und für wen welche Zeit gilt, erfährt der Server nicht.
//
// Der Server speichert nur Zeitpunkte bzw. Restzeiten. Die Geräte rechnen
// die Anzeige selbst hoch, damit nicht jede Sekunde Daten fließen. Den Gong
// erzeugt die Tafel im Browser (Web Audio), es gibt keine Tondateien.
package timer

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// MaxDuration begrenzt die einstellbare Dauer.
const MaxDuration = 24 * time.Hour

// Arten des Timers.
const (
	ModeCountdown = "countdown"
	ModeStopwatch = "stoppuhr"
	ModeUntil     = "bis"
)

// MaxExtraMinutes begrenzt die Verlängerung einer weiteren Zeit.
const MaxExtraMinutes = 240

// extraTime ist eine weitere Zeit: so viele Minuten länger als der Countdown.
type extraTime struct {
	On      bool `json:"on"`
	Minutes int  `json:"minutes"`
}

// MaxLabel begrenzt die Beschriftung bei „Bis Uhrzeit“.
const MaxLabel = 60

// Tool ist der Timer.
type Tool struct {
	// Now kann in Tests ersetzt werden.
	Now func() time.Time
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "timer",
		Name:        "Timer",
		Description: "Countdown, Stoppuhr oder „bis Uhrzeit“, mit Kreis oder Balken und Gong. Sichtbar auf Tafel und Schülergeräten.",
		StudentView: true,
		Size:        [2]float64{5.0 / 24, 4.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	now := t.Now
	if now == nil {
		now = time.Now
	}
	d := 5 * time.Minute
	return &instance{now: now, mode: ModeCountdown, style: "kreis", sound: true, duration: d, remaining: d,
		extra: [2]extraTime{{Minutes: 15}, {Minutes: 30}}}
}

type instance struct {
	now   func() time.Time
	mode  string
	style string // "kreis" oder "balken"
	sound bool   // Gong am Ende

	running bool

	// Countdown
	duration  time.Duration
	remaining time.Duration // gültig, solange nicht läuft; mit weiteren Zeiten auch negativ
	endsAt    time.Time     // gültig, solange läuft
	extra     [2]extraTime  // Zeit B und Zeit C

	// Stoppuhr
	elapsed   time.Duration // gültig, solange nicht läuft
	startedAt time.Time     // gültig, solange läuft (Startzeit abzüglich bisheriger Zeit)

	// Bis Uhrzeit
	target time.Time
	label  string
}

type view struct {
	Mode  string `json:"mode"`
	Style string `json:"style"`
	Sound bool   `json:"sound"`

	Running    bool  `json:"running"`
	DurationMs int64 `json:"durationMs"`
	// RemainingMs ist negativ, wenn nur noch weitere Zeiten laufen.
	RemainingMs int64 `json:"remainingMs"`
	EndsAt      int64 `json:"endsAt,omitempty"` // Unix-Millisekunden

	ElapsedMs int64 `json:"elapsedMs"`
	StartedAt int64 `json:"startedAt,omitempty"`

	TargetAt int64  `json:"targetAt,omitempty"`
	Label    string `json:"label,omitempty"`

	// Extra sind Zeit B und Zeit C. Tafel und Schüler bekommen sie nur, wenn
	// eine davon eingeschaltet ist, und von einer ausgeschalteten keine Minuten.
	Extra []extraTime `json:"extra,omitempty"`
}

// longest ist die größte eingeschaltete Verlängerung, 0 = keine weitere Zeit.
func (in *instance) longest() time.Duration {
	m := 0
	for _, e := range in.extra {
		if e.On {
			m = max(m, e.Minutes)
		}
	}
	return time.Duration(m) * time.Minute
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
		in.mode = ModeCountdown
		in.duration, in.remaining, in.running = d, d, false
	case "mode":
		var p struct {
			Mode string `json:"mode"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
		switch p.Mode {
		case ModeCountdown, ModeStopwatch, ModeUntil:
		default:
			return errors.New("unbekannte Art")
		}
		if p.Mode != in.mode {
			in.mode = p.Mode
			in.reset()
		}
	case "until":
		var p struct {
			At    int64  `json:"at"` // Unix-Millisekunden
			Label string `json:"label"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Uhrzeit")
		}
		at := time.UnixMilli(p.At)
		if d := at.Sub(in.now()); d <= 0 || d > MaxDuration {
			return errors.New("die Uhrzeit muss in den nächsten 24 Stunden liegen")
		}
		label, err := cleanLabel(p.Label)
		if err != nil {
			return err
		}
		in.mode, in.target, in.label, in.running = ModeUntil, at, label, true
	case "label":
		// Nur die Beschriftung von „Bis Uhrzeit“ ändern, die Uhrzeit bleibt.
		var p struct {
			Label string `json:"label"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Beschriftung")
		}
		if in.mode != ModeUntil || in.target.IsZero() {
			return errors.New("erst eine Uhrzeit setzen")
		}
		label, err := cleanLabel(p.Label)
		if err != nil {
			return err
		}
		in.label = label
	case "extra":
		// Zeit B und C; gilt auch, während der Countdown läuft.
		var p struct {
			Times []extraTime `json:"times"`
		}
		if err := json.Unmarshal(data, &p); err != nil || len(p.Times) != len(in.extra) {
			return errors.New("ungültige Angabe")
		}
		for _, e := range p.Times {
			if e.Minutes < 1 || e.Minutes > MaxExtraMinutes {
				return errors.New("die Verlängerung muss zwischen 1 und 240 Minuten liegen")
			}
		}
		copy(in.extra[:], p.Times)
		in.remaining = max(in.remaining, -in.longest())
	case "options":
		var p struct {
			Style *string `json:"style"`
			Sound *bool   `json:"sound"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Einstellung")
		}
		if p.Style != nil {
			if *p.Style != "kreis" && *p.Style != "balken" {
				return errors.New("unbekannte Darstellung")
			}
			in.style = *p.Style
		}
		if p.Sound != nil {
			in.sound = *p.Sound
		}
	case "start":
		in.start()
	case "pause":
		in.pause()
	case "reset":
		in.reset()
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func cleanLabel(s string) (string, error) {
	label := strings.TrimSpace(s)
	if utf8.RuneCountInString(label) > MaxLabel {
		return "", errors.New("die Beschriftung ist zu lang")
	}
	return label, nil
}

func (in *instance) start() {
	if in.running {
		return
	}
	switch in.mode {
	case ModeCountdown:
		if in.remaining+in.longest() <= 0 {
			in.remaining = in.duration
		}
		in.endsAt = in.now().Add(in.remaining)
		in.running = true
	case ModeStopwatch:
		in.startedAt = in.now().Add(-in.elapsed)
		in.running = true
	}
}

func (in *instance) pause() {
	if !in.running {
		return
	}
	switch in.mode {
	case ModeCountdown:
		in.remaining = max(in.endsAt.Sub(in.now()), -in.longest())
		in.running = false
	case ModeStopwatch:
		in.elapsed = in.now().Sub(in.startedAt)
		in.running = false
	}
}

func (in *instance) reset() {
	in.running = false
	in.remaining = in.duration
	in.elapsed = 0
	in.target, in.label = time.Time{}, ""
}

func (in *instance) View(a tools.Actor) any {
	v := view{Mode: in.mode, Style: in.style, Sound: in.sound, Running: in.running, DurationMs: in.duration.Milliseconds()}
	now := in.now()
	switch in.mode {
	case ModeCountdown:
		if a.Role == tools.RoleTeacher {
			v.Extra = append(v.Extra, in.extra[:]...)
		} else if in.longest() > 0 {
			for _, e := range in.extra {
				if !e.On {
					e.Minutes = 0
				}
				v.Extra = append(v.Extra, e)
			}
		}
		if in.running {
			v.EndsAt = in.endsAt.UnixMilli()
			v.RemainingMs = max(in.endsAt.Sub(now), -in.longest()).Milliseconds()
		} else {
			v.RemainingMs = in.remaining.Milliseconds()
		}
	case ModeStopwatch:
		if in.running {
			v.StartedAt = in.startedAt.UnixMilli()
			v.ElapsedMs = now.Sub(in.startedAt).Milliseconds()
		} else {
			v.ElapsedMs = in.elapsed.Milliseconds()
		}
	case ModeUntil:
		if !in.target.IsZero() {
			v.TargetAt = in.target.UnixMilli()
			v.RemainingMs = max(in.target.Sub(now), 0).Milliseconds()
			v.Label = in.label
		}
	}
	return v
}

func (in *instance) Leave(string) {}

// Rest hält Countdown und Stoppuhr an, wenn die Lehrkraft die Phase verlässt.
// „Bis Uhrzeit“ läuft weiter, weil die Uhrzeit feststeht. Auch mit weiteren
// Zeiten läuft er weiter: Eine Prüfung darf durch das Umschalten nicht stehen
// bleiben.
func (in *instance) Rest() {
	if in.mode == ModeCountdown && in.longest() > 0 {
		return
	}
	in.pause()
}
