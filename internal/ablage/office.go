package ablage

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"
)

// Office-Dateien (Word, Excel, PowerPoint, LibreOffice) sind ZIP-Archive.
// Die Metadaten stehen in eigenen Teilen, die hier durch leere ersetzt
// werden. Alle übrigen Teile werden unverändert (auch unausgepackt)
// übernommen, damit die Datei sich weiter öffnen lässt.

const (
	coreXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"></cp:coreProperties>`
	appXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"></Properties>`
	customXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/custom-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"></Properties>`
	metaXML = `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" office:version="1.2"><office:meta/></office:document-meta>`
)

// maxPart begrenzt die Größe eines Teils, der zum Bearbeiten ausgepackt wird.
const maxPart = 4 << 20

// printerItem findet in settings.xml von LibreOffice die Einträge mit
// Druckername und Druckereinrichtung (enthält Geräte- und Rechnerangaben).
var printerItem = regexp.MustCompile(`<config:config-item config:name="(?:PrinterName|PrinterSetup|PrinterPaperFromSetup)"[^>]*?(?:/>|>[^<]*</config:config-item>)`)

var odfMime = map[string]bool{MimeODT: true, MimeODS: true, MimeODP: true}

func readPart(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxPart {
		return nil, errBroken
	}
	rc, err := f.Open()
	if err != nil {
		return nil, errBroken
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxPart+1))
	if err != nil || len(b) > maxPart {
		return nil, errBroken
	}
	return b, nil
}

var errBroken = errors.New("die Datei ist beschädigt")

// officeType erkennt am Inhalt des Archivs, ob es eine Office-Datei ist.
func officeType(zr *zip.Reader) (string, error) {
	names := map[string]*zip.File{}
	for _, f := range zr.File {
		names[f.Name] = f
	}
	if f, ok := names["mimetype"]; ok {
		b, err := readPart(f)
		if err != nil {
			return "", err
		}
		if m := strings.TrimSpace(string(b)); odfMime[m] {
			return m, nil
		}
		return "", ErrType
	}
	if _, ok := names["[Content_Types].xml"]; ok {
		for prefix, mime := range map[string]string{"word/": MimeDOCX, "xl/": MimeXLSX, "ppt/": MimePPTX} {
			for n := range names {
				if strings.HasPrefix(n, prefix) {
					return mime, nil
				}
			}
		}
	}
	return "", ErrType
}

func cleanOffice(data []byte) ([]byte, string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, "", errBroken
	}
	mime, err := officeType(zr)
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		var repl []byte
		switch name := f.Name; {
		case name == "docProps/core.xml":
			repl = []byte(coreXML)
		case name == "docProps/app.xml":
			repl = []byte(appXML)
		case name == "docProps/custom.xml":
			repl = []byte(customXML)
		case name == "meta.xml" && odfMime[mime]:
			repl = []byte(metaXML)
		case name == "settings.xml" && odfMime[mime]:
			b, err := readPart(f)
			if err != nil {
				return nil, "", err
			}
			repl = printerItem.ReplaceAll(b, nil)
		}
		if repl == nil {
			if err := zw.Copy(f); err != nil {
				return nil, "", errBroken
			}
			continue
		}
		// Neuer Teil ohne Zeitstempel und Kommentar der Vorlage.
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate})
		if err != nil {
			return nil, "", errBroken
		}
		if _, err := w.Write(repl); err != nil {
			return nil, "", errBroken
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", errBroken
	}
	return buf.Bytes(), mime, nil
}
