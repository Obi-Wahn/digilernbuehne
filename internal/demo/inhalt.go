package demo

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/obi-wahn/digilernbuehne/internal/mitgeliefert"
	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Die erfundene Klasse. Vor- und Nachname beginnen gleich und der Nachname ist
// ein Tier, damit sofort klar ist, dass es keine echten Schüler sind.
var namen = []string{
	"Ada Adler", "Ben Biber", "Clara Chamäleon", "David Dachs", "Emma Eule", "Finn Fuchs",
	"Greta Giraffe", "Hugo Hase", "Ida Igel", "Jonas Jaguar", "Kira Koala", "Leo Luchs",
	"Mila Marder", "Nico Nashorn", "Olivia Otter", "Paul Pinguin", "Quirin Qualle", "Rosa Robbe",
	"Samir Seehund", "Tilda Tiger", "Umut Uhu", "Vera Vielfraß", "Willi Wal", "Zoe Zebra",
}

const (
	frageWasser = "Was fällt dir zum Wasser ein?"
	frageEnde   = "Das nehme ich mit"
)

// woerter sind die Antworten der Klasse auf die Fragen der Demo, häufige vorn.
var woerter = map[string][]string{
	frageWasser: {
		"Regen", "Meer", "trinken", "Wolken", "Fluss", "schwimmen", "Eis", "Schnee", "Fische",
		"nass", "Quelle", "Grundwasser", "Dampf", "Pfütze", "Wellen", "Gewitter", "Tau", "Regenbogen",
	},
	frageEnde: {
		"Kreislauf", "Verdunstung", "Wolken", "Wasser sparen", "Regen", "Grundwasser", "Wasserdampf",
		"Teamarbeit", "Experiment", "Kondensation", "Quelle", "Versickern",
	},
}

// woerterSonst passen zu jeder anderen Frage, die jemand in der Demo stellt.
var woerterSonst = []string{
	"spannend", "Neues", "Fragen", "Ideen", "wichtig", "Beispiel", "zusammen", "ausprobieren",
	"überraschend", "Alltag", "knifflig", "nachdenken",
}

// Selbst gezeichnet, die Quelle ist wasserkreislauf.svg.
//
//go:embed wasserkreislauf.png
var bildPNG []byte

// tafelbild ist die Zeichnung auf dem Whiteboard, im Format der Vorlagen.
//
//go:embed tafelbild.json
var tafelbild []byte

const merkblatt = `Merkblatt: Der Wasserkreislauf (Beispieldatei der Demo)

1. Die Sonne erwärmt das Meer. Wasser verdunstet und steigt als Wasserdampf auf.
2. In der Höhe ist es kalt. Der Dampf kondensiert zu Tröpfchen, Wolken entstehen.
3. Aus den Wolken fällt Regen, Schnee oder Hagel.
4. Das Wasser fließt über Bäche und Flüsse zurück ins Meer oder versickert im Boden.
`

// phasenInhalt füllt eine Phase der Demo.
type phasenInhalt struct {
	name    string
	vorlage room.Template
	// spiele ergänzt, was nicht in einer Vorlage steht, z. B. Stimmen und
	// Gruppen. Die Phase ist dabei geöffnet. Kann nil sein.
	spiele func(r *regie)
}

// ausgefuellt nennt zu den mitgelieferten Vorlagen (nach ihrer Datei) die
// Einstellungen, die die Demo ersetzt, und was dort passiert ist. Die Demo zeigt
// nur diese Vorlagen, denn ein Verlauf hat höchstens room.MaxPhases Phasen.
var ausgefuellt = map[string]struct {
	werkzeuge map[string]daten
	spiele    func(r *regie)
}{
	"stundeneinstieg": {map[string]daten{
		"aufgabe":   {"title": "Was weißt du schon über Wasser?"},
		"wortwolke": {"prompt": frageWasser},
	}, func(r *regie) { r.sammleWoerter(4) }},
	"stillarbeit": {map[string]daten{
		"aufgabe": {"title": "Warum regnet es?", "text": "Lies den Text auf Seite 12.\nUnterstreiche alle Fachwörter.\n" +
			"Erkläre in drei Sätzen, wie Regen entsteht.\nMelde auf deinem Gerät, wenn du fertig bist oder Hilfe brauchst."},
	}, func(r *regie) {
		for _, i := range []int{7, 13} {
			r.schueler(i, "meldungen", "set", daten{"status": "hilfe"})
		}
		for _, i := range []int{0, 4, 10, 18, 23} {
			r.schueler(i, "meldungen", "set", daten{"status": "fertig"})
		}
	}},
	"ich-du-wir": {map[string]daten{
		"aufgabe": {"text": "Ich: Wohin verschwindet eine Pfütze? Notiere deine Vermutung.\n" +
			"Du: Vergleicht eure Vermutungen zu zweit.\nWir: Wir sammeln die Ergebnisse an der Tafel."},
		"arbeitsform": {"form": "partner", "light": "gelb"},
	}, func(r *regie) { r.tu("aufgabe", "step", daten{"index": 1}) }},
	"gruppenarbeit": {map[string]daten{
		"aufgabe": {"title": "Baut ein Modell des Wasserkreislaufs", "text": "Verteilt die Rollen: Material, Zeit, Protokoll, Vortrag.\n" +
			"Baut das Modell im Glas auf.\nBeobachtet zehn Minuten und notiert.\nBereitet die Vorstellung vor."},
	}, func(r *regie) { r.tu("gruppen", "make", daten{"by": "anzahl", "n": 6}) }},
	"stationenlernen": {map[string]daten{
		"aufgabe": {"title": "Stationen zum Wasser", "text": "Station 1: Wasser verdunsten lassen\nStation 2: Wolke im Glas\n" +
			"Station 3: Wasser filtern\nStation 4: Film und Quiz"},
		// example.org ist für Beispiele reserviert.
		"links": {"links": []daten{
			{"title": "Film: Der Weg eines Tropfens", "url": "https://example.org/film", "visible": true},
			{"title": "Quiz zum Wasserkreislauf", "url": "https://example.org/quiz", "visible": true},
		}},
	}, nil},
	"tafelanschrieb": {map[string]daten{"whiteboard": nil}, nil},
	"pruefung": {map[string]daten{
		"aufgabe": {"title": "Test: Der Wasserkreislauf", "text": "Name und Datum auf jedes Blatt.\nLies zuerst alle Aufgaben.\n" +
			"Erlaubte Hilfsmittel: Lineal und Buntstifte.\nHandy und Smartwatch ausschalten und weglegen.\nBei Fragen leise melden.\nAm Ende alles noch einmal durchsehen."},
	}, nil},
	"abschlussrunde": {map[string]daten{
		"wortwolke": {"prompt": frageEnde},
	}, func(r *regie) {
		r.starteAbstimmung()
		r.sammleWoerter(3)
	}},
}

// phasen liefert die Phasen der Demo: die ausgefüllten Vorlagen und am Ende
// die Werkzeuge, die in keiner Vorlage vorkommen, darunter der Sitzplan.
func phasen() []phasenInhalt {
	var out []phasenInhalt
	for _, e := range mitgeliefert.Templates() {
		inhalt, ok := ausgefuellt[e.Key]
		if !ok {
			continue
		}
		p := phasenInhalt{name: e.Name}
		if err := json.Unmarshal(e.Data, &p.vorlage); err != nil {
			panic(fmt.Errorf("mitgelieferte Vorlage %s: %w", e.Key, err))
		}
		for id, neu := range inhalt.werkzeuge {
			if id == "whiteboard" {
				p.vorlage.Tools[id] = tafelbild
				continue
			}
			p.vorlage.Tools[id] = ersetze(p.vorlage.Tools[id], neu)
		}
		p.spiele = inhalt.spiele
		out = append(out, p)
	}
	return append(out, weitere(), sitzplanPhase())
}

// ersetze überschreibt einzelne Einstellungen eines Werkzeugs.
func ersetze(alt json.RawMessage, neu daten) json.RawMessage {
	m := daten{}
	if len(alt) > 0 {
		json.Unmarshal(alt, &m)
	}
	for k, v := range neu {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return b
}

func weitere() phasenInhalt {
	return phasenInhalt{
		name: "Weitere Werkzeuge",
		vorlage: room.Template{
			Version: room.TemplateVersion,
			Shown:   []string{"bild", "nachricht", "zufall", "wuerfel", "beitreten"},
			Grid:    room.Grid{On: true, Cols: 24, Rows: 12},
			Rects: map[string]room.Rect{
				"bild":      {X: 0, Y: 0, W: 14.0 / 24, H: 8.0 / 12},
				"nachricht": {X: 14.0 / 24, Y: 0, W: 10.0 / 24, H: 4.0 / 12},
				"zufall":    {X: 14.0 / 24, Y: 4.0 / 12, W: 10.0 / 24, H: 4.0 / 12},
				"wuerfel":   {X: 0, Y: 8.0 / 12, W: 14.0 / 24, H: 4.0 / 12},
				"beitreten": {X: 14.0 / 24, Y: 8.0 / 12, W: 10.0 / 24, H: 4.0 / 12},
			},
			Background: room.TemplateBackground{Color: "standard", Scheme: "dunkel"},
			Tools:      map[string]json.RawMessage{"wuerfel": json.RawMessage(`{"count":3}`)},
		},
		spiele: func(r *regie) {
			r.ladeHoch("bild", tools.Upload{Name: "Wasserkreislauf.png", Data: bildPNG})
			r.tu("zufall", "pick", nil)
			r.tu("wuerfel", "roll", nil)
			r.tu("nachricht", "send", daten{"text": "Dein Modell ist richtig gut geworden!", "to": r.klasse.schueler[4].actor.ClientID})
			r.schueler(4, "nachricht", "read", daten{"id": 1})
			r.ladeHoch("nachricht", tools.Upload{Name: "Merkblatt Wasserkreislauf.txt", Data: []byte(merkblatt)})
			r.tu("nachricht", "send", daten{"text": "Bitte bringt morgen ein leeres Glas mit Deckel mit."})
			for i := range r.klasse.schueler {
				if i%5 != 0 {
					r.schueler(i, "nachricht", "read", daten{"id": 2})
				}
			}
		},
	}
}

// sitzplanPhase zeigt die Klasse an Vierertischen.
func sitzplanPhase() phasenInhalt {
	return phasenInhalt{
		name: "Sitzplan",
		vorlage: room.Template{
			Version:    room.TemplateVersion,
			Shown:      []string{"sitzplan"},
			Grid:       room.Grid{On: true, Cols: 24, Rows: 12},
			Rects:      map[string]room.Rect{"sitzplan": {X: 0, Y: 0, W: 1, H: 1}},
			Background: room.TemplateBackground{Color: "standard", Scheme: "dunkel"},
		},
		spiele: func(r *regie) {
			var tische []daten
			for i := range (len(r.klasse.schueler) + 3) / 4 {
				tische = append(tische, daten{"x": 180 + i%3*320, "y": 190 + i/3*260, "cols": 2, "rows": 2})
			}
			r.tu("sitzplan", "layout", daten{"scale": 1.25, "tables": tische})
			r.tu("sitzplan", "random", daten{"all": true})
		},
	}
}

// sammleWoerter lässt jeden Schüler zwei Wörter schicken. Alle sind
// freigegeben, nur die neuen Wörter der letzten n Schüler warten noch. Das
// dritte Wort schickt die Klasse, sobald jemand zusieht.
func (r *regie) sammleWoerter(n int) {
	k := r.klasse
	schicke := func(i int) {
		var z sicht
		for range 2 {
			if b := k.schueler[i].holeZustand(); b != nil {
				z = sicht{}
				json.Unmarshal(b, &z)
			}
			k.koepfe[i].sicht = z
			if a := k.koepfe[i].absicht(); a != nil && a.tool == "wortwolke" {
				k.sende(i, a.tool, a.name, a.daten)
			}
		}
	}
	grenze := len(k.schueler) - n
	for i := range grenze {
		schicke(i)
	}
	r.tu("wortwolke", "approveAll", nil)
	for i := grenze; i < len(k.schueler); i++ {
		schicke(i)
	}
}

// starteAbstimmung startet die vorbereitete Frage und zeigt das Ergebnis. Die
// letzten Stimmen kommen, sobald jemand zusieht.
func (r *regie) starteAbstimmung() {
	var st struct {
		Tools struct {
			Abstimmung struct {
				Draft struct {
					Question string   `json:"question"`
					Options  []string `json:"options"`
				} `json:"draft"`
			} `json:"abstimmung"`
		} `json:"tools"`
	}
	json.Unmarshal(r.lk.holeZustand(), &st)
	d := st.Tools.Abstimmung.Draft
	r.tu("abstimmung", "start", daten{"question": d.Question, "options": d.Options})
	r.tu("abstimmung", "reveal", daten{"on": true})
	for i := range r.klasse.schueler {
		if i%5 != 0 {
			r.schueler(i, "abstimmung", "vote", daten{"option": waehle(len(d.Options))})
		}
	}
}
