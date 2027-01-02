package timer

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

func neuerTimer(t *testing.T) (in *instance, now *time.Time, must func(action, data string)) {
	jetzt := time.Unix(1000, 0)
	in = Tool{Now: func() time.Time { return jetzt }}.New().(*instance)
	return in, &jetzt, func(action, data string) {
		t.Helper()
		if err := in.Handle(teacher, action, json.RawMessage(data)); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
}

const mitBundC = `{"times":[{"on":true,"minutes":15},{"on":true,"minutes":30}]}`

func TestWeitereZeiten(t *testing.T) {
	in, now, must := neuerTimer(t)
	rest := func() time.Duration { return time.Duration(in.View(teacher).(view).RemainingMs) * time.Millisecond }

	must("set", `{"seconds":2700}`)
	must("extra", mitBundC)
	must("start", "")
	// Zeit A ist seit fünf Minuten um, die anderen laufen. Die Pause hält sie an.
	*now = now.Add(50 * time.Minute)
	if rest() != -5*time.Minute {
		t.Fatal(rest())
	}
	must("pause", "")
	*now = now.Add(time.Hour)
	if rest() != -5*time.Minute {
		t.Fatal("Pause hält die weiteren Zeiten nicht an:", rest())
	}
	must("start", "")
	if v := in.View(teacher).(view); !v.Running || rest() != -5*time.Minute {
		t.Fatalf("Weiter beginnt von vorn: %+v", v)
	}
	// Die Verlängerung lässt sich im Lauf ändern, der Lauf bleibt.
	ende := in.endsAt
	must("extra", `{"times":[{"on":true,"minutes":20},{"on":false,"minutes":30}]}`)
	if !in.running || in.endsAt != ende {
		t.Fatal("Ändern stört den Lauf")
	}
	// Ganz abgelaufen: Start beginnt wieder mit der vollen Zeit.
	*now = now.Add(time.Hour)
	must("pause", "")
	if rest() != -20*time.Minute {
		t.Fatal(rest())
	}
	must("start", "")
	if rest() != 45*time.Minute {
		t.Fatal(rest())
	}
}

func TestWeitereZeitenAnsicht(t *testing.T) {
	in, _, must := neuerTimer(t)
	tafel := tools.Actor{Role: tools.RoleBoard}
	if v := in.View(tafel).(view); v.Extra != nil {
		t.Fatal("ohne weitere Zeiten sieht die Tafel nichts davon:", v.Extra)
	}
	must("extra", `{"times":[{"on":true,"minutes":10},{"on":false,"minutes":25}]}`)
	if v := in.View(tafel).(view); len(v.Extra) != 2 || v.Extra[0].Minutes != 10 || v.Extra[1].Minutes != 0 {
		t.Fatal(v.Extra)
	}
	if v := in.View(teacher).(view); v.Extra[1].Minutes != 25 {
		t.Fatal(v.Extra)
	}
	must("mode", `{"mode":"stoppuhr"}`)
	if v := in.View(tafel).(view); v.Extra != nil {
		t.Fatal("nur der Countdown hat weitere Zeiten")
	}
	for _, d := range []string{`{"times":[]}`, `{"times":[{"on":true,"minutes":0},{"minutes":5}]}`, `{"times":[{"on":true,"minutes":241},{"minutes":5}]}`, `kaputt`} {
		if in.Handle(teacher, "extra", json.RawMessage(d)) == nil {
			t.Errorf("%s sollte abgelehnt werden", d)
		}
	}
	if in.Handle(tools.Actor{Role: tools.RoleStudent}, "extra", json.RawMessage(mitBundC)) != tools.ErrForbidden {
		t.Error("Schüler dürfen die Zeiten nicht ändern")
	}
}

func TestWeitereZeitenBeimPhasenwechsel(t *testing.T) {
	in, _, must := neuerTimer(t)
	must("start", "")
	in.Rest()
	if in.running {
		t.Fatal("ein einfacher Countdown hält an")
	}
	must("extra", mitBundC)
	must("start", "")
	in.Rest()
	if !in.running {
		t.Fatal("mit weiteren Zeiten läuft er weiter")
	}
}

func TestWeitereZeitenInVorlage(t *testing.T) {
	in, _, must := neuerTimer(t)
	if b, _ := json.Marshal(in.Template()); string(b) != `{"mode":"countdown","seconds":300,"style":"kreis","sound":true}` {
		t.Fatalf("%s", b)
	}
	must("extra", mitBundC)
	b, _ := json.Marshal(in.Template())
	neu, _, _ := neuerTimer(t)
	if err := neu.ApplyTemplate(b); err != nil || neu.extra != in.extra || neu.running {
		t.Fatal(err, neu.extra)
	}
}
