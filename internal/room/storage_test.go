package room

import (
	"errors"
	"strings"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/nachricht"
)

func TestStorageLimits(t *testing.T) {
	h := NewHub(tools.NewRegistry(nachricht.Tool{}))
	h.SetStorageLimits(100, 150)
	a, b := h.Create(), h.Create()
	file := func(n int) tools.Upload {
		return tools.Upload{Name: "Liste.txt", Data: []byte(strings.Repeat("x", n))}
	}

	if err := h.Upload(a, "nachricht", 0, file(60)); err != nil {
		t.Fatal(err)
	}
	err := h.Upload(a, "nachricht", 0, file(60))
	if !errors.Is(err, ErrStorageFull) || !strings.Contains(err.Error(), "diese Tafel") {
		t.Fatalf("Grenze pro Tafel greift nicht: %v", err)
	}
	if err := h.Upload(b, "nachricht", 0, file(60)); err != nil {
		t.Fatal(err)
	}
	err = h.Upload(b, "nachricht", 0, file(40))
	if !errors.Is(err, ErrStorageFull) || !strings.Contains(err.Error(), "Servers") {
		t.Fatalf("Grenze für den Server greift nicht: %v", err)
	}
	if got := h.StoredBytes(); got != 120 {
		t.Fatalf("belegt: %d", got)
	}
	// Eine beendete Tafel gibt ihren Speicher frei.
	h.End(a.Code)
	if err := h.Upload(b, "nachricht", 0, file(30)); err != nil {
		t.Fatalf("nach Beenden kein Platz: %v", err)
	}
}

func TestNormalizeCode(t *testing.T) {
	for in, want := range map[string]string{
		"kx7p-m3qa":   "KX7PM3QA",
		" KX7P M3QA ": "KX7PM3QA",
		"KX7PM3QA":    "KX7PM3QA",
	} {
		if got := NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, erwartet %q", in, got, want)
		}
	}
}
