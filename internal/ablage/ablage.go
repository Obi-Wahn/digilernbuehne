// Package ablage hält Dateien, die die Lehrkraft an die Schülergeräte
// verteilt (zum Herunterladen). Mehrere Werkzeuge nutzen sie: die Anhänge
// der Mitteilung und der Aufgabe und das Original-PDF im Werkzeug „Bild“.
//
// Die Dateien liegen nur im Arbeitsspeicher des Raums. Beim Hochladen wird
// der Dateityp am Inhalt erkannt (nicht am Namen), nur bekannte Typen werden
// angenommen, und Metadaten wie Autor, Firma oder Aufnahmeort werden
// entfernt, soweit das Format es erlaubt (siehe Clean).
package ablage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Grenzen einer Ablage.
const (
	MaxFiles = 10
	MaxFile  = tools.MaxUpload
	MaxTotal = 50 << 20
	MaxName  = 100 // Zeichen
)

// File ist eine verteilte Datei.
type File struct {
	ID   string // zufällig, Teil der Adresse
	Name string // Dateiname beim Herunterladen
	Mime string
	Data []byte
	// Cleaned meldet, ob Metadaten entfernt wurden (bzw. keine enthalten
	// sein können). false heißt: unverändert übernommen.
	Cleaned bool
}

// Kind ist die grobe Art einer Datei für das passende Symbol.
func (f *File) Kind() string { return kindOf(f.Mime) }

// List ist die Ablage eines Werkzeugs. Sie ist nicht synchronisiert; wie
// alle Werkzeugdaten wird sie unter der Sperre des Raums benutzt.
type List struct {
	files []*File
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Len liefert die Zahl der Dateien.
func (l *List) Len() int { return len(l.files) }

// Size liefert, wie viele Bytes die Dateien zusammen belegen.
func (l *List) Size() int { return l.total() }

func (l *List) total() int {
	n := 0
	for _, f := range l.files {
		n += len(f.Data)
	}
	return n
}

// Add prüft eine hochgeladene Datei, entfernt Metadaten und nimmt sie auf.
func (l *List) Add(name string, data []byte) (*File, error) {
	if len(data) > MaxFile {
		return nil, fmt.Errorf("die Datei ist zu groß (höchstens %d MB)", MaxFile>>20)
	}
	if len(l.files) >= MaxFiles {
		return nil, fmt.Errorf("es sind höchstens %d Dateien möglich, bitte erst eine entfernen", MaxFiles)
	}
	clean, mime, ext, cleaned, err := Clean(name, data)
	if err != nil {
		return nil, err
	}
	if l.total()+len(clean) > MaxTotal {
		return nil, fmt.Errorf("zusammen sind höchstens %d MB möglich, bitte erst eine Datei entfernen", MaxTotal>>20)
	}
	f := &File{ID: newID(), Name: SafeName(name, ext), Mime: mime, Data: clean, Cleaned: cleaned}
	l.files = append(l.files, f)
	return f, nil
}

// Get liefert die Datei mit der ID id.
func (l *List) Get(id string) (*File, bool) {
	for _, f := range l.files {
		if f.ID == id {
			return f, true
		}
	}
	return nil, false
}

// Remove entfernt eine Datei. Unbekannte IDs werden ignoriert.
func (l *List) Remove(id string) {
	l.files = slices.DeleteFunc(l.files, func(f *File) bool { return f.ID == id })
}

// Rename gibt einer Datei einen neuen Namen; die Endung bleibt.
func (l *List) Rename(id, name string) error {
	f, ok := l.Get(id)
	if !ok {
		return errors.New("diese Datei gibt es nicht mehr")
	}
	if strings.TrimSpace(name) == "" {
		return errors.New("bitte einen Namen angeben")
	}
	f.Name = SafeName(name, path.Ext(f.Name))
	return nil
}

// Clear entfernt alle Dateien.
func (l *List) Clear() { l.files = nil }

// File liefert eine Datei zum Herunterladen.
func (l *List) File(id string) (tools.File, bool) {
	f, ok := l.Get(id)
	if !ok {
		return tools.File{}, false
	}
	return tools.File{Data: f.Data, Mime: f.Mime, Name: f.Name}, true
}

// Item ist eine Datei, wie sie in den Ansichten erscheint.
type Item struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int    `json:"size"`
	Kind string `json:"kind"`
	// Cleaned sieht nur die Lehrkraft.
	Cleaned *bool `json:"cleaned,omitempty"`
}

// View liefert die Dateien für eine Rolle. Die Lehrkraft erfährt zusätzlich,
// ob Metadaten entfernt wurden.
func (l *List) View(r tools.Role) []Item {
	out := make([]Item, 0, len(l.files))
	for _, f := range l.files {
		it := Item{ID: f.ID, Name: f.Name, Size: len(f.Data), Kind: f.Kind()}
		if r == tools.RoleTeacher {
			c := f.Cleaned
			it.Cleaned = &c
		}
		out = append(out, it)
	}
	return out
}

// SafeName macht aus einem Dateinamen der Lehrkraft einen harmlosen Namen:
// ohne Pfad und Steuerzeichen, höchstens MaxName Zeichen, mit der Endung ext
// des erkannten Typs. Ohne Namen heißt die Datei „Datei“.
func SafeName(name, ext string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	if name == "." || name == "/" {
		name = ""
	}
	if !utf8.ValidString(name) {
		name = strings.ToValidUTF8(name, "")
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), r == '"', r == '/', r == ':', r == '*', r == '?', r == '<', r == '>', r == '|':
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	// Vorhandene Endung durch die erkannte ersetzen (Groß-/Kleinschreibung egal).
	if e := path.Ext(name); e != "" && (strings.EqualFold(e, ext) || knownExt(e)) {
		name = strings.TrimSpace(strings.TrimSuffix(name, e))
	}
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "Datei"
	}
	if r := []rune(name); len(r) > MaxName {
		name = strings.TrimSpace(string(r[:MaxName]))
	}
	return name + ext
}

// Aktionen, mit denen die Lehrkraft eine Ablage bearbeitet. Werkzeuge mit
// Ablage reichen sie an Handle weiter.
const (
	ActionRemove = "datei-entfernen"  // {"id": …}
	ActionRename = "datei-umbenennen" // {"id": …, "name": …}
	ActionClear  = "dateien-leeren"
)

// Handle verarbeitet eine Aktion zur Ablage. handled ist false, wenn die
// Aktion nicht zur Ablage gehört.
func (l *List) Handle(action string, data json.RawMessage) (handled bool, err error) {
	if action != ActionRemove && action != ActionRename && action != ActionClear {
		return false, nil
	}
	var p struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return true, errors.New("ungültige Angabe")
		}
	}
	switch action {
	case ActionRemove:
		l.Remove(p.ID)
	case ActionRename:
		return true, l.Rename(p.ID, p.Name)
	case ActionClear:
		l.Clear()
	}
	return true, nil
}
