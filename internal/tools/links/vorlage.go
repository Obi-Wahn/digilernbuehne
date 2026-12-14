package links

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

type vorlageLink struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Visible bool   `json:"visible"`
}

type vorlage struct {
	Links []vorlageLink `json:"links"`
	Style string        `json:"style"`
	// Focus ist die Stelle des groß gezeigten Links in Links, -1 = keiner.
	Focus int `json:"focus"`
}

// Template liefert die Links in ihrer Reihenfolge und die Darstellung.
func (in *instance) Template() any {
	v := vorlage{Links: []vorlageLink{}, Style: in.style, Focus: -1}
	for i, l := range in.links {
		v.Links = append(v.Links, vorlageLink{l.title, l.url, l.visible})
		if l.id == in.focus {
			v.Focus = i
		}
	}
	return v
}

// ApplyTemplate legt die Links neu an, mit denselben Prüfungen wie beim
// Eintippen (nur http und https, keine Zugangsdaten).
func (in *instance) ApplyTemplate(data json.RawMessage) error {
	var v vorlage
	if err := json.Unmarshal(data, &v); err != nil {
		return errors.New("ungültige Vorlage")
	}
	for i, l := range v.Links {
		b, _ := json.Marshal(map[string]string{"title": l.Title, "url": l.URL})
		if err := in.Handle(tools.Teacher, "add", b); err != nil {
			return err
		}
		added := in.links[len(in.links)-1]
		added.visible = l.Visible
		if i == v.Focus {
			in.focus = added.id
		}
	}
	if v.Style != "" {
		b, _ := json.Marshal(map[string]string{"style": v.Style})
		return in.Handle(tools.Teacher, "style", b)
	}
	return nil
}
