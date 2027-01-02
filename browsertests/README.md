# Browser-Tests

Diese Tests starten das echte Programm und bedienen Tafel, Lehrkraft und Schüler in einem Browser, so wie im Unterricht. Sie laufen automatisch bei jedem Pull Request und auf dem Hauptzweig.

| Datei | Prüft |
|---|---|
| `tests/abstimmung.spec.js` | Hinweis auf Feedback: Frage eintragen, vorherige Eingabe zurückholen, abstimmen |
| `tests/anmelden.spec.js` | PIN, Sperre nach Fehlversuchen, Abmelden, Neuladen |
| `tests/auswahl.spec.js` | Seite „Neue Tafel“: wartende Anzeige antippen, laufende Tafeln, passt auf verschiedene Bildschirme; Demo-Tafel von der Startseite und aus dem Menü starten |
| `tests/beitreten.spec.js` | wartende Anzeige, Raumcode, Link aus dem QR-Code, einzeilige Kopfzeile auf dem Handy, Verlassen, Tafel beenden |
| `tests/demo.spec.js` | Demo-Tafel: ausgefüllte Phasen, erfundene Klasse macht mit, ein echtes Gerät kommt dazu |
| `tests/gruppen.spec.js` | Schüler wählen ihre Gruppe selbst: volle Gruppe, wechseln, Höchstzahl durch die Lehrkraft überschreiten, sperren und wieder öffnen, Themen, Auflösen und Rückgängig |
| `tests/hintergrund.spec.js` | mitgelieferte Motive wählen, Tafel zeigt sie, Werkzeuge liegen davor |
| `tests/klasse-unten.spec.js` | Bereich „Klasse“ unter der Bühne: nur bei genug Platz, zuerst ohne Namen, Hilfe erledigen, Mitteilung, Namen ziehen, Tipp zum Vollbild |
| `tests/konten.spec.js` | Lehrer-Konten einrichten, Start-PIN, eigene Tafeln, Vorlagen freigeben, PIN ändern und zurücksetzen, Konto löschen |
| `tests/leeren.spec.js` | Tafel leeren und zurücknehmen, Inhalte bleiben |
| `tests/lehrkraft-ansicht.spec.js` | Name und kleine Leiste verdecken die Kachel nicht, Antippen der Ecke nimmt nichts versehentlich von der Tafel, Brief-Symbol in der Klassenliste |
| `tests/leiste.spec.js` | Werkzeugleiste und Favoriten, „Alle Werkzeuge“ mit „Einstellen“, Antippen wählt nur aus, Kachel-Menü, Phasen blättern, Einstellungsfenster rechts |
| `tests/orte.spec.js` | Ort angeben (einzeln und als Gruppe), Anzahlen auf der Tafel, Liste nach Orten, Rückruf, Netzausfall ohne Verlust, Verlassen |
| `tests/platz.spec.js` | volle Tafel: Kacheln rücken für ein neues Werkzeug zusammen (Klick und Hineinziehen) und danach zurück; Doppelklick legt jedes Werkzeug auf die Tafel |
| `tests/serverstatus.spec.js` | Fenster „Serverstatus“: Zahlen, Aktualisierung, Warnungen |
| `tests/sitzplan.spec.js` | Sitzplan: Vorlagen, Zufall, Antippen, Ziehen und Tastatur, Platz bleibt ohne Verbindung, Sicht vom Pult, gleiche Namen, Datei und PDF, schmales Gerät |
| `tests/team.spec.js` | Zu zweit an einer Tafel: einladen, mitsteuern, aufhören, entfernen; nachfragen statt überschreiben; Rückgängig nur für eigene Striche; Anzeige in der Kopfzeile |
| `tests/timer.spec.js` | Timer auf allen Geräten: Start, Pause, Ende, Zurücksetzen |
| `tests/verbindung.spec.js` | Netzausfall bei Schülern, Tafel und Lehrkraft |
| `tests/verlauf.spec.js` | Unterrichtsverlauf: Phasen wechseln, Stand behalten, Vorschau, speichern, löschen und zurücknehmen; Vorlage laden und zurückholen |
| `tests/vorlagen.spec.js` | Liste der Vorlagen mit Reitern, speichern, umbenennen, löschen; Prüfung mit drei Zeiten; noch einmal abstimmen; Aussehen der laufenden Tafel bleibt |
| `tests/whiteboard.spec.js` | Große Ansicht: hohe, beschriftete Leiste nur bei freiem Platz, Wechsel nie mitten im Strich |
| `tests/whiteboard-text.spec.js` | Text im Whiteboard tippen: live auf der Tafel, markieren und ändern, Umbruch am Rand, Bildschirmtastatur, Netzausfall |
| `tests/zentrale.spec.js` | Anmeldung über die Schulapp-Zentrale: Lehrkraft ohne PIN, Kind direkt in der Tafel seiner Klasse, Gast mit Raumcode, Alle abmelden; Kind bekommt auf einem anderen Gerät Ort und Meldung zurück; Klassenliste zeigt, wer noch nicht angemeldet ist; Liste vorab: Sitzplan und Gruppen vorbereiten, Hinweis „nicht in Klasse“; ungültiger Schlüssel |

Jeder Test schlägt außerdem fehl, wenn auf einer Seite ein JavaScript-Fehler auftritt oder eine Seite etwas aus dem Internet laden will.

## Selbst ausführen

Nötig sind Go und Node.js ab Version 20. Zum Bauen und Benutzen der DigiLernbühne braucht man Node.js nicht.

```sh
cd browsertests
npm ci                                             # einmalig
npx playwright install --only-shell chromium       # einmalig, lädt den Testbrowser
npm test                                           # alle Tests
npm test -- tests/timer.spec.js                    # nur eine Datei
```

Das Programm wird dabei aus dem aktuellen Quelltext gebaut. Bei einem Fehler liegen Bildschirmfotos unter `ergebnisse/`, in der CI als Datei `browsertests-bericht` am Lauf.

## Neue Tests

- `hilfen/buehne.js` enthält die Bausteine: `server` (eigener Server je Test, eigener Port, eigener Datenordner), `geraet()` (ein weiteres Gerät) und `leitung` (Verbindung, die sich mit `trenne()` und `verbinde()` unterbrechen lässt).
- Keine festen Wartezeiten, sondern mit `expect` auf das warten, was auf dem Bildschirm stehen soll.
- Nur erfundene, neutrale Daten verwenden, bei Namen zum Beispiel Tiere.

Verwendet wird [Playwright](https://playwright.dev) (Apache-2.0), nur für die Tests.
