package timer

import (
	"encoding/json"
	"strings"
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

func TestStopwatch(t *testing.T) {
	now := time.Unix(1000, 0)
	in := Tool{Now: func() time.Time { return now }}.New()
	for _, s := range []struct{ action, data string }{{"mode", `{"mode":"stoppuhr"}`}, {"start", ""}} {
		if err := in.Handle(teacher, s.action, json.RawMessage(s.data)); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(30 * time.Second)
	if err := in.Handle(teacher, "pause", nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if err := in.Handle(teacher, "start", nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15 * time.Second)
	v := in.View(teacher).(view)
	if v.Mode != ModeStopwatch || !v.Running || v.ElapsedMs != 45000 || v.StartedAt != time.Unix(1000+3600, 0).UnixMilli() {
		t.Fatalf("Stoppuhr: %+v", v)
	}
	if err := in.Handle(teacher, "reset", nil); err != nil {
		t.Fatal(err)
	}
	if v := in.View(teacher).(view); v.Running || v.ElapsedMs != 0 {
		t.Fatalf("nach reset: %+v", v)
	}
}

func TestUntil(t *testing.T) {
	now := time.Unix(1000, 0)
	in := Tool{Now: func() time.Time { return now }}.New()
	at := now.Add(10 * time.Minute).UnixMilli()
	data, _ := json.Marshal(map[string]any{"at": at, "label": "Pause"})
	if err := in.Handle(teacher, "until", data); err != nil {
		t.Fatal(err)
	}
	now = now.Add(4 * time.Minute)
	v := in.View(teacher).(view)
	if v.Mode != ModeUntil || v.TargetAt != at || v.RemainingMs != 6*60000 || v.Label != "Pause" {
		t.Fatalf("bis Uhrzeit: %+v", v)
	}
	past, _ := json.Marshal(map[string]any{"at": now.Add(-time.Minute).UnixMilli()})
	if err := in.Handle(teacher, "until", past); err == nil {
		t.Fatal("Zeitpunkt in der Vergangenheit sollte abgelehnt werden")
	}
}

func TestUntilLabelAendern(t *testing.T) {
	now := time.Unix(1000, 0)
	in := Tool{Now: func() time.Time { return now }}.New()
	if err := in.Handle(teacher, "label", json.RawMessage(`{"label":"Pause"}`)); err == nil {
		t.Fatal("ohne Uhrzeit sollte die Beschriftung abgelehnt werden")
	}
	at := now.Add(10 * time.Minute).UnixMilli()
	data, _ := json.Marshal(map[string]any{"at": at, "label": "Pause"})
	if err := in.Handle(teacher, "until", data); err != nil {
		t.Fatal(err)
	}
	if err := in.Handle(teacher, "label", json.RawMessage(`{"label":"  Abgabe der Aufgabe  "}`)); err != nil {
		t.Fatal(err)
	}
	v := in.View(teacher).(view)
	if v.Label != "Abgabe der Aufgabe" || v.TargetAt != at || !v.Running {
		t.Fatalf("nach Beschriftung ändern: %+v", v)
	}
	if err := in.Handle(teacher, "label", json.RawMessage(`{"label":""}`)); err != nil {
		t.Fatal(err)
	}
	if v := in.View(teacher).(view); v.Label != "" || v.TargetAt != at {
		t.Fatalf("Beschriftung leeren: %+v", v)
	}
	long, _ := json.Marshal(map[string]any{"label": strings.Repeat("x", MaxLabel+1)})
	if err := in.Handle(teacher, "label", long); err == nil {
		t.Fatal("zu lange Beschriftung sollte abgelehnt werden")
	}
}

func TestOptions(t *testing.T) {
	in := Tool{}.New()
	if err := in.Handle(teacher, "options", json.RawMessage(`{"style":"balken","sound":false}`)); err != nil {
		t.Fatal(err)
	}
	if v := in.View(teacher).(view); v.Style != "balken" || v.Sound {
		t.Fatalf("Optionen: %+v", v)
	}
	if err := in.Handle(teacher, "options", json.RawMessage(`{"style":"spirale"}`)); err == nil {
		t.Fatal("unbekannte Darstellung sollte abgelehnt werden")
	}
	if err := in.Handle(teacher, "mode", json.RawMessage(`{"mode":"sanduhr"}`)); err == nil {
		t.Fatal("unbekannte Art sollte abgelehnt werden")
	}
}
