package room

import (
	"errors"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
)

// Eine Nachricht, die beim Entfernen schon unterwegs war, ändert nichts mehr.
func TestUninvitedCannotAct(t *testing.T) {
	h := NewHub(tools.NewRegistry(timer.Tool{}))
	r := h.Create()
	h.AssignOwner(0, 1)
	fuchs := &fakeClient{actor: tools.Actor{Role: tools.RoleTeacher, ClientID: "f", Account: 2, Name: "Fuchs"}}
	if err := r.Invite(2, "Fuchs"); err != nil {
		t.Fatal(err)
	}
	r.Join(fuchs)
	show := Message{Action: "show", Data: []byte(`{"tool":"timer"}`)}
	r.Handle(fuchs, show)
	if len(r.shown) != 1 {
		t.Fatal("Eingeladene bedienen die Tafel")
	}
	r.Uninvite(2)
	if fuchs.last(t)["fatal"] != true {
		t.Fatalf("letzte Nachricht: %v", fuchs.last(t))
	}
	r.Handle(fuchs, Message{Action: "clear"})
	if len(r.shown) != 1 {
		t.Fatal("nach dem Entfernen darf nichts mehr gehen")
	}
}

func TestInviteLimit(t *testing.T) {
	h := NewHub(tools.NewRegistry(timer.Tool{}))
	r := h.Create()
	h.AssignOwner(0, 1)
	for _, id := range []int64{2, 3, 2, 1} {
		if err := r.Invite(id, "x"); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Invite(4, "x"); !errors.Is(err, ErrTooManyGuests) {
		t.Fatalf("dritte Einladung: %v", err)
	}
	h.EndOwned(2) // Konto gelöscht
	if r.MaySteer(2) || !r.MaySteer(3) {
		t.Fatal("nur die Einladung des gelöschten Kontos endet")
	}
}
