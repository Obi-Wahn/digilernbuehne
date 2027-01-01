// DigiLernbühne: digitale Tafel mit Werkzeugen für Unterricht und
// Classroom-Management. Läuft offline im Schulnetz auf Windows, Linux,
// macOS und dem Raspberry Pi.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/obi-wahn/digilernbuehne/internal/room"
	"github.com/obi-wahn/digilernbuehne/internal/server"
	"github.com/obi-wahn/digilernbuehne/internal/store"
	"github.com/obi-wahn/digilernbuehne/internal/tools"
	"github.com/obi-wahn/digilernbuehne/internal/tools/abstimmung"
	"github.com/obi-wahn/digilernbuehne/internal/tools/arbeitsform"
	"github.com/obi-wahn/digilernbuehne/internal/tools/aufgabe"
	"github.com/obi-wahn/digilernbuehne/internal/tools/beitreten"
	"github.com/obi-wahn/digilernbuehne/internal/tools/bild"
	"github.com/obi-wahn/digilernbuehne/internal/tools/gruppen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/links"
	"github.com/obi-wahn/digilernbuehne/internal/tools/meldungen"
	"github.com/obi-wahn/digilernbuehne/internal/tools/nachricht"
	"github.com/obi-wahn/digilernbuehne/internal/tools/schulapps"
	"github.com/obi-wahn/digilernbuehne/internal/tools/sitzplan"
	"github.com/obi-wahn/digilernbuehne/internal/tools/timer"
	"github.com/obi-wahn/digilernbuehne/internal/tools/uhr"
	"github.com/obi-wahn/digilernbuehne/internal/tools/whiteboard"
	"github.com/obi-wahn/digilernbuehne/internal/tools/wortwolke"
	"github.com/obi-wahn/digilernbuehne/internal/tools/wuerfel"
	"github.com/obi-wahn/digilernbuehne/internal/tools/zufall"
	"github.com/obi-wahn/digilernbuehne/web"
)

// version wird beim Bauen mit -ldflags "-X main.version=…" gesetzt.
var version = "dev"

// registry enthält alle Werkzeuge. Neue Werkzeuge hier eintragen.
// apps liefert die Schul-Apps der Zentrale.
func registry(apps *schulapps.Quelle) *tools.Registry {
	return tools.NewRegistry(
		timer.Tool{},
		meldungen.Tool{},
		nachricht.Tool{},
		zufall.Tool{},
		gruppen.Tool{},
		sitzplan.Tool{},
		arbeitsform.Tool{},
		uhr.Tool{},
		wuerfel.Tool{},
		aufgabe.Tool{},
		beitreten.Tool{},
		links.Tool{},
		abstimmung.Tool{},
		wortwolke.Tool{},
		bild.Tool{},
		schulapps.Tool{Quelle: apps},
		whiteboard.Tool{},
	)
}

func main() {
	addr := flag.String("addr", ":8080", "Adresse und Port, auf dem der Server lauscht")
	dataDir := flag.String("daten", "daten", "Ordner für die lokale Datenbank")
	publicURL := flag.String("url", "", "öffentliche Adresse für QR-Code und Beitrittslink, z. B. http://tafel.local:8080")
	var sp speicher
	flag.IntVar(&sp.tafel, "speicher-tafel", room.DefaultRoomStorage>>20, "höchstens so viele MB an Bildern und Dateien pro Tafel")
	flag.IntVar(&sp.gesamt, "speicher-gesamt", room.DefaultTotalStorage>>20, "höchstens so viele MB an Bildern und Dateien für alle Tafeln zusammen (liegen im Arbeitsspeicher)")
	var gr grenzen
	flag.IntVar(&gr.schueler, "max-schueler", room.DefaultMaxStudents, "höchstens so viele Schüler pro Tafel")
	flag.IntVar(&gr.tafeln, "max-tafeln", room.DefaultMaxRooms, "höchstens so viele Tafeln gleichzeitig")
	flag.IntVar(&gr.verbindungen, "max-verbindungen", server.DefaultMaxConns, "höchstens so viele verbundene Geräte gleichzeitig, von einer Adresse höchstens die Hälfte")
	var pb pinBefehl
	flag.StringVar(&pb.setzen, "pin", "", "PIN der Lehrkraft setzen (4 bis 64 Zeichen) und beenden")
	flag.BoolVar(&pb.stdin, "pin-stdin", false, "PIN der Lehrkraft aus der ersten Zeile der Standardeingabe lesen, setzen und beenden")
	flag.BoolVar(&pb.neu, "neue-pin", false, "neue Zufalls-PIN erzeugen, anzeigen und beenden")
	flag.BoolVar(&pb.status, "pin-status", false, "anzeigen, ob eine PIN gesetzt ist, und beenden")
	flag.BoolVar(&pb.json, "json", false, "Ergebnis der PIN-Befehle als JSON ausgeben")
	showVersion := flag.Bool("version", false, "Version anzeigen")
	flag.Parse()

	if *showVersion {
		fmt.Println("DigiLernbühne", version)
		return
	}
	// PIN-Befehle laufen auch, während der Server läuft, und wirken sofort.
	if pb.aktiv() {
		os.Exit(pinAusfuehren(pb, *dataDir, os.Stdin, os.Stdout, os.Stderr))
	}
	if sp.tafel < 1 || sp.gesamt < 1 {
		fmt.Fprintln(os.Stderr, "-speicher-tafel und -speicher-gesamt müssen mindestens 1 (MB) sein")
		os.Exit(2)
	}
	if gr.schueler < 1 || gr.tafeln < 1 || gr.verbindungen < 1 {
		fmt.Fprintln(os.Stderr, "-max-schueler, -max-tafeln und -max-verbindungen müssen mindestens 1 sein")
		os.Exit(2)
	}
	if err := run(*addr, *dataDir, *publicURL, sp, gr); err != nil {
		log.Fatal(err)
	}
}

// speicher sind die Speichergrenzen für Dateien in MB.
type speicher struct{ tafel, gesamt int }

// grenzen sind die Höchstzahlen zum Schutz vor Überlastung.
type grenzen struct{ schueler, tafeln, verbindungen int }

func run(addr, dataDir, publicURL string, sp speicher, gr grenzen) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("Datenordner anlegen: %w", err)
	}
	st, err := store.Open(filepath.Join(dataDir, dbDateiname))
	if err != nil {
		return err
	}
	defer st.Close()

	auth := server.NewAuth(st)
	if ok, err := auth.HasPIN(); err != nil {
		return err
	} else if !ok {
		pin := server.RandomPIN()
		if err := auth.SetPIN(pin); err != nil {
			return err
		}
		fmt.Println("Erster Start: Die PIN für die Lehrkraft lautet", pin)
		fmt.Println("Ändern mit: digilernbuehne -pin <neue PIN>")
	}

	apps := schulapps.NewQuelle(st)
	hub := room.NewHub(registry(apps))
	hub.SetStorageLimits(sp.tafel<<20, sp.gesamt<<20)
	hub.SetLimits(gr.schueler, gr.tafeln)
	apps.OnChange(func() { hub.RefreshTool(schulapps.ID) })
	// Läuft die DigiLernbühne über die Schulapp-Zentrale, gibt die ihr ein
	// Geheimnis für die Einmal-Schlüssel mit. Ohne bleibt alles wie immer.
	zentraleGeheimnis := server.ZentraleGeheimnis()
	srv := server.New(server.Config{PublicURL: publicURL, MaxConns: gr.verbindungen, Version: version, Apps: apps,
		ZentraleSchluessel: zentraleGeheimnis}, hub, auth, web.Static())
	if len(zentraleGeheimnis) >= 32 {
		log.Printf("Anmeldung über die Schulapp-Zentrale ist an.")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go srv.Housekeeping(ctx)
	go apps.Run(ctx, func() bool { return hub.UsesTool(schulapps.ID) })

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	printAddresses(ln.Addr().(*net.TCPAddr))

	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	if err := hs.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func printAddresses(addr *net.TCPAddr) {
	fmt.Printf("DigiLernbühne %s läuft. Im Browser öffnen:\n", version)
	hosts := []string{addr.IP.String()}
	if addr.IP.IsUnspecified() {
		hosts = append([]string{"localhost"}, server.LANAddresses()...)
	}
	for _, h := range hosts {
		base := fmt.Sprintf("http://%s", net.JoinHostPort(h, fmt.Sprint(addr.Port)))
		fmt.Printf("  %s/tafel      (Tafel)\n  %s/lehrkraft  (Lehrkraft)\n  %s/schueler   (Schüler)\n", base, base, base)
	}
}
