package abstimmung

import (
	"encoding/json"
	"errors"
	"strings"
)

// vorlage ist die vorbereitete Frage, nie Stimmen.
type vorlage struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

// Template liefert die Frage der laufenden oder vorbereiteten Abstimmung.
func (in *instance) Template() any {
	if len(in.options) > 0 {
		return vorlage{in.question, in.options}
	}
	// Ein halb getippter Entwurf ohne zwei Antworten ergibt keine Vorlage.
	if opts, err := CleanOptions(in.draftOptions); err == nil {
		return vorlage{in.draftQuestion, opts}
	}
	return nil
}

// ApplyTemplate legt die Frage ins Formular der Lehrkraft. Die Abstimmung
// startet erst, wenn die Lehrkraft es im Unterricht will.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	q := strings.Join(strings.Fields(v.Question), " ")
	if len([]rune(q)) > maxQuestionLen {
		return errors.New("Die Frage ist zu lang (höchstens 200 Zeichen).")
	}
	opts, err := CleanOptions(v.Options)
	if err != nil {
		return err
	}
	in.draftQuestion, in.draftOptions = q, opts
	return nil
}
