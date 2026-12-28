// Package bild zeigt Bilder der Lehrkraft auf der Tafel und auf Wunsch auf
// den Schülergeräten, z. B. ein Arbeitsblatt, ein Foto oder eine Grafik.
//
// Die Lehrkraft lädt bis zu maxImages Bilder hoch und wählt, welches gerade
// zu sehen ist. Die Bilder liegen nur im Arbeitsspeicher des Raums; mit
// „Tafel beenden“ sind sie weg. Metadaten wie Aufnahmeort oder Gerätename
// werden beim Hochladen entfernt (internal/bilddatei).
//
// PDFs wandelt die Lehrkraft-Ansicht vor dem Hochladen in Seitenbilder um.
// Auf Wunsch wird zusätzlich das Original-PDF verteilt: Es kommt in die
// Ablage des Werkzeugs (internal/ablage), die Tafel zeigt dazu nur einen
// Hinweis, die Schülergeräte bekommen es zum Herunterladen.
package bild

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/ablage"
	"github.com/obi-wahn/digilernbuehne/internal/bilddatei"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	// maxImages reicht auch für ein PDF mit einigen Seiten.
	maxImages = 30
	// MaxImage ist die größte erlaubte Bilddatei in Bytes.
	MaxImage = 10 << 20
	// maxTotal begrenzt den Speicher aller Bilder eines Raums.
	maxTotal = 60 << 20
)

// Darstellungen in der Kachel.
const (
	FitContain = "ganz"    // ganzes Bild, ggf. mit Rand
	FitCover   = "fuellen" // Kachel ganz füllen, Ränder des Bildes abschneiden
)

// Tool ist das Werkzeug „Bild“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "bild",
		Name:        "Bild",
		Description: "Ein Bild, Foto oder Arbeitsblatt (PNG, JPEG, WebP oder PDF) auf der Tafel zeigen.",
		StudentView: true,
		Size:        [2]float64{12.0 / 24, 8.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{fit: FitContain} }

type picture struct {
	id   string // zufällig, Teil der Adresse
	data []byte
	mime string
}

type instance struct {
	images  []*picture
	current string // ID des gezeigten Bildes, "" = keins
	fit     string
	files   ablage.List // Dateien zum Herunterladen, z. B. das Original-PDF
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (in *instance) find(id string) (int, *picture) {
	for i, im := range in.images {
		if im.id == id {
			return i, im
		}
	}
	return -1, nil
}

func (in *instance) total() int {
	n := 0
	for _, im := range in.images {
		n += len(im.data)
	}
	return n
}

// Size liefert den Speicher aller Bilder und Dateien.
func (in *instance) Size() int { return in.total() + in.files.Size() }

// Upload übernimmt ein neues Bild und zeigt es sofort. Dateien zum
// Herunterladen (z. B. das Original-PDF) kommen in die Ablage.
func (in *instance) Upload(u tools.Upload) error {
	if u.Kind == tools.KindDownload {
		_, err := in.files.Add(u.Name, u.Data)
		return err
	}
	if u.Kind != tools.KindDefault {
		return errors.New("unbekannte Art der Datei")
	}
	data := u.Data
	if len(data) > MaxImage {
		return fmt.Errorf("das Bild ist zu groß (höchstens %d MB)", MaxImage>>20)
	}
	if len(in.images) >= maxImages {
		return fmt.Errorf("es sind höchstens %d Bilder möglich, bitte erst eins löschen", maxImages)
	}
	clean, mime, err := bilddatei.Clean(data)
	if err != nil {
		return err
	}
	if in.total()+len(clean) > maxTotal {
		return fmt.Errorf("zusammen sind höchstens %d MB Bilder möglich, bitte erst eins löschen", maxTotal>>20)
	}
	im := &picture{id: newID(), data: clean, mime: mime}
	in.images = append(in.images, im)
	in.current = im.id
	return nil
}

// File liefert ein Bild oder eine Datei der Ablage anhand ihrer ID.
func (in *instance) File(name string) (tools.File, bool) {
	if _, im := in.find(name); im != nil {
		return tools.File{Data: im.data, Mime: im.mime}, true
	}
	return in.files.File(name)
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	if ok, err := in.files.Handle(action, data); ok {
		return err
	}
	var p struct {
		ID    string `json:"id"`
		Index *int   `json:"index"` // statt ID: Bild an dieser Stelle (z. B. erste PDF-Seite)
		Dir   int    `json:"dir"`
		Fit   string `json:"fit"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
	}
	switch action {
	case "show":
		if p.Index != nil {
			if *p.Index < 0 || *p.Index >= len(in.images) {
				return errors.New("dieses Bild gibt es nicht")
			}
			p.ID = in.images[*p.Index].id
		}
		if _, im := in.find(p.ID); im == nil {
			return errors.New("dieses Bild gibt es nicht mehr")
		}
		in.current = p.ID
	case "hide":
		in.current = ""
	case "step":
		// Vor- oder zurückblättern, am Ende wieder von vorn.
		if len(in.images) == 0 || (p.Dir != 1 && p.Dir != -1) {
			return nil
		}
		i, _ := in.find(in.current)
		if i < 0 {
			i = 0
			if p.Dir < 0 {
				i = len(in.images) - 1
			}
		} else {
			i = (i + p.Dir + len(in.images)) % len(in.images)
		}
		in.current = in.images[i].id
	case "remove":
		i, _ := in.find(p.ID)
		if i < 0 {
			return nil
		}
		in.images = slices.Delete(in.images, i, i+1)
		if in.current == p.ID {
			in.current = ""
			if len(in.images) > 0 {
				in.current = in.images[min(i, len(in.images)-1)].id
			}
		}
	case "fit":
		if p.Fit != FitContain && p.Fit != FitCover {
			return errors.New("unbekannte Darstellung")
		}
		in.fit = p.Fit
	case "clear":
		in.images = nil
		in.current = ""
		in.files.Clear()
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

func (in *instance) View(a tools.Actor) any {
	if a.Role == tools.RoleTeacher {
		list := make([]map[string]any, 0, len(in.images))
		for _, im := range in.images {
			list = append(list, map[string]any{"id": im.id, "size": len(im.data)})
		}
		return map[string]any{"images": list, "current": in.current, "fit": in.fit, "max": maxImages, "files": in.files.View(a.Role)}
	}
	// Tafel und Schüler sehen nur das gezeigte Bild. Die Adresse baut das
	// Frontend aus Raumcode und ID (/api/rooms/{code}/werkzeuge/bild/{id}).
	return map[string]any{"current": in.current, "fit": in.fit, "files": in.files.View(a.Role)}
}

func (in *instance) Leave(string) {}
