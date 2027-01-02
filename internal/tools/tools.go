// Package tools definiert die Schnittstelle, über die Werkzeuge (Timer,
// Meldungen, Zufallsauswahl, …) in die DigiLernbühne eingebunden werden.
//
// Ein Werkzeug besteht aus zwei Teilen:
//
//   - einem Go-Teil (dieses Paket), der den Zustand pro Raum hält, Aktionen
//     der Teilnehmenden verarbeitet und für jede Rolle festlegt, was sie sieht;
//   - einem JavaScript-Modul unter web/static/tools/<id>.js, das die Anzeige
//     für Tafel, Lehrkraft und Schüler übernimmt.
//
// Neue Werkzeuge werden in main.go in der Registry eingetragen.
package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// Role ist die Rolle eines verbundenen Geräts.
type Role string

const (
	RoleBoard   Role = "tafel"
	RoleTeacher Role = "lehrkraft"
	RoleStudent Role = "schueler"
)

// Valid meldet, ob r eine bekannte Rolle ist.
func (r Role) Valid() bool {
	return r == RoleBoard || r == RoleTeacher || r == RoleStudent
}

// Actor beschreibt, wer eine Aktion auslöst oder eine Ansicht erhält.
type Actor struct {
	Role     Role
	ClientID string // stabil pro Gerät/Tab, kein personenbezogenes Merkmal
	Name     string // bei Schülern: frei gewählter Name oder Kürzel, bei Lehrkräften der Kontoname
	// Account ist das Konto der Lehrkraft, 0 bei gemeinsamer PIN und allen anderen.
	Account int64
	// Simulated: erfundener Schüler einer Demo-Tafel, kein echtes Gerät. Er
	// belegt keinen Platz und hält die Tafel nicht am Leben.
	Simulated bool
}

// Info beschreibt ein Werkzeug für die Werkzeugliste der Lehrkraft.
type Info struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// StudentView gibt an, ob das Werkzeug eine Schüleransicht hat.
	StudentView bool `json:"studentView"`
	// Size ist die Standardgröße auf der Bühne als Anteil von Breite und
	// Höhe (0 bis 1). Leer heißt DefaultSize.
	Size [2]float64 `json:"size"`
}

// DefaultSize ist die Standardgröße eines Werkzeugs ohne eigene Angabe.
var DefaultSize = [2]float64{6.0 / 24, 4.0 / 12}

// SizeOf liefert die Standardgröße eines Werkzeugs.
func (i Info) SizeOf() [2]float64 {
	if i.Size[0] <= 0 || i.Size[1] <= 0 {
		return DefaultSize
	}
	return i.Size
}

// Tool ist ein registrierbares Werkzeug. Pro Raum wird mit New eine eigene
// Instanz angelegt.
type Tool interface {
	Info() Info
	New() Instance
}

// Instance ist der Zustand eines Werkzeugs in einem Raum. Alle Methoden
// werden vom Raum unter seiner Sperre aufgerufen; Instanzen müssen daher
// nicht selbst synchronisieren.
type Instance interface {
	// Handle verarbeitet eine Aktion. Fehler werden nur an den Absender
	// zurückgemeldet.
	Handle(a Actor, action string, data json.RawMessage) error
	// View liefert, was a sehen darf. nil bedeutet: nichts anzeigen.
	View(a Actor) any
	// Leave wird aufgerufen, wenn ein Schüler den Raum verlässt, damit
	// keine Daten über die Sitzung hinaus liegen bleiben. Werkzeuge mit
	// Keeper erfahren von einem bloßen Verbindungsabbruch nichts.
	Leave(clientID string)
}

// Keeper können Werkzeuge implementieren, die etwas über einen Schüler
// behalten sollen, wenn nur die Verbindung abreißt (WLAN weg, Handy gesperrt,
// Seite neu geladen), z. B. Meldung, Ort und Gruppe. Der Raum ruft Leave dann
// erst auf, wenn der Schüler die Tafel verlässt, abgemeldet wird oder die
// Lehrkraft ihn aus der Liste nimmt.
type Keeper interface {
	KeepsAway()
}

// Grouper ist ein Werkzeug, das Schüler in Gruppen einteilt.
type Grouper interface {
	Groups() [][]Student
}

// GroupAware können Werkzeuge implementieren, die die Gruppen kennen müssen
// (z. B. ein Ort für die ganze Gruppe). Der Raum ruft SetGroups nach jeder
// Änderung auf.
type GroupAware interface {
	SetGroups([][]Student)
}

// RosterAware können Werkzeuge implementieren, die auch mit Kindern arbeiten,
// die noch nicht angemeldet sind (Sitzplan, Gruppen). Die Liste ist die
// Klassenliste der Schulapp-Zentrale, leer ohne. Unter der ClientID läuft das
// Kind, sobald es sich anmeldet. Der Raum ruft SetRoster beim Anlegen und bei
// jeder Änderung auf.
type RosterAware interface {
	SetRoster([]Student)
}

// Absences sind die Schüler (ClientID), die laut Lehrkraft heute fehlen. Eine
// fehlende Verbindung allein zählt nicht. Alle Werkzeuge eines Raums teilen
// sich dieselbe Angabe und ändern sie nur in Handle. Meldet sich jemand an,
// löscht der Raum den Eintrag.
type Absences map[string]bool

// AbsenceAware können Werkzeuge implementieren, die „Fehlt heute“ kennen. Der
// Raum ruft SetAbsences beim Anlegen und nach jeder Aktion auf, die etwas
// daran ändern kann.
type AbsenceAware interface {
	SetAbsences(Absences)
}

// ErrForbidden wird zurückgegeben, wenn eine Rolle eine Aktion nicht
// ausführen darf.
var ErrForbidden = errors.New("diese Aktion ist für deine Rolle nicht erlaubt")

// ErrUnknownAction wird bei unbekannten Aktionen zurückgegeben.
func ErrUnknownAction(action string) error {
	return fmt.Errorf("unbekannte Aktion %q", action)
}

// Registry hält alle verfügbaren Werkzeuge.
type Registry struct {
	tools    map[string]Tool
	perPhase map[string]bool
}

// NewRegistry legt eine Registry mit den übergebenen Werkzeugen an.
func NewRegistry(ts ...Tool) *Registry {
	r := &Registry{tools: map[string]Tool{}, perPhase: map[string]bool{}}
	for _, t := range ts {
		id := t.Info().ID
		if _, dup := r.tools[id]; dup {
			panic("Werkzeug doppelt registriert: " + id)
		}
		r.tools[id] = t
		_, r.perPhase[id] = t.New().(Templater)
	}
	return r
}

// PerPhase meldet, ob das Werkzeug id in jeder Phase eines
// Unterrichtsverlaufs einen eigenen Stand hat. Das gilt für alle mit
// Templater; die anderen sind in allen Phasen gleich.
func (r *Registry) PerPhase(id string) bool { return r.perPhase[id] }

// Get liefert das Werkzeug mit der ID id.
func (r *Registry) Get(id string) (Tool, bool) {
	t, ok := r.tools[id]
	return t, ok
}

// Infos liefert die Beschreibungen aller Werkzeuge, sortiert nach Name.
func (r *Registry) Infos() []Info {
	out := make([]Info, 0, len(r.tools))
	for _, t := range r.tools {
		out = append(out, t.Info())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Student ist ein gerade verbundener Schüler.
type Student struct {
	ClientID string
	Name     string
}

// StudentAware können Werkzeuge implementieren, die wissen müssen, wer
// gerade verbunden ist (z. B. Zufallsauswahl, Gruppen). Der Raum ruft
// SetStudents beim Anlegen sowie bei jedem Beitritt und Verlassen auf.
// Die Liste ist nach Namen sortiert und liegt nur im Arbeitsspeicher.
type StudentAware interface {
	SetStudents([]Student)
}

// MaxUpload ist die größte Datei in Bytes, die der Server für ein Werkzeug
// überhaupt annimmt. Werkzeuge können kleinere Grenzen setzen (Bilder z. B.
// 10 MB).
const MaxUpload = 20 << 20

// Arten hochgeladener Dateien.
const (
	// KindDefault ist die übliche Datei des Werkzeugs, z. B. ein Bild.
	KindDefault = ""
	// KindDownload ist eine Datei, die Schüler herunterladen können.
	KindDownload = "download"
	// KindElement ist ein Bild, das frei auf der Fläche liegt (Whiteboard).
	KindElement = "element"
)

// Upload ist eine von der Lehrkraft hochgeladene Datei.
type Upload struct {
	Data []byte
	// Name ist der Dateiname, den die Lehrkraft angegeben hat (kann leer sein).
	Name string
	// Kind ist KindDefault, KindDownload oder KindElement.
	Kind string
}

// File ist eine Datei eines Werkzeugs zum Abruf.
type File struct {
	Data []byte
	Mime string
	// Name ist der Dateiname beim Herunterladen. Leer heißt: im Browser
	// anzeigen (z. B. ein Bild), sonst wird die Datei heruntergeladen.
	Name string
}

// Uploader können Werkzeuge implementieren, die Dateien der Lehrkraft
// annehmen (z. B. Bilder oder Dateien zum Herunterladen). Die Dateien liegen
// nur im Arbeitsspeicher des Raums. Beide Methoden laufen wie alle anderen
// unter der Sperre des Raums.
type Uploader interface {
	// Upload prüft und übernimmt eine hochgeladene Datei.
	Upload(u Upload) error
	// File liefert die Datei mit dem Namen name zum Abruf. Namen müssen
	// unvorhersehbar sein, weil der Abruf nur den Raumcode prüft.
	File(name string) (File, bool)
	// Size liefert, wie viele Bytes die Dateien des Werkzeugs gerade
	// belegen (für die Speichergrenzen pro Tafel und Server).
	Size() int
}

// Trimmer können Uploader zusätzlich implementieren, die gelöschte Dateien
// noch für Rückgängig aufheben. Reicht der Speicher nicht, ruft der Server
// Trim auf; danach zählt Size nur noch, was wirklich zu sehen ist.
type Trimmer interface {
	Trim()
}

// Live ist das Ergebnis einer Live-Aktion (siehe Streamer).
type Live struct {
	// All geht sofort an alle Geräte, die das Werkzeug sehen (auch an den
	// Absender). nil heißt: nichts verschicken.
	All any
	// Sender geht nur an das Gerät, das die Aktion ausgelöst hat.
	Sender any
	// State: danach zusätzlich den vollständigen Zustand an alle schicken.
	State bool
}

// Streamer können Werkzeuge implementieren, die viele kleine Änderungen in
// kurzer Zeit haben, z. B. Striche beim Zeichnen. Statt nach jeder Aktion
// den ganzen Zustand aller Werkzeuge an alle Geräte zu schicken, reicht der
// Raum nur die kleine Änderung weiter (Nachrichtentyp "live").
//
// Der Raum ruft Stream vor Handle auf. Liefert Stream ok = false, ist es
// keine Live-Aktion und Handle übernimmt wie gewohnt.
type Streamer interface {
	Stream(a Actor, action string, data json.RawMessage) (out Live, ok bool, err error)
}

// Templater können Werkzeuge implementieren, deren Einstellungen und Inhalte
// sich in einer Unterrichtsvorlage speichern lassen, z. B. der Text einer
// Aufgabe, die Fragen einer Abstimmung oder die Dauer des Timers.
//
// Eine Vorlage liegt dauerhaft in der Datenbank des Servers. Sie darf daher
// nie etwas von Schülern enthalten (Namen, Stimmen, Wörter, Meldungen,
// Gruppen) und keine hochgeladenen Dateien. Laufende Zustände (Timer läuft,
// Abstimmung offen) gehören auch nicht hinein: Eine geladene Vorlage ist
// vorbereitet, gestartet wird im Unterricht.
type Templater interface {
	// Template liefert, was gespeichert werden soll (wird als JSON
	// gespeichert). nil heißt: nichts Besonderes, Standard beim Laden.
	Template() any
	// ApplyTemplate übernimmt eine gespeicherte Vorlage in eine frisch
	// angelegte Instanz. Die Daten kommen aus der Datenbank oder aus einer
	// hochgeladenen Datei und müssen wie bei Handle geprüft werden.
	ApplyTemplate(data json.RawMessage) error
}

// Rester können Werkzeuge implementieren, bei denen etwas anzuhalten ist, wenn
// ihre Phase verlassen wird (z. B. der laufende Timer). Der Stand bleibt
// erhalten; kehrt die Lehrkraft zurück, geht es von dort weiter.
type Rester interface {
	Rest()
}

// Teacher ist die Lehrkraft als Absender, z. B. wenn ein Werkzeug eine
// Vorlage über seine eigenen Aktionen (mit deren Prüfungen) übernimmt.
var Teacher = Actor{Role: RoleTeacher}
