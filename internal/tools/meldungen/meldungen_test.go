package meldungen

import (
	"encoding/json"
	"testing"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func TestRoleViews(t *testing.T) {
	in := Tool{}.New()
	anna := tools.Actor{Role: tools.RoleStudent, ClientID: "a", Name: "Anna"}
	ben := tools.Actor{Role: tools.RoleStudent, ClientID: "b", Name: "Ben"}
	teacher := tools.Actor{Role: tools.RoleTeacher}
	board := tools.Actor{Role: tools.RoleBoard}

	if err := in.Handle(anna, "set", json.RawMessage(`{"status":"fertig"}`)); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(ben, "set", json.RawMessage(`{"status":"hilfe"}`)); err != nil {
		t.Fatal(err)
	}

	// Die Tafel sieht keine Namen.
	b, _ := json.Marshal(in.View(board))
	if string(b) != `{"counts":{"fertig":1,"hilfe":1}}` {
		t.Fatalf("Tafel: %s", b)
	}
	// Schüler sehen nur sich selbst.
	b, _ = json.Marshal(in.View(anna))
	if string(b) != `{"status":"fertig"}` {
		t.Fatalf("Schüler: %s", b)
	}
	// Lehrkraft sieht Namen, Hilfe zuerst.
	entries := in.View(teacher).(map[string]any)["entries"].([]teacherEntry)
	if len(entries) != 2 || entries[0].Name != "Ben" || entries[1].Name != "Anna" {
		t.Fatalf("Lehrkraft: %+v", entries)
	}

	// Verlässt ein Schüler den Raum, verschwindet seine Meldung.
	in.Leave("b")
	b, _ = json.Marshal(in.View(board))
	if string(b) != `{"counts":{"fertig":1,"hilfe":0}}` {
		t.Fatalf("nach Leave: %s", b)
	}

	if err := in.Handle(board, "clearAll", nil); err != tools.ErrForbidden {
		t.Fatalf("Tafel darf nichts löschen, err=%v", err)
	}
	if err := in.Handle(teacher, "clearAll", nil); err != nil {
		t.Fatal(err)
	}
	if n := len(in.View(teacher).(map[string]any)["entries"].([]teacherEntry)); n != 0 {
		t.Fatalf("nach clearAll: %d Einträge", n)
	}
	if err := in.Handle(anna, "set", json.RawMessage(`{"status":"<script>"}`)); err == nil {
		t.Fatal("unbekannter Status sollte abgelehnt werden")
	}
}
