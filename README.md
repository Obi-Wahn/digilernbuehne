# DigiLernbühne

Eine digitale Tafel für den Unterricht, mit Werkzeugen für Unterricht und Classroom-Management.

- **Offline:** läuft komplett im Schulnetz, ohne Internet, ohne Cloud, ohne CDNs oder externe Schriften.
- **Datensparsam:** keine Konten für Schüler, kein Tracking. Schülernamen liegen nur im Arbeitsspeicher und verschwinden, sobald jemand den Raum verlässt.
- **Eine Datei:** der Server ist ein einzelnes Programm für Windows, Linux, macOS und den Raspberry Pi. Alle Geräte greifen nur per Browser zu.

## Drei Ansichten

| Ansicht | Adresse | Zweck |
|---|---|---|
| Tafel | `/tafel` | Großanzeige im Klassenraum. Zeigt Datum, Uhrzeit und einen Anzeigecode, bis die Lehrkraft ihr eine Tafel schickt. Dann Raumcode und QR-Code und nur das, was die Lehrkraft freigibt. |
| Lehrkraft | `/lehrkraft` | Steuerung aller Werkzeuge, mit PIN geschützt. Legt neue Tafeln an und schickt sie auf eine wartende Anzeige. |
| Schüler | `/schueler` | Beitritt per Raumcode oder QR-Code mit frei gewähltem Namen oder Kürzel. |

## Starten

```sh
go run .
```

Beim ersten Start wird eine sechsstellige PIN für die Lehrkraft erzeugt und angezeigt. Danach im Browser öffnen:

1. Auf dem Tafelrechner `http://<server>:8080/tafel` öffnen. Die Anzeige zeigt Datum, Uhrzeit und einen dreistelligen Anzeigecode.
2. Auf dem Gerät der Lehrkraft `http://<server>:8080/lehrkraft` öffnen, die PIN eingeben und „Neue Tafel auf Anzeige …“ wählen. Die Tafel erscheint sofort auf der Anzeige. Mit „Tafel beenden“ kehrt die Anzeige zu Datum und Uhrzeit zurück.
3. Schüler scannen den QR-Code oder öffnen `/schueler` und geben den Raumcode ein.

Eine Tafel lässt sich auch ohne wartende Anzeige anlegen. Auf dem Tafelrechner öffnet man dann den angezeigten Link (`/tafel?raum=CODE`) oder gibt den Raumcode ein und klickt „Übernehmen“.

### Optionen

| Option | Standard | Bedeutung |
|---|---|---|
| `-addr` | `:8080` | Adresse und Port |
| `-daten` | `daten` | Ordner für die lokale SQLite-Datenbank |
| `-url` | automatisch | Adresse für QR-Code und Beitrittslink, z. B. `http://tafel.local:8080` |
| `-pin <PIN>` | | PIN der Lehrkraft setzen und beenden |
| `-neue-pin` | | neue Zufalls-PIN erzeugen, anzeigen und beenden |

## Bauen

Es wird nur Go benötigt (Version siehe `go.mod`). Es gibt kein cgo und keinen Frontend-Build. Die Weboberfläche wird in die Programmdatei eingebettet.

```sh
go build -o digilernbuehne .                                   # für das eigene System
GOOS=linux GOARCH=arm64 go build -o digilernbuehne-pi .         # Raspberry Pi (64 Bit)
GOOS=linux GOARCH=arm GOARM=7 go build -o digilernbuehne-pi32 . # Raspberry Pi (32 Bit)
GOOS=windows GOARCH=amd64 go build -o digilernbuehne.exe .
GOOS=darwin GOARCH=arm64 go build -o digilernbuehne-mac .
```

Die GitHub-Action baut diese Varianten bei jedem Push automatisch.

## Tests

```sh
go test ./...
```

## Werkzeuge

| Werkzeug | Tafel | Lehrkraft | Schüler |
|---|---|---|---|
| Timer | Countdown, Stoppuhr oder „bis Uhrzeit“ als Kreis oder Balken, Gong am Ende | Art wählen, einstellen, starten, pausieren, Gong an/aus | dieselbe Anzeige |
| Meldungen | nur Anzahlen „fertig“ und „Hilfe“ | Liste mit Namen, abhaken | „Ich bin fertig“ oder „Ich brauche Hilfe“ |
| Zufallsauswahl | gezogener Name, kurz spannend aufgedeckt | ziehen, „jeder nur einmal pro Runde“, Verlauf | nur „Du bist dran!“ |
| Gruppen bilden | alle Gruppen mit Farbe und Nummer | nach Anzahl oder Größe bilden, neu mischen, Nachzügler verteilen | nur die eigene Gruppe |
| Arbeitsform und Ampel | Symbol für Still-, Partner-, Gruppenarbeit oder Gespräch und eine Ampel (Ruhe, Flüstern, Sprechen) | umschalten | dieselbe Anzeige |
| Uhr und Ablauf | analoge/digitale Uhr, Tagesablauf mit laufendem Abschnitt | Ablauf als Text eingeben | dieselbe Anzeige |
| Würfel | 1 bis 6 Würfel mit Animation und Summe | würfeln, Anzahl wählen | dieselbe Anzeige |
| Aufgabe | Überschrift und Aufgabentext in drei Schriftgrößen | Text eingeben, für Schüler freigeben | Aufgabe, wenn freigegeben |

Zufallsauswahl und Gruppen nutzen nur die Namen der gerade verbundenen Schüler. Es gibt keine gespeicherte Namensliste. Wer den Raum verlässt, verschwindet auch aus Gruppen und Verlauf. Alle Symbole sind selbst als SVG gezeichnet, der Gong wird im Browser erzeugt. Browser spielen Töne meist erst ab, wenn einmal auf die Tafel geklickt wurde (z. B. auf „Vollbild“).

Wie ein neues Werkzeug hinzukommt, steht in [docs/ARCHITEKTUR.md](docs/ARCHITEKTUR.md).

## Lizenz

MIT, siehe [LICENSE](LICENSE).
