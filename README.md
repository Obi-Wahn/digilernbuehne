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
| `-pin-stdin` | | PIN aus der ersten Zeile der Standardeingabe lesen, setzen und beenden |
| `-neue-pin` | | neue Zufalls-PIN erzeugen, anzeigen und beenden |
| `-pin-status` | | anzeigen, ob eine PIN gesetzt ist, und beenden |
| `-json` | | Ergebnis der PIN-Befehle als JSON ausgeben |

## PIN verwalten

PIN vergessen? Auf dem Rechner, auf dem der Server läuft, mit demselben Datenordner eine neue PIN setzen:

```sh
digilernbuehne -daten <Datenordner> -neue-pin       # neue Zufalls-PIN, wird angezeigt
digilernbuehne -daten <Datenordner> -pin 4711       # eigene PIN (4 bis 64 Zeichen)
echo 4711 | digilernbuehne -daten <Datenordner> -pin-stdin   # dasselbe, PIN nicht in der Prozessliste
digilernbuehne -daten <Datenordner> -pin-status     # ist schon eine PIN gesetzt?
```

Die Befehle dürfen laufen, **während der Server läuft**. Ein Neustart ist nicht nötig:

- Die neue PIN gilt sofort für jede neue Anmeldung, die alte PIN wird abgelehnt.
- Alle bisherigen Anmeldungen der Lehrkraft verfallen. Wer angemeldet war, muss die neue PIN eingeben, sobald die Seite neu lädt oder die Verbindung neu aufbaut.
- Eine bereits offene Lehrkraft-Seite mit stehender Verbindung bleibt bis dahin verbunden. Wer das ausschließen will (z. B. weil die alte PIN bekannt geworden ist), startet den Server einmal neu.

Die PIN lässt sich bewusst **nicht über das Netz** zurücksetzen, sondern nur von jemandem, der auf dem Server-Rechner Zugriff auf den Datenordner hat.

### Für Programme (z. B. eine App-Verwaltung)

Mit `-json` schreibt jeder PIN-Befehl genau eine JSON-Zeile auf stdout:

| Befehl | Ausgabe bei Erfolg |
|---|---|
| `-neue-pin` | `{"ok":true,"action":"new","pin":"042137"}` |
| `-pin` / `-pin-stdin` | `{"ok":true,"action":"set"}` |
| `-pin-status` | `{"ok":true,"action":"status","pin_set":true}` |

Bei einem Fehler: `{"ok":false,"error":"<Text>","error_code":"<Code>"}`.

| Exit-Code | `error_code` | Bedeutung |
|---|---|---|
| 0 | | Erfolg |
| 1 | `storage` | Datenordner oder Datenbank nicht nutzbar |
| 2 | `invalid_pin` | PIN zu kurz oder zu lang (4 bis 64 Zeichen) |
| 2 | `usage` | keine oder mehrere PIN-Befehle auf einmal |

Unbekannte Optionen beendet das Programm ebenfalls mit Exit-Code 2, dann aber ohne JSON (nur Hilfetext auf stderr). `-pin-status` legt keinen Datenordner an. Ohne `-json` gehen Fehlermeldungen auf stderr.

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
| Timer | großer Countdown mit Signalton | einstellen, starten, pausieren | Countdown |
| Meldungen | nur Anzahlen „fertig“ und „Hilfe“ | Liste mit Namen, abhaken | „Ich bin fertig“ oder „Ich brauche Hilfe“ |

Wie ein neues Werkzeug hinzukommt, steht in [docs/ARCHITEKTUR.md](docs/ARCHITEKTUR.md).

## Lizenz

MIT, siehe [LICENSE](LICENSE).
