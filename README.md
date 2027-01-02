# DigiLernbühne

[![CI](https://github.com/Obi-Wahn/digilernbuehne/actions/workflows/ci.yml/badge.svg)](https://github.com/Obi-Wahn/digilernbuehne/actions/workflows/ci.yml)

**Die digitale Tafel für den Unterricht, die im Schulnetz bleibt.** Timer, Aufgaben, Abstimmungen, Meldungen, Gruppen und mehr, gesteuert vom Gerät der Lehrkraft und gezeigt auf der Tafel. Schülerinnen und Schüler machen mit dem Handy, Tablet oder Laptop mit, ohne Konto und ohne App.

![Die Tafel mit Aufgabe, Timer, Arbeitsform und Ampel, Meldungen, Abstimmung und QR-Code zum Beitreten](docs/bilder/tafel.png)

- **Offline:** läuft komplett im Schulnetz, ohne Internet, ohne Cloud, ohne CDNs oder externe Schriften.
- **Datensparsam:** keine Konten für Schüler, kein Tracking. Namen, Stimmen und Dateien liegen nur im Arbeitsspeicher und sind mit „Tafel beenden“ weg.
- **Eine Datei:** der Server ist ein einzelnes Programm für Windows, Linux, macOS und den Raspberry Pi. Alle anderen Geräte brauchen nur einen Browser.

## Drei Ansichten

| Tafel | Lehrkraft | Schüler |
|---|---|---|
| Großanzeige im Klassenraum (`/tafel`). Zeigt nur, was die Lehrkraft auf die Bühne legt. | Steuerung aller Werkzeuge (`/lehrkraft`), mit PIN geschützt. Werkzeuge auf die Bühne ziehen, anordnen, einstellen. | Beitritt per QR-Code oder Raumcode (`/schueler`) mit frei gewähltem Namen oder Kürzel. |

<p align="center">
  <img src="docs/bilder/lehrkraft.png" alt="Ansicht der Lehrkraft: links die Favoriten, in der Mitte die Bühne, rechts das Fenster „Meldungen“ mit allen Schülern: wer Hilfe braucht, wer fertig ist und wer arbeitet" width="68%">
  &nbsp;
  <img src="docs/bilder/schueler-handy.png" alt="Ansicht auf dem Handy eines Schülers: Timer, Arbeitsform, Meldeknöpfe und Abstimmungsergebnis" width="24%">
</p>

So läuft eine Abstimmung: Die Schüler tippen auf ihren Geräten, die Tafel zählt mit und zeigt das Ergebnis, sobald die Lehrkraft die Abstimmung beendet.

![Abstimmung: Auf der Tafel steigt die Zahl der Stimmen, auf dem Handy wird eine Antwort angetippt, am Ende erscheint das Ergebnis als Balken](docs/bilder/abstimmung.gif)

Alle Namen und Inhalte in den Bildern sind erfunden.

## Schnellstart

1. **Herunterladen:** Unter [Releases](https://github.com/Obi-Wahn/digilernbuehne/releases/latest) die passende Datei für den Rechner holen, der als Server laufen soll:

   | Rechner | Datei |
   |---|---|
   | Windows | `digilernbuehne-windows-amd64.exe` |
   | Mac mit Apple-Chip (M1 und neuer) | `digilernbuehne-darwin-arm64` |
   | Mac mit Intel-Chip | `digilernbuehne-darwin-amd64` |
   | Linux-PC | `digilernbuehne-linux-amd64` |
   | Raspberry Pi mit 64-Bit-System (Pi 3, 4, 5) | `digilernbuehne-linux-arm64` |
   | Raspberry Pi mit 32-Bit-System | `digilernbuehne-linux-armv7` |

2. **Starten:**
   - **Windows:** Datei doppelklicken. Meldet sich SmartScreen, auf „Weitere Informationen“ und „Trotzdem ausführen“ klicken. Fragt die Firewall, den Zugriff im privaten Netzwerk erlauben.
   - **macOS:** Im Terminal `chmod +x digilernbuehne-darwin-*` und dann `./digilernbuehne-darwin-arm64` (bzw. `-amd64`). Blockiert macOS das Programm, unter Systemeinstellungen › Datenschutz & Sicherheit „Dennoch öffnen“ wählen.
   - **Linux und Raspberry Pi:** `chmod +x digilernbuehne-linux-*` und dann z. B. `./digilernbuehne-linux-arm64`.

   Beim ersten Start zeigt das Programm die **PIN für die Lehrkraft** und die Adressen an. Das Fenster offen lassen, solange die Tafel gebraucht wird.

3. **Im Browser öffnen** (`<server>` ist der Name oder die IP-Adresse des Server-Rechners im Schulnetz):
   - Auf dem Tafelrechner `http://<server>:8080/tafel`. Die Anzeige zeigt Datum, Uhrzeit und einen dreistelligen Anzeigecode.
   - Auf dem Gerät der Lehrkraft `http://<server>:8080/lehrkraft`, PIN eingeben und die wartende Anzeige wählen. Die neue Tafel erscheint dort sofort.
   - Die Schüler scannen den QR-Code auf der Tafel oder öffnen `/schueler` und geben den Raumcode ein.

Mit „Tafel beenden“ kehrt die Anzeige zu Datum und Uhrzeit zurück, und alle Daten der Stunde sind gelöscht. Eine Tafel lässt sich mit „Ohne Anzeige“ auch ohne wartende Anzeige anlegen. Auf dem Tafelrechner öffnet man dann den angezeigten Link (`/tafel?raum=CODE`) oder gibt den Raumcode ein.

**Für die Schul-IT:** Dauerhafter Betrieb (z. B. als Dienst auf dem Raspberry Pi), feste Adresse für den QR-Code, alle Optionen, eigene Konten für Lehrkräfte, PIN zurücksetzen und Aktualisieren stehen in [docs/BETRIEB.md](docs/BETRIEB.md).

## Werkzeuge

| Werkzeug | Tafel | Lehrkraft | Schüler |
|---|---|---|---|
| Timer | Countdown, Stoppuhr oder „bis Uhrzeit“ als Kreis oder Balken, Gong am Ende; für Prüfungen bis zu drei Zeiten („Zeit A, B, C“) mit Endzeit und Restzeit | Art wählen, einstellen, starten, pausieren, Gong an/aus; beim Countdown zwei weitere Zeiten mit Verlängerung in Minuten | dieselbe Anzeige |
| Meldungen | nur Anzahlen „fertig“ und „Hilfe“, auf Wunsch auch je Ort | alle Schüler mit Namen: wer Hilfe braucht oben, dann „Fertig“, dann „Arbeitet“ (nichts gemeldet), abhaken; auf Wunsch nach dem Ort fragen, wenn die Klasse im Schulgebäude verteilt arbeitet, und dafür Orte vorgeben | „Ich bin fertig“ oder „Ich brauche Hilfe“; eigenen Ort antippen oder eintippen, in Gruppen gilt er für alle; nach einem Rückruf „Ich bin wieder da“ |
| Mitteilung | nur Mitteilungen an alle, die neueste groß; bei Dateien nur ein Hinweis; Mitteilungen an einzelne nie | kurze Mitteilung (bis 300 Zeichen) an alle oder an einen Schüler schicken (Strg+Enter), auf Wunsch mit bis zu 5 Dateien (PDF, Bilder, Word, Excel, PowerPoint, LibreOffice, Text, je bis 20 MB); Adressen im Text werden zu Links; sehen, wer gelesen hat, zurücknehmen; beim Senden automatisch für Schülergeräte freigegeben | neue Mitteilung erscheint groß über allem mit leisem Ton und „OK, gelesen“, Dateien zum Herunterladen; Mitteilungen an alle und an sich selbst in der Kachel |
| Zufallsauswahl | gezogener Name, kurz spannend aufgedeckt | ziehen, „jeder nur einmal pro Runde“, Verlauf | nur „Du bist dran!“ |
| Gruppen bilden | alle Gruppen mit Farbe, Nummer und auf Wunsch Thema | zufällig nach Anzahl oder Größe bilden, oder die Schüler bis zu einer Höchstzahl selbst wählen lassen und dann sperren; einzelne umsetzen, „Fehlt heute“, Übrige verteilen, Themen, Rückgängig | die eigene Gruppe; beim Selbstwählen alle Gruppen mit freien Plätzen |
| Sitzplan | den Plan mit Vornamen, dazu Tafel oder Bildschirm, Fenster- und Türseite | Tische nach Vorlage aufstellen (Reihen, Einzeltische, U-Form, Doppel-U, U mit Innentischen, Vierer- und Sechsertische, Fischgräte, Stuhlkreis) und jederzeit verschieben (auf Wunsch mit Raster), drehen, dazustellen oder löschen; Namen durch Ziehen oder Antippen setzen oder zufällig verteilen, Plätze festhalten oder freihalten; Sicht vom Pult (Vorgabe) oder der Klasse; als Datei zum Wiederhochladen oder als PDF speichern | nur der eigene Platz |
| Arbeitsform und Ampel | Symbol für Still-, Partner-, Gruppenarbeit oder Gespräch und eine Ampel (Ruhe, Flüstern, Sprechen) | umschalten | dieselbe Anzeige |
| Uhr | analoge oder digitale Uhr mit Datum | analog an/aus | dieselbe Anzeige |
| Würfel | 1 bis 6 Würfel mit Animation und Summe | würfeln, Anzahl wählen | dieselbe Anzeige |
| Aufgabe | Überschrift und Schritte mit bis zu drei Ebenen (1. / 1.1, 1. / a) / i) oder Punkte) oder freier Text, in drei Schriftgrößen; beim Durchgehen ist der aktuelle Schritt hervorgehoben, erledigte haben einen Haken; bei angehängten Dateien ein Hinweis | eine Zeile pro Schritt, Tab rückt ein; Schritte durchgehen (weiter, zurück, anklicken); für Schüler freigeben; Dateien anhängen | Aufgabe, wenn freigegeben; angehängte Dateien zum Herunterladen (auch ohne Freigabe des Textes) |
| Beitreten (QR-Code) | QR-Code zum Beitreten, darunter (in breiten Kacheln daneben) Adresse des Servers und Raumcode; wächst mit der Kachel | Adresse und Raumcode einzeln ein- oder ausblenden | – (Schüler sind schon beigetreten) |
| Links | Links als Liste, mit QR-Code je Link oder ein Link groß mit QR-Code | Links eintragen (ohne Protokoll wird `https://` ergänzt, `http://` nur wenn angegeben), sortieren, bearbeiten, einzeln aus- und einblenden | Knöpfe zum Antippen, öffnen im neuen Tab |
| Abstimmung | Frage mit Antworten (A, B, C …); das Ergebnis als Balken mit Anzahl und Prozent erst, wenn die Lehrkraft es zeigt oder die Abstimmung beendet | Frage und 2 bis 8 Antworten eingeben (Vorlagen wie Ja/Nein, A bis D, Schulnoten; Feedback-Frage zur Stunde mit einem Klick), live mitzählen, beenden, wieder öffnen, Stimmen löschen, noch einmal abstimmen und mit dem vorigen Ergebnis vergleichen | Antwort antippen, ändern oder zurücknehmen; nach Freigabe das Ergebnis mit eigener Antwort markiert |
| Bild | ein Bild (PNG, JPEG, WebP) oder eine PDF-Seite randlos in der Kachel, ganz oder die Kachel füllend; ist das Original-PDF verteilt, ein kleiner Hinweis „Datei auf euren Geräten“ | bis zu 30 Bilder hochladen (Knopf, Hineinziehen oder Strg+V), eins zeigen, blättern, löschen; Kachel ans Bild anpassen; PDF: Seiten wählen, die als Bilder hochgeladen werden, auf Wunsch das Original-PDF zusätzlich verteilen | das gezeigte Bild, antippen öffnet es groß; Knopf zum Herunterladen des Original-PDFs |
| Wortwolke | nur freigegebene Wörter als Wolke, häufige Wörter größer; füllt die Kachel | Frage oder Impuls, Wörter pro Gerät (1, 3, 5, 10, beliebig), Wörter freigeben oder ablehnen, einzeln wieder von der Tafel nehmen | Wörter schicken und sehen, ob sie freigegeben sind |
| Whiteboard | die Striche der Lehrkraft live, auf Wunsch auf Karo, Linien oder Punkten; Farben passend zum Farbschema der Tafel | schreiben und zeichnen mit Stift, Finger oder Maus; Stift, Textmarker, Radierer, 8 Farben, Stiftgröße stufenweise per Schieberegler, gerade Linien, Pfeile und Formen (Strich am Ende kurz stillhalten: Linie mit 15°-Einrasten, Pfeil mit einer oder zwei Spitzen, Dreieck, Viereck, Rechteck, Kreis, Ellipse; abschaltbar), Formen-Menü mit Koordinatensystem, Zahlenstrahl, Tabelle und Sprechblase (auf die Fläche ziehen oder in der gewünschten Größe aufziehen), Text tippen (Stelle antippen und schreiben, die Tafel zeigt es live; später ändern, verschieben, umfärben, größer oder kleiner ziehen), durch schnelles Drüberkritzeln löschen (abschaltbar), Markieren (Geschriebenes, Formen, Texte und Bilder umkreisen oder antippen, dann verschieben oder löschen), Laserpointer (roter Punkt, der Stift, Finger oder Maus folgt, oder Leuchtstrich zum Umkreisen, der nach 3 Sekunden von selbst verschwindet), Bilder und PDF-Seiten einfügen (frei verschiebbar und an der Ecke größer oder kleiner zu ziehen, oder als feste Seite zum Beschriften), Rückgängig und Wiederholen, „Große Ansicht“ über den ganzen Bildschirm (mit „Alles löschen“, „Tafel füllen“, „Neue Seite“, „Seite löschen“, „PDF/Bild“ und „Schüler groß“ direkt in der Leiste), „Tafel füllen“ (Kachel über die ganze Tafel und zurück), als Bild speichern (mit Papier), alles löschen. Apple Pencil (iPad) und Surface-Stift mit Druckstärke; ist ein Stift erkannt, darf die Hand aufliegen, und der Stift hat immer Vorrang vor Fingern. Die Radiertaste des Surface-Stifts radiert; „Bei allen Schülern groß zeigen“, „Schüler dürfen als Bild speichern“ (an oder aus) | dieselbe Anzeige, mit Knopf „Groß“ im Vollbild über den ganzen Bildschirm (bleibt live); als Bild speichern, wenn die Lehrkraft es erlaubt |
| Schul-Apps | die Apps der Schulapp-Zentrale als Kacheln mit Symbol und Namen; ein Tipp öffnet die App in einem neuen Tab; füllt die Kachel | Adresse der Zentrale unter „Menü ▾ → Einstellungen der Schule“ (gilt für alle Tafeln, ohne Angabe `http://` und Port 8000), einzelne Apps ausblenden, nur Symbole zeigen | dieselben Kacheln zum Antippen |

Links neben der Bühne steht eine schmale Leiste mit den Favoriten der Lehrkraft und allem, was gerade auf der Tafel liegt. Die übrigen Werkzeuge öffnet „Alle Werkzeuge“, geordnet in vier Gruppen; ein Stern holt ein Werkzeug fest in die Leiste. Das merkt sich jedes Gerät für sich, und die Leiste lässt sich einklappen. An jeder Kachel auf der Bühne erscheint beim Zeigen oder Antippen eine kleine Leiste: von der Tafel nehmen, Einstellungen und „⋮“ für ganze Bühne oder „Festhalten“ gegen versehentliches Verschieben. Antippen wählt eine Kachel nur aus; ihre Einstellungen öffnet erst der Knopf in dieser Leiste, immer am rechten Rand. Ist die Tafel sehr breit, bleibt unter der Bühne Platz: Dort steht dann „Klasse“ im Überblick mit der Zahl der Hilferufe und der längsten Wartezeit, wer fertig ist, Mitteilung an alle und Namen ziehen. Weil der Bildschirm oft gespiegelt ist, stehen dort zuerst nur Zahlen, Namen erst nach „Namen zeigen“. Gruppen, Meldungen, Mitteilung, Sitzplan und Zufallsauswahl tragen in der Leiste ein kleines Regler-Zeichen: Solange sie nicht auf der Tafel liegen, öffnet ein Klick ihre Einstellungen. Mit „Einstellen“ unter „Alle Werkzeuge“ lässt sich jedes Werkzeug vorbereiten, bevor die Klasse es sieht.

Der Knopf mit der Schülerzahl oben rechts öffnet den Bereich „Klasse“. Dort sieht die Lehrkraft alle verbundenen Schüler mit ihren Meldungen (wer Hilfe braucht, steht oben, mit Wartezeit, ein Klick markiert sie als erledigt), Gruppe und „dran“. Sie kann an alle oder an einzelne schreiben und sieht, ob gelesen wurde. Außerdem kann sie dort einen Namen ziehen. Der Bereich nutzt nur die Daten der Werkzeuge Meldungen, Mitteilung, Zufallsauswahl und Gruppen und speichert nichts selbst. Die Zufallsauswahl nutzt nur die Namen der gerade verbundenen Schüler, Gruppen und Sitzplan kennen zusätzlich die Klassenliste der Schulapp-Zentrale, falls es eine gibt. Gespeichert wird keine Namensliste. Wer die Tafel verlässt, verschwindet auch aus Gruppen und Verlauf. Reißt nur die Verbindung ab, bleibt ein Schüler mit Meldung, Ort und Gruppe als „offline“ in der Liste, und beim Wiederkommen ist alles noch da; mit „✕“ nimmt ihn die Lehrkraft heraus. Auf dem Sitzplan bleibt ein vergebener Platz mit Namen in jedem Fall bestehen.

Kommen die Kinder über die Schulapp-Zentrale und gibt sie die Klassenliste mit, steht unten in der Liste auch, wer noch nicht angemeldet ist. Die Liste kommt, sobald die Lehrkraft die DigiLernbühne aus der Zentrale öffnet (mit einer älteren Zentrale erst mit dem ersten Kind).

Damit lässt sich die Stunde vorbereiten, bevor ein Kind da ist: Im Sitzplan stehen alle Kinder der Klasse unter „Ohne Platz“, und „Gruppen bilden“ verteilt die ganze Klasse. Kursive Namen sind noch nicht angemeldet. Meldet sich ein Kind an, hat es schon seinen Platz und seine Gruppe. „Fehlt heute“ gilt für Sitzplan und Gruppen gemeinsam und endet, wenn sich das Kind doch anmeldet. Wer nicht auf der Klassenliste steht, etwa ein Gast mit Raumcode, trägt bei der Lehrkraft den Hinweis „nicht in Klasse“. Eine Tafel ohne verbundenes Gerät wird nach 2 Stunden verworfen; für den nächsten Tag lässt sich der Sitzplan als Datei sichern.

Arbeitet die Klasse im Gebäude verteilt, ordnet „Orte“ die Liste danach, wer wo ist; ein Ort mit Hilferuf steht oben. Im Fenster „Meldungen“ steht der Ort ebenfalls bei jedem Namen. „Alle zurückrufen“ schickt eine Mitteilung und zählt, wer sich zurückgemeldet hat. Die Lehrkraft kann Schüler auch selbst abhaken. Der Zähler kennt nur Meldungen von Geräten und ersetzt keine Anwesenheitskontrolle. Ein gesperrtes Handy oder eines ohne WLAN bekommt den Rückruf womöglich nicht, deshalb am besten zusätzlich im Timer mit „bis Uhrzeit“ eine feste Rückkehrzeit zeigen.

Alle Symbole sind selbst als SVG gezeichnet, der Gong wird im Browser erzeugt. Browser spielen Töne meist erst ab, wenn einmal auf die Tafel geklickt wurde (z. B. auf „Vollbild“).

## Vorlagen und Unterrichtsverlauf

- **Vorlagen:** Unter „Vorlagen“ speichert die Lehrkraft den Aufbau einer Tafel und lädt ihn später wieder. 17 Vorlagen liegen bei. Für den Unterricht: Stundeneinstieg, Tafelanschrieb, Abschlussrunde, Stillarbeit, Ich – Du – Wir, Gruppenarbeit, Gruppenpuzzle, Stationenlernen, Wochenplan oder Lernzeit, Präsentationen, Diskussion oder Debatte, Prüfung und Vertretungsstunde. Für das Schulleben: Klassenrat, Projekttag, Tag der offenen Tür und Erster Schultag. Eine laufende Tafel behält beim Laden ihren Hintergrund und ihre Farben, auch für neue Phasen; das gespeicherte Aussehen gilt, wenn eine neue Tafel mit der Vorlage beginnt. Nach dem Laden lässt sich die vorherige Tafel mit allen Ergebnissen zurückholen.
- **Unterrichtsverlauf:** Unter „Verlauf planen“ reiht die Lehrkraft bis zu 12 Vorlagen oder leere Tafeln als Phasen aneinander und speichert sie unter einem Namen. Ein eigener Verlauf bringt das Aussehen seiner Phasen mit. Bei jeder Phase stehen ihre Werkzeuge, und ein Klick zeigt sie als Vorschau auf der Bühne der Lehrkraft. Die Tafel der Klasse ändert sich dabei nicht. Eine Beispielstunde liegt bei. Starten lässt sich ein Verlauf auf einer laufenden Tafel oder gleich beim Anlegen („Womit beginnen?“).
- **Im Unterricht** steht oben die gezeigte Phase, zum Beispiel „2/5 Erarbeitung“. „Weiter“, der Pfeil zurück oder ein Tipp auf den Namen mit der Liste aller Phasen wechselt; von selbst wechselt nichts. Jede Phase behält ihren Stand, zum Beispiel Tafelbild, Wortwolke und Abstimmung. Countdown und Stoppuhr halten beim Verlassen der Phase an. „Bis Uhrzeit“ und ein Countdown mit weiteren Zeiten laufen weiter. Bilder, Mitteilungen, Meldungen und Gruppen gelten für alle Phasen. „Verlauf löschen“ (unter „Vorlagen ▾ → Verlauf planen“) nimmt den Verlauf von der Tafel: Die gezeigte Phase bleibt stehen, gespeicherte Verläufe bleiben erhalten, und mit „Rückgängig“ kommt er kurz danach noch zurück.

## Lehrer-Konten

Anfangs nutzen alle Lehrkräfte eine gemeinsame PIN. Auf Wunsch bekommt jede ein eigenes Konto mit Name oder Kürzel und eigener PIN („Lehrer-Konten“ im Menü „Mehr“ der Seite „Neue Tafel“ oder im Menü einer laufenden Tafel). Dann sieht jede Lehrkraft nur ihre eigenen Tafeln und kann für eine Stunde zu zweit andere zum Mitsteuern einladen. Vorlagen und Verläufe sind privat, bis man sie für alle freigibt. Ein Verwaltungskonto legt die Konten an und hilft bei vergessenen PINs. Einzelheiten stehen in [docs/BETRIEB.md](docs/BETRIEB.md#lehrer-konten).

## Mit der Schulapp-Zentrale

Läuft die DigiLernbühne über die [Schulapp-Zentrale](https://github.com/Obi-Wahn/schulapp-control-center), kommen Lehrkräfte mit „Admin-Bereich“ und ihrem Konto aus der Zentrale an, ohne PIN. Beim Anlegen einer Tafel wählen sie eine ihrer Klassen. Angemeldete Kinder tippen in der Zentrale auf die Kachel und landen mit ihrem Namen direkt in der Tafel ihrer Klasse, ohne Raumcode. Die PIN, der Raumcode und frei gewählte Namen funktionieren weiter. Ohne Zentrale ändert sich nichts. Einzelheiten stehen in [docs/BETRIEB.md](docs/BETRIEB.md#schulapp-zentrale).

## Demo-Tafel

Zum Ausprobieren und Vorführen gibt es „Demo-Tafel starten“: auf der Startseite (danach PIN eingeben), auf der Seite „Neue Tafel“ und im „Menü ▾“ einer laufenden Tafel. Es braucht dafür keine weiteren Geräte. Acht der mitgelieferten Vorlagen erscheinen als ausgefüllte Phasen zum Thema Wasserkreislauf, danach folgen weitere Werkzeuge wie Bild, Mitteilung, Zufallsauswahl und Würfel und ein Sitzplan. Dazu gehört eine erfundene Klasse mit 24 Schülern: Sie stimmt ab, schickt Wörter, liest Mitteilungen, meldet sich und lässt sich in Gruppen einteilen, auch wenn du eigene Fragen stellst oder andere Vorlagen anhängst. Mit „Selbst als Schüler mitmachen“ siehst du die Schüleransicht. Alle Ansichten tragen den Hinweis „Demo“. Andere Tafeln bleiben unberührt, und mit „Tafel beenden“ ist die Demo wieder weg. Nicht dabei sind die Schul-Apps, weil sie eine Zentrale brauchen.

## Datenschutz

- Es gibt keine Schülerkonten und keine gespeicherte Namensliste. Mit der Schulapp-Zentrale kommen Kinder mit ihrem Namen aus der Zentrale; auch dann speichert die DigiLernbühne davon nichts, Name und Klasse liegen nur im Arbeitsspeicher. Die Datenbank auf dem Server enthält nur die PIN (als Hash), Lehrer-Konten, falls eingerichtet (Name oder Kürzel und PIN als Hash, keine E-Mail-Adressen und keine Anmeldezeiten; bei Konten aus der Schulapp-Zentrale Name und Kennung der Zentrale, ohne PIN), Einstellungen wie die Adresse der Schulapp-Zentrale sowie die Unterrichtsvorlagen und Unterrichtsverläufe der Lehrkräfte.
- Unterrichtsvorlagen und Unterrichtsverläufe speichern nur den Aufbau der Tafel: Werkzeuge, Anordnung, Raster, Hintergrund, Kachelfarben und Einstellungen der Werkzeuge (z. B. Aufgabentext, Timer-Dauer, Fragen von Abstimmung und Wortwolke, Links, Whiteboard-Zeichnung der Lehrkraft). Nichts von Schülern (Namen, Stimmen, Wörter, Meldungen, Gruppen), keine hochgeladenen Bilder oder Dateien und kein eigenes Hintergrundbild. Mit der gemeinsamen PIN sehen alle Lehrkräfte dieselben Vorlagen und Verläufe, mit Lehrer-Konten nur eigene und freigegebene. Als Datei lassen sie sich auf einen anderen Server mitnehmen.
- Was während einer Stunde in den Phasen eines Verlaufs entsteht, auch in gerade nicht gezeigten, liegt nur im Arbeitsspeicher und ist mit „Tafel beenden“ gelöscht. Verlässt ein Schüler die Tafel, werden seine Daten auch in den ruhenden Phasen gelöscht.
- Die Tafel zeigt bei Meldungen nur Anzahlen. Namen sieht nur die Lehrkraft.
- Orte geben die Schüler selbst an, Geräte werden nicht geortet. Wer wo ist, sieht nur die Lehrkraft; Schüler sehen nur den Ort der eigenen Gruppe. Die Tafel zeigt Anzahlen je Ort nur, wenn die Lehrkraft es einschaltet, und selbst eingetippte Orte nur als „anderer Ort“.
- Reißt die Verbindung eines Schülers ab, behält der Server Name, Meldung, Ort, Gruppe und Mitteilungen an ihn im Arbeitsspeicher, bis er die Tafel verlässt, die Lehrkraft ihn aus der Liste nimmt, die Zentrale ihn abmeldet oder die Tafel endet. Wiedererkannt wird er am Browser-Tab, mit der Schulapp-Zentrale an der Kennung des Kindes, nie am Namen. Nur der Sitzplan vergleicht auch Namen. Diese Kennung liegt nur im Arbeitsspeicher und geht an kein anderes Schülergerät und nicht an die Tafel.
- Die Klassenliste der Schulapp-Zentrale sieht nur die Lehrkraft, deren Tafel für diese Klasse läuft. Sie liegt nur im Arbeitsspeicher, höchstens 12 Stunden oder bis „Alle abmelden“ in der Zentrale, auch über das Ende einer Tafel hinaus. So ist sie schon da, wenn die Kinder vor der Lehrkraft kommen. Auf die Tafel und die Schülergeräte kommen Namen daraus nur über Gruppen und Sitzplan, wenn die Lehrkraft sie freigibt. Wählen die Schüler ihre Gruppe selbst, sehen Gäste mit Raumcode nur freie Plätze und keine Namen.
- Abstimmung und Wortwolke sind anonym: Niemand sieht, wer wie abgestimmt oder welches Wort geschickt hat, auch die Lehrkraft nicht. Der Server merkt sich nur im Arbeitsspeicher, welches Gerät (zufällige Kennung, kein Name) schon abgestimmt bzw. wie viele Wörter geschickt hat. Verlässt ein Schüler die Tafel, bleibt seine Stimme in der Zählung, die Zuordnung zum Gerät wird gelöscht. Damit kein Wort nach einem Verbindungsabbruch doppelt zählt, bleiben bei der Wortwolke nur Prüfwerte bis zur neuen Runde oder „Tafel beenden“.
- Der Sitzplan liegt nur im Arbeitsspeicher und ist mit „Tafel beenden“ gelöscht. Wer einen Platz hat oder von Hand ergänzt wurde, bleibt bis dahin mit Namen auf dem Plan, auch ohne Verbindung; „Alles löschen“ entfernt ihn sofort. Die Tafel zeigt Vornamen (bei gleichen Vornamen mit Anfangsbuchstaben), ein Schülergerät nur den eigenen Platz ohne andere Namen. Datei und PDF entstehen im Browser der Lehrkraft und enthalten die Namen; der Server speichert sie nicht.
- Whiteboard-Striche liegen nur im Arbeitsspeicher und sind mit „Tafel beenden“ gelöscht. „Als Bild speichern“ entsteht im Browser des jeweiligen Geräts, der Server speichert nichts.
- Bilder und verteilte Dateien liegen nur im Arbeitsspeicher und sind mit „Tafel beenden“ gelöscht. Beim Hochladen entfernt der Server Metadaten: bei Bildern Aufnahmeort, Kameradaten und Kommentare, bei PDFs Autor, Titel, Programm und XMP-Daten, bei Word, Excel und PowerPoint die Dokumenteigenschaften (Autor, Firma, letzte Bearbeitung), bei LibreOffice die Metadaten und Druckerangaben. Geschützte PDFs bleiben unverändert; die Lehrkraft sieht das an der Datei. PDF-Seiten werden im Browser der Lehrkraft zu Bildern umgewandelt und enthalten keine Angaben aus dem PDF. Die Tafel zeigt von verteilten Dateien nur die Namen.
- Die Seiten laden nichts aus dem Internet. Die Content-Security-Policy erlaubt nur den eigenen Server, der QR-Code entsteht auf dem Server.

## Wie es weitergeht

Ideen für die nächsten Schritte stehen in der [Roadmap](ROADMAP.md). Wie ein neues Werkzeug hinzukommt, steht in [docs/ARCHITEKTUR.md](docs/ARCHITEKTUR.md).

## Selbst bauen

Es wird nur Go benötigt (Version siehe `go.mod`). Es gibt kein cgo und keinen Frontend-Build. Die Weboberfläche wird in die Programmdatei eingebettet.

Vor dem ersten Bauen einmal PDF.js holen (braucht Internet, nur beim Bauen, nicht im Betrieb):

```sh
go generate ./web   # lädt PDF.js in fester Version, prüft die Prüfsumme, legt es unter web/static/vendor ab
```

PDF.js (Mozilla, Apache-2.0) wandelt im Werkzeug „Bild“ PDFs in Seitenbilder um. Es wird nicht im Repository mitgeliefert. Ohne diesen Schritt läuft alles andere, nur PDFs lassen sich dann nicht zeigen.

```sh
go run .                                                       # direkt starten
go build -o digilernbuehne .                                   # für das eigene System
GOOS=linux GOARCH=arm64 go build -o digilernbuehne-pi .         # Raspberry Pi (64 Bit)
GOOS=linux GOARCH=arm GOARM=7 go build -o digilernbuehne-pi32 . # Raspberry Pi (32 Bit)
GOOS=windows GOARCH=amd64 go build -o digilernbuehne.exe .
GOOS=darwin GOARCH=arm64 go build -o digilernbuehne-mac .
go test ./...                                                  # Tests
```

Zusätzlich gibt es [Browser-Tests](browsertests/README.md), die Tafel, Lehrkraft und Schüler in einem echten Browser bedienen. Nur sie brauchen Node.js, zum Bauen und Benutzen ist es nicht nötig.

Die CI prüft bei jedem Pull Request und auf dem Hauptzweig Formatierung, Tests und Browser-Tests und baut alle Varianten. Fertige Programmdateien mit Prüfsummen (`SHA256SUMS.txt`) hängen an jedem [Release](https://github.com/Obi-Wahn/digilernbuehne/releases).

## Lizenz

MIT, siehe [LICENSE](LICENSE).
