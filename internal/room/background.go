package room

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"slices"

	"github.com/obi-wahn/digilernbuehne/internal/bilddatei"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// Der Hintergrund der Bühne: eine Farbe, optional ein Muster darüber oder ein
// eigenes Bild der Lehrkraft. Das Bild liegt nur im Arbeitsspeicher und gehört
// zum Raum; mit „Tafel beenden“ ist es weg.

// BackgroundColors sind die wählbaren Farben (Schlüssel; die Farbwerte stehen
// im CSS). "standard" folgt dem Farbschema der Tafel (dunkel oder hell).
var BackgroundColors = []string{"standard", "dunkel", "tafelgruen", "blau", "lila", "hellgrau", "weiss", "sand", "mint"}

// BackgroundPatterns sind die wählbaren Muster ("" = keins).
var BackgroundPatterns = []string{"", "karo", "linien", "punkte"}

// BackgroundMotifs sind die mitgelieferten, selbst gezeichneten Motive
// ("" = keins). Die Zeichnungen liegen als SVG in web/static/hintergruende.
var BackgroundMotifs = []string{
	"",
	// Schule
	"kreidetafel", "schreibtisch", "entdecken", "heft",
	// Fächer
	"musik", "sport", "kunst",
	// Orte und Natur
	"unterwasser", "wald", "berge", "dschungel", "stadt",
	// Jahreszeiten
	"fruehling", "sommer", "herbst", "winter",
	// Feste
	"weihnachten", "ostern", "fasching", "halloween", "silvester", "geburtstag",
}

// BoardSchemes sind die Farbschemata der Kacheln: "dunkel" (Standard),
// "hell", "auto" (jedes Gerät nach seiner eigenen Einstellung) oder ein
// farbiges Thema. Die Farbwerte stehen im CSS ([data-kachel]).
var BoardSchemes = []string{
	"dunkel", "hell", "auto",
	// dunkle Themen
	"tafelgruen", "nachtblau", "aubergine",
	// helle Themen
	"sand", "mint", "himmel",
}

// MaxBackgroundImage ist die größte erlaubte Bilddatei in Bytes.
const MaxBackgroundImage = 3 << 20

// BackgroundView ist der Hintergrund im Zustand für Tafel und Lehrkraft.
type BackgroundView struct {
	Color   string `json:"color"`
	Pattern string `json:"pattern,omitempty"`
	// Motif ist ein mitgeliefertes Motiv; es ersetzt Farbe und Muster.
	Motif string `json:"motif,omitempty"`
	// Image ist die Adresse des eigenen Bildes, falls eines gesetzt ist.
	Image string `json:"image,omitempty"`
	// Scheme ist das Farbschema der Kacheln (siehe BoardSchemes).
	Scheme string `json:"scheme"`
}

type background struct {
	color   string
	pattern string
	motif   string
	scheme  string
	image   []byte
	mime    string
	// version ist zufällig, damit niemand die Adresse des Bildes einer
	// ruhenden Phase erraten kann.
	version int64
}

func newBackground() background {
	return background{color: "standard", scheme: "dunkel"}
}

func (b *background) set(color, pattern, motif string) error {
	if !slices.Contains(BackgroundColors, color) {
		return errors.New("unbekannte Hintergrundfarbe")
	}
	if !slices.Contains(BackgroundPatterns, pattern) {
		return errors.New("unbekanntes Muster")
	}
	if !slices.Contains(BackgroundMotifs, motif) {
		return errors.New("unbekanntes Motiv")
	}
	if motif != "" {
		// Ein Motiv bringt seinen eigenen Hintergrund mit.
		pattern = ""
	}
	b.color, b.pattern, b.motif = color, pattern, motif
	return nil
}

func (b *background) setScheme(scheme string) error {
	if !slices.Contains(BoardSchemes, scheme) {
		return errors.New("unbekanntes Farbschema")
	}
	b.scheme = scheme
	return nil
}

func (b *background) clearImage() {
	b.image, b.mime = nil, ""
}

func (b *background) view(code string) *BackgroundView {
	v := &BackgroundView{Color: b.color, Pattern: b.pattern, Motif: b.motif, Scheme: b.scheme}
	if b.image != nil {
		v.Image = fmt.Sprintf("/api/rooms/%s/hintergrund?v=%d", url.PathEscape(code), b.version)
	}
	return v
}

// SetBackgroundImage setzt das eigene Hintergrundbild. Erlaubt sind PNG,
// JPEG und WebP bis MaxBackgroundImage; Metadaten werden entfernt.
func (r *Room) SetBackgroundImage(data []byte) error {
	if len(data) > MaxBackgroundImage {
		return fmt.Errorf("das Bild ist zu groß (höchstens %d MB)", MaxBackgroundImage>>20)
	}
	// Prüft das Format und entfernt Metadaten (z. B. Aufnahmeort).
	clean, mime, err := bilddatei.Clean(data)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return errors.New("diese Tafel ist beendet")
	}
	r.bg.image = clean
	r.bg.mime = mime
	r.bg.version = 1 + rand.Int64N(math.MaxInt64-1)
	r.broadcastLocked(tools.RoleBoard, tools.RoleTeacher)
	return nil
}

// BackgroundImage liefert das eigene Hintergrundbild mit dieser version, auch
// aus einer ruhenden Phase (für die Vorschau). Mit 0 ist es das gezeigte, falls
// eines gesetzt ist.
func (r *Room) BackgroundImage(version int64) (data []byte, mime string, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bg.image != nil && (version == 0 || version == r.bg.version) {
		return r.bg.image, r.bg.mime, true
	}
	if version != 0 {
		for _, s := range r.restingLocked() {
			if s.bg.image != nil && s.bg.version == version {
				return s.bg.image, s.bg.mime, true
			}
		}
	}
	return nil, "", false
}
