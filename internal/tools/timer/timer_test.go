package timer

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

var teacher = tools.Actor{Role: tools.RoleTeacher}

func TestTimerLifecycle(t *testing.T) {
	now := time.Unix(1000, 0)
	in := Tool{Now: func() time.Time { return now }}.New()

	must := func(action string, data string) {
		t.Helper()
		if err := in.Handle(teacher, action, json.RawMessage(data)); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	get := func() view { return in.View(teacher).(view) }

	must("set", `{"seconds":60}`)
	if v := get(); v.DurationMs != 60000 || v.RemainingMs != 60000 || v.Running {
		t.Fatalf("nach set: %+v", v)
	}
	must("start", "")
	now = now.Add(20 * time.Second)
	if v := get(); !v.Running || v.RemainingMs != 40000 || v.EndsAt != time.Unix(1060, 0).UnixMilli() {
		t.Fatalf("laufend: %+v", v)
	}
	must("pause", "")
	now = now.Add(time.Hour)
	if v := get(); v.Running || v.RemainingMs != 40000 {
		t.Fatalf("pausiert: %+v", v)
	}
	must("start", "")
	now = now.Add(50 * time.Second)
	if v := get(); v.RemainingMs != 0 {
		t.Fatalf("abgelaufen: %+v", v)
	}
	must("reset", "")
	if v := get(); v.Running || v.RemainingMs != 60000 {
		t.Fatalf("zurückgesetzt: %+v", v)
	}
}

func TestTimerRejects(t *testing.T) {
	in := Tool{}.New()
	if err := in.Handle(tools.Actor{Role: tools.RoleStudent}, "start", nil); err != tools.ErrForbidden {
		t.Fatalf("Schüler dürfen den Timer nicht starten, err=%v", err)
	}
	for _, d := range []string{`{"seconds":0}`, `{"seconds":-5}`, `{"seconds":90000}`, `kaputt`} {
		if err := in.Handle(teacher, "set", json.RawMessage(d)); err == nil {
			t.Errorf("set %s sollte abgelehnt werden", d)
		}
	}
	if err := in.Handle(teacher, "explodieren", nil); err == nil {
		t.Error("unbekannte Aktion sollte abgelehnt werden")
	}
}
