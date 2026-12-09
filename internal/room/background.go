package room

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Der Hintergrund der Bühne: eine Farbe, optional ein Muster darüber oder ein
// eigenes Bild der Lehrkraft. Das Bild liegt nur im Arbeitsspeicher und gehört
// zum Raum; mit „Tafel beenden“ ist es weg.

// BackgroundColors sind die wählbaren Farben (Schlüssel; die Farbwerte stehen
// im CSS).
var BackgroundColors = []string{"dunkel", "tafelgruen", "blau", "lila", "hellgrau", "weiss", "sand", "mint"}

// BackgroundPatterns sind die wählbaren Muster ("" = keins).
var BackgroundPatterns = []string{"", "karo", "linien", "punkte"}

// MaxBackgroundImage ist die größte erlaubte Bilddatei in Bytes.
const MaxBackgroundImage = 3 << 20

// BackgroundView ist der Hintergrund im Zustand für Tafel und Lehrkraft.
type BackgroundView struct {
	Color   string `json:"color"`
	Pattern string `json:"pattern,omitempty"`
	// Image ist die Adresse des eigenen Bildes, falls eines gesetzt ist.
	Image string `json:"image,omitempty"`
}

type background struct {
	color   string
	pattern string
	image   []byte
	mime    string
	version int
}

func newBackground() background {
	return background{color: "dunkel"}
}

func (b *background) set(color, pattern string) error {
	if !slices.Contains(BackgroundColors, color) {
		return errors.New("unbekannte Hintergrundfarbe")
	}
	if !slices.Contains(BackgroundPatterns, pattern) {
		return errors.New("unbekanntes Muster")
	}
	b.color, b.pattern = color, pattern
	return nil
}

func (b *background) clearImage() {
	b.image, b.mime = nil, ""
}

func (b *background) view(code string) *BackgroundView {
	v := &BackgroundView{Color: b.color, Pattern: b.pattern}
	if b.image != nil {
		v.Image = fmt.Sprintf("/api/rooms/%s/hintergrund?v=%d", url.PathEscape(code), b.version)
	}
	return v
}

// SetBackgroundImage setzt das eigene Hintergrundbild. Erlaubt sind PNG,
// JPEG und WebP bis MaxBackgroundImage.
func (r *Room) SetBackgroundImage(data []byte) error {
	if len(data) == 0 {
		return errors.New("leere Datei")
	}
	if len(data) > MaxBackgroundImage {
		return fmt.Errorf("das Bild ist zu groß (höchstens %d MB)", MaxBackgroundImage>>20)
	}
	mime := http.DetectContentType(data)
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, mime) {
		return errors.New("bitte ein PNG-, JPEG- oder WebP-Bild wählen")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return errors.New("diese Tafel ist beendet")
	}
	r.bg.image = slices.Clone(data)
	r.bg.mime = mime
	r.bg.version++
	r.broadcastLocked(tools.RoleBoard, tools.RoleTeacher)
	return nil
}

// BackgroundImage liefert das eigene Hintergrundbild, falls eines gesetzt ist.
func (r *Room) BackgroundImage() (data []byte, mime string, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bg.image == nil {
		return nil, "", false
	}
	return r.bg.image, r.bg.mime, true
}
