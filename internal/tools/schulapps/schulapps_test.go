package schulapps

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/tools"
)

type memSettings map[string]string

func (m memSettings) Setting(k string) (string, error) { return m[k], nil }
func (m memSettings) SetSetting(k, v string) error     { m[k] = v; return nil }

func TestNormalizeAddress(t *testing.T) {
	cases := map[string]string{
		"":                             "",
		"zentrale.local":               "http://zentrale.local:8000",
		"Zentrale.Local:8123":          "http://zentrale.local:8123",
		"192.0.2.10":                   "http://192.0.2.10:8000",
		"http://192.0.2.10:8000/":      "http://192.0.2.10:8000",
		"http://192.0.2.10/verwaltung": "http://192.0.2.10:8000",
		"https://zentrale.example":     "https://zentrale.example",
		"[2001:db8::1]":                "http://[2001:db8::1]:8000",
	}
	for in, want := range cases {
		got, err := NormalizeAddress(in)
		if err != nil || got != want {
			t.Errorf("NormalizeAddress(%q) = %q, %v; erwartet %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"ftp://x", "http://a:b@x", "a b", "http://"} {
		if _, err := NormalizeAddress(bad); err == nil {
			t.Errorf("NormalizeAddress(%q) sollte fehlschlagen", bad)
		}
	}
}

// zentrale simuliert die Startseiten-Schnittstelle der Zentrale.
func zentrale(t *testing.T, antwort func(r *http.Request) any) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/startseite" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(antwort(r))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestLoad(t *testing.T) {
	s := zentrale(t, func(r *http.Request) any {
		host := strings.Split(r.Host, ":")[0]
		return map[string]any{
			"name":    "Schulapp-Zentrale",
			"adresse": "http://192.0.2.7:8000/",
			"apps": []map[string]any{
				{"id": "netz", "name": "Netz\nWerk", "symbol": "🌐", "beschreibung": "Netze bauen", "url": "http://" + host + ":8300/", "bereit": true},
				{"id": "maus", "name": "Maus", "symbol": "🖱️", "url": "/apps/maus/index.html", "bereit": true},
				{"id": "boese", "name": "Böse", "url": "javascript:alert(1)"},
				{"id": "lang", "name": "Lang", "symbol": strings.Repeat("x", 30), "url": "https://example.org", "bereit": false},
			},
		}
	})
	q := NewQuelle(nil)
	addr := strings.Replace(s.URL, "127.0.0.1", "localhost", 1)
	apps, name, err := q.load(context.Background(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if name != "Schulapp-Zentrale" || len(apps) != 3 {
		t.Fatalf("name %q, apps %+v", name, apps)
	}
	// Die Zentrale ist als localhost eingetragen: Apps bekommen die
	// Schulnetz-Adresse, die die Zentrale meldet.
	if apps[0].URL != "http://192.0.2.7:8300/" || apps[0].Name != "Netz Werk" || apps[0].Symbol != "🌐" || !apps[0].Ready {
		t.Errorf("App 1: %+v", apps[0])
	}
	port := s.URL[strings.LastIndex(s.URL, ":")+1:]
	if apps[1].URL != "http://192.0.2.7:"+port+"/apps/maus/index.html" {
		t.Errorf("App 2: %+v", apps[1])
	}
	if apps[2].Symbol != "" || apps[2].URL != "https://example.org" || apps[2].Ready {
		t.Errorf("App 3: %+v", apps[2])
	}
}

func TestLoadErrors(t *testing.T) {
	q := NewQuelle(nil)
	if _, _, err := q.load(context.Background(), "http://127.0.0.1:1"); err == nil {
		t.Error("nicht erreichbare Zentrale sollte einen Fehler geben")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html>keine Zentrale</html>"))
	}))
	defer s.Close()
	if _, _, err := q.load(context.Background(), s.URL); err == nil {
		t.Error("fremder Server sollte einen Fehler geben")
	}
}

func TestToolViewsAndRefresh(t *testing.T) {
	bereit := true
	s := zentrale(t, func(*http.Request) any {
		return map[string]any{"name": "Z", "apps": []map[string]any{
			{"id": "a", "name": "A", "symbol": "A", "url": "http://192.0.2.1:8100/", "bereit": bereit},
			{"id": "b", "name": "B", "url": "http://192.0.2.1:8200/", "bereit": true},
		}}
	})
	settings := memSettings{}
	q := NewQuelle(settings)
	changed := make(chan struct{}, 10)
	q.OnChange(func() { changed <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go q.Run(ctx, nil)

	in := Tool{Quelle: q}.New()
	teacher := tools.Actor{Role: tools.RoleTeacher}
	student := tools.Actor{Role: tools.RoleStudent, ClientID: "s"}
	if err := in.Handle(student, "address", json.RawMessage(`{"address":"x"}`)); err != tools.ErrForbidden {
		t.Fatalf("Schüler dürfen nichts einstellen: %v", err)
	}
	data, _ := json.Marshal(map[string]string{"address": s.URL})
	if err := in.Handle(teacher, "address", data); err != nil {
		t.Fatal(err)
	}
	if settings[SettingKey] != s.URL {
		t.Errorf("Adresse nicht gespeichert: %q", settings[SettingKey])
	}
	wait := func() {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			if apps, st := q.Snapshot(); st.OK && len(apps) == 2 {
				return
			}
			select {
			case <-changed:
			case <-deadline:
				t.Fatal("Liste kam nicht an")
			}
		}
	}
	wait()

	if err := in.Handle(teacher, "visible", json.RawMessage(`{"id":"b","on":false}`)); err != nil {
		t.Fatal(err)
	}
	sv := in.View(student).(map[string]any)
	if apps := sv["apps"].([]App); len(apps) != 1 || apps[0].ID != "a" {
		t.Errorf("Schüler sehen ausgeblendete App: %+v", sv["apps"])
	}
	tv := in.View(teacher).(map[string]any)
	if b, _ := json.Marshal(tv); !strings.Contains(string(b), `"visible":false`) {
		t.Errorf("Lehrkraft sieht Ausblendung nicht: %s", b)
	}

	// Eine zweite Quelle liest die gespeicherte Adresse.
	if q2 := NewQuelle(settings); q2.status.Address != s.URL {
		t.Errorf("gespeicherte Adresse nicht gelesen: %q", q2.status.Address)
	}
	// Leere Adresse schaltet ab.
	in.Handle(teacher, "address", json.RawMessage(`{"address":""}`))
	if apps, st := q.Snapshot(); len(apps) != 0 || st.Address != "" {
		t.Errorf("nach Abschalten: %+v %+v", apps, st)
	}
}

func TestCheck(t *testing.T) {
	q := NewQuelle(nil)
	if st, _ := q.Check(); st.Loading || len(q.wake) != 0 {
		t.Fatal("ohne Adresse wird nichts abgerufen")
	}
	q.address = "http://zentrale.example:8000"
	q.set(q.address, []App{{ID: "a"}}, Status{OK: true})
	if st, n := q.Check(); !st.OK || n != 1 || len(q.wake) != 0 {
		t.Fatalf("frisches Ergebnis: %+v, %d Apps", st, n)
	}
	// Veraltet: neu abrufen, aber nicht bei jeder Nachfrage.
	q.checked = time.Now().Add(-time.Hour)
	if st, _ := q.Check(); !st.Loading || st.OK || len(q.wake) != 1 {
		t.Fatalf("veraltetes Ergebnis: %+v", st)
	}
	<-q.wake
	if st, _ := q.Check(); !st.Loading || len(q.wake) != 0 {
		t.Fatalf("Abruf läuft schon: %+v", st)
	}
}
