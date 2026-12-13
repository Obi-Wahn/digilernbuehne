package ablage

import (
	"bytes"
	"context"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// pdfTimeout begrenzt die Zeit für das Bereinigen eines PDFs.
const pdfTimeout = 20 * time.Second

// cleanPDF entfernt Dokumentinfo (Autor, Titel, Programm, Daten) und
// XMP-Metadaten, indem das PDF mit pdfcpu neu geschrieben wird. Alte
// Fassungen aus inkrementellen Speicherungen fallen dabei ebenfalls weg.
// Geschützte (verschlüsselte) PDFs bleiben unverändert, damit ihr Schutz
// erhalten bleibt; ebenso PDFs, die pdfcpu nicht lesen kann.
func cleanPDF(data []byte) (out []byte, cleaned bool) {
	defer func() {
		if recover() != nil {
			out, cleaned = data, false
		}
	}()
	c, cancel := context.WithTimeout(context.Background(), pdfTimeout)
	defer cancel()
	// Ohne Konfigurationsdatei: pdfcpu soll nichts auf die Platte schreiben.
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	ctx, err := api.ReadContext(c, bytes.NewReader(data), conf)
	if err != nil || ctx.Encrypt != nil {
		return data, false
	}
	ctx.Info = nil
	if root, err := ctx.Catalog(); err == nil {
		root.Delete("Metadata")
		root.Delete("PieceInfo")
	}
	var buf bytes.Buffer
	if err := api.WriteContext(c, ctx, &buf); err != nil {
		return data, false
	}
	return buf.Bytes(), true
}
