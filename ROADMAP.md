# Roadmap

Die DigiLernbühne wächst Schritt für Schritt. Auf dieser Seite stehen **Ideen**, über deren Reihenfolge noch nicht entschieden ist. Was davon kommt und wann, hängt davon ab, was sich im Unterricht bewährt. Rückmeldungen und Vorschläge sind als [Issue](https://github.com/Obi-Wahn/digilernbuehne/issues) willkommen.

Für alle Ideen gilt weiter: offline im Schulnetz, keine Schülerkonten, Schülerdaten nur im Arbeitsspeicher.

## Schon da

Timer, Meldungen (auf Wunsch mit Ort im Schulgebäude und Rückruf), Mitteilungen an Schüler (auch mit Dateien), Zufallsauswahl, Gruppen bilden, Arbeitsform und Ampel, Uhr, Würfel, Aufgabe, Beitreten per QR-Code, Links, Abstimmung, Bild (auch PDF-Seiten), Wortwolke, Whiteboard (mit Apple Pencil und Surface-Stift) und Schul-Apps. Dazu Unterrichtsvorlagen (acht liegen bei) und Unterrichtsverläufe mit mehreren Phasen, eine Demo-Tafel mit erfundener Klasse, eigene Konten für Lehrkräfte, eine frei anordenbare Bühne mit Hintergründen und Motiven, ein dunkler und ein heller Modus für alle Ansichten sowie fertige Programmdateien für Windows, macOS, Linux und den Raspberry Pi. Was sich in welcher Version geändert hat, steht bei den [Releases](https://github.com/Obi-Wahn/digilernbuehne/releases).

## Ideen

### Sicherheit und Betrieb

- **Sicherheit gezielt prüfen:** Tests dafür, dass Schülergeräte keine Aktionen der Lehrkraft auslösen und keine nicht freigegebenen Inhalte abrufen können, dass Raumcodes nicht einfach zu erraten sind und dass der Server auch bei vielen gleichzeitigen Verbindungen stabil bleibt.
- **HTTPS als Option:** verschlüsselte Verbindungen im Schulnetz, z. B. mit einem eigenen oder selbst signierten Zertifikat. Damit wären auch Mikrofon oder Kamera im Browser möglich.
- **Feste Adresse per mDNS:** den Server ohne Einrichtung als `digilernbuehne.local` erreichbar machen.

### Unterricht

- **Unterrichtsvorlagen erweitern:** auf Wunsch Bilder und Dateien mitspeichern (brauchen Platz auf dem Server).
- **Whiteboard erweitern:** mehrere Seiten, Text und Formen, Zeichnen direkt an einer Touch-Tafel und auf Wunsch einzelne Schüler mitzeichnen lassen.
- **Feedback und Stimmungsbarometer:** kurze Rückmeldung am Ende der Stunde, auf der Tafel nur als Summe.
- **Schülerbeiträge:** Texte oder Fotos von Schülergeräten, die erst nach Freigabe der Lehrkraft auf der Tafel erscheinen.
- **Sitzplan:** nur wenn die Lehrkraft ihn ausdrücklich speichern will, möglichst mit Kürzeln.
- **Punktetafel** für Gruppen oder Teams.
- **Lautstärke-Messung** über das Mikrofon der Tafel, ausgewertet nur im Browser (braucht HTTPS).
