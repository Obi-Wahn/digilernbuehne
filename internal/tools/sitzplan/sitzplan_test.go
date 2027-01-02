package sitzplan

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var (
	teacher = tools.Actor{Role: tools.RoleTeacher}
	board   = tools.Actor{Role: tools.RoleBoard}
)

func student(id string) tools.Actor { return tools.Actor{Role: tools.RoleStudent, ClientID: id} }

type bench struct {
	*testing.T
	in *instance
}

// neu liefert einen Plan mit tables Zweiertischen und verbundenen Schülern;
// deren Gerät heißt wie der Name.
func neu(t *testing.T, tables int, names ...string) bench {
	t.Helper()
	b := bench{t, Tool{Shuffle: func(int, func(i, j int)) {}}.New().(*instance)}
	for i := range tables {
		b.do("addTable", fmt.Sprintf(`{"x":%d,"y":200,"cols":2}`, 100+i*200))
	}
	b.online(names...)
	return b
}

func (b bench) online(names ...string) {
	list := make([]tools.Student, len(names))
	for i, n := range names {
		list[i] = tools.Student{ClientID: n, Name: n}
	}
	b.in.SetStudents(list)
}

func (b bench) do(action, data string) {
	b.Helper()
	if err := b.in.Handle(teacher, action, json.RawMessage(data)); err != nil {
		b.Fatalf("%s %s: %v", action, data, err)
	}
}

func (b bench) fails(action, data string) {
	b.Helper()
	if err := b.in.Handle(teacher, action, json.RawMessage(data)); err == nil {
		b.Fatalf("%s %s: Fehler erwartet", action, data)
	}
}

func (b bench) view() teacherView { return b.in.View(teacher).(teacherView) }

func (b bench) person(name string) personView {
	b.Helper()
	for _, p := range b.view().People {
		if p.Name == name {
			return p
		}
	}
	b.Fatalf("%q steht nicht auf der Liste", name)
	return personView{}
}

// seats beschreibt alle Plätze, z. B. „Ameise - | Biene -“.
func (b bench) seats() string {
	var ts []string
	for _, t := range b.view().Tables {
		var ss []string
		for _, s := range t.Seats {
			l := s.Label
			if s.Blocked {
				l = "x"
			} else if l == "" {
				l = "-"
			}
			if s.Fixed {
				l += "!"
			}
			ss = append(ss, l)
		}
		ts = append(ts, strings.Join(ss, " "))
	}
	return strings.Join(ts, " | ")
}

func (b bench) want(seats string) {
	b.Helper()
	if got := b.seats(); got != seats {
		b.Fatalf("Plätze: %q, erwartet %q", got, seats)
	}
}

func (b bench) sit(name string, table, seat int) {
	b.Helper()
	b.do("seat", fmt.Sprintf(`{"person":%d,"table":%d,"seat":%d}`, b.person(name).ID, b.in.tables[table].id, seat))
}

func TestSeatSwapAndRandom(t *testing.T) {
	b := neu(t, 2, "Ameise", "Biene", "Dachs")
	b.sit("Ameise", 0, 0)
	b.sit("Biene", 0, 1)
	b.sit("Ameise", 0, 1) // tauschen
	b.want("Biene Ameise | - -")
	b.sit("Dachs", 0, 0) // verdrängt
	b.want("Dachs Ameise | - -")
	if p := b.person("Biene"); p.Seated {
		t.Fatal("Biene sollte ohne Platz sein")
	}

	first := b.in.tables[0].id
	b.do("fix", fmt.Sprintf(`{"table":%d,"seat":1,"on":true}`, first))
	b.do("block", fmt.Sprintf(`{"table":%d,"seat":0,"on":true}`, b.in.tables[1].id))
	b.do("random", `{"all":true}`)
	b.want("Dachs Ameise! | x Biene")
	b.fails("random", `{"all":false}`) // alle sitzen
	b.do("undo", "")
	b.want("Dachs Ameise! | x -")

	b.do("absent", fmt.Sprintf(`{"person":%d,"on":true}`, b.person("Biene").ID))
	b.fails("random", `{"all":false}`) // wer fehlt, wird nicht verteilt
}

func TestTablesAndUndo(t *testing.T) {
	b := neu(t, 1, "Ameise")
	b.sit("Ameise", 0, 0)
	id := b.in.tables[0].id
	b.do("turnTable", fmt.Sprintf(`{"id":%d}`, id))
	b.do("turnTable", fmt.Sprintf(`{"id":%d}`, id))
	if tb := b.in.tables[0]; tb.cols != 1 || tb.rows != 2 || tb.rot != 0 {
		t.Fatalf("nach einer Vierteldrehung: %+v", tb)
	}
	b.do("moveTable", fmt.Sprintf(`{"id":%d,"x":-50,"y":9999}`, id))
	if tb := b.in.tables[0]; tb.x != 0 || tb.y != Height {
		t.Fatalf("Tisch liegt außerhalb: %+v", tb)
	}
	// Gleiche Stelle: nichts zurückzunehmen.
	n := len(b.in.undo)
	b.do("moveTable", fmt.Sprintf(`{"id":%d,"x":0,"y":9999}`, id))
	if len(b.in.undo) != n {
		t.Fatal("wirkungslose Aktion steht im Verlauf")
	}
	b.online() // Ameise verliert die Verbindung und danach den Tisch
	b.do("removeTable", fmt.Sprintf(`{"id":%d}`, id))
	if p := b.person("Ameise"); p.Seated || p.Online {
		t.Fatalf("Ameise: %+v", p)
	}
	b.do("undo", "")
	b.want("Ameise -")

	b.fails("addTable", `{"x":1,"y":1,"cols":3}`)
	for range MaxTables {
		_ = b.in.Handle(teacher, "addTable", json.RawMessage(`{"x":1,"y":1,"cols":2}`))
	}
	if b.in.seatCount() != MaxSeats || len(b.in.undo) > maxUndo {
		t.Fatalf("%d Plätze, %d Schritte", b.in.seatCount(), len(b.in.undo))
	}
	b.do("clear", "")
	if v := b.view(); len(v.Tables) != 0 || len(v.People) != 0 || v.Undo {
		t.Fatalf("nach dem Löschen: %+v", v)
	}
}

func TestLayoutKeepsPeople(t *testing.T) {
	b := neu(t, 2, "Ameise", "Biene", "Dachs")
	b.do("random", `{"all":true}`)
	b.do("layout", `{"scale":1,"keep":true,"tables":[{"x":1,"y":1,"cols":2,"rows":1}]}`)
	b.want("Ameise Biene")
	if b.person("Dachs").Seated {
		t.Fatal("für Dachs ist kein Platz")
	}
	b.do("undo", "")
	b.want("Ameise Biene | Dachs -")
	b.fails("layout", `{"scale":9,"tables":[]}`)
	b.fails("layout", `{"scale":1,"tables":[{"cols":4,"rows":1}]}`)
	b.want("Ameise Biene | Dachs -")
}

func TestReconnect(t *testing.T) {
	b := neu(t, 1, "Ameise", "Biene")
	b.sit("Ameise", 0, 0)
	b.online()
	b.want("Ameise -") // Platz bleibt, wer keinen hat, verschwindet
	if v := b.view(); len(v.People) != 1 || v.People[0].Online || v.People[0].Absent {
		t.Fatalf("nach dem Abbruch: %+v", v.People)
	}
	b.do("absent", fmt.Sprintf(`{"person":%d,"on":true}`, b.person("Ameise").ID))
	b.online("Ameise")
	if p := b.person("Ameise"); !p.Online || p.Absent || !p.Seated {
		t.Fatalf("wieder da: %+v", p)
	}
	// Neues Gerät, gleicher Name.
	b.online()
	b.in.SetStudents([]tools.Student{{ClientID: "neu", Name: "ameise"}})
	if v := b.view(); len(v.People) != 1 || !v.People[0].Online {
		t.Fatalf("neues Gerät: %+v", v.People)
	}
	if v := b.in.View(student("neu")).(planView); !v.Tables[0].Seats[0].Me {
		t.Fatal("neues Gerät sieht seinen Platz nicht")
	}
}

const file = `{"format":"digilernbuehne-sitzplan","version":1,"scale":1,"front":"tafel","left":"tuer","right":"fenster",
"tables":[{"x":100,"y":100,"cols":2,"rows":1,"seats":[{"name":"Mila Marder","fixed":true},{"name":"Mila Maus"}]},
{"x":300,"y":100,"cols":2,"rows":1,"seats":[{"name":"Otto Otter"},{"blocked":true}]}],"without":["Igel"]}`

func TestLoadAsksForSameNames(t *testing.T) {
	b := neu(t, 0, "Mila", "Otto", "Uhu")
	b.do("load", file)
	b.want("Mila Mar.! Mila Mau. | Otto x")
	if p := b.person("Otto Otter"); !p.Online {
		t.Fatal("Otto ist eindeutig und sollte zugeordnet sein")
	}
	mila := b.person("Mila")
	if len(mila.MaybeIDs) != 2 || mila.Seated {
		t.Fatalf("Nachfrage zu Mila fehlt: %+v", mila)
	}
	b.fails("same", fmt.Sprintf(`{"person":%d,"as":%d}`, mila.ID, b.person("Igel").ID))
	b.do("same", fmt.Sprintf(`{"person":%d,"as":%d}`, mila.ID, b.person("Mila Maus").ID))
	if !b.person("Mila Maus").Online || b.person("Mila Marder").Online {
		t.Fatal("falsche Mila zugeordnet")
	}
	b.do("undo", "")
	b.do("notSame", fmt.Sprintf(`{"person":%d}`, b.person("Mila").ID))
	if len(b.person("Mila").MaybeIDs) != 0 {
		t.Fatal("Nachfrage sollte weg sein")
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	b := neu(t, 1, "Ameise")
	b.sit("Ameise", 0, 0)
	for _, f := range []string{
		``, `[]`, `{}`,
		strings.Replace(file, "digilernbuehne", "andere", 1),
		strings.Replace(file, `"version":1`, `"version":2`, 1),
		strings.Replace(file, `"scale":1`, `"scale":0`, 1),
		strings.Replace(file, `"cols":2`, `"cols":-2`, 1),
		strings.Replace(file, `"cols":2`, `"cols":1`, 1), // mehr Namen als Plätze
		strings.Replace(file, `"tuer"`, `"<b>"`, 1),
		strings.Replace(file, `["Igel"]`, `["Igel"`+strings.Repeat(`,"Igel"`, MaxPeople)+`]`, 1),
	} {
		b.fails("load", f)
	}
	b.want("Ameise -")
	b.do("load", strings.Replace(file, "Otto Otter", "  Otto\\u202e\\n "+strings.Repeat("o", 90), 1))
	for _, p := range b.view().People {
		if len([]rune(p.Name)) > maxName || strings.ContainsAny(p.Name, "\u202e\n") {
			t.Fatalf("Name nicht bereinigt: %q", p.Name)
		}
	}
}

func TestViews(t *testing.T) {
	b := neu(t, 2, "Mila Marder", "Mila Otter", "A. K.")
	b.do("random", `{"all":true}`)
	js := func(a tools.Actor) string {
		x, err := json.Marshal(b.in.View(a))
		if err != nil {
			t.Fatal(err)
		}
		return string(x)
	}
	if s := js(board); !strings.Contains(s, "Mila M.") || !strings.Contains(s, "A. K.") || strings.Contains(s, "Marder") || strings.Contains(s, "person") {
		t.Fatalf("Tafel: %s", s)
	}
	if s := js(student("Mila Otter")); strings.Contains(s, "Mila") || strings.Contains(s, "A. K.") || strings.Count(s, `"me":true`) != 1 {
		t.Fatalf("Schülergerät: %s", s)
	}
	if s := js(student("fremd")); strings.Contains(s, `"me"`) {
		t.Fatalf("fremdes Gerät: %s", s)
	}
	for _, a := range []tools.Actor{board, student("A. K.")} {
		if b.in.Handle(a, "clear", nil) != tools.ErrForbidden {
			t.Fatal("nur die Lehrkraft darf den Plan ändern")
		}
	}
}

func TestAddPeople(t *testing.T) {
	b := neu(t, 1, "Ameise")
	b.do("addPeople", `{"names":"Biene, Dachs; Ameise"}`)
	if n := len(b.view().People); n != 4 {
		t.Fatalf("%d Personen", n) // die zweite Ameise ist jemand anderes
	}
	b.fails("addPeople", `{"names":" , "}`)
	b.fails("removePerson", fmt.Sprintf(`{"person":%d}`, 0))
	b.do("removePerson", fmt.Sprintf(`{"person":%d}`, b.person("Biene").ID))
	if n := len(b.view().People); n != 3 {
		t.Fatalf("%d Personen nach dem Entfernen", n)
	}
}

// Mit der Klassenliste zählt die Kennung, nicht der Name.
func TestRoster(t *testing.T) {
	b := neu(t, 2)
	kind := func(id, name string) tools.Student { return tools.Student{ClientID: id, Name: name} }
	b.in.SetRoster([]tools.Student{kind("z-1", "Mila"), kind("z-2", "Mila"), kind("z-3", "Otto")})
	v := b.view()
	if len(v.People) != 3 || v.Roster != 3 || !v.People[0].Waiting || !v.People[0].Listed {
		t.Fatalf("Liste: %+v", v.People)
	}
	b.sit("Otto", 0, 0)
	b.do("seat", fmt.Sprintf(`{"person":%d,"table":%d,"seat":1}`, v.People[0].ID, b.in.tables[0].id))
	b.fails("removePerson", fmt.Sprintf(`{"person":%d}`, v.People[1].ID))
	// Beide Milas melden sich an: keine Nachfrage, jede ist die Richtige.
	b.in.SetStudents([]tools.Student{kind("z-2", "Mila"), kind("z-1", "Mila"), kind("gast", "Otto")})
	for _, p := range b.view().People {
		if p.Listed != (p.Name == "Mila" || !p.Online) || p.Guest == p.Listed || p.Waiting != (p.Name == "Otto" && !p.Online) {
			t.Fatalf("nach dem Anmelden: %+v", p)
		}
	}
	if s := b.in.View(student("z-1")).(planView).Tables[0].Seats[1]; !s.Me {
		t.Fatal("Mila sitzt nicht auf ihrem Platz")
	}
	// Neuer Name, neues Kind, Otto ist nicht mehr in der Klasse: Sein Platz bleibt.
	b.in.SetRoster([]tools.Student{kind("z-1", "Milena"), kind("z-2", "Mila"), kind("z-4", "Uhu")})
	b.want("Otto Milena | - -")
	if p := b.person("Uhu"); p.Seated || !p.Waiting {
		t.Fatalf("neues Kind: %+v", p)
	}
	for _, p := range b.view().People {
		if p.Name == "Otto" && !p.Guest {
			t.Fatalf("Otto: %+v", p)
		}
	}
}
