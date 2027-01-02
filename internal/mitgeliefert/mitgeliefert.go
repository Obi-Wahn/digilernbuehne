// Package mitgeliefert enthält Unterrichtsvorlagen und einen Beispielverlauf,
// die jeder Installation beiliegen. Sie stecken im Programm und nicht in der
// Datenbank: Eigene Vorlagen bleiben unberührt, und neue Versionen bringen
// neue Fassungen mit, ohne etwas zu überschreiben.
//
// Die Dateien in vorlagen/ haben dasselbe Format wie eine heruntergeladene
// Vorlage (*.dlb-vorlage.json). Eine neue entsteht also am einfachsten auf der
// Bühne; danach hier einordnen.
package mitgeliefert

import (
	"embed"
	"encoding/json"
	"fmt"

	"github.com/obi-wahn/digilernbuehne/internal/room"
)

//go:embed vorlagen/*.json
var files embed.FS

// Entry ist ein mitgelieferter Eintrag. Seine ID ist negativ und gilt nur,
// solange das Programm läuft.
type Entry struct {
	ID   int64
	Key  string // Vorlage: Name der Datei ohne Endung
	Name string
	// Area und Group ordnen eine Vorlage in der Übersicht ein (Reiter und
	// Zwischenüberschrift). Group kann leer sein.
	Area, Group string
	List        []string // Vorlage: IDs der Werkzeuge; Verlauf: Namen der Phasen
	Data        []byte   // room.Template bzw. room.Flow als JSON
}

// order sind die Vorlagen in der Reihenfolge der Übersicht.
var order = []struct {
	area, group string
	keys        []string
}{
	{"Unterricht", "Beginnen, erklären, abschließen", []string{"stundeneinstieg", "tafelanschrieb", "abschlussrunde"}},
	{"Unterricht", "Allein und gemeinsam arbeiten", []string{
		"stillarbeit", "ich-du-wir", "gruppenarbeit", "gruppenpuzzle", "stationenlernen", "wochenplan",
	}},
	{"Unterricht", "Vortragen, prüfen, vertreten", []string{"praesentationen", "debatte", "pruefung", "vertretung"}},
	{"Schulleben", "", []string{"klassenrat", "projekttag", "offene-tuer", "erster-schultag"}},
}

// flows sind die Verläufe: Name und Phasen (Name und Datei der Vorlage).
var flows = []struct {
	name   string
	phases [][2]string
}{
	{"Beispielstunde", [][2]string{
		{"Einstieg", "stundeneinstieg"},
		{"Stillarbeit", "stillarbeit"},
		{"Gruppenarbeit", "gruppenarbeit"},
		{"Abschluss", "abschlussrunde"},
	}},
}

// read liest eine Vorlage. Fehler wären Fehler im Programm und fallen in den
// Tests auf, deshalb panic.
func read(key string) (name string, t room.Template) {
	b, err := files.ReadFile("vorlagen/" + key + ".json")
	if err != nil {
		panic(err)
	}
	var f struct {
		Name     string        `json:"name"`
		Template room.Template `json:"vorlage"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		panic(fmt.Errorf("mitgelieferte Vorlage %s: %w", key, err))
	}
	return f.Name, f.Template
}

func entry(i int, name string, list []string, v any) Entry {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return Entry{ID: int64(-1 - i), Name: name, List: list, Data: b}
}

// Templates liefert die mitgelieferten Vorlagen.
func Templates() []Entry {
	var out []Entry
	for _, o := range order {
		for _, key := range o.keys {
			name, t := read(key)
			e := entry(len(out), name, t.Shown, t)
			e.Key, e.Area, e.Group = key, o.area, o.group
			out = append(out, e)
		}
	}
	return out
}

// Flows liefert die mitgelieferten Verläufe.
func Flows() []Entry {
	var out []Entry
	for i, f := range flows {
		fl := room.Flow{Version: room.FlowVersion}
		for _, p := range f.phases {
			_, t := read(p[1])
			fl.Phases = append(fl.Phases, room.FlowPhase{Name: p[0], Template: t})
		}
		out = append(out, entry(i, f.name, fl.Names(), fl))
	}
	return out
}
