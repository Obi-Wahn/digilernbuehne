# DigiLernbühne

Eine digitale Tafel für den Unterricht, mit Werkzeugen für Unterricht und Classroom-Management.

- **Offline:** läuft komplett im Schulnetz, ohne Internet, ohne Cloud, ohne CDNs oder externe Schriften.
- **Datensparsam:** keine Konten für Schüler, kein Tracking. Schülernamen liegen nur im Arbeitsspeicher und verschwinden, sobald jemand den Raum verlässt.
- **Eine Datei:** der Server ist ein einzelnes Programm für Windows, Linux, macOS und den Raspberry Pi. Alle Geräte greifen nur per Browser zu.

## Drei Ansichten

| Ansicht | Adresse | Zweck |
|---|---|---|
| Tafel | `/tafel` | Großanzeige im Klassenraum. Zeigt Datum, Uhrzeit und einen Anzeigecode, bis die Lehrkraft ihr eine Tafel schickt. Solange keine Werkzeuge auf der Tafel liegen, zeigt sie Uhrzeit, Datum, Raumcode und QR-Code, sonst nur das, was die Lehrkraft freigibt. |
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

Vor dem ersten Bauen einmal PDF.js holen (braucht Internet, nur beim Bauen, nicht im Betrieb):

```sh
go generate ./web   # lädt PDF.js in fester Version, prüft die Prüfsumme, legt es unter web/static/vendor ab
```

PDF.js (Mozilla, Apache-2.0) wandelt im Werkzeug „Bild“ PDFs in Seitenbilder um. Es wird nicht im Repository mitgeliefert. Ohne diesen Schritt läuft alles andere, nur PDFs lassen sich dann nicht zeigen.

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
| Uhr | analoge oder digitale Uhr mit Datum | analog an/aus | dieselbe Anzeige |
| Würfel | 1 bis 6 Würfel mit Animation und Summe | würfeln, Anzahl wählen | dieselbe Anzeige |
| Aufgabe | Überschrift und Schritte mit bis zu drei Ebenen (1. / 1.1, 1. / a) / i) oder Punkte) oder freier Text, in drei Schriftgrößen; beim Durchgehen ist der aktuelle Schritt hervorgehoben, erledigte haben einen Haken; bei angehängten Dateien ein Hinweis | eine Zeile pro Schritt, Tab rückt ein; Schritte durchgehen (weiter, zurück, anklicken); für Schüler freigeben; Dateien anhängen | Aufgabe, wenn freigegeben; angehängte Dateien zum Herunterladen (auch ohne Freigabe des Textes) |
| Beitreten (QR-Code) | QR-Code zum Beitreten, darunter (in breiten Kacheln daneben) Adresse des Servers und Raumcode; wächst mit der Kachel | Adresse und Raumcode einzeln ein- oder ausblenden | – (Schüler sind schon im Raum) |
| Links | Links als Liste, mit QR-Code je Link oder ein Link groß mit QR-Code | Links eintragen (ohne Protokoll wird `https://` ergänzt, `http://` nur wenn angegeben), sortieren, bearbeiten, einzeln aus- und einblenden | Knöpfe zum Antippen, öffnen im neuen Tab |
| Abstimmung | Frage mit Antworten (A, B, C …); das Ergebnis als Balken mit Anzahl und Prozent erst, wenn die Lehrkraft es zeigt oder die Abstimmung beendet | Frage und 2 bis 8 Antworten eingeben (Vorlagen wie Ja/Nein, A bis D, Schulnoten), live mitzählen, beenden, wieder öffnen, neue Runde | Antwort antippen, ändern oder zurücknehmen; nach Freigabe das Ergebnis mit eigener Antwort markiert |
| Bild | ein Bild (PNG, JPEG, WebP) oder eine PDF-Seite randlos in der Kachel, ganz oder die Kachel füllend; ist das Original-PDF verteilt, ein kleiner Hinweis „Datei auf euren Geräten“ | bis zu 30 Bilder hochladen (Knopf, Hineinziehen oder Strg+V), eins zeigen, blättern, löschen; Kachel ans Bild anpassen; PDF: Seiten wählen, die als Bilder hochgeladen werden, auf Wunsch das Original-PDF zusätzlich verteilen | das gezeigte Bild, antippen öffnet es groß; Knopf zum Herunterladen des Original-PDFs |
| Dateien | nur ein Hinweis, welche Dateien auf den Schülergeräten bereitstehen, plus ein kurzer Text der Lehrkraft | bis zu 10 Dateien (PDF, Bilder, Word, Excel, PowerPoint, LibreOffice, Text, je bis 20 MB) hochladen, umbenennen, entfernen; Hinweis eintragen | Knöpfe zum Herunterladen |
| Wortwolke | nur freigegebene Wörter als Wolke, häufige Wörter größer; füllt die Kachel | Frage oder Impuls, Wörter pro Gerät (1, 3, 5, 10, beliebig), Wörter freigeben oder ablehnen, einzeln wieder von der Tafel nehmen | Wörter schicken und sehen, ob sie freigegeben sind |
| Schul-Apps | die Apps der Schulapp-Zentrale als Kacheln mit Symbol und Namen; ein Tipp öffnet die App in einem neuen Tab; füllt die Kachel | Adresse der Zentrale eintragen (gilt für alle Tafeln, ohne Angabe `http://` und Port 8000), einzelne Apps ausblenden, nur Symbole zeigen | dieselben Kacheln zum Antippen |

Zufallsauswahl und Gruppen nutzen nur die Namen der gerade verbundenen Schüler. Es gibt keine gespeicherte Namensliste. Wer den Raum verlässt, verschwindet auch aus Gruppen und Verlauf. Alle Symbole sind selbst als SVG gezeichnet, der Gong wird im Browser erzeugt. Browser spielen Töne meist erst ab, wenn einmal auf die Tafel geklickt wurde (z. B. auf „Vollbild“).

Abstimmung und Wortwolke sind anonym: Niemand sieht, wer wie abgestimmt oder welches Wort geschickt hat, auch die Lehrkraft nicht. Der Server merkt sich nur im Arbeitsspeicher, welches Gerät (zufällige Kennung, kein Name) schon abgestimmt bzw. wie viele Wörter geschickt hat. Verlässt ein Schüler den Raum, bleibt seine Stimme in der Zählung, die Zuordnung zum Gerät wird gelöscht.

Bilder und verteilte Dateien liegen nur im Arbeitsspeicher und sind mit „Tafel beenden“ gelöscht. Beim Hochladen entfernt der Server Metadaten: bei Bildern Aufnahmeort, Kameradaten und Kommentare, bei PDFs Autor, Titel, Programm und XMP-Daten, bei Word, Excel und PowerPoint die Dokumenteigenschaften (Autor, Firma, letzte Bearbeitung), bei LibreOffice die Metadaten und Druckerangaben. Geschützte PDFs bleiben unverändert; die Lehrkraft sieht das an der Datei. PDF-Seiten werden im Browser der Lehrkraft zu Bildern umgewandelt und enthalten keine Angaben aus dem PDF. Die Tafel zeigt von verteilten Dateien nur die Namen.

Wie ein neues Werkzeug hinzukommt, steht in [docs/ARCHITEKTUR.md](docs/ARCHITEKTUR.md).

## Lizenz

MIT, siehe [LICENSE](LICENSE).
