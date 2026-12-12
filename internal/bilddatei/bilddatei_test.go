package bilddatei

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func testImage() image.Image {
	return image.NewRGBA(image.Rect(0, 0, 8, 6))
}

func pngChunk(typ string, data []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(b, typ...)
	b = append(b, data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(append([]byte(typ), data...)))
}

func TestPNG(t *testing.T) {
	var b bytes.Buffer
	png.Encode(&b, testImage())
	raw := b.Bytes()
	// Text-Chunk mit erfundenem Autor hinter IHDR (8 Byte Signatur + 25 Byte IHDR) einfügen.
	in := append(append(append([]byte{}, raw[:33]...), pngChunk("tEXt", []byte("Author\x00Beispielperson"))...), raw[33:]...)
	out, mime, err := Clean(in)
	if err != nil || mime != PNG {
		t.Fatalf("Clean: %v %s", err, mime)
	}
	if bytes.Contains(out, []byte("Beispielperson")) {
		t.Fatal("Text-Chunk nicht entfernt")
	}
	if !bytes.Equal(out, raw) {
		t.Fatal("Bild verändert")
	}
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Fatal(err)
	}
}

// exifSegment baut ein APP1-Segment mit Orientierung und einem Text, der für
// GPS-Daten steht.
func exifSegment(orientation uint16) []byte {
	t := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 2, 0}
	t = binary.LittleEndian.AppendUint16(t, 0x0112)
	t = binary.LittleEndian.AppendUint16(t, 3)
	t = binary.LittleEndian.AppendUint32(t, 1)
	t = binary.LittleEndian.AppendUint16(t, orientation)
	t = append(t, 0, 0)
	t = append(t, 0x0e, 0x01, 2, 0, 12, 0, 0, 0, 38, 0, 0, 0) // ImageDescription
	t = append(t, 0, 0, 0, 0)
	t = append(t, "GPS-Beispiel"...)
	payload := append([]byte("Exif\x00\x00"), t...)
	seg := []byte{0xFF, 0xE1}
	seg = binary.BigEndian.AppendUint16(seg, uint16(len(payload)+2))
	return append(seg, payload...)
}

func TestJPEG(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, testImage(), nil)
	raw := b.Bytes()
	com := []byte{0xFF, 0xFE, 0, 9, 'K', 'a', 'm', 'e', 'r', 'a', '!'}
	in := append(append(append(append([]byte{}, raw[:2]...), exifSegment(6)...), com...), raw[2:]...)
	out, mime, err := Clean(in)
	if err != nil || mime != JPEG {
		t.Fatalf("Clean: %v %s", err, mime)
	}
	if bytes.Contains(out, []byte("GPS-Beispiel")) || bytes.Contains(out, []byte("Kamera")) {
		t.Fatal("Metadaten nicht entfernt")
	}
	if _, err := jpeg.Decode(bytes.NewReader(out)); err != nil {
		t.Fatal(err)
	}
	// Die Drehung bleibt erhalten.
	i := bytes.Index(out, []byte("Exif\x00\x00"))
	if i < 0 || exifOrientation(out[i:]) != 6 {
		t.Fatal("Orientierung verloren")
	}

	// Ohne Drehung kommt kein EXIF-Segment hinein.
	in = append(append(append([]byte{}, raw[:2]...), exifSegment(1)...), raw[2:]...)
	out, _, _ = Clean(in)
	if bytes.Contains(out, []byte("Exif")) || !bytes.Equal(out, raw) {
		t.Fatal("unnötiges EXIF-Segment")
	}
}

func webpChunk(typ string, data []byte) []byte {
	b := append([]byte(typ), binary.LittleEndian.AppendUint32(nil, uint32(len(data)))...)
	b = append(b, data...)
	if len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func TestWebP(t *testing.T) {
	vp8x := make([]byte, 10)
	vp8x[0] = 0x08 | 0x04 // EXIF und XMP vorhanden
	body := []byte("WEBP")
	body = append(body, webpChunk("VP8X", vp8x)...)
	body = append(body, webpChunk("VP8L", []byte{0x2f, 1, 2, 3, 4})...)
	body = append(body, webpChunk("EXIF", []byte("GPS-Beispiel"))...)
	body = append(body, webpChunk("XMP ", []byte("<x>Autor</x>"))...)
	in := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	in = append(in, body...)
	out, mime, err := Clean(in)
	if err != nil || mime != WebP {
		t.Fatalf("Clean: %v %s", err, mime)
	}
	if bytes.Contains(out, []byte("GPS")) || bytes.Contains(out, []byte("Autor")) {
		t.Fatal("Metadaten nicht entfernt")
	}
	if got := binary.LittleEndian.Uint32(out[4:]); int(got) != len(out)-8 {
		t.Fatalf("RIFF-Länge %d, erwartet %d", got, len(out)-8)
	}
	if out[20]&0x0c != 0 {
		t.Fatal("Kennzeichen nicht gelöscht")
	}
}

func TestRejects(t *testing.T) {
	for name, in := range map[string][]byte{
		"leer":        nil,
		"pdf":         []byte("%PDF-1.4\n"),
		"svg":         []byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>"),
		"gif":         []byte("GIF89a......"),
		"jpeg-kaputt": {0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF},
		"png-kaputt":  append([]byte("\x89PNG\r\n\x1a\n"), 0, 0, 0, 200, 'I', 'H', 'D', 'R'),
	} {
		if _, _, err := Clean(in); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}
