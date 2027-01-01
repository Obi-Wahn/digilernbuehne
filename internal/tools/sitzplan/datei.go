package sitzplan

import (
	"encoding/json"
	"errors"
	"math"
)

// Format und Version der Datei „Als Datei speichern“. Die Datei entsteht im
// Browser der Lehrkraft (web/static/js/sitzplan-editor.js).
const (
	FileFormat  = "digilernbuehne-sitzplan"
	FileVersion = 1
)

type fileTable struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Cols  int     `json:"cols"`
	Rows  int     `json:"rows"`
	Rot   int     `json:"rot"`
	Chair bool    `json:"chair"`
	// Seats ist in Dateien enthalten, bei „layout“ nicht.
	Seats []fileSeat `json:"seats"`
}

type fileSeat struct {
	Name    string `json:"name"`
	Manual  bool   `json:"manual"`
	Fixed   bool   `json:"fixed"`
	Blocked bool   `json:"blocked"`
}

var errFile = errors.New("das ist keine gültige Sitzplan-Datei")

// readTables prüft Tische aus dem Browser oder aus einer Datei.
func (in *instance) readTables(list []fileTable, scale float64) ([]table, float64, error) {
	if len(list) > MaxTables {
		return nil, 0, errFull
	}
	if math.IsNaN(scale) || scale < 0.4 || scale > 1.6 {
		return nil, 0, errors.New("ungültige Größe der Tische")
	}
	out := make([]table, 0, len(list))
	seats := 0
	for _, f := range list {
		if f.Cols < 1 || f.Cols > 3 || f.Rows < 1 || f.Rows > 3 || f.Rot < -180 || f.Rot > 180 {
			return nil, 0, errors.New("ungültiger Tisch")
		}
		n := f.Cols * f.Rows
		if seats += n; seats > MaxSeats {
			return nil, 0, errFull
		}
		if len(f.Seats) > n {
			return nil, 0, errors.New("ungültiger Tisch")
		}
		t := table{id: in.newID(), cols: f.Cols, rows: f.Rows, rot: f.Rot, chair: f.Chair, seats: make([]seat, n)}
		t.x, t.y = clampPos(f.X, f.Y)
		out = append(out, t)
	}
	return out, scale, nil
}

// layout ersetzt die Tische durch eine Vorlage. Mit keep bekommen alle, die
// schon saßen, der Reihe nach einen neuen Platz.
func (in *instance) layout(data json.RawMessage) error {
	var p struct {
		Tables []fileTable `json:"tables"`
		Scale  float64     `json:"scale"`
		Keep   bool        `json:"keep"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return errors.New("ungültige Angabe")
	}
	ts, scale, err := in.readTables(p.Tables, p.Scale)
	if err != nil {
		return err
	}
	var seated []int
	for _, t := range in.tables {
		for _, s := range t.seats {
			if s.person != 0 {
				seated = append(seated, s.person)
			}
		}
	}
	in.tables, in.scale = ts, scale
	if p.Keep {
		for i := range ts {
			for j := range ts[i].seats {
				if len(seated) > 0 {
					ts[i].seats[j].person, seated = seated[0], seated[1:]
				}
			}
		}
	}
	for _, id := range seated {
		in.keepUnseated(id)
	}
	return nil
}

// load übernimmt eine gespeicherte Datei. Alles wird geprüft wie eine Eingabe
// von Fremden; unbekannte Felder zählen nicht.
func (in *instance) load(data json.RawMessage) error {
	var f struct {
		Format  string      `json:"format"`
		Version int         `json:"version"`
		Scale   float64     `json:"scale"`
		Front   string      `json:"front"`
		Left    string      `json:"left"`
		Right   string      `json:"right"`
		Tables  []fileTable `json:"tables"`
		Without []string    `json:"without"`
	}
	if err := json.Unmarshal(data, &f); err != nil || f.Format != FileFormat {
		return errFile
	}
	if f.Version != FileVersion {
		return errors.New("diese Sitzplan-Datei stammt aus einer anderen Version der DigiLernbühne")
	}
	ts, scale, err := in.readTables(f.Tables, f.Scale)
	if err != nil {
		return err
	}
	if err := in.setRoom(f.Front, f.Left, f.Right); err != nil {
		return err
	}
	// Verbundene Geräte kommen frisch dazu und werden danach zugeordnet.
	in.people = nil
	add := func(name string, manual bool) int {
		if name = cleanName(name); name == "" {
			return 0
		}
		in.people = append(in.people, person{id: in.newID(), name: name, keep: true, manual: manual})
		return in.nextID
	}
	for i, ft := range f.Tables {
		for j, fs := range ft.Seats {
			id := add(fs.Name, fs.Manual)
			ts[i].seats[j] = seat{person: id, fixed: fs.Fixed && id != 0, blocked: fs.Blocked && id == 0}
		}
	}
	for _, name := range f.Without {
		add(name, false)
	}
	if len(in.people) > MaxPeople {
		return errFile
	}
	in.tables, in.scale = ts, scale
	in.connectStudents()
	return nil
}
