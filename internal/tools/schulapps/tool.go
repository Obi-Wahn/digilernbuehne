package schulapps

import (
	"encoding/json"
	"errors"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// ID ist die Kennung des Werkzeugs.
const ID = "schulapps"

// Tool ist das Werkzeug „Schul-Apps“. Alle Räume teilen sich eine Quelle.
type Tool struct {
	Quelle *Quelle
}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          ID,
		Name:        "Schul-Apps",
		Description: "Die Apps der Zentrale als Kacheln zeigen. Ein Klick öffnet die App in einem neuen Tab.",
		StudentView: true,
		Size:        [2]float64{8.0 / 24, 5.0 / 12},
	}
}

func (t Tool) New() tools.Instance {
	if t.Quelle != nil {
		t.Quelle.Refresh() // frische Liste, sobald ein Raum das Werkzeug öffnet
	}
	return &instance{q: t.Quelle, hidden: map[string]bool{}}
}

type instance struct {
	q *Quelle
	// hidden sind Apps, die die Lehrkraft in diesem Raum ausgeblendet hat.
	hidden map[string]bool
	// compact zeigt nur die Symbole, ohne Namen darunter.
	compact bool
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	var p struct {
		Address string `json:"address"`
		ID      string `json:"id"`
		On      bool   `json:"on"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
	}
	switch action {
	case "address":
		if in.q == nil {
			return errors.New("Schul-Apps sind nicht verfügbar.")
		}
		return in.q.SetAddress(p.Address)
	case "refresh":
		if in.q != nil {
			in.q.Refresh()
		}
	case "visible":
		if p.ID == "" || len(p.ID) > 60 {
			return errors.New("ungültige App")
		}
		if p.On {
			delete(in.hidden, p.ID)
		} else if len(in.hidden) < 200 {
			in.hidden[p.ID] = true
		}
	case "compact":
		in.compact = p.On
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) View(a tools.Actor) any {
	var apps []App
	var st Status
	if in.q != nil {
		apps, st = in.q.Snapshot()
	}
	type entry struct {
		App
		Visible bool `json:"visible"`
	}
	if a.Role == tools.RoleTeacher {
		list := make([]entry, 0, len(apps))
		for _, app := range apps {
			list = append(list, entry{app, !in.hidden[app.ID]})
		}
		return map[string]any{"status": st, "apps": list, "compact": in.compact}
	}
	list := make([]App, 0, len(apps))
	for _, app := range apps {
		if !in.hidden[app.ID] {
			list = append(list, app)
		}
	}
	return map[string]any{
		"apps":       list,
		"compact":    in.compact,
		"configured": st.Address != "",
		"reachable":  st.OK || st.Loading || st.Checked == 0,
	}
}

func (in *instance) Leave(string) {}
