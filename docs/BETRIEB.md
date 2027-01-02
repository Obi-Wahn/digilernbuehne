# Betrieb für die Schul-IT

Die DigiLernbühne ist eine einzige Programmdatei. Sie braucht keine Installation, keine Laufzeitumgebung und kein Internet. Was sie dauerhaft speichert (PIN-Hash, Lehrer-Konten, Einstellungen, Unterrichtsvorlagen und Unterrichtsverläufe), liegt in einem Datenordner, standardmäßig `daten` neben dem Ort, an dem das Programm gestartet wird.

## Netzwerk

- Der Server lauscht standardmäßig auf Port **8080** an allen Netzwerkschnittstellen. Tafelrechner, Lehrkraft- und Schülergeräte müssen diesen Port erreichen.
- Unter Windows fragt die Firewall beim ersten Start nach. Den Zugriff für private Netzwerke erlauben.
- Unter Linux mit aktiver Firewall den Port freigeben, z. B. `sudo ufw allow 8080/tcp`.
- Die Seiten laden nichts aus dem Internet. Der Server baut von sich aus nur dann eine Verbindung auf, wenn unter „Einstellungen der Schule“ („Menü ▾“ der Lehrkraft) eine Adresse der Zentrale eingetragen ist.

## Feste Adresse für den QR-Code

Der QR-Code auf der Tafel enthält die Adresse des Servers. Ohne Angabe nimmt das Programm die Adresse, mit der die Seite aufgerufen wurde (bei `localhost` eine IP-Adresse des Rechners). Hat der Server einen festen Namen im Schulnetz, sollte man ihn mit `-url` angeben, damit der QR-Code immer stimmt, auch nach einem Wechsel der IP-Adresse:

```sh
./digilernbuehne -url http://digilernbuehne.local:8080
```

Ein Raspberry Pi mit dem Hostnamen `digilernbuehne` ist mit Raspberry Pi OS im lokalen Netz meist automatisch als `digilernbuehne.local` erreichbar (mDNS). Ob das im eigenen Schulnetz klappt, hängt von dessen Einrichtung ab.

## Optionen

| Option | Standard | Bedeutung |
|---|---|---|
| `-addr` | `:8080` | Adresse und Port |
| `-daten` | `daten` | Ordner für die lokale SQLite-Datenbank |
| `-url` | automatisch | Adresse für QR-Code und Beitrittslink, z. B. `http://tafel.local:8080` |
| `-speicher-tafel` | `100` | höchstens so viele MB an Bildern und Dateien pro Tafel |
| `-speicher-gesamt` | `300` | höchstens so viele MB an Bildern und Dateien für alle Tafeln zusammen |
| `-max-schueler` | `60` | höchstens so viele Schüler pro Tafel |
| `-max-tafeln` | `50` | höchstens so viele Tafeln gleichzeitig |
| `-max-verbindungen` | `1000` | höchstens so viele verbundene Geräte gleichzeitig |
| `-pin <PIN>` | | PIN der Lehrkraft setzen und beenden |
| `-pin-stdin` | | PIN aus der ersten Zeile der Standardeingabe lesen, setzen und beenden |
| `-neue-pin` | | neue Zufalls-PIN erzeugen, anzeigen und beenden |
| `-pin-status` | | anzeigen, ob eine PIN gesetzt ist, und beenden |
| `-json` | | Ergebnis der PIN-Befehle als JSON ausgeben |


## Schutz vor Überlastung

Damit einzelne Geräte den Server nicht lahmlegen, gibt es Höchstwerte. Sie liegen weit über dem, was im Unterricht vorkommt:

- **Schüler pro Tafel:** Ist die Tafel voll, sieht der Schüler eine Meldung bei der Eingabe des Raumcodes. Ein zweiter Tab oder ein Neuverbinden nach einem WLAN-Abbruch belegt keinen weiteren Platz.
- **Tafeln:** Tafeln, mit denen niemand mehr verbunden ist, verschwinden nach zwei Stunden von selbst. Früher frei wird der Platz mit „Tafel beenden“.
- **Verbindungen:** Gezählt werden alle Geräte zusammen, auch wartende Anzeigen. Für Lehrkräfte und Tafeln bleiben 50 Plätze zusätzlich frei. Eine einzelne IP-Adresse bekommt höchstens die Hälfte der Plätze. Liegen alle Geräte der Schule hinter derselben Adresse (z. B. hinter einem Proxy), `-max-verbindungen` auf das Doppelte der erwarteten Geräte setzen. Abgewiesene Geräte versuchen es von selbst wieder.
- **Tempo:** Schickt ein Gerät dauerhaft sehr viele Nachrichten, liest der Server sie langsamer. Bei Schülergeräten und Tafeln sind das mehr als 10 pro Sekunde, bei der Lehrkraft mehr als 200. Whiteboard und Laserpointer bleiben darunter. Dabei geht nichts verloren. Von einer Adresse nimmt der Server außerdem höchstens 200 neue Verbindungen auf einmal an, danach 20 pro Sekunde.

Greift eine Grenze für Verbindungen, steht höchstens einmal pro Minute ein Hinweis in der Ausgabe des Programms, ohne IP-Adresse.

## Serverstatus

Lehrkräfte sehen unter „Menü ▾ → Serverstatus …“ oder auf der Seite „Neue Tafel“ unter „Mehr ▾“ (auch ohne laufende Tafel; mit eigenem Konto steht dort der Kontoname), wie es dem Server geht: Version und Laufzeit, laufende Tafeln, verbundene Geräte, Speicher für Bilder und Dateien und ob die Zentrale erreichbar ist. Das Fenster nennt nur Zahlen, keine Namen, Raumcodes oder IP-Adressen. Ab 80 % eines Höchstwerts warnt es und sagt, was hilft. Auch die Grenzen je Tafel und je IP-Adresse werden geprüft.

Nicht enthalten sind die Auslastung von Prozessor und Arbeitsspeicher des Rechners und ein Hinweis auf neuere Versionen, denn der Server fragt nicht im Internet nach.

## Dauerhaft betreiben

### Raspberry Pi und Linux (systemd)

Programm und Datenordner an einen festen Ort legen und einen eigenen Benutzer ohne Anmeldung anlegen:

```sh
sudo useradd --system --home /var/lib/digilernbuehne --create-home digilernbuehne
sudo install -m 755 digilernbuehne-linux-arm64 /usr/local/bin/digilernbuehne
sudo -u digilernbuehne digilernbuehne -daten /var/lib/digilernbuehne -neue-pin
```

Dann die Datei `/etc/systemd/system/digilernbuehne.service` anlegen:

```ini
[Unit]
Description=DigiLernbühne
After=network-online.target
Wants=network-online.target

[Service]
User=digilernbuehne
ExecStart=/usr/local/bin/digilernbuehne -daten /var/lib/digilernbuehne -url http://digilernbuehne.local:8080
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Starten und beim Hochfahren automatisch starten:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now digilernbuehne
journalctl -u digilernbuehne -f   # Ausgaben ansehen
```

### Windows

Die einfachste Lösung ist eine Verknüpfung im Autostart-Ordner (`Win+R`, `shell:startup`). In den Eigenschaften der Verknüpfung lassen sich Optionen anhängen, z. B. `-url http://digilernbuehne.local:8080`. Für einen Start ohne Anmeldung eignet sich die Aufgabenplanung mit dem Auslöser „Beim Start des Computers“.

### Beenden

Strg+C im Fenster oder das Signal SIGTERM (z. B. `systemctl stop`) beenden das Programm sauber. Alle offenen Tafeln und ihre Daten sind danach gelöscht.

## Aktualisieren

Server beenden, die neue Datei aus den [Releases](https://github.com/Obi-Wahn/digilernbuehne/releases/latest) an die Stelle der alten legen und wieder starten. PIN und Datenordner bleiben erhalten. Die Prüfsummen stehen in `SHA256SUMS.txt`:

```sh
sha256sum -c SHA256SUMS.txt --ignore-missing
```

`digilernbuehne -version` zeigt die installierte Version. Welche Version gerade läuft, steht im [Serverstatus](#serverstatus).

## Sichern

Zu sichern ist nur der Datenordner. Er enthält die PIN als bcrypt-Hash, Lehrer-Konten (Name oder Kürzel und PIN-Hash), Einstellungen, Unterrichtsvorlagen und Unterrichtsverläufe, aber keine Schülerdaten.

Unter Linux und macOS darf nur der Benutzer die Datenbank lesen, unter dem der Server läuft. Die Sicherung muss deshalb unter diesem Benutzer oder als Administrator laufen. Einen neuen Datenordner legt das Programm ebenfalls geschützt an, die Rechte eines vorhandenen Ordners ändert es nicht. Unter Windows gelten die Rechte des Ordners: Er sollte dort liegen, wo andere Benutzer des Rechners keinen Zugriff haben.

## Lehrer-Konten

Nach der Installation und nach dem Aktualisieren nutzen alle Lehrkräfte eine gemeinsame PIN. Wer eigene Konten möchte, wählt „Lehrer-Konten“ im Menü „Mehr“ der Seite „Neue Tafel“ oder bei einer geöffneten Tafel im „Menü ▾“.

- **Einrichten:** Das erste Konto wird die Verwaltung und bekommt eine neue PIN. Die gemeinsame PIN gilt danach nicht mehr, alle anderen werden abgemeldet. Zurück zur gemeinsamen PIN geht es nicht, also vorher den Datenordner sichern, wenn es nur ein Versuch sein soll.
- **Konten anlegen:** Die Verwaltung gibt nur einen Namen oder ein Kürzel ein und reicht die angezeigte Start-PIN weiter. Die Lehrkraft ersetzt sie beim ersten Anmelden durch eine eigene.
- **PIN vergessen:** Die Verwaltung vergibt unter „Lehrer-Konten“ eine neue Start-PIN. Hat die Verwaltung ihre eigene PIN vergessen, helfen die Befehle unter [PIN verwalten](#pin-verwalten).
- **Tafeln** sieht und steuert nur, wer sie angelegt hat, auch die Verwaltung sieht keine fremden.
- **Zu zweit unterrichten:** „Menü ▾“ → „Lehrkraft einladen …“, dann den Namen oder das Kürzel genau eintippen. Die Tafel erscheint bei der anderen Lehrkraft unter den laufenden Tafeln. Höchstens zwei Lehrkräfte lassen sich einladen. Sie bedienen alles mit und sehen auch die Namen der Schüler, können die Tafel aber nicht beenden. Die Einladung endet mit der Tafel oder mit „Entfernen“.
- **Vorlagen und Verläufe** sind privat, bis die Lehrkraft sie für alle freigibt. Vorhandene bleiben beim Einrichten freigegeben und gehören der Verwaltung.
- **Konto löschen:** Laufende Tafeln des Kontos enden, private Vorlagen und Verläufe werden gelöscht, freigegebene übernimmt die Verwaltung.

Die Verbindung ist nicht verschlüsselt. Konten schützen vor neugierigen Blicken, nicht vor jemandem, der das Netz abhört. Lehrkräfte sollten deshalb keine PIN nehmen, die sie auch woanders benutzen.

## Schulapp-Zentrale

Startet die [Schulapp-Zentrale](https://github.com/Obi-Wahn/schulapp-control-center) die DigiLernbühne, gibt sie ihr ein Geheimnis in der Umgebungsvariable `ZENTRALE_SCHLUESSEL` mit (ältere Zentralen: `DIGILERNBUEHNE_ZENTRALE_SCHLUESSEL`; mindestens 32 Zeichen). Fehlt sie, läuft alles wie immer.

- **Lehrkräfte:** „Admin-Bereich“ öffnet `/lehrkraft` mit einem Einmal-Schlüssel (HMAC-SHA256, 60 Sekunden, nur einmal gültig) hinter dem `#`. Jedes Konto der Zentrale bekommt hier beim ersten Mal ein eigenes Konto ohne PIN. Der erste Admin der Zentrale wird mit einem schon vorhandenen Verwaltungskonto verbunden, dessen Vorlagen und Verläufe bleiben also bei ihm. Diese Konten zählen nicht als eingerichtete Lehrer-Konten: Die gemeinsame PIN bzw. die PIN der Verwaltung gilt weiter als Notzugang.
- **Kinder:** Beim Anlegen einer Tafel wählt die Lehrkraft eine ihrer Klassen aus der Zentrale. Die Kachel der Zentrale öffnet `/schueler` mit einem Schlüssel für das Kind (Name und Klasse) oder nur für die Klasse (dann tippt das Kind seinen Namen). Das Kind landet direkt in der Tafel seiner Klasse, bei mehreren wählt es, bei keiner wartet die Seite. Gespeichert wird davon nichts. Kommt ein Kind mit eigenem Schlüssel wieder, auch in einem neuen Tab oder auf einem anderen Gerät, bekommt es Meldung, Ort, Gruppe und Mitteilungen in dieser Tafel zurück.
- **Klassenliste:** Gibt die Zentrale dem Schlüssel eines Kindes die Namen der ganzen Klasse mit, zeigt „Klasse“ der Lehrkraft auch, wer noch nicht angemeldet ist. Neuere Fassungen der Zentrale schicken die Listen der eigenen Klassen schon, wenn die Lehrkraft die DigiLernbühne öffnet, damit sich Sitzplan und Gruppen vorbereiten lassen. Ältere tun das nicht, dann kommt die Liste erst mit dem ersten Kind oder gar nicht.
- **Alle abmelden** in der Zentrale trennt die Kinder dieser Klasse. Auch Kinder, die gerade offline sind, verschwinden dann aus der Liste der Lehrkraft.
- **Konto gelöscht** in der Zentrale: Die Tafeln des Kontos enden, alle seine Vorlagen und Verläufe (auch private) gehen an den Admin der Zentrale.
- Aufrufe für die Zentrale: `GET /api/info`, `POST /api/zentrale/anmelden`, `POST /api/zentrale/schueler`, `POST /api/zentrale/klassenliste`, `GET /api/zentrale/tafeln`, `POST /api/zentrale/abmelden`, `POST /api/zentrale/konto`.

## PIN verwalten

Die Befehle setzen die gemeinsame PIN oder, sobald [Lehrer-Konten](#lehrer-konten) eingerichtet sind, die PIN des Verwaltungskontos.

PIN vergessen? Auf dem Rechner, auf dem der Server läuft, mit demselben Datenordner eine neue PIN setzen:

```sh
digilernbuehne -daten <Datenordner> -neue-pin       # neue Zufalls-PIN, wird angezeigt
digilernbuehne -daten <Datenordner> -pin 4711       # eigene PIN (4 bis 64 Zeichen)
echo 4711 | digilernbuehne -daten <Datenordner> -pin-stdin   # dasselbe, PIN nicht in der Prozessliste
digilernbuehne -daten <Datenordner> -pin-status     # ist schon eine PIN gesetzt?
```

Die Befehle dürfen laufen, **während der Server läuft**. Ein Neustart ist nicht nötig:

- Die neue PIN gilt sofort für jede neue Anmeldung, die alte PIN wird abgelehnt.
- Alle bisherigen Anmeldungen mit der alten PIN verfallen. Offene Lehrkraft-Seiten trennt der Server innerhalb einer Minute, die Tafeln laufen weiter.

Diese PIN lässt sich bewusst **nicht über das Netz** zurücksetzen, sondern nur von jemandem, der auf dem Server-Rechner Zugriff auf den Datenordner hat.

### Für Programme (z. B. eine App-Verwaltung)

Mit `-json` schreibt jeder PIN-Befehl genau eine JSON-Zeile auf stdout:

| Befehl | Ausgabe bei Erfolg |
|---|---|
| `-neue-pin` | `{"ok":true,"action":"new","pin":"042137"}` |
| `-pin` / `-pin-stdin` | `{"ok":true,"action":"set"}` |
| `-pin-status` | `{"ok":true,"action":"status","pin_set":true}` |

Sind Lehrer-Konten eingerichtet, steht zusätzlich der Name des Verwaltungskontos in der Antwort, z. B. `"account":"Eule"`.

Bei einem Fehler: `{"ok":false,"error":"<Text>","error_code":"<Code>"}`.

| Exit-Code | `error_code` | Bedeutung |
|---|---|---|
| 0 | | Erfolg |
| 1 | `storage` | Datenordner oder Datenbank nicht nutzbar |
| 2 | `invalid_pin` | PIN zu kurz oder zu lang (4 bis 64 Zeichen) |
| 2 | `usage` | keine oder mehrere PIN-Befehle auf einmal |

Unbekannte Optionen beendet das Programm ebenfalls mit Exit-Code 2, dann aber ohne JSON (nur Hilfetext auf stderr). `-pin-status` legt keinen Datenordner an. Ohne `-json` gehen Fehlermeldungen auf stderr.
