// Package web bettet die Browser-Oberfläche in die Programmdatei ein, damit
// der Server als einzelne Datei ohne weitere Dateien ausgeliefert werden kann.
package web

import (
	"embed"
	"io/fs"
)

// PDF.js wird nicht mitgeliefert, sondern beim Bauen geholt (siehe
// pdfjs-holen); es landet in static/vendor/pdfjs.
//
//go:generate go run ./pdfjs-holen

//go:embed static
var files embed.FS

// Static liefert den Inhalt von web/static.
func Static() fs.FS {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
