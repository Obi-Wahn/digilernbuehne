package schulapps

import (
	"encoding/json"
	"errors"
	"sort"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// vorlage enthält, welche Apps ausgeblendet sind und ob nur Symbole zu
// sehen sind. Die Adresse der Zentrale gilt für den ganzen Server und gehört
// nicht in eine Vorlage.
type vorlage struct {
	Hidden  []string `json:"hidden,omitempty"`
	Compact bool     `json:"compact"`
}

// Template liefert die Auswahl der Apps.
func (in *instance) Template() any {
	v := vorlage{Compact: in.compact}
	for id := range in.hidden {
		v.Hidden = append(v.Hidden, id)
	}
	sort.Strings(v.Hidden)
	return v
}

// ApplyTemplate übernimmt die Auswahl der Apps.
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	for _, id := range v.Hidden {
		b, _ := json.Marshal(map[string]any{"id": id, "on": false})
		if err := in.Handle(tools.Teacher, "visible", b); err != nil {
			return err
		}
	}
	in.compact = v.Compact
	return nil
}
