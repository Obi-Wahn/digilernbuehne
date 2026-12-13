package ablage

import (
	"bytes"
	"errors"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/obi-wahn/digilernbuehne/internal/bilddatei"
)

// Dateitypen, die verteilt werden dürfen.
const (
	MimePDF  = "application/pdf"
	MimeDOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	MimeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	MimePPTX = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	MimeODT  = "application/vnd.oasis.opendocument.text"
	MimeODS  = "application/vnd.oasis.opendocument.spreadsheet"
	MimeODP  = "application/vnd.oasis.opendocument.presentation"
	MimeText = "text/plain; charset=utf-8"
)

// ErrType meldet einen Dateityp, der nicht verteilt werden darf.
var ErrType = errors.New("dieser Dateityp geht nicht; erlaubt sind PDF, Bilder (PNG, JPEG, WebP), Word, Excel, PowerPoint, LibreOffice und Textdateien")

var extOf = map[string]string{
	MimePDF:        ".pdf",
	bilddatei.PNG:  ".png",
	bilddatei.JPEG: ".jpg",
	bilddatei.WebP: ".webp",
	MimeDOCX:       ".docx",
	MimeXLSX:       ".xlsx",
	MimePPTX:       ".pptx",
	MimeODT:        ".odt",
	MimeODS:        ".ods",
	MimeODP:        ".odp",
	MimeText:       ".txt",
}

// textExt sind Endungen, die eine Textdatei behalten darf.
var textExt = map[string]bool{".txt": true, ".csv": true, ".md": true}

// knownExt meldet, ob e eine Endung ist, die SafeName ersetzen darf.
func knownExt(e string) bool {
	e = strings.ToLower(e)
	if e == ".jpeg" || textExt[e] {
		return true
	}
	for _, x := range extOf {
		if x == e {
			return true
		}
	}
	return false
}

func kindOf(mime string) string {
	switch mime {
	case MimePDF:
		return "pdf"
	case bilddatei.PNG, bilddatei.JPEG, bilddatei.WebP:
		return "bild"
	case MimeDOCX, MimeODT:
		return "text"
	case MimeXLSX, MimeODS:
		return "tabelle"
	case MimePPTX, MimeODP:
		return "praesentation"
	case MimeText:
		return "text"
	}
	return "datei"
}

// Clean erkennt den Typ einer Datei am Inhalt und entfernt Metadaten:
//
//   - Bilder: Aufnahmeort, Kameradaten, Kommentare (internal/bilddatei);
//   - PDF: Dokumentinfo (Autor, Titel, Programm, Datum) und XMP-Metadaten;
//   - Word, Excel, PowerPoint: Autor, Firma, letzte Bearbeitung, eigene
//     Eigenschaften (docProps);
//   - LibreOffice: meta.xml und die Druckerangaben in settings.xml.
//
// cleaned ist false, wenn die Datei unverändert bleibt, weil das Entfernen
// nicht ging (z. B. ein geschütztes PDF). ext ist die passende Endung.
func Clean(name string, data []byte) (clean []byte, mime, ext string, cleaned bool, err error) {
	if len(data) == 0 {
		return nil, "", "", false, errors.New("leere Datei")
	}
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		clean, cleaned = cleanPDF(data)
		return clean, MimePDF, ".pdf", cleaned, nil
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		clean, mime, err = cleanOffice(data)
		if err != nil {
			return nil, "", "", false, err
		}
		return clean, mime, extOf[mime], true, nil
	}
	switch m := http.DetectContentType(data); {
	case m == bilddatei.PNG || m == bilddatei.JPEG || m == bilddatei.WebP:
		clean, mime, err = bilddatei.Clean(data)
		if err != nil {
			return nil, "", "", false, err
		}
		return clean, mime, extOf[mime], true, nil
	case strings.HasPrefix(m, "text/plain") && utf8.Valid(data):
		ext = ".txt"
		if e := strings.ToLower(path.Ext(name)); textExt[e] {
			ext = e
		}
		// Text hat keine versteckten Metadaten.
		return data, MimeText, ext, true, nil
	}
	return nil, "", "", false, ErrType
}
