# Architektur

```
 Tafelrechner        Lehrkraft-Gerät        Schülergeräte
  /tafel              /lehrkraft             /schueler
     │                    │                      │
     └──── WebSocket ─────┼──── WebSocket ───────┘
                          │
              ┌───────────┴───────────┐
              │  digilernbuehne       │   eine Programmdatei
              │  (Pi oder beliebiger  │   Go, ohne cgo
              │   PC im Schulnetz)    │
              │  ├ Räume (RAM)        │
              │  ├ Werkzeuge          │
              │  └ SQLite (Einstellungen)
              └───────────────────────┘
```

## Technikwahl: Go

- **Eine Datei ohne Abhängigkeiten:** Für den Pi und für Schul-IT ist das am einfachsten. Man muss nur kopieren und starten, ohne Node.js oder eine Laufzeitumgebung.
- **Cross-Compiling ohne cgo:** SQLite läuft über den reinen Go-Treiber `modernc.org/sqlite`, deshalb lassen sich alle Plattformen von einem Rechner aus bauen.
- **Wenig Ressourcen:** Ein Pi 3 reicht für mehrere Klassen gleichzeitig.
- Das Frontend ist reines HTML, CSS und JavaScript mit ES-Modulen und braucht weder Build-Schritt noch npm. Es wird mit `go:embed` eingebettet.

## Ordner

| Pfad | Inhalt |
|---|---|
| `main.go` | Start, Optionen, Liste der Werkzeuge |
| `internal/server` | HTTP, Sicherheits-Header, PIN-Anmeldung und Lehrer-Konten, WebSocket, QR-Code |
| `internal/room` | Räume, Freigaben, Verteilung der Zustände je Rolle |
| `internal/tools` | Schnittstelle für Werkzeuge und Registry |
| `internal/tools/<id>` | Server-Teil eines Werkzeugs |
| `internal/mitgeliefert` | mitgelieferte Unterrichtsvorlagen und Beispielverlauf (JSON, ins Programm eingebettet) |
| `internal/demo` | Demo-Tafel: ausgefüllte Phasen und eine erfundene Klasse, die mitmacht |
| `internal/store` | SQLite mit einfachen Migrationen |
| `web/static` | Seiten, CSS, gemeinsame JS-Helfer |
| `web/static/tools/<id>.js` | Browser-Teil eines Werkzeugs |
| `browsertests` | Browser-Tests mit Playwright (nur hier npm, nicht Teil des Programms) |

## Räume und Rollen

Ein *Raum* ist der interne Name für eine laufende Tafel mit allen verbundenen Geräten. In der Oberfläche heißt er immer „Tafel“, nur der Code zum Beitreten heißt „Raumcode“.

- Eine **Tafel** ohne Raum ist eine *wartende Anzeige*: Der Server schickt ihr `{"type":"standby","display":"ABC"}`, sie zeigt Datum, Uhrzeit und den dreistelligen Anzeigecode. Anzeigen leben nur im Arbeitsspeicher; nach dem Neuladen meldet sich die Anzeige mit ihrem bisherigen Code (`display` im Hello) wieder an.
- Die **Lehrkraft** legt eine Tafel an (`POST /api/rooms`) und schickt sie auf eine Anzeige (`GET /api/displays`, `POST /api/displays/{code}` mit `{"room":"…"}`, alles nur mit Token). Die Anzeige erhält dann `welcome` und gehört zum Raum. Sie merkt sich den Raumcode, sodass ein Neuladen denselben Raum behält. Alternativ übernimmt die Tafel einen Raum über `/tafel?raum=CODE` oder die Code-Eingabe.
- Die **Lehrkraft** meldet sich mit PIN an (bcrypt-Hash in SQLite, Sitzungstoken nur im RAM, Sperre nach 5 Fehlversuchen) und wählt einen Raum. Ändert sich die PIN, auch durch einen zweiten Prozess wie `-neue-pin`, verfallen alle Tokens sofort. Offene Lehrkraft-Ansichten trennt der Server dann ebenfalls (`dropRevoked`), nach einem Befehl auf der Kommandozeile innerhalb einer Minute.
- **Lehrer-Konten** sind freiwillig, siehe [unten](#lehrer-konten).
- **Schüler** treten mit Code und Namen bei. Steuerzeichen werden entfernt, der Name wird auf 24 Zeichen gekürzt.
- Räume leben nur im Arbeitsspeicher. Ist ein Raum zwei Stunden lang leer, wird er verworfen.
- „Tafel beenden“ (`DELETE /api/rooms/{code}`, nur mit Token) verwirft den Raum sofort samt Werkzeugdaten. Lehrkraft und Schüler werden getrennt, die Tafel erhält `{"type":"ended"}` und wird wieder zur wartenden Anzeige.

Die Lehrkraft gibt Werkzeuge frei (Werkzeugleiste neben der Bühne, Aktion `show`/`hide`). Tafel und Schüler sehen und bedienen nur freigegebene Werkzeuge. Für jede Rolle berechnet der Server einen eigenen Zustand. Die Tafel bekommt Schülernamen nur von Werkzeugen, deren Zweck das ist (gezogener Name bei der Zufallsauswahl, Gruppenlisten, Sitzplan), und nur solange die Lehrkraft das Werkzeug freigibt. Meldungen zeigt sie zum Beispiel nur als Anzahlen, und Schüler sehen bei der Zufallsauswahl nur, ob sie selbst dran sind.

## Lehrer-Konten

Ohne Konten gilt eine gemeinsame PIN, und alles gehört allen (Besitzer 0). `POST /api/konten/einrichten` legt das Verwaltungskonto an (`internal/store/konten.go`, `internal/server/konten.go`); ab dann meldet man sich mit Name und PIN an.

- **Gespeichert** werden in der Tabelle `konten` Name oder Kürzel, PIN-Hash (bcrypt), Rolle und ob noch die Start-PIN gilt, dazu bei Vorlagen und Verläufen der Besitzer und die Freigabe. Keine E-Mail-Adressen, keine Anmeldezeiten.
- **PIN der Verwaltung:** Ihr Hash bleibt in der Einstellung `teacher_pin_hash`, in der vorher die gemeinsame PIN stand. So wirken `-neue-pin` und die anderen PIN-Befehle unverändert.
- **Start-PIN:** Die Verwaltung vergibt sie beim Anlegen und Zurücksetzen. Mit ihr geht nur `POST /api/konto/pin`, alles andere antwortet mit 403.
- **Tafeln** gehören dem Konto, das sie angelegt hat (`Room.Owner`, nur im RAM). Fremde Tafeln meldet der Server wie unbekannte, auch der Verwaltung (`teamRoom` und `handleWS`). Neue Adressen, die eine Tafel ändern, müssen `teamRoom` benutzen; was nur der Besitzer darf, prüft zusätzlich `ownerOnly`.
- **Team-Teaching** (`internal/room/team.go`, `internal/server/team.go`, `web/static/js/team.js`): Wem die Tafel gehört, der lädt mit `POST /api/rooms/{code}/lehrkraefte` (`{"name":"…"}`, genauer Name) bis zu zwei Lehrkräfte ein. Sie bedienen alles (`MaySteer`), können die Tafel aber nicht beenden und niemanden einladen. `DELETE …/lehrkraefte/{id}` nimmt die Einladung zurück und trennt die Geräte sofort; Eingeladene dürfen damit nur sich selbst abmelden. Einladungen liegen nur im Arbeitsspeicher und enden mit der Tafel oder mit dem Konto. `room.team` im Zustand der Lehrkraft nennt, wer gerade mitsteuert, mit gemeinsamer PIN nur die Zahl der Geräte.
- **Vorlagen und Verläufe:** `store.Collection` arbeitet aus Sicht eines Kontos: eigene und freigegebene lesen, nur eigene ändern. `PUT /api/vorlagen/{id}/geteilt` gibt frei.
- **Verwaltung:** Nur sie erreicht `/api/konten` und ändert die Adresse der Zentrale. Wird ein Konto gelöscht, enden seine Tafeln, private Einträge verschwinden, freigegebene übernimmt die Verwaltung.
- **Fehlversuche** zählen je Adresse und eingegebenem Namen (5), dazu je Adresse über alle Namen (30). Die Antwort verrät nicht, ob es ein Konto gibt.

## Unterrichtsverlauf

Ein Verlauf (`internal/room/verlauf.go`) reiht bis zu 12 Phasen aneinander, jede mit einer eigenen Unterrichtsvorlage.

- **Stand:** Zu jeder Phase gehören eigene Instanzen der Werkzeuge mit `tools.Templater`, dazu gezeigte Werkzeuge, Freigaben, Anordnung und Hintergrund (`stand`). Der Stand der gezeigten Phase steckt im Raum, die anderen ruhen im Arbeitsspeicher. Eine Phase entsteht erst beim ersten Öffnen aus ihrer Vorlage. Werkzeuge ohne `Templater` (Bild, Mitteilung, Meldungen, Gruppen, Sitzplan) gehören der ganzen Tafel.
- **Aussehen:** Hintergrund, Farbschema und Kachelfarben aus einer Vorlage gelten nur auf einer neuen Tafel. Beim Laden in eine laufende Tafel und beim Anhängen einer Phase setzt `withLookLocked` das Aussehen der gezeigten Tafel ein, samt eigenem Bild; es liegt dann nur einmal im Speicher. Ein mitgelieferter Verlauf verhält sich genauso, ein selbst gespeicherter behält das Aussehen seiner Phasen.
- **Ruhen:** Erfüllt ein Werkzeug `tools.Rester`, ruft der Raum beim Verlassen der Phase `Rest()` auf; der Timer hält damit Countdown und Stoppuhr an, außer der Countdown hat weitere Zeiten (Prüfung). `Leave` gilt auch für ruhende Phasen, und ihre Dateien zählen bei den Speichergrenzen mit.
- **Kennung:** Der Zustand nennt in `stands` je Werkzeug die Kennung seines Stands. Ändert sie sich, baut der Browser das Werkzeug neu auf. Aktionen und Uploads schicken sie als `stand` mit. Kommt etwas erst nach dem Wechsel an, trägt der Server es bei der Lehrkraft in der ruhenden Phase nach und verwirft es bei Schülern und Tafel.
- **Vorschau:** `GET /api/rooms/{code}/phasen/{id}` (nur mit Token) liefert, was die Tafel in dieser Phase zeigen würde. Der Raum wechselt dabei nicht, und eine noch nie geöffnete Phase bleibt ungeöffnet. Bilder ruhender Phasen sind nur über ihre zufällige Adresse abrufbar.
- **Aktionen** (nur Lehrkraft, ohne Werkzeug): `phase`, `phaseNew`, `phaseRename`, `phaseMove`, `phaseRemove`, `flowEnd`, `flowBack` und `restore`. `flowEnd` löscht den Verlauf von der Tafel, die gezeigte Phase bleibt stehen. `flowBack` holt ihn 15 Sekunden lang zurück, danach oder sobald etwas Neues geladen wird, sind die anderen Phasen endgültig weg. `restore` tauscht die Tafel mit der, die vor dem letzten Laden einer Vorlage oder eines Verlaufs da war. Wird der Speicher knapp, fällt dieser frühere Stand weg, wenn er Dateien enthält.
- **Speichern:** Vorlagen und Verläufe liegen in den SQLite-Tabellen `vorlagen` und `verlaeufe`, erreichbar über `/api/vorlagen` und `/api/verlaeufe` (nur mit Token). `POST /api/vorlagen/{id}/phase` hängt eine Vorlage als Phase an, `POST /api/rooms` mit `{"verlauf": id}` beginnt gleich mit einem Verlauf. Gespeichert wird nur der Aufbau.
- **Mitgeliefert:** Die Einträge aus `internal/mitgeliefert` haben negative IDs, lassen sich laden und herunterladen, aber nicht ändern oder löschen. Die Dateien haben dasselbe Format wie eine heruntergeladene Vorlage. `order` ordnet sie in Bereich (Reiter) und Gruppe (Zwischenüberschrift) ein; `/api/vorlagen` nennt beides als `bereich` und `gruppe`.

## Demo-Tafel

`POST /api/rooms` mit `{"demo": true}` legt eine Tafel an, die `internal/demo` füllt. Zustand und Raumliste nennen sie mit `demo`, damit alle Ansichten sie kennzeichnen.

- **Phasen:** eine je Vorlage in `ausgefuellt`, eine mit weiteren Werkzeugen und eine mit dem Sitzplan. `inhalt.go` ersetzt einzelne Einstellungen der Vorlagen und spielt danach die passenden Aktionen (Wörter, Stimmen, Gruppen). Eine neue Vorlage erscheint nur mit einem Eintrag dort, denn ein Verlauf hat höchstens 12 Phasen.
- **Klasse:** Jeder erfundene Schüler ist ein `room.Client` ohne Netzwerk. Er bekommt denselben Zustand wie ein Schülergerät und löst dieselben Aktionen aus, mit zufälliger Pause. Werkzeuge brauchen dafür nichts Eigenes. Soll die Klasse auf ein neues Werkzeug reagieren, kommt das in `klasse.go` dazu (`sicht`, `absicht`).
- **Keine echten Geräte:** `Actor.Simulated` kennzeichnet sie. Sie zählen nicht bei den Höchstzahlen und halten die Tafel nicht am Leben: Ist zwei Stunden lang kein echtes Gerät verbunden, wird sie samt Klasse verworfen.

## Protokoll (WebSocket `/ws`)

Der Client schickt zuerst:

```json
{"type":"hello","role":"tafel|lehrkraft|schueler","room":"ABCDE","token":"…","name":"…","clientId":"…","display":"…"}
```

Der Server antwortet mit `welcome` (Raumcode, Client-ID, Beitrittslink, Tafel-Link) und danach bei jeder Änderung mit:

```json
{"type":"state","serverTime":1765275000000,
 "room":{"code":"ABCDE","shown":["timer"],"studentCount":3,"boardOnline":true,"you":{"role":"schueler","name":"Anna"}},
 "tools":{"timer":{"durationMs":300000,"remainingMs":300000,"running":false}}}
```

Aktionen:

```json
{"type":"action","tool":"timer","action":"start","data":{}}
{"type":"action","tool":"","action":"show","data":{"tool":"timer"}}   // Raum-Aktion, nur Lehrkraft
```

Ändert eine Lehrkraft die ganze Tafel (Phase gewechselt, geleert, Vorlage geladen), bekommen andere Lehrkraft-Geräte `{"type":"notice","message":"…"}` und zeigen kurz, wer es war. `{"type":"rejoin"}` kommt vor dem Trennen, wenn sich die Ansicht neu verbinden soll, weil gerade Konten eingerichtet wurden.

Fehler kommen als `{"type":"error","message":"…"}`. Bei `"fatal":true` verbindet sich der Client nicht neu. Nimmt der Server wegen Überlastung keine Verbindung an, kommt ein Fehler ohne `fatal`, und der Client versucht es mit wachsendem Abstand wieder. Änderungen durch einzelne Geräte (beitreten, gehen, abstimmen) schickt der Raum bei großem Andrang gebündelt an alle (`announceLocked`). Die Höchstwerte stehen in `internal/server/last.go` und `internal/room/grenzen.go` und sind in [BETRIEB.md](BETRIEB.md) beschrieben. Wie weit sie ausgeschöpft sind, liefert `GET /api/status` (nur mit Token, nur Zahlen) für das Fenster „Serverstatus“ (`web/static/js/serverstatus.js`).

### Bühne: Werkzeuge frei anordnen

Die Werkzeuge liegen auf der Tafel frei auf einer Fläche, der Bühne. Position und Größe sind Anteile der Bühne (0 bis 1), damit das Layout auf jedem Bildschirm gleich aussieht. Das Layout gehört zum Raum und lebt wie alles andere nur im Arbeitsspeicher (`internal/room/layout.go`).

- Die Lehrkraft legt die Werkzeuge frei ab. Ein neu eingeblendetes Werkzeug bekommt seine Standardgröße (`size` in `tools.Info`, Anteile der Bühne) und den ersten freien Platz von oben links, oder die Stelle `at`, an der die Lehrkraft es aus der Werkzeugleiste auf die Bühne gezogen hat. Ausgeblendete Werkzeuge behalten ihren Platz, solange er frei ist.
- Ist kein Platz mehr frei, rücken die vorhandenen Werkzeuge zusammen (`internal/room/platz.go`): Der Server sucht einen Bereich, dessen Rand kein Werkzeug schneidet (Reihe, Spalte, einzelne Kachel oder ganze Bühne), und schafft darin einen Streifen für das neue. Er nimmt die Anordnung, die am wenigsten verkleinert und verschiebt. Kommt das neue Werkzeug wieder von der Tafel, kehren die anderen zurück, außer die Lehrkraft hat inzwischen etwas von Hand verschoben. Das gilt auch, wenn die Lehrkraft es aus der Werkzeugleiste auf andere zieht (`at`): Dann entsteht der Platz möglichst nah an dieser Stelle. Überdecken kann sich nur, was sie danach auf der Bühne von Hand übereinanderschiebt.
- Welche Werkzeuge immer in der Leiste stehen (`dlb-favoriten`) und ob sie eingeklappt ist (`dlb-leiste-zu`), liegt im `localStorage` des Geräts. „Festhalten“ sperrt eine Kachel nur in diesem Browser gegen Verschieben (`sessionStorage` `dlb-fest`, je Tafel und Phase); der Server weiß davon nichts.
- „Aufräumen“ (`arrange`) legt alle angezeigten Werkzeuge einmal in Standardgröße ohne Überlappung neben- und untereinander. Reicht der Platz nicht, werden sie kleiner.
- „Leeren“ (`clear`, `internal/room/leeren.go`) nimmt alle Werkzeuge von der Tafel, wie der Papierkorb jeder einzelnen Kachel: Inhalte, Plätze und Freigaben für Schülergeräte bleiben. `unclear` nimmt das letzte Leeren zurück. Inzwischen neu gezeigte Werkzeuge bleiben dabei liegen. Im Unterrichtsverlauf gilt beides nur für die gezeigte Phase.
- Das Raster (grob 12 × 6, mittel 24 × 12, fein 48 × 24) ist ein- und ausschaltbar. Ist es an, rasten Position und Größe auf dem Server ein.
- Die Reihenfolge in `shown` ist der Stapel: Das zuletzt verschobene Werkzeug liegt oben.
- Alle Rollen erhalten `room.layout` mit `grid`, `rects`, `aspect` und `screen`. Tafel und Lehrkraft bekommen Layout-Änderungen sofort, Schülergeräte gebündelt nach 250 ms (`scheduleStudentsLocked`), weil beim Ziehen viele Nachrichten kommen. Ab 700 px Breite zeigt die Schüleransicht die Werkzeuge damit wie auf der Tafel, schmaler als eine Spalte in Lesereihenfolge.
- Die Lehrkraft sieht in ihrer Ansicht ein verkleinertes Abbild der Tafel (`boardTools` enthält dafür die Tafel-Ansicht der Werkzeuge) und zieht dort die Werkzeuge (`/js/buehne-editor.js`). Ein Klick auf ein Werkzeug öffnet daneben ein schwebendes Fenster mit seinen Einstellungen (dem Lehrkraft-Teil des Werkzeugs). Alle Lehrkraft-Teile bleiben dafür eingebunden, das Fenster zeigt nur das gewählte. Gruppen, Meldungen, Sitzplan und Zufallsauswahl lassen sich auch einstellen, wenn sie nicht auf der Tafel liegen.

Werkzeuge mit Schüleransicht kann die Lehrkraft auch ohne Tafel für die Schülergeräte freigeben (Raum-Aktion `students` mit `{"tool":"zufall","on":true}`). Dann zieht sie zum Beispiel einen Namen nur für sich, und nur der gezogene Schüler sieht „Du bist dran“. Schüler finden solche Werkzeuge direkt in `room.shown`, die Lehrkraft zusätzlich in `room.forStudents`. Die Tafel sieht davon nichts.

```json
{"type":"action","tool":"","action":"move","data":{"tool":"timer","x":0.5,"y":0,"w":0.25,"h":0.5}}  // Lehrkraft
{"type":"action","tool":"","action":"front","data":{"tool":"timer"}}                                   // Lehrkraft
{"type":"action","tool":"","action":"grid","data":{"on":true,"cols":24,"rows":12}}                     // Lehrkraft
{"type":"action","tool":"","action":"show","data":{"tool":"timer","at":[0.5,0.25]}}                   // Lehrkraft: auf die Bühne gezogen
{"type":"action","tool":"","action":"arrange"}                                                         // Lehrkraft: aufräumen
{"type":"action","tool":"","action":"clear"}                                                           // Lehrkraft: Tafel leeren, "unclear" nimmt es zurück
{"type":"action","tool":"","action":"screen","data":{"w":1576,"h":840}}                                // nur Tafel: Größe der Bühne
```

### Hintergrund der Bühne

Die Lehrkraft wählt eine Farbe (`dunkel`, `tafelgruen`, `blau`, `lila`, `hellgrau`, `weiss`, `sand`, `mint`) und optional ein Muster (`karo`, `linien`, `punkte`). Die Muster sind reines CSS, es gibt keine Bilddateien. Alle Rollen erhalten `room.background` mit `color`, `pattern` und gegebenenfalls `image`. Die Schüleransicht nutzt ihn nur in der breiten Darstellung wie auf der Tafel.

Statt Farbe und Muster kann die Lehrkraft ein mitgeliefertes Motiv wählen (`motif`), gruppiert nach Schule (`kreidetafel`, `schreibtisch`, `entdecken`, `heft`), Fächer (`musik`, `sport`, `kunst`), Orte und Natur (`unterwasser`, `wald`, `berge`, `dschungel`, `stadt`), Jahreszeiten (`fruehling`, `sommer`, `herbst`, `winter`) und Festen (`weihnachten`, `ostern`, `fasching`, `halloween`, `silvester`, `geburtstag`). Die Motive sind selbst gezeichnete SVG-Dateien in `web/static/hintergruende/` und werden mit der Programmdatei ausgeliefert, also auch offline. Jede Datei hat keine feste Größe: Verschachtelte `<svg>` mit `preserveAspectRatio` heften die Zeichnungen an Ecken und Ränder, sodass sie auf jedem Seitenverhältnis passen und die Mitte für die Werkzeuge frei bleibt. Ein Motiv ersetzt das Muster; welche Motive hell sind (dunkle Schrift außerhalb der Werkzeuge), steht in `BG_MOTIF_GROUPS` in `/js/buehne.js`.

Ein eigenes Bild lädt die Lehrkraft mit `POST /api/rooms/{code}/hintergrund` hoch (nur mit Token, PNG, JPEG oder WebP bis 3 MB, geprüft am Dateiinhalt, Metadaten werden entfernt, siehe unten). Es liegt nur im Arbeitsspeicher des Raums und ist mit „Tafel beenden“ gelöscht. Tafel, Lehrkraft und Schülergeräte (in der breiten Darstellung) laden es über `GET /api/rooms/{code}/hintergrund?v=N`. Wer den Raumcode kennt, kann es abrufen, so wie die Tafel selbst.

```json
{"type":"action","tool":"","action":"background","data":{"color":"tafelgruen","pattern":"karo"}}       // Lehrkraft
{"type":"action","tool":"","action":"noImage"}                                                          // Lehrkraft: eigenes Bild entfernen
```

### Dateien für Werkzeuge (z. B. Bilder)

Werkzeuge, die Dateien der Lehrkraft annehmen, erfüllen zusätzlich `tools.Uploader` (`Upload(tools.Upload)` und `File(name)`). Die Lehrkraft lädt mit `POST /api/rooms/{code}/werkzeuge/{werkzeug}?art=…&name=…` hoch (nur mit Token, höchstens `tools.MaxUpload` = 20 MB, das Werkzeug kann weniger erlauben, Bilder z. B. 10 MB). `art` ist leer (die übliche Datei des Werkzeugs, etwa ein Bild) oder `download` (Datei zum Herunterladen), `name` der Dateiname. Liefert `File` einen Namen, schickt der Server die Datei als Anhang (`Content-Disposition: attachment`), sonst zum Anzeigen. Abgerufen wird mit `GET /api/rooms/{code}/werkzeuge/{werkzeug}/{name}`. Der Name ist zufällig (128 Bit) und steht nur in den Ansichten, die die Datei zeigen dürfen; im Browser baut `toolFileUrl(werkzeug, name)` die Adresse. Die Dateien liegen nur im Arbeitsspeicher des Raums und sind mit „Tafel beenden“ gelöscht.

Bilder prüft `internal/bilddatei` am Inhalt (PNG, JPEG, WebP) und schneidet Metadaten heraus, ohne das Bild neu zu kodieren: bei PNG Text-, Zeit- und EXIF-Chunks, bei JPEG alle APP-Segmente außer JFIF, Farbprofil und Adobe sowie Kommentare, bei WebP EXIF und XMP. Bei JPEG bleibt nur die Drehung (EXIF-Orientierung) erhalten, damit Hochkant-Fotos richtig stehen. So gehen Aufnahmeort, Kameramodell oder Namen aus Fotos nicht an Tafel und Schülergeräte.

### Dateien verteilen (`internal/ablage`)

Dateien zum Herunterladen hält `ablage.List`. Sie wird von der Mitteilung (Werkzeug `nachricht`, Anhänge), von der Aufgabe (Anhänge) und vom Bild (Original-PDF) genutzt. Die Mitteilung hält einen Entwurf, in den hochgeladen wird; beim Senden wandern dessen Dateien an die Mitteilung. Das frühere Werkzeug „Dateien“ ist darin aufgegangen; ältere Vorlagen mit `dateien` zeigen stattdessen die Mitteilung. `List.Add` erkennt den Typ am Inhalt und nimmt nur PDF, PNG/JPEG/WebP, Word/Excel/PowerPoint (OOXML), LibreOffice (ODF) und UTF-8-Text an. Metadaten werden entfernt: Bilder über `internal/bilddatei`, PDFs durch Neuschreiben mit pdfcpu ohne Dokumentinfo und XMP (geschützte oder unlesbare PDFs bleiben unverändert, `Cleaned` ist dann false und die Lehrkraft sieht einen Hinweis), Office-Dateien durch Ersetzen von `docProps/core.xml`, `app.xml`, `custom.xml` bzw. `meta.xml` und Entfernen der Druckerangaben aus `settings.xml`; alle anderen Teile werden roh kopiert. Dateinamen werden bereinigt (`ablage.SafeName`), die Endung passt immer zum erkannten Typ. Tafel und Schüler sehen nur ID, Name, Größe und Art. Im Browser bauen `js/dateien.js` den Tafel-Hinweis, die Knöpfe für Schüler und die Verwaltung für die Lehrkraft.

```json
{"type":"action","tool":"nachricht","action":"datei-umbenennen","data":{"id":"…","name":"Blatt 2"}} // Lehrkraft (auch bei aufgabe und bild)
{"type":"action","tool":"nachricht","action":"datei-entfernen","data":{"id":"…"}}
{"type":"action","tool":"nachricht","action":"send","data":{"text":"Bis Freitag","to":""}} // Dateien des Entwurfs gehen mit
```

### PDFs zeigen

PDFs wandelt die Lehrkraft-Ansicht mit PDF.js (`js/pdf.js`) in JPEG-Seitenbilder um und lädt sie wie Bilder hoch; so sehen alle Geräte die Seiten, auch solche ohne PDF-Anzeige. PDF.js wird nicht eingecheckt: `go generate ./web` führt `web/pdfjs-holen` aus, das eine feste Version von npm lädt, die SHA-512-Prüfsumme prüft und die nötigen Dateien nach `web/static/vendor/pdfjs` legt (eingebettet, ausgeliefert unter `/vendor/`). Wegen der CSP läuft PDF.js ohne `eval` und ohne WebAssembly (JavaScript-Ersatzdecoder).

```json
{"type":"action","tool":"bild","action":"show","data":{"id":"…"}}   // Lehrkraft: Bild zeigen
{"type":"action","tool":"bild","action":"show","data":{"index":0}}  // Lehrkraft: Bild an Stelle 0 zeigen (erste PDF-Seite)
{"type":"action","tool":"bild","action":"step","data":{"dir":1}}     // Lehrkraft: nächstes Bild
{"type":"action","tool":"bild","action":"fit","data":{"fit":"fuellen"}} // Lehrkraft: Kachel füllen statt ganzes Bild
```

### Verbindungsabbruch und Wiederkommen (`internal/room/abwesend.go`)

- **Verlassen** (Nachricht `leave` des Schülers, „Alle abmelden“ der Zentrale): `Room.Dismiss` ruft `Leave` in allen Werkzeugen auf, und diese löschen alles über den Schüler. Nur der Sitzplan behält vergebene Plätze.
- **Abbruch** (jedes andere Ende der Verbindung, auch Neuladen): `Room.Leave` merkt sich den Schüler als abwesend. Werkzeuge mit `tools.Keeper` behalten seine Daten, alle anderen vergessen ihn sofort; so bleiben Abstimmung und Wortwolke anonym. Nur die Lehrkraft bekommt die Abwesenden (`room.away`) und kann sie mit `forget` entfernen. Höchstens 60, darüber fällt weg, wer am längsten fort ist.
- **Wiedererkennen:** über die `clientId` des Tabs. Kommt ein Kind mit Kennung aus der Zentrale, bildet der Server die `clientId` selbst: `z-` und HMAC-SHA256 über Tafel, Klasse und Kennung. Dasselbe Kind ist damit auf jedem Gerät derselbe Schüler, in jeder Tafel aber ein anderer. Kennungen mit `z-` nimmt der Server von keinem Gerät an. Steht `namensliste` in `/api/info` auf `true`, kann die Zentrale dem Schlüssel eines Kindes die ganze Klassenliste beilegen (`kinder`). Der Server hält sie höchstens 12 Stunden im Arbeitsspeicher und gibt sie mit `Room.SetRoster` an die Tafeln der Klasse; `room.roster` nennt nur der Lehrkraft die Namen, die weder verbunden noch offline sind. Meldet `/api/info` auch `namenslisteVorab`, schickt die Zentrale die Listen schon, wenn eine Lehrkraft die DigiLernbühne öffnet: je Klasse ein Schlüssel mit Rolle `klassenliste` an `POST /api/zentrale/klassenliste`, von Server zu Server. Werkzeuge mit `tools.RosterAware` (Gruppen, Sitzplan) bekommen die Liste über `SetRoster`; Plätze und Gruppen hängen an der `clientId` und überstehen so Anmeldung und neue Listen. Über den Namen ordnet der Raum nie zu; das macht nur der Sitzplan für Plätze von Schülern, die nicht auf der Klassenliste stehen.
- Verbindet sich ein Gerät neu, bevor der Server das Ende der alten Verbindung bemerkt, zählt der Schüler durchgehend als verbunden.

### Orte (`internal/tools/meldungen/orte.go`)

- Aktionen der Lehrkraft: `places` (Einstellungen und vorgegebene Orte), `recall` und `recallEnd` (Rückruf), `present` (jemand ist wieder da), `deleteAll`. Schüler: `place` und `back`.
- Die Gruppen kommen vom Raum: Das Werkzeug mit `tools.Grouper` liefert sie, `tools.GroupAware` bekommt sie nach jeder Änderung. Während eines Rückrufs gilt `place` nur für das eigene Gerät, sonst gälte die ganze Gruppe als zurück, sobald ein Kind da ist.
- Die Liste im Fenster „Meldungen“ (`/js/meldungen-liste.js`) zeigt alle Schüler, auch ohne Meldung. „Arbeitet“ ist kein eigener Status, sondern heißt: verbunden und nichts gemeldet. Wer verbunden oder offline ist, nimmt sie wie der Bereich „Klasse“ aus dem Zustand des Raums (`inDerListe` in `/js/klasse.js`).
- Den Text des Rückrufs schickt die Seite der Lehrkraft als normale Mitteilung.

### Schul-Apps der Zentrale (`internal/tools/schulapps`)

Das Werkzeug „Schul-Apps“ zeigt die Apps der Schulapp-Zentrale als Kacheln; ein Tipp öffnet die App in einem neuen Tab, eingebettet wird nichts. Der Server der DigiLernbühne holt die Liste selbst von der öffentlichen Schnittstelle der Zentrale (`GET <Zentrale>/api/startseite`, dieselbe wie ihre Startseite für die Klasse). So braucht die Zentrale keine Änderung und der Browser keine Ausnahme in der CSP. Es kommen nur Apps an, die die Zentrale für Schüler freigegeben hat und die laufen.

- Die Adresse der Zentrale trägt die Lehrkraft unter „Menü ▾ → Einstellungen der Schule“ ein (die Seite schickt sie über die laufende Tafel an das Werkzeug, Aktion `address`); sie liegt als Einstellung `zentrale_adresse` in SQLite und gilt für alle Räume. Ohne Protokoll gilt `http://`, ohne Port 8000. Leer schaltet den Abruf ab.
- Eine gemeinsame `schulapps.Quelle` fragt alle 20 Sekunden nach, aber nur, solange ein Raum mit verbundenen Geräten das Werkzeug benutzt, und sofort beim Öffnen oder nach „Neu laden“. Ändert sich die Liste, schickt `Hub.RefreshTool` allen betroffenen Räumen ihren Zustand neu. Der Serverstatus stößt einen Abruf an, wenn der letzte älter als 20 Sekunden ist (`Quelle.Check`).
- An die Zentrale geht nur die Anfrage selbst, keine Raum- oder Schülerdaten. Antworten sind auf 1 MB und 60 Apps begrenzt, Adressen nur `http`/`https`.
- Ist die Zentrale als `localhost` eingetragen, gelten für die Apps die Schulnetz-Adresse, die die Zentrale meldet, ersatzweise im Browser der Rechnername, unter dem die DigiLernbühne geöffnet wurde.
- Pro Raum kann die Lehrkraft einzelne Apps ausblenden und „nur Symbole“ wählen (nur RAM).

### Live-Nachrichten (Whiteboard)

Normalerweise schickt der Raum nach jeder Aktion allen Geräten ihren vollständigen Zustand. Beim Zeichnen kämen so viele Nachrichten pro Sekunde mit allen Strichen zusammen. Werkzeuge mit vielen kleinen Änderungen erfüllen deshalb zusätzlich `tools.Streamer`: Der Raum ruft `Stream(actor, action, data)` vor `Handle` auf. Liefert es `ok`, gibt es statt des Zustands eine kleine Nachricht `{"type":"live","tool":"whiteboard","data":…}`, und zwar `All` an alle Geräte, die das Werkzeug gerade sehen (wie im Zustand: Lehrkraft immer, Tafel wenn es auf der Tafel liegt, Schüler zusätzlich nur mit Schüleransicht), und `Sender` nur an das auslösende Gerät. Mit `State` folgt zusätzlich der normale Zustand. Im Browser reicht `ToolHost` Live-Nachrichten an `live(data)` des Werkzeugs weiter.

Das Whiteboard (`internal/tools/whiteboard`) nutzt das so:

- Nur die Lehrkraft zeichnet. Ein Strich beginnt mit `begin` (ID, Art `stift` oder `marker`, Farbe, Breite, erster Punkt), bekommt mit `points` weitere Punkte ab Nummer `from` und endet mit `end`. Punkte sind ganze Zahlen `x, y, Druck` (Breite der Fläche 10000 Einheiten, Druck 0 bis 100). Schon bekannte Punkte werden übersprungen, doppelte Nachrichten verdoppeln also nichts.
- Hält die Lehrkraft den Stift am Ende eines Strichs etwa eine halbe Sekunde still, erkennt der Browser (`web/static/js/formen.js`, selbst geschrieben) eine gerade Linie, einen Pfeil, ein Dreieck, Viereck, Rechteck, einen Kreis oder eine Ellipse. `shape` ersetzt dann alle Punkte des Strichs und markiert ihn als `straight` (gerade Stücke, gleiche Breite; geschlossene Formen enden an ihrem ersten Punkt). Der Strich behält ID und Platz im Verlauf, Rückgängig nimmt also die ganze Form weg. Eine Linie folgt dem Stift weiter, solange er aufliegt. Ein Pfeil entsteht in einem Zug (Schaft und Spitze, auch an beiden Enden) oder aus einem „V“ am Ende einer geraden Linie; dann ist die Spitze ein eigener Strich.
- Formen aus mehreren Teilstücken (Pfeil, Tabelle …) sind ein einziger `straight`-Strich, damit Radierer, Rückgängig und Vorlagen sie als Ganzes behandeln. Ein Punkt mit Druck 0 heißt dort „neu ansetzen“, ohne Linie vom Punkt davor (`joined` in `formen.js`); die Breite kommt vom Druck des ersten Punkts.
- Das Formen-Menü (`web/static/js/formen-vorlagen.js`) berechnet Koordinatensystem, Zahlenstrahl, Tabelle und Sprechblase im Browser und schickt sie beim Loslassen fertig mit `begin` und `end`; die Vorschau davor sieht nur die Lehrkraft. Auf Karo, Linien und Punkten rasten sie am Papier ein (Sprechblase ausgenommen).
- Kritzelt die Lehrkraft mit dem Stift schnell über vorhandene Striche, löscht der Browser beim Absetzen die überkritzelten Striche und die Kritzelei mit einem gemeinsamen `erase` (`web/static/js/kritzeln.js`, selbst geschrieben). Es zählt nur, was mindestens fünfmal schnell hin und her geht und einen Strich zum großen Teil (mindestens 40 %) überdeckt. Umrisse beim Ausmalen, nur teilweise getroffene lange Linien und verdichtete Schraffuren bleiben stehen, ebenso alles unter dem Textmarker. Einmal Rückgängig holt Striche und Kritzelei zurück, ein zweites Mal nimmt die Kritzelei weg.
- Mit „Markieren“ umkreist die Lehrkraft Striche oder tippt einen an (`web/static/js/auswahl.js`, selbst geschrieben; umkreist ist, was mindestens zur Hälfte in der Schlinge liegt) und zieht sie an eine andere Stelle. Schlinge und Rahmen sieht nur die Lehrkraft. `move` nennt je Strich die neue, absolute Lage seines ersten Punkts (`items`), doppelte Nachrichten verschieben also nichts doppelt. Alle Schritte eines Ziehens tragen dieselbe `group` und sind zusammen ein Schritt im Verlauf; solange `live` gesetzt ist, folgen weitere. Bei vielen Strichen kommen die Schritte seltener, bei mehr als 250 erst beim Loslassen.
- Bilder und PDF-Seiten kommen entweder als feste Seite (Hintergrund) oder frei verschiebbar auf das Whiteboard; das wählt die Lehrkraft beim Einfügen. Verschiebbare Bilder sind Striche der Art `bild` mit zwei Punkten (Ecken links oben und rechts unten), deshalb gelten Markieren, `move`, `erase` und Rückgängig unverändert. Die Datei kommt zuerst per Upload (`art=element`, `name` = Kennung vom Browser), danach legt `image` sie mit dieser Kennung (`ref`) auf die Seite. `move` nennt bei Bildern zusätzlich die Breite `w`, die Höhe folgt dem Seitenverhältnis. Bilder liegen immer unter dem Geschriebenen; Radierer und Drüberkritzeln lassen sie stehen. Die Farbe „Schwarz oder Weiß“ richtet sich auf einem Bild nach dessen Helligkeit. Höchstens 30 Bilder pro Seite. Gelöschte Bilder bleiben für Rückgängig im Speicher; wird er knapp, gibt `tools.Trimmer` sie frei. Vorlagen speichern keine Bilder.
- Getippter Text (`web/static/js/tippen.js`, `text.go`) ist ein Strich der Art `text` mit zwei Punkten (Ecken), `size` ist die Schriftgröße. Anlegen, Tippen, Umfärben und Größe ändern gehen mit `text`, das immer den ganzen Text nennt (höchstens 1000 Zeichen); ohne Text verschwindet er. Tafel und Schülergeräte sehen schon das Tippen (`live`, höchstens etwa zwölf Nachrichten pro Sekunde). Alle Schritte einer Bearbeitung tragen dieselbe `group` und sind zusammen ein Schritt im Verlauf; Verschieben läuft über `move`. Weil jedes Gerät andere Systemschriften hat, legt das Gerät der Lehrkraft die Zeilen (`lines`) und ihre Breiten (`widths`) fest; die anderen brechen nicht selbst um, sondern passen jede Zeile auf ihre Breite an. `wrap` ist die am Griff gewählte Breite (0 = bis zum Rand). Radierer und Drüberkritzeln löschen den ganzen Text, Vorlagen speichern ihn mit. Verdeckt auf dem Tablet die Bildschirmtastatur die Schreibmarke, rutscht in der großen Ansicht nur die Fläche hoch.
- `erase` (Radierer, ganze Striche), `undo`, `redo` und `clear` gehen ebenfalls live an alle (`remove`, `add` mit Stelle in der Reihenfolge, `clear`).
- Rückgängig und Wiederholen (`rueckgaengig.go`) gelten mit Lehrer-Konten je Person, auf allen ihren Geräten. Hat die andere Lehrkraft einen Strich inzwischen verändert, bleibt er stehen und es kommt ein Hinweis. Mit der gemeinsamen PIN ist der Verlauf gemeinsam. Was gerade auf einem anderen Gerät entsteht (Strich, Text), bleibt immer verschont.
- Der Laserpointer (`web/static/js/laser.js`, selbst geschrieben) gehört nicht zur Zeichnung: `laser` prüft der Server nur und reicht es weiter, ohne etwas zu speichern. Er kommt also nicht in den Verlauf, in Vorlagen oder in „Als Bild speichern“. `kind` ist `punkt` (`pts` ist die Lage) oder `strich` (`pts` sind weitere Punkte ab Nummer `from`, hier nur `x, y`); `end` beendet den Strich, `off` nimmt den Laser sofort weg. Jedes Gerät blendet Leuchtstriche selbst aus, 3 Sekunden nach dem letzten Absetzen und alle gemeinsam. Solange der Laser leuchtet, meldet sich das Gerät der Lehrkraft mindestens jede Sekunde; bleibt das aus (Verbindung abgebrochen), verschwindet er nach 3,5 Sekunden.
- Wer das Werkzeug neu einbindet oder sich neu verbunden hat (Browser-Ereignis `dlb-verbunden`), holt mit `sync` einmal alle Striche (`all`, nur an den Absender).
- Im normalen Zustand stehen nur Papier (`paper`), Form der Kachel (`aspect`, damit schmale Schülergeräte die Form kennen) und `big`: Schaltet die Lehrkraft „Bei allen Schülern groß zeigen“ ein (Aktion `big`), öffnet sich das Whiteboard auf allen Schülergeräten bildschirmfüllend. Tippt ein Schüler selbst auf „Groß“, schaltet der Browser zusätzlich ins echte Vollbild (Fullscreen API; das braucht ein Antippen, iPhones können es für Webseiten nicht, dort bleibt es bildschirmfüllend in der Seite). Schüler können es selbst schließen und mit dem Knopf „Groß“ wieder öffnen; das Gerät folgt nur dem Umschalten der Lehrkraft.
- Farben sind Namen der CSS-Farbvariablen (`fg`, `rot`, `blau` …), damit die Striche zum Farbschema der Tafel passen.
- Grenzen: 3000 Striche, 150 000 Punkte, 100 Schritte zum Rückgängigmachen je Lehrkraft. Alles nur im Arbeitsspeicher.
- Im Browser zeichnet die Lehrkraft mit Pointer Events. Apple Pencil und Surface-Stift melden sich als `pen` mit Druckstärke; sobald ein Stift erkannt ist, zeichnet nur noch der Stift (Handballen). Der Stift hat immer Vorrang: Ein Strich, den ein Finger oder der Handballen gerade zieht, wird verworfen, sobald der Stift aufsetzt. Berührungen auf der Fläche und während eines Stiftstrichs auch daneben starten keine Gesten (Scrollen, Zoomen), weil Safari sonst den Stiftstrich abbricht. Die Radiertaste des Surface-Stifts radiert.

## Sitzplan

Der Server (`internal/tools/sitzplan`) hält Tische, Plätze und Personen und rechnet in einem Raum von 1000 × 640 Einheiten, oben ist vorn. Vorlagen, Zeichnung und PDF stehen in `web/static/js/sitzplaene.js`, die große Ansicht der Lehrkraft in `web/static/js/sitzplan-editor.js`, alles selbst geschrieben.

- **Vorlagen** berechnet der Browser passend zur Zahl der Plätze und schickt die fertigen Tische mit `layout`. Danach lassen sie sich einzeln ändern (`addTable`, `moveTable`, `turnTable`, `removeTable`).
- **Raster:** hilft nur beim Verschieben in der großen Ansicht. Der Browser rundet die Lage auf halbe Plätze (`einrasten`), der Server kennt es nicht, deshalb erscheint es weder auf der Tafel noch in Datei und PDF.
- **Ohne Verbindung** behält eine Person ihren Platz; `Leave` löscht hier nichts. Wer keinen Platz hat und nicht von Hand ergänzt wurde, verschwindet wie bei den anderen Werkzeugen. Wiedererkannt wird zuerst das Gerät, dann der gleiche Name, dann ein Namensanfang („Mila“ und „Mila Marder“). Passt ein Name zu mehreren, entscheidet die Lehrkraft (`same`, `notSame`). „Fehlt“ setzt nur die Lehrkraft.
- **Ansichten:** Die Tafel bekommt kurze Namen (`label`), ein Schülergerät nur `me` am eigenen Platz, beide keine Kennungen und keine Angaben wie „offline“ oder „fehlt“.
- **Datei** (`datei.go`): JSON mit `format`, `version`, Raum, Tischen und Namen, im Browser erzeugt. Beim Laden (`load`) prüft der Server alles neu: Format, Version, Grenzen (60 Tische, 60 Plätze, 120 Namen), Namen werden bereinigt wie beim Beitreten.
- **PDF:** Der Browser zeichnet die Seiten auf ein Canvas und legt sie als JPEG in ein kleines PDF ohne Metadaten. So stimmen auch Buchstaben, die den eingebauten PDF-Schriften fehlen.
- „Rückgängig“ merkt sich die letzten 20 Stände im Arbeitsspeicher; `clear` löscht auch diese.
- Kein `Templater`: Der Plan gehört der ganzen Tafel, und in Vorlagen sollen keine Namen stehen.

## Ein neues Werkzeug hinzufügen

1. **Server-Teil** `internal/tools/<id>/<id>.go` mit einem Typ, der `tools.Tool` erfüllt:
   - `Info()` gibt ID, Name, Beschreibung und an, ob es eine Schüleransicht gibt.
   - `New()` liefert eine `tools.Instance` pro Raum:
     - `Handle(actor, action, data)` prüft die Rolle und ändert den Zustand.
     - `View(actor)` legt fest, was diese Rolle sieht (`nil` heißt nichts).
     - `Leave(clientID)` löscht die Daten eines Schülers, der gegangen ist. Erfüllt die Instanz `tools.Keeper` (Meldungen, Gruppen, Mitteilung), ruft der Raum `Leave` bei einem bloßen Verbindungsabbruch noch nicht auf, siehe „Verbindungsabbruch“.
   - Methoden laufen unter der Sperre des Raums, eigene Mutexe sind also nicht nötig.
   - Hat ein Werkzeug viele kleine Änderungen in kurzer Zeit (wie das Whiteboard), erfüllt es zusätzlich `tools.Streamer` (siehe „Live-Nachrichten“).
   - Braucht ein Werkzeug die Liste der gerade verbundenen Schüler (wie Zufallsauswahl und Gruppen), erfüllt die Instanz zusätzlich `tools.StudentAware`. Der Raum ruft dann `SetStudents(liste)` beim Anlegen und bei jedem Beitritt und Verlassen auf. Eine gespeicherte Namensliste gibt es nicht. Die Klassenliste der Zentrale bekommt, wer `tools.RosterAware` erfüllt. „Fehlt heute“ führt der Raum für alle gemeinsam (`tools.Absences`, `tools.AbsenceAware`): Ein Werkzeug ändert die Angabe, der Raum sagt es den anderen, und beim Beitritt löscht er sie.
   - Lassen sich Einstellungen oder Inhalte des Werkzeugs als Unterrichtsvorlage speichern (Text, Fragen, Dauer, Darstellung), erfüllt die Instanz zusätzlich `tools.Templater`: `Template()` liefert, was gespeichert wird, `ApplyTemplate(daten)` übernimmt es in eine frische Instanz und prüft dabei alles wie `Handle` (am einfachsten über die eigenen Aktionen mit `tools.Teacher`). Nie etwas von Schülern, keine hochgeladenen Dateien und keine laufenden Zustände (Timer läuft, Abstimmung offen). Vorlagen liegen in der SQLite-Tabelle `vorlagen`; beim Laden ersetzt `room.ApplyTemplate` alle Werkzeuge mit `Templater`, Werkzeuge ohne behalten ihren Stand (z. B. Bilder).
2. **In `main.go`** in `registry()` eintragen.
3. **Browser-Teil** `web/static/tools/<id>.js`:
   ```js
   export function mount(el, role, ctx) {
     // role: "tafel" | "lehrkraft" | "schueler"
     // ctx.action(name, data) schickt eine Aktion an das eigene Werkzeug
     // nur Lehrkraft: ctx.upload(datei, {art, name}) lädt hoch (tools.Uploader),
     // ctx.fitTile(breite / höhe) passt die Kachel an ein Seitenverhältnis an,
     // ctx.tile() liefert Form (aspect), Farbschema (scheme: "dunkel"/"hell") und farbiges Thema (kachel) der Kachel auf der Tafel,
     // ctx.openSchool() öffnet die Einstellungen der Schule
     return { update(view) { … }, live(data) { … }, destroy() { … } };
   }
   ```
   `mount` wird einmal aufgerufen und `update` bei jeder Änderung. Eingabefelder bleiben also erhalten.

   **Aufbau des Lehrkraft-Teils:** Alle Werkzeugfenster sind gleich geordnet. Der Lehrkraft-Teil legt seine Bedienelemente mit `abschnitt(art, …)` aus `/js/client.js` in diese Abschnitte, in dieser Reihenfolge, und lässt weg, was er nicht braucht:
   - `inhalt`: was gezeigt wird (Text, Frage, Bilder, Links, Dateien); ein „Übernehmen“ gibt es nur hier.
   - `bedienen`: was im Unterricht live passiert (Start, Würfeln, Namen ziehen); der blaue Hauptknopf steht hier.
   - `sichern`: auf dem eigenen Gerät speichern und wieder laden (bisher nur beim Sitzplan).
   - `darstellung`: wie es auf der Tafel aussieht. Die Lehrkraft-Seite hängt die Kachelfarbe als letzte Zeile an (und legt den Abschnitt an, wenn er fehlt).
   - `schueler`: was Schülergeräte sehen oder dürfen, auch „Auf Schülergeräten zeigen, auch ohne Tafel“.
   - Danach `fuss({ datenschutz, links, rechts })`: links ein aufklappbarer Datenschutz-Hinweis, rechts rote Löschknöpfe mit „Alles löschen“.

   Das Fenster steht immer am rechten Rand, auf schmalen Bildschirmen unten. Sein Kopf bleibt beim Scrollen stehen (Höhe `--kopf`; was im Fenster selbst oben kleben soll, rechnet sie ein). Inhalt und Bedienen sind anfangs offen, die übrigen zu; `kurz(abschnitt, text)` zeigt im Kopf eines geschlossenen Abschnitts eine Kurzfassung (z. B. „Kreis · Gong an“). Welche Abschnitte offen sind, merkt sich jedes Gerät je Werkzeug (`localStorage` `dlb-abschnitte`). Was in einem Abschnitt selten gebraucht wird, steht zugeklappt in `selten(titel, …)`; `inGebrauch(true)` klappt es auf, sobald es benutzt wird (z. B. weitere Zeiten beim Timer, angehängte Dateien). Ausnahme Whiteboard: Unter der Zeichenfläche steht nichts, weil dort beim Schreiben die Hand liegt; die gleichen Teile öffnet das Zahnrad in der Leiste über der Fläche. In der großen Ansicht stehen die Einstellungen, die man mitten im Schreiben braucht, zusätzlich als Knöpfe in der Leiste. Bliebe unter der Fläche sonst Platz leer, wird diese Leiste zweizeilig und beschriftet alle Knöpfe (Klasse `wb-hoch`); `chooseBar()` prüft vorher, dass die Fläche dabei gleich groß bleibt, und wartet, bis kein Strich mehr läuft.
4. **Styles** in `web/static/css/app.css` unter einem eigenen Abschnitt ablegen. Auf der Tafel ist jede Werkzeug-Kachel ein CSS-Container (`container-type: size`), Größen dort also in `cqw`, `cqh` oder `cqmin` angeben, dann passt das Werkzeug in jede Kachelgröße. Wegen der Content-Security-Policy keine `style`-Attribute setzen, sondern `el.style.setProperty(…)`.
5. **Symbole und Töne** selbst erstellen: Symbole als SVG im Code zeichnen (siehe `arbeitsform.js`, `wuerfel.js`), Töne mit Web Audio erzeugen (`web/static/js/klang.js`). Keine fremden Icon-, Schrift- oder Tondateien.
6. **Tests** neben dem Server-Teil schreiben (siehe `timer_test.go`).

## Datenschutz im Überblick

- Es werden keine externen Ressourcen geladen. Die Content-Security-Policy erlaubt nur den eigenen Server.
- Der QR-Code wird auf dem Server erzeugt.
- SQLite enthält den PIN-Hash, die Lehrer-Konten (falls eingerichtet), die Adresse der Zentrale sowie die Unterrichtsvorlagen und Unterrichtsverläufe (Aufbau der Tafel ohne Schülerdaten). Schülerdaten liegen ausschließlich im RAM.
- Die Datenbankdateien darf unter Linux und macOS nur der Benutzer lesen, unter dem der Server läuft (`0600`, `store.Open` stellt das bei jedem Start sicher). Unter Windows gelten die Rechte des Ordners.
- Nach dem Verlassen der Tafel bleibt im RAM, was Mehrfach-Eingaben verhindert: bei der Abstimmung die zufällige Kennung der Geräte, die schon abgestimmt haben (ohne ihre Antwort), bei der Wortwolke Prüfwerte (SHA-256) aus Kennung und Wort. Beides verschwindet mit einer neuen Runde oder mit „Tafel beenden“.
- Gespeichert wird später nur, was die Lehrkraft ausdrücklich will (z. B. Sitzpläne), und nach Möglichkeit mit Kürzeln.

## Nächste Schritte

Ideen für die Weiterentwicklung stehen in der [Roadmap](../ROADMAP.md).
