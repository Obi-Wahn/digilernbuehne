package ablage

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

// testPDF baut ein kleines PDF mit Dokumentinfo und XMP-Metadaten.
func testPDF() []byte {
	xmp := `<?xpacket begin=""?><x:xmpmeta xmlns:x="adobe:ns:meta/"><dc:creator>Erika Beispiel</dc:creator></x:xmpmeta><?xpacket end="w"?>`
	content := "0 0 1 rg 20 20 100 100 re f"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R /Metadata 5 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream", len(xmp), xmp),
		"<< /Author (Erika Beispiel) /Title (Testklasse) /Creator (Textprogramm) >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := []int{}
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R /Info 6 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return b.Bytes()
}

func testZip(t *testing.T, parts [][2]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i, p := range parts {
		method := zip.Deflate
		if i == 0 && p[0] == "mimetype" {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: p[0], Method: method})
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, p[1])
	}
	zw.Close()
	return b.Bytes()
}

func zipText(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

func TestCleanPDF(t *testing.T) {
	clean, mime, ext, cleaned, err := Clean("blatt.pdf", testPDF())
	if err != nil || mime != MimePDF || ext != ".pdf" || !cleaned {
		t.Fatalf("Clean = %q %q %v %v", mime, ext, cleaned, err)
	}
	for _, s := range []string{"Erika", "Testklasse", "Textprogramm", "xmpmeta"} {
		if bytes.Contains(clean, []byte(s)) {
			t.Errorf("%q steht noch im PDF", s)
		}
	}
	if !bytes.HasPrefix(clean, []byte("%PDF-")) {
		t.Error("kein PDF mehr")
	}
}

func TestCleanBrokenPDFStaysUnchanged(t *testing.T) {
	in := []byte("%PDF-1.4\nkaputt")
	clean, mime, _, cleaned, err := Clean("x.pdf", in)
	if err != nil || mime != MimePDF || cleaned || !bytes.Equal(clean, in) {
		t.Fatalf("Clean = %q %v %v", mime, cleaned, err)
	}
}

func TestCleanDOCX(t *testing.T) {
	in := testZip(t, [][2]string{
		{"[Content_Types].xml", "<Types/>"},
		{"word/document.xml", "<w:document>Hallo</w:document>"},
		{"docProps/core.xml", "<cp:coreProperties><dc:creator>Erika Beispiel</dc:creator></cp:coreProperties>"},
		{"docProps/app.xml", "<Properties><Company>Beispielschule</Company></Properties>"},
	})
	clean, mime, ext, _, err := Clean("a.docx", in)
	if err != nil || mime != MimeDOCX || ext != ".docx" {
		t.Fatalf("Clean = %q %q %v", mime, ext, err)
	}
	parts := zipText(t, clean)
	if parts["word/document.xml"] != "<w:document>Hallo</w:document>" {
		t.Error("Inhalt verändert")
	}
	for name, s := range parts {
		if strings.Contains(s, "Erika") || strings.Contains(s, "Beispielschule") {
			t.Errorf("%s enthält noch Metadaten: %s", name, s)
		}
	}
}

func TestCleanODT(t *testing.T) {
	in := testZip(t, [][2]string{
		{"mimetype", MimeODT},
		{"content.xml", "<office:document-content>Hallo</office:document-content>"},
		{"meta.xml", "<office:meta><meta:initial-creator>Erika Beispiel</meta:initial-creator></office:meta>"},
		{"settings.xml", `<config><config:config-item config:name="PrinterName" config:type="string">Drucker-Raum-12</config:config-item><config:config-item config:name="ZoomFactor" config:type="int">100</config:config-item></config>`},
	})
	clean, mime, _, _, err := Clean("a.odt", in)
	if err != nil || mime != MimeODT {
		t.Fatalf("Clean = %q %v", mime, err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(clean), int64(len(clean)))
	if zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
		t.Error("mimetype muss unkomprimiert vorn stehen")
	}
	parts := zipText(t, clean)
	if strings.Contains(parts["meta.xml"], "Erika") || strings.Contains(parts["settings.xml"], "Drucker") {
		t.Errorf("Metadaten übrig: %v", parts)
	}
	if !strings.Contains(parts["settings.xml"], "ZoomFactor") {
		t.Error("übrige Einstellungen fehlen")
	}
}

func TestCleanRejects(t *testing.T) {
	for name, data := range map[string][]byte{
		"zip":    testZip(t, [][2]string{{"a.txt", "x"}}),
		"exe":    []byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff"),
		"html":   []byte("<!DOCTYPE html><script>alert(1)</script>"),
		"leer":   {},
		"binaer": {0, 1, 2, 3, 0, 0, 0, 0},
	} {
		if _, _, _, _, err := Clean("x", data); err == nil {
			t.Errorf("%s wurde angenommen", name)
		}
	}
}

func TestCleanText(t *testing.T) {
	_, mime, ext, _, err := Clean("liste.CSV", []byte("a;b\n1;2\n"))
	if err != nil || mime != MimeText || ext != ".csv" {
		t.Fatalf("Clean = %q %q %v", mime, ext, err)
	}
}

func TestSafeName(t *testing.T) {
	for _, c := range []struct{ in, ext, want string }{
		{"Arbeitsblatt.pdf", ".pdf", "Arbeitsblatt.pdf"},
		{`C:\Users\x\Desktop\Blatt 1.PDF`, ".pdf", "Blatt 1.pdf"},
		{"../../etc/passwd", ".txt", "passwd.txt"},
		{"foto.jpeg", ".jpg", "foto.jpg"},
		{"bericht.exe", ".pdf", "bericht.exe.pdf"},
		{"", ".docx", "Datei.docx"},
		{"a\"b<c>\x00d", ".txt", "abcd.txt"},
		{strings.Repeat("x", 300), ".pdf", strings.Repeat("x", MaxName) + ".pdf"},
	} {
		if got := SafeName(c.in, c.ext); got != c.want {
			t.Errorf("SafeName(%q) = %q, erwartet %q", c.in, got, c.want)
		}
	}
}

func TestList(t *testing.T) {
	var l List
	f, err := l.Add("blatt.pdf", testPDF())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Rename(f.ID, "Neu"); err != nil || f.Name != "Neu.pdf" {
		t.Fatalf("Rename: %v %q", err, f.Name)
	}
	got, ok := l.File(f.ID)
	if !ok || got.Name != "Neu.pdf" || got.Mime != MimePDF {
		t.Fatalf("File = %+v %v", got, ok)
	}
	if v := l.View(tools.RoleStudent); len(v) != 1 || v[0].Cleaned != nil || v[0].Kind != "pdf" {
		t.Errorf("Schüleransicht: %+v", v)
	}
	if v := l.View(tools.RoleTeacher); v[0].Cleaned == nil || !*v[0].Cleaned {
		t.Errorf("Lehrkraftansicht: %+v", v)
	}
	for range MaxFiles - 1 {
		if _, err := l.Add("t.txt", []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Add("t.txt", []byte("x")); err == nil {
		t.Error("zu viele Dateien angenommen")
	}
	l.Remove(f.ID)
	if _, ok := l.Get(f.ID); ok || l.Len() != MaxFiles-1 {
		t.Error("Remove")
	}
}
