// pdfjs-holen lädt PDF.js (Mozilla, Apache-2.0) in einer festen Version vom
// npm-Verzeichnis, prüft die Prüfsumme und legt die benötigten Dateien unter
// web/static/vendor/pdfjs ab. Von dort bettet go:embed sie in die
// Programmdatei ein; die DigiLernbühne braucht zur Laufzeit kein Internet.
//
// PDF.js wird nicht ins Repository kopiert, sondern beim Bauen geholt:
//
//	go generate ./web
//
// Ohne diesen Schritt läuft alles außer dem Umwandeln von PDFs in Bilder.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	version = "6.5.438"
	tarball = "https://registry.npmjs.org/pdfjs-dist/-/pdfjs-dist-" + version + ".tgz"
	// integrity ist die Prüfsumme aus dem npm-Verzeichnis (dist.integrity).
	integrity = "sha512-vg8Pw1x+AFKy4AMDvhuWl5cOYV8d698UoEANoFFhc79hqXDnZQqnOXoxw3HG907WHOg1JYOvLhP756boddFxpA=="
	target    = "static/vendor/pdfjs"
)

// wanted meldet, ob eine Datei aus dem Paket gebraucht wird: die Bibliothek
// samt Worker, die JavaScript-Ersatzdecoder (ohne WebAssembly, wegen der
// strengen CSP), Standardschriften, Zeichentabellen und die Lizenzen.
func wanted(name string) bool {
	switch {
	case name == "LICENSE", name == "build/pdf.min.mjs", name == "build/pdf.worker.min.mjs":
		return true
	case strings.HasPrefix(name, "wasm/") && strings.HasSuffix(name, "_nowasm_fallback.js"):
		return true
	case strings.HasPrefix(name, "wasm/LICENSE_"):
		return true
	case strings.HasPrefix(name, "standard_fonts/"), strings.HasPrefix(name, "cmaps/"):
		return true
	}
	return false
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pdfjs-holen:", err)
		os.Exit(1)
	}
}

func run() error {
	stamp := filepath.Join(target, "VERSION")
	if b, err := os.ReadFile(stamp); err == nil && strings.TrimSpace(string(b)) == version {
		fmt.Println("PDF.js", version, "ist schon da.")
		return nil
	}
	fmt.Println("Lade PDF.js", version, "…")
	client := &http.Client{Timeout: 2 * time.Minute}
	res, err := client.Get(tarball)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Download: %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 100<<20))
	if err != nil {
		return err
	}
	sum := sha512.Sum512(data)
	if got := "sha512-" + base64.StdEncoding.EncodeToString(sum[:]); got != integrity {
		return fmt.Errorf("Prüfsumme stimmt nicht (%s)", got)
	}
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name, ok := strings.CutPrefix(h.Name, "package/")
		if !ok || h.Typeflag != tar.TypeReg || strings.Contains(name, "..") || !wanted(name) {
			continue
		}
		// build/ und wasm/ flach ablegen, Schriften und Tabellen in Ordnern.
		out := filepath.Join(target, filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(name, "build/"), "wasm/")))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(tr, 20<<20))
		if err != nil {
			return err
		}
		if err := os.WriteFile(out, b, 0o644); err != nil {
			return err
		}
		n++
	}
	if n < 5 {
		return fmt.Errorf("nur %d Dateien gefunden", n)
	}
	fmt.Println(n, "Dateien nach", target, "geschrieben.")
	return os.WriteFile(stamp, []byte(version+"\n"), 0o644)
}
