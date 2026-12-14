package timer

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// vorlage ist, was eine Unterrichtsvorlage vom Timer speichert. „Bis
// Uhrzeit“ gilt nur für einen Tag und wird deshalb als Countdown gespeichert.
type vorlage struct {
	Mode    string `json:"mode"`
	Seconds int64  `json:"seconds"`
	Style   string `json:"style"`
	Sound   bool   `json:"sound"`
}

// Template liefert Art, Dauer und Darstellung, nicht den Lauf.
func (in *instance) Template() any {
	mode := in.mode
	if mode != ModeStopwatch {
		mode = ModeCountdown
	}
	return vorlage{Mode: mode, Seconds: int64(in.duration.Seconds()), Style: in.style, Sound: in.sound}
}

// ApplyTemplate stellt den Timer wie gespeichert ein, ohne ihn zu starten.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	if v.Seconds > 0 {
		if err := in.Handle(tools.Teacher, "set", mustJSON(map[string]any{"seconds": v.Seconds})); err != nil {
			return err
		}
	}
	if v.Mode == ModeStopwatch {
		if err := in.Handle(tools.Teacher, "mode", mustJSON(map[string]any{"mode": v.Mode})); err != nil {
			return err
		}
	}
	return in.Handle(tools.Teacher, "options", mustJSON(map[string]any{"style": v.Style, "sound": v.Sound}))
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
