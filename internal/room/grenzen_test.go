package room

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
)

func client(role tools.Role, id string) *fakeClient {
	return &fakeClient{actor: tools.Actor{Role: role, ClientID: id, Name: "Test"}}
}

func TestMaxStudents(t *testing.T) {
	h := NewHub(tools.NewRegistry(timer.Tool{}))
	h.SetLimits(2, 0)
	r := h.Create()
	a, b := client(tools.RoleStudent, "a"), client(tools.RoleStudent, "b")
	for _, c := range []*fakeClient{a, b} {
		if err := r.Join(c, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	full := client(tools.RoleStudent, "c")
	if err := r.Join(full, []byte(`{}`)); !errors.Is(err, ErrFull) || full.count() != 0 {
		t.Fatalf("dritter Schüler: %v, %d Nachrichten", err, full.count())
	}
	// Neuverbinden mit derselben Geräte-ID klappt auch an der vollen Tafel.
	if err := r.Join(client(tools.RoleStudent, "a")); err != nil {
		t.Fatalf("Neuverbinden: %v", err)
	}
	// Lehrkraft und Anzeige belegen keine Schülerplätze.
	for _, role := range []tools.Role{tools.RoleTeacher, tools.RoleBoard} {
		if err := r.Join(client(role, "x")); err != nil {
			t.Fatalf("%s: %v", role, err)
		}
	}
	r.Leave(b)
	if err := r.Join(full); err != nil {
		t.Fatalf("frei gewordener Platz: %v", err)
	}
}

func TestMaxSameDeviceAndBoards(t *testing.T) {
	h := NewHub(tools.NewRegistry(timer.Tool{}))
	r := h.Create()
	for i := range maxPerStudent + 1 {
		if err := r.Join(client(tools.RoleStudent, "a")); errors.Is(err, ErrFull) != (i == maxPerStudent) {
			t.Fatalf("Verbindung %d desselben Geräts: %v", i+1, err)
		}
	}
	for i := range maxBoards + 1 {
		if err := r.Join(client(tools.RoleBoard, fmt.Sprint(i))); errors.Is(err, ErrFull) != (i == maxBoards) {
			t.Fatalf("Anzeige %d: %v", i+1, err)
		}
	}
}

func TestMaxRooms(t *testing.T) {
	h := NewHub(tools.NewRegistry(timer.Tool{}))
	h.SetLimits(0, 2)
	r := h.Create()
	if h.Create() == nil || h.Create() != nil {
		t.Fatal("genau zwei Tafeln erwartet")
	}
	h.End(r.Code)
	if h.Create() == nil {
		t.Fatal("nach dem Beenden ist wieder Platz")
	}
}

// TestJoinBurst: Tritt eine ganze Klasse auf einmal bei, bekommt die
// Lehrkraft wenige gebündelte Zustände, zuletzt den vollständigen. Jeder
// Schüler sieht die Tafel trotzdem sofort.
func TestJoinBurst(t *testing.T) {
	r := NewHub(tools.NewRegistry(timer.Tool{})).Create()
	teacher := client(tools.RoleTeacher, "l")
	r.Join(teacher)
	for i := range 60 {
		c := client(tools.RoleStudent, fmt.Sprint(i))
		r.Join(c)
		if c.count() == 0 {
			t.Fatalf("Schüler %d ohne Zustand", i)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		n := teacher.last(t)["room"].(map[string]any)["studentCount"]
		if n == 60.0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Lehrkraft sieht %v Schüler", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := teacher.count(); n > 30 {
		t.Errorf("Lehrkraft bekam %d Nachrichten", n)
	}
}
