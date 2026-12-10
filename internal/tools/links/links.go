// Package links teilt Links mit der Klasse: Internetadressen, Apps im
// Schulnetz (z. B. http://192.168.1.50:3000) oder Seiten der Schulplattform.
// Die Lehrkraft trägt sie ein, Schüler öffnen sie auf ihren Geräten, die
// Tafel zeigt sie als Liste, mit QR-Codes oder einen Link groß.
//
// Die Links liegen nur im Arbeitsspeicher des Raums. Der Server ruft die
// Adressen nie selbst auf (keine Vorschau, keine Favicons); die QR-Codes
// erzeugt er offline.
package links

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

const (
	maxLinks    = 20
	maxTitleLen = 80
	maxURLLen   = 2000
	qrSize      = 320
)

// Darstellungen auf der Tafel.
const (
	StyleList   = "liste"   // Titel und Adresse
	StyleQR     = "qr"      // Liste mit QR-Code je Link
	StyleSingle = "einzeln" // ein Link groß mit QR-Code
)

// Tool ist das Werkzeug „Links“.
type Tool struct{}

func (Tool) Info() tools.Info {
	return tools.Info{
		ID:          "links",
		Name:        "Links",
		Description: "Links ins Internet, zu Apps im Schulnetz oder zur Schulplattform teilen.",
		StudentView: true,
		Size:        [2]float64{7.0 / 24, 6.0 / 12},
	}
}

func (Tool) New() tools.Instance { return &instance{style: StyleList, nextID: 1} }

type link struct {
	id      int
	title   string
	url     string
	visible bool
	qr      string // data:-URL des QR-Codes, erst bei Bedarf erzeugt
}

type instance struct {
	links  []*link
	nextID int
	style  string
	focus  int // ID des groß gezeigten Links (Darstellung „einzeln“)
}

// Normalize prüft eine eingegebene Adresse und ergänzt https://, wenn kein
// Protokoll angegeben ist. http:// bleibt nur, wenn es ausdrücklich
// eingetippt wurde. Erlaubt sind nur http und https.
func Normalize(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("Bitte eine Adresse eingeben.")
	}
	if len(s) > maxURLLen {
		return "", errors.New("Die Adresse ist zu lang.")
	}
	if strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return "", errors.New("Die Adresse darf keine Leerzeichen enthalten.")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("Das ist keine gültige Adresse.")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("Nur Adressen mit http:// oder https:// sind erlaubt.")
	}
	if u.Hostname() == "" {
		return "", errors.New("In der Adresse fehlt der Server, z. B. schule.example.")
	}
	if u.User != nil {
		return "", errors.New("Benutzername oder Passwort gehören nicht in einen geteilten Link.")
	}
	return u.String(), nil
}

func cleanTitle(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > maxTitleLen {
		return "", errors.New("Der Titel ist zu lang.")
	}
	return s, nil
}

func (in *instance) find(id int) (int, *link) {
	for i, l := range in.links {
		if l.id == id {
			return i, l
		}
	}
	return -1, nil
}

func (in *instance) Handle(a tools.Actor, action string, data json.RawMessage) error {
	if a.Role != tools.RoleTeacher {
		return tools.ErrForbidden
	}
	var p struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
		URL   string `json:"url"`
		On    bool   `json:"on"`
		Dir   int    `json:"dir"`
		Style string `json:"style"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &p); err != nil {
			return errors.New("ungültige Angabe")
		}
	}
	switch action {
	case "add", "edit":
		addr, err := Normalize(p.URL)
		if err != nil {
			return err
		}
		title, err := cleanTitle(p.Title)
		if err != nil {
			return err
		}
		if action == "add" {
			if len(in.links) >= maxLinks {
				return errors.New("Es sind höchstens 20 Links möglich.")
			}
			in.links = append(in.links, &link{id: in.nextID, title: title, url: addr, visible: true})
			in.nextID++
			return nil
		}
		_, l := in.find(p.ID)
		if l == nil {
			return errors.New("Diesen Link gibt es nicht mehr.")
		}
		if l.url != addr {
			l.qr = ""
		}
		l.title, l.url = title, addr
	case "remove":
		i, l := in.find(p.ID)
		if l == nil {
			return nil
		}
		in.links = append(in.links[:i], in.links[i+1:]...)
	case "move":
		i, l := in.find(p.ID)
		j := i + p.Dir
		if l == nil || (p.Dir != -1 && p.Dir != 1) || j < 0 || j >= len(in.links) {
			return nil
		}
		in.links[i], in.links[j] = in.links[j], in.links[i]
	case "visible":
		if _, l := in.find(p.ID); l != nil {
			l.visible = p.On
		}
	case "focus":
		if _, l := in.find(p.ID); l != nil {
			in.focus = l.id
		}
	case "style":
		switch p.Style {
		case StyleList, StyleQR, StyleSingle:
			in.style = p.Style
		default:
			return errors.New("unbekannte Darstellung")
		}
	case "clear":
		in.links = nil
		in.focus = 0
	default:
		return tools.ErrUnknownAction(action)
	}
	return nil
}

// qrOf erzeugt den QR-Code eines Links einmal und merkt ihn sich.
func (l *link) qrOf() string {
	if l.qr == "" {
		png, err := qrcode.Encode(l.url, qrcode.Medium, qrSize)
		if err != nil {
			return ""
		}
		l.qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	return l.qr
}

// focused liefert den groß gezeigten Link: den gewählten, wenn er sichtbar
// ist, sonst den ersten sichtbaren.
func (in *instance) focused() *link {
	var first *link
	for _, l := range in.links {
		if !l.visible {
			continue
		}
		if l.id == in.focus {
			return l
		}
		if first == nil {
			first = l
		}
	}
	return first
}

func (in *instance) View(a tools.Actor) any {
	items := []map[string]any{}
	switch a.Role {
	case tools.RoleTeacher:
		for _, l := range in.links {
			items = append(items, map[string]any{"id": l.id, "title": l.title, "url": l.url, "visible": l.visible})
		}
		var focus int
		if f := in.focused(); f != nil {
			focus = f.id
		}
		return map[string]any{"style": in.style, "focus": focus, "links": items}
	case tools.RoleStudent:
		for _, l := range in.links {
			if l.visible {
				items = append(items, map[string]any{"id": l.id, "title": l.title, "url": l.url})
			}
		}
		return map[string]any{"links": items}
	}
	// Tafel
	if in.style == StyleSingle {
		if f := in.focused(); f != nil {
			items = append(items, map[string]any{"id": f.id, "title": f.title, "url": f.url, "qr": f.qrOf()})
		}
		return map[string]any{"style": in.style, "links": items}
	}
	for _, l := range in.links {
		if !l.visible {
			continue
		}
		item := map[string]any{"id": l.id, "title": l.title, "url": l.url}
		if in.style == StyleQR {
			item["qr"] = l.qrOf()
		}
		items = append(items, item)
	}
	return map[string]any{"style": in.style, "links": items}
}

func (in *instance) Leave(string) {}
