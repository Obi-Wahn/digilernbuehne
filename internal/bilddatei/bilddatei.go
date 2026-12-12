// Package bilddatei prüft hochgeladene Bilder und entfernt Metadaten, bevor
// andere Geräte sie zu sehen bekommen. Fotos von Handys enthalten oft
// Aufnahmeort (GPS), Gerätename, Datum oder Kommentare; das alles soll nicht
// an Tafel und Schülergeräte gehen.
//
// Die Bilder werden nicht neu kodiert (keine Qualitätsverluste), sondern nur
// die Metadaten-Abschnitte herausgeschnitten. Bei JPEG bleibt allein die
// Drehung des Fotos (EXIF-Orientierung) erhalten, damit Hochkant-Fotos nicht
// auf der Seite liegen.
package bilddatei

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/http"
)

// Unterstützte Bildformate.
const (
	PNG  = "image/png"
	JPEG = "image/jpeg"
	WebP = "image/webp"
)

// ErrFormat meldet ein nicht unterstütztes Dateiformat.
var ErrFormat = errors.New("bitte ein PNG-, JPEG- oder WebP-Bild wählen")

// errBroken meldet eine beschädigte Datei.
var errBroken = errors.New("die Bilddatei ist beschädigt")

// Clean erkennt das Format am Inhalt (nicht am Dateinamen) und liefert das
// Bild ohne Metadaten zurück. data wird nicht verändert.
func Clean(data []byte) (clean []byte, mime string, err error) {
	if len(data) == 0 {
		return nil, "", errors.New("leere Datei")
	}
	switch mime = http.DetectContentType(data); mime {
	case PNG:
		clean, err = cleanPNG(data)
	case JPEG:
		clean, err = cleanJPEG(data)
	case WebP:
		clean, err = cleanWebP(data)
	default:
		return nil, "", ErrFormat
	}
	if err != nil {
		return nil, "", err
	}
	return clean, mime, nil
}

// ---- PNG ----

// pngDrop sind Chunks mit Text, Zeitstempel oder EXIF-Daten.
var pngDrop = map[string]bool{"tEXt": true, "zTXt": true, "iTXt": true, "eXIf": true, "tIME": true}

func cleanPNG(data []byte) ([]byte, error) {
	const sig = 8
	if len(data) < sig {
		return nil, errBroken
	}
	out := bytes.NewBuffer(make([]byte, 0, len(data)))
	out.Write(data[:sig])
	for p := sig; p < len(data); {
		if p+12 > len(data) {
			return nil, errBroken
		}
		n := int(binary.BigEndian.Uint32(data[p:]))
		end := p + 12 + n // Länge, Typ, Daten, CRC
		if n < 0 || end > len(data) || end < p {
			return nil, errBroken
		}
		typ := string(data[p+4 : p+8])
		if !pngDrop[typ] {
			out.Write(data[p:end])
		}
		p = end
		if typ == "IEND" {
			break
		}
	}
	return out.Bytes(), nil
}

// ---- JPEG ----

func cleanJPEG(data []byte) ([]byte, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, errBroken
	}
	out := bytes.NewBuffer(make([]byte, 0, len(data)))
	out.Write(data[:2]) // SOI
	orientation := 0
	wroteOrientation := false
	p := 2
	for {
		if p+4 > len(data) || data[p] != 0xFF {
			return nil, errBroken
		}
		marker := data[p+1]
		if marker == 0xFF { // Füllbyte
			p++
			continue
		}
		n := int(binary.BigEndian.Uint16(data[p+2:]))
		end := p + 2 + n
		if n < 2 || end > len(data) {
			return nil, errBroken
		}
		seg := data[p:end]
		payload := data[p+4 : end]
		switch {
		case marker == 0xDA: // Start of Scan: ab hier nur noch Bilddaten
			if orientation > 1 && !wroteOrientation {
				out.Write(orientationSegment(orientation))
			}
			out.Write(data[p:])
			return out.Bytes(), nil
		case marker == 0xE1: // APP1: EXIF oder XMP
			if o := exifOrientation(payload); o > 0 {
				orientation = o
			}
		case marker == 0xE0: // APP0 (JFIF) bleibt, danach ggf. die Drehung
			out.Write(seg)
			if orientation > 1 && !wroteOrientation {
				out.Write(orientationSegment(orientation))
				wroteOrientation = true
			}
		case marker == 0xE2 && bytes.HasPrefix(payload, []byte("ICC_PROFILE\x00")):
			out.Write(seg) // Farbprofil: nötig für richtige Farben, nichts Persönliches
		case marker == 0xEE: // APP14 (Adobe): nötig für die Farbumrechnung
			out.Write(seg)
		case marker >= 0xE0 && marker <= 0xEF, marker == 0xFE:
			// übrige APP-Segmente und Kommentare weglassen
		default:
			out.Write(seg)
		}
		p = end
	}
}

// exifOrientation liest die Orientierung (Tag 0x0112) aus einem
// EXIF-APP1-Segment. 0 = nicht gefunden.
func exifOrientation(payload []byte) int {
	if !bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
		return 0
	}
	t := payload[6:]
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 0
	}
	count := int(bo.Uint16(t[ifd:]))
	for i := range count {
		e := ifd + 2 + i*12
		if e+12 > len(t) {
			return 0
		}
		if bo.Uint16(t[e:]) == 0x0112 && bo.Uint16(t[e+2:]) == 3 {
			if o := int(bo.Uint16(t[e+8:])); o >= 1 && o <= 8 {
				return o
			}
			return 0
		}
	}
	return 0
}

// orientationSegment baut ein minimales EXIF-Segment, das nur die
// Orientierung enthält.
func orientationSegment(o int) []byte {
	b := []byte{
		0xFF, 0xE1, 0, 34, // APP1, Länge 34
		'E', 'x', 'i', 'f', 0, 0,
		'M', 'M', 0, 42, 0, 0, 0, 8, // TIFF-Kopf, IFD0 bei 8
		0, 1, // ein Eintrag
		0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, byte(o), 0, 0, // Orientierung, SHORT, 1 Wert
		0, 0, 0, 0, // kein weiteres IFD
	}
	return b
}

// ---- WebP ----

func cleanWebP(data []byte) ([]byte, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, errBroken
	}
	out := bytes.NewBuffer(make([]byte, 0, len(data)))
	out.Write(data[:12])
	vp8x := -1
	for p := 12; p < len(data); {
		if p+8 > len(data) {
			return nil, errBroken
		}
		typ := string(data[p : p+4])
		n := int(binary.LittleEndian.Uint32(data[p+4:]))
		end := p + 8 + n + n%2 // Chunks sind auf gerade Länge aufgefüllt
		if n < 0 || end > len(data) || end < p {
			if end == len(data)+1 && n%2 == 1 { // fehlendes Füllbyte am Ende tolerieren
				end = len(data)
			} else {
				return nil, errBroken
			}
		}
		switch typ {
		case "EXIF", "XMP ":
			// weglassen
		default:
			if typ == "VP8X" {
				vp8x = out.Len()
			}
			out.Write(data[p:end])
		}
		p = end
	}
	b := out.Bytes()
	if vp8x >= 0 && vp8x+9 <= len(b) {
		b[vp8x+8] &^= 0x08 | 0x04 // Kennzeichen „EXIF“ und „XMP“ löschen
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	return b, nil
}
