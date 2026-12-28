# Betrieb für die Schul-IT

Die DigiLernbühne ist eine einzige Programmdatei. Sie braucht keine Installation, keine Laufzeitumgebung und kein Internet. Was sie dauerhaft speichert (PIN-Hash, Einstellungen und Unterrichtsvorlagen), liegt in einem Datenordner, standardmäßig `daten` neben dem Ort, an dem das Programm gestartet wird.

## Netzwerk

- Der Server lauscht standardmäßig auf Port **8080** an allen Netzwerkschnittstellen. Tafelrechner, Lehrkraft- und Schülergeräte müssen diesen Port erreichen.
- Unter Windows fragt die Firewall beim ersten Start nach. Den Zugriff für private Netzwerke erlauben.
- Unter Linux mit aktiver Firewall den Port freigeben, z. B. `sudo ufw allow 8080/tcp`.
- Die Seiten laden nichts aus dem Internet. Der Server baut von sich aus nur dann eine Verbindung auf, wenn unter „Einstellungen der Schule“ (Menü „Tafel“ der Lehrkraft) eine Adresse der Zentrale eingetragen ist.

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
| `-pin <PIN>` | | PIN der Lehrkraft setzen und beenden |
| `-pin-stdin` | | PIN aus der ersten Zeile der Standardeingabe lesen, setzen und beenden |
| `-neue-pin` | | neue Zufalls-PIN erzeugen, anzeigen und beenden |
| `-pin-status` | | anzeigen, ob eine PIN gesetzt ist, und beenden |
| `-json` | | Ergebnis der PIN-Befehle als JSON ausgeben |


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

`digilernbuehne -version` zeigt die installierte Version.

## Sichern

Zu sichern ist nur der Datenordner. Er enthält die PIN als bcrypt-Hash, Einstellungen und Unterrichtsvorlagen, aber keine Schülerdaten.

Unter Linux und macOS darf nur der Benutzer die Datenbank lesen, unter dem der Server läuft. Die Sicherung muss deshalb unter diesem Benutzer oder als Administrator laufen. Einen neuen Datenordner legt das Programm ebenfalls geschützt an, die Rechte eines vorhandenen Ordners ändert es nicht. Unter Windows gelten die Rechte des Ordners: Er sollte dort liegen, wo andere Benutzer des Rechners keinen Zugriff haben.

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
