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

func TestUsage(t *testing.T) {
	h := NewHub(tools.NewRegistry(nachricht.Tool{}))
	h.SetStorageLimits(100, 150)
	h.SetLimits(4, 3)
	a, b := h.Create(), h.Create()
	for r, n := range map[*Room]int{a: 60, b: 20} {
		if err := h.Upload(r, "nachricht", 0, tools.Upload{Name: "Liste.txt", Data: []byte(strings.Repeat("x", n))}); err != nil {
			t.Fatal(err)
		}
	}
	// Zwei Tabs desselben Geräts sind ein Schüler, die erfundene Klasse zählt nicht.
	b.Join(client(tools.RoleStudent, "a"))
	b.Join(client(tools.RoleStudent, "a"))
	b.Join(client(tools.RoleTeacher, "l"))
	b.Join(&fakeClient{actor: tools.Actor{Role: tools.RoleStudent, ClientID: "demo", Simulated: true}})
	want := Usage{Rooms: 2, MaxRooms: 3, FullestStudents: 1, MaxStudents: 4, Stored: 80, MaxStored: 150, FullestStored: 60, MaxPerRoom: 100}
	if got := h.Usage(); got != want {
		t.Fatalf("Usage() = %+v, erwartet %+v", got, want)
	}
}
