[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | **Deutsch** | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — NetFlow-, sFlow- und IPFIX-Collector und Traffic-Analyzer

Flow-Analyse für sFlow, NetFlow und IPFIX in einem einzigen Programm: wer
die Bandbreite nutzt, wohin der Verkehr geht und ob die Zahlen mit den
Schnittstellenzählern der Geräte selbst übereinstimmen, in einer
Weboberfläche und einer Terminaloberfläche.

Eine selbst gehostete Alternative zu ntopng, ElastiFlow, pmacct mit Grafana
oder den Flow-Modulen von PRTG und SolarWinds NTA, für Netzwerküberwachung,
Bandbreitenüberwachung, Top Talkers, DDoS- und Scan-Erkennung sowie
pcap-Analyse, ohne Elasticsearch, Kafka oder eine separate Datenbank.

- Eine einzige ausführbare Datei für Windows, Linux und macOS; keine Datenbank zu installieren, funktioniert offline.
- Ihre Verkehrsdaten bleiben auf Ihrem eigenen Server: keine Telemetrie, nichts geht an uns oder an eine Cloud. traffic66 verbindet sich nur dorthin, wo Sie es einrichten (Ihr DNS-Resolver, SNMP zu Ihren Geräten, Ihr Syslog- oder LDAP-Server), oder wenn Sie die Geo-Datenbank aktualisieren lassen.
- sFlow v5, NetFlow v5/v9 und IPFIX auf jedem UDP-Port oder lokale Erfassung an einer Schnittstelle.
- Prüft seine Zahlen gegen die Schnittstellenzähler (sFlow oder SNMP) und erklärt, warum sie abweichen.
- Erkennt Scans, Passwortraten, Lateral Movement, ungewöhnliche Uploads, Floods und Verkehr mit Adressen aus Bedrohungslisten, auch durch Sampling hindurch.
- `traffic66 capture.pcap` analysiert Paketmitschnitte ohne jede Einrichtung.
- 16 Sprachen. Kostenlos für nichtkommerzielle Nutzung; Unternehmen können weniger als 32 Tage evaluieren, danach ist eine kommerzielle Lizenz nötig ([Lizenz](#licence)).

![Übersicht: offene Befunde, Bandbreite nach Anwendung im Vergleich zur gleichen Zeit gestern, wichtigste Clients und Dienste](images/overview.png)

<sub>Alle Screenshots stammen aus `traffic66 demo`, einem simulierten Firmennetz.</sub>

<a id="contents"></a>

## Inhalt

1. [Schnellstart](#1-quick-start)
2. [Beispiele](#2-examples)
3. [Benutzer und Passwörter](#3-users-and-passwords)
4. [Flows von Ihren Geräten senden](#4-send-flows-from-your-devices)
5. [Prüfen, ob Flows ankommen](#5-check-that-flows-arrive)
6. [Schnittstellen und Zähler](#6-interfaces-and-counters)
7. [Namen, Länder und Bedrohungslisten](#7-names-countries-and-threat-lists)
8. [Die Weboberfläche verwenden](#8-using-the-web-ui)
9. [Offline-pcap, Terminaloberfläche, lokale Erfassung](#9-offline-pcap-terminal-ui-local-capture)
10. [Optionen und Daten](#10-options-and-data)
11. [Sicherheit und Fehlerbehebung](#11-security-troubleshooting)
12. [Installieren, aktualisieren, Reverse Proxy, Überwachung](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. Schnellstart

1. Archiv für Ihr System herunterladen: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Entpacken und das Programm starten:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` entpacken und `traffic66.exe` starten. Per Doppelklick gestartet, läuft es hinter einem Symbol im Infobereich: Der Browser öffnet die Weboberfläche, das Log geht nach `traffic66.log` im Datenverzeichnis, und **Beenden** im Menü des Symbols stoppt es sauber. Aus einem Terminal gestartet, läuft es in diesem Terminal und Strg+C stoppt es.

macOS: zuerst im Ordner `xattr -dr com.apple.quarantine .` ausführen.

Dann:

- Weboberfläche: `http://<Server-IP>:8066`. Sie lauscht auf allen Netzwerkschnittstellen.
- Anmelden: Benutzer `admin`, Passwort `traffic66`. Bei der ersten Anmeldung setzen Sie ein neues Passwort.
- Geräte an die Server-IP senden lassen: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (alle Schnittstellen; jeder Port nimmt jedes Protokoll).
- **Linux, optional:** Zum Start ist keine Systemänderung nötig. Zeigt `netstat -su` später unter Last wachsende Fehler beim Empfangspuffer, kann ein höheres `net.core.rmem_max` helfen; der Befehl steht im Linux-Dienst-Beispiel unten.

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. Beispiele

<a id="command-cheat-sheet"></a>

### Befehlsübersicht

| Aufgabe | Befehl |
|---|---|
| sFlow 6343, NetFlow v5/v9 2055, IPFIX 4739 erfassen (Standard) | `./traffic66` |
| Nur sFlow, UDP 6343 | `./traffic66 -listen sflow=:6343` |
| Nur NetFlow v5/v9 auf 2055 und IPFIX auf 4739 | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| Andere UDP-Ports | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| Collector an eine IP-Adresse binden | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Weboberfläche auf IP und Port | `./traffic66 -addr 10.0.0.5:8080` |
| Weboberfläche nur auf diesem Rechner | `./traffic66 -addr 127.0.0.1:8066` |
| Weboberfläche über HTTPS | bei einer frischen Installation standardmäßig an; `./traffic66 -tls` erzwingt es |
| Weboberfläche über reines HTTP | `./traffic66 -http` |
| Datenverzeichnis | `./traffic66 -data /var/lib/traffic66` |
| Flow-Details 7 Tage behalten | `./traffic66 -retention-days 7` |
| Speicher: 20 % des RAM für die Datenbank | `./traffic66 -memory 0.20` |
| Netzwerkkarten für lokale Erfassung auflisten | `./traffic66 interfaces` |
| Eigene Netzwerkkarte erfassen (Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| Eigene Netzwerkkarte erfassen (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| Eigene Netzwerkkarte erfassen (Windows, Npcap nötig) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| admin-Passwort setzen oder zurücksetzen (ggf. -data DIR) | `./traffic66 passwd` |
| Zufälliges admin-Passwort setzen und ausgeben | `./traffic66 passwd -generate` |
| Benutzer anlegen oder Passwort ändern | `./traffic66 passwd -user alice` |
| Benutzer auflisten | `./traffic66 passwd -list` |
| Passwort nur für diesen Lauf (Skripte, Container) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| Terminaloberfläche auf dem traffic66-Rechner | `./traffic66 tui` |
| Terminaloberfläche zu einem entfernten Server | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| Sprache der Terminaloberfläche | `./traffic66 tui -lang ja` |
| Mitschnittdatei analysieren | `./traffic66 capture.pcap` |
| Testflows an einen Collector senden | `./traffic66 simulate -to 192.0.2.50` |
| Demo mit simulierten Geräten | `./traffic66 demo` |
| Alle Optionen | `./traffic66 serve -h` |

Sprache der Weboberfläche: unten im Menü (kein Flag). Weiteres: `traffic66 serve -h`.

<a id="device-configuration"></a>

### Gerätekonfiguration

`192.0.2.50` ist traffic66, `192.0.2.1` das Gerät; Timeouts und Abtastraten: [Abschnitt 4](#4-send-flows-from-your-devices).

```
! Cisco IOS-XE, NetFlow v9 (IPFIX: add "export-protocol ipfix" and use "transport udp 4739")
flow exporter T66
 destination 192.0.2.50
 transport udp 2055
 option sampler-table
flow monitor T66
 exporter T66
 record netflow ipv4 original-input
 cache timeout active 60
interface GigabitEthernet0/0/0
 ip flow monitor T66 input
```

```
# Huawei CloudEngine, sFlow
sflow agent ip 192.0.2.1
sflow collector 1 ip 192.0.2.50
interface 10GE1/0/1
 sflow sampling collector 1
 sflow sampling rate 4096
 sflow sampling inbound
 sflow counter collector 1
 sflow counter interval 30
```

```
# Huawei AR/NE, NetStream (NetFlow v9)
ip netstream export version 9
ip netstream export host 192.0.2.50 2055
ip netstream timeout active 1
interface GigabitEthernet0/0/1
 ip netstream inbound
 ip netstream sampler fix-packets 1000 inbound
```

```
# H3C Comware 7, sFlow
sflow agent ip 192.0.2.1
sflow collector 1 ip 192.0.2.50
interface Ten-GigabitEthernet1/0/1
 sflow sampling-rate 4096
 sflow flow collector 1
 sflow counter interval 30
 sflow counter collector 1
```

```
# Juniper EX/QFX, sFlow
set protocols sflow collector 192.0.2.50 udp-port 6343
set protocols sflow sample-rate ingress 4096
set protocols sflow interfaces ge-0/0/0

# Arista EOS, sFlow
sflow sample 4096
sflow destination 192.0.2.50
sflow run
```

```
# MikroTik RouterOS 7, NetFlow v9 (IPFIX: version=ipfix port=4739)
/ip traffic-flow set enabled=yes interfaces=all active-flow-timeout=1m
/ip traffic-flow target add dst-address=192.0.2.50 port=2055 version=9

# Linux host, softflowd
softflowd -i eth0 -n 192.0.2.50:2055 -v 9 -t maxlife=60
```

### Firewall öffnen

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

Erlauben Sie die Collector-Ports nur von den Geräten, die an diesen Server exportieren.

Der Collector hält nur eine begrenzte Menge an Zustand. Über alle NetFlow- und IPFIX-Exporter zusammen speichert er höchstens 100.000 Templates, 1.048.576 Template-Felder und 32 MB an Datensätzen, die auf ihr Template warten, sowie höchstens 250.000 Records, die auf eine Sampling-Rate warten; eine Exporter-Sitzung hält höchstens 512 Templates, und eine Quelladresse darf höchstens 256 Observation Domains öffnen. Die Tabelle fasst 10.000 Exporter (sFlow-Agents: 10.000, höchstens 1.024 von einer Quelladresse). Ist sie voll, überlässt ein Exporter, der noch keinen Record geliefert hat, einem neuen seinen Platz, ebenso einer, der länger als 10 Minuten still war. Exporter, die Records liefern, behalten ihren Platz.

### Weboberfläche nur auf diesem Rechner, über SSH

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### Als Dienst: Linux (systemd)

```
sudo mkdir -p /opt/traffic66 && curl -fsSL https://github.com/githubflyideas/traffic66/releases/latest/download/traffic66-linux-amd64.tar.gz | sudo tar xz -C /opt/traffic66 --strip-components=1
sudo useradd --system --no-create-home --shell /usr/sbin/nologin traffic66
sudo install -d -o traffic66 -g traffic66 /var/lib/traffic66
sudo -u traffic66 /opt/traffic66/traffic66 passwd -data /var/lib/traffic66
```

`/etc/systemd/system/traffic66.service`:

```
[Unit]
Description=traffic66 flow analytics
After=network-online.target

[Service]
User=traffic66
ExecStart=/opt/traffic66/traffic66 -data /var/lib/traffic66
Restart=on-failure
MemoryMax=2G
#AmbientCapabilities=CAP_NET_RAW CAP_NET_ADMIN   # only for local capture

[Install]
WantedBy=multi-user.target
```

Der Hinweis zum Empfangspuffer aus dem [Schnellstart](#1-quick-start) gilt auch hier — ohne ihn kann der Kernel unter Last Flow-Datagramme verwerfen:

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # should print 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### Als Dienst: Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66 läuft als Windows-Dienst: `Stop-Service traffic66` und das Herunterfahren von Windows beenden es sauber, und das Protokoll geht nach `traffic66.log` im Datenverzeichnis. Eine früher als geplante Aufgabe eingerichtete Installation läuft weiter, doch das Beenden der Aufgabe beendet das Programm sofort; zum Umstellen `Unregister-ScheduledTask -TaskName traffic66` ausführen und dann die Zeilen oben.

### Als Dienst: macOS

Nach `/usr/local/traffic66` entpacken, das Quarantäne-Attribut entfernen, `traffic66 passwd -data "/Library/Application Support/traffic66"` ausführen und über einen LaunchDaemon starten, dessen `ProgramArguments` das Programm, `-data` und dieses Verzeichnis sind, mit `RunAtLoad` und `KeepAlive`.

<a id="3-users-and-passwords"></a>

## 3. Benutzer und Passwörter

Bei einer neuen Installation melden Sie sich als `admin` / `traffic66` an;
die erste Anmeldung verlangt ein neues Passwort, bevor irgendetwas anderes
angezeigt wird (die Demo behält `traffic66`). Danach ändern Sie unter
**Konto**, am Fuß des Menüs, Ihr Passwort; der Administrator (`admin`) legt
dort auch Benutzer an, löscht sie und setzt ihre Passwörter zurück. Die
Anmeldung über LDAP / Active Directory ist ebenfalls möglich ([unten](#anmeldung-über-ldap--active-directory)).

Benutzer werden als gesalzene Hashes in `password` im Datenverzeichnis
gespeichert. Dasselbe geht auf dem traffic66-Rechner mit einem einzigen
Befehl (fügen Sie `-data …` hinzu, wenn traffic66 damit läuft):

| Ziel | Befehl |
|---|---|
| Passwort von `admin` ändern | `traffic66 passwd` |
| `alice` anlegen oder ihr Passwort ändern | `traffic66 passwd -user alice` |
| `alice` löschen | `traffic66 passwd -user alice -delete` |
| Benutzer auflisten | `traffic66 passwd -list` |

Änderungen gelten sofort. Abgesehen von der Benutzerverwaltung haben alle
Benutzer dieselben Rechte. Für Skripte und Container nimmt `TRAFFIC66_PASSWORD=…` (oder `-password`) für diesen Lauf nur `-user`
mit diesem Passwort an; die Konten in der Passwortdatei bleiben unverändert,
werden aber nicht verwendet, und Benutzer und Passwörter lassen sich weder in
der Weboberfläche noch über `/api/users` ändern (sie antworten `409 accounts_fixed`). Fünf falsche Passwörter in einer Minute sperren die
Adresse für eine Minute.

Die Option `-password` tut für einen Lauf dasselbe, ist aber veraltet: Ein Passwort auf der Kommandozeile ist in der Prozessliste sichtbar, verwenden Sie daher `TRAFFIC66_PASSWORD` oder die Passwortdatei. Dasselbe gilt für `traffic66 tui -password`.

<a id="4-send-flows-from-your-devices"></a>

### Anmeldung über LDAP / Active Directory

Installationen mit einer Enterprise- oder MSP-Lizenz können Personen mit ihrem Verzeichniskonto anmelden lassen. Eingerichtet wird es als `admin` unter **Einstellungen → Externe Authentifizierung**, oder auf der Kommandozeile:

```
# Active Directory
TRAFFIC66_LDAP_PASSWORD='…' traffic66 serve \
  -ldap ldaps://dc1.corp.example \
  -ldap-bind-dn "CN=svc-traffic66,OU=Service,DC=corp,DC=example" \
  -ldap-base "DC=corp,DC=example" \
  -ldap-group "CN=NetOps,OU=Groups,DC=corp,DC=example" \
  -ldap-admin-group "CN=NetOps-Admins,OU=Groups,DC=corp,DC=example"

# OpenLDAP: the same with -ldap-preset openldap
```

| Option | |
|---|---|
| `-ldap` | `ldaps://host` (Port 636) oder `ldap://host` (389), das per StartTLS verschlüsselt wird |
| `-ldap-bind-dn` | ein Dienstkonto, das Personen und Gruppen lesen darf; sein Passwort aus `-ldap-bind-password-file`, `-ldap-bind-password-cmd` oder `TRAFFIC66_LDAP_PASSWORD` |
| `-ldap-base` | wo nach Personen gesucht wird |
| `-ldap-group` | Mitglieder dürfen sich anmelden; leer lässt jeden herein, den der Benutzerfilter findet |
| `-ldap-admin-group` | Mitglieder melden sich als Administratoren an |
| `-ldap-preset` | `ad` (Standard) oder `openldap`: die Filter unten |
| `-ldap-user-filter`, `-ldap-group-filter`, `-ldap-name-attr` | um die Filter der Vorgabe zu ändern |
| `-ldap-ca` | eine PEM-Zertifizierungsstelle für das Zertifikat des Verzeichnisses, wenn die des Systems es nicht abdeckt |
| `-ldap-insecure` | `ldap://` ohne StartTLS erlauben; Passwörter gehen dann unverschlüsselt über das Netz |

Auf der Seite gespeicherte Einstellungen liegen in `ldap.json` im Datenverzeichnis
(nur für den Benutzer von traffic66 lesbar, da es das Passwort des Dienstkontos
enthält) und gelten von da an vor den Optionen. **Testen** auf der Seite führt
eine Anmeldung Schritt für Schritt aus (verbinden, Dienstkonto, Benutzer finden,
Passwort, Gruppen) und zeigt, wo sie stehen bleibt, bevor etwas gespeichert wird.

So läuft eine Anmeldung ab: Das Dienstkonto findet den einen Eintrag, der zum
eingegebenen Namen passt (`sAMAccountName` oder `userPrincipalName` bei AD, `uid` bei
OpenLDAP; deaktivierte AD-Konten werden nicht gefunden), traffic66 prüft das
Passwort, indem es sich als dieser Eintrag bindet, und sucht die Person dann in den Gruppen.
AD-Gruppen zählen beliebig tief verschachtelt. Ein doppelt gefundener Name, ein leeres
Passwort und eine Person in keiner der Gruppen werden abgelehnt.

- Ein Name, der auch ein lokales Konto ist, meint immer das lokale; das
  Verzeichnis wird nicht gefragt. `admin` bleibt lokal und ist der Weg hinein, wenn
  das Verzeichnis ausfällt.
- Verzeichnisbenutzer melden sich mit dem Namen an, den das Verzeichnis für sie hat, daher
  sind `Alice` und `alice@corp.example` dieselbe Person.
- Wer deaktiviert oder aus der Gruppe genommen wird, verliert seine Sitzung binnen
  fünf Minuten. Ist das Verzeichnis nicht erreichbar, laufen Sitzungen weiter, und
  neue Anmeldungen erfahren das.
- Verzeichnis-Administratoren dürfen die Installation ändern, aber nicht die lokalen
  Konten oder die Verzeichniseinstellungen: Die bleiben beim lokalen `admin`.
- Endet die Lizenz, endet die Anmeldung über das Verzeichnis; lokale Konten und
  alles andere laufen weiter.
- Die Anmeldeformen, die ein Programm verwendet (API-Tokens, Basic-Auth), gelten für lokale
  Konten.

## 4. Flows von Ihren Geräten senden

`192.0.2.50` ist traffic66, `192.0.2.1` das Gerät. Setzen Sie den Active
Timeout auf 60 Sekunden, lassen Sie NetFlow/IPFIX-Geräte ihre
Sampler-Optionen exportieren und sampeln Sie **jede Schnittstelle
eingehend** (oder nur die Randschnittstellen): Dann wird jedes Paket genau
einmal gezählt. sFlow-Raten: etwa 1:1000 für 1 Gb/s, 1:4096 für 10 Gb/s,
1:8192 für 40/100 Gb/s.

Konfiguration für Cisco, Huawei, H3C, Juniper, Arista, MikroTik und softflowd: [Beispiele → Gerätekonfiguration](#device-configuration).

<a id="5-check-that-flows-arrive"></a>

## 5. Prüfen, ob Flows ankommen

**Einstellungen** listet innerhalb von Sekunden jedes Gerät auf, das
irgendetwas sendet: Protokoll, Sampling-Rate, Verluste, die gesampelten
Schnittstellen und was zu beheben ist, wenn der Status nicht grün ist.
sFlow-Verluste werden aufgeteilt in Verluste auf dem Weg (erhöhen Sie
`net.core.rmem_max`, wenn `netstat -su` Pufferfehler zeigt) und Samples,
die das Gerät selbst verworfen hat.

Direkt nach dem Start ist eine kurze Wartezeit normal: Die Diagramme hängen etwa eine Minute hinterher, NetFlow-v9/IPFIX-Daten warten auf das Template des Geräts, und Datensätze eines Geräts, das seine Sampling-Rate noch nicht gemeldet hat, werden bis zu 5 Minuten zurückgehalten (`-sampling-wait`), dann als 1:1 gezählt und hier markiert.

![Einstellungen: jedes Gerät mit Protokoll, Sampling, Verlusten und was zu beheben ist](images/sources.png)

Fehlt ein Gerät? Führen Sie `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739` aus: Kommt dort nichts an, liegt es am Routing, an einer
Firewall oder an der Gerätekonfiguration; kommen Pakete an, aber unter
**Einstellungen** erscheint nichts, liegt es an der lokalen Firewall oder an
`-listen`. `traffic66 simulate -to 192.0.2.50` von einem anderen Rechner
testet den Weg mit simulierten Geräten.

<a id="6-interfaces-and-counters"></a>

## 6. Schnittstellen und Zähler

Flow-Zahlen sind Schätzungen (Samples × Sampling-Rate). **Schnittstellenprüfung**
vergleicht sie mit den Schnittstellenzählern des Geräts (sFlow-Zähler oder
SNMP über eine `snmp`-Zeile unter Namen) und erklärt, warum sie abweichen:
nicht gesampelte Schnittstellen, derselbe Verkehr doppelt gesampelt,
Verluste auf dem Weg oder eine unbekannte Sampling-Rate. Jede Schnittstelle
hat ein Diagramm in Bit/s und eines in Paketen/s, eingehend grün und
ausgehend blau, Zähler gestrichelt.

In jeder Zeile vergibt **✎** einen Namen und ein kurzes Tag (etwa *uplink*),
und **☆** macht sie zur Standardschnittstelle (★), mit der die Seiten
geöffnet werden.

Ein Gerät, das nur einige Schnittstellen sampelt, zeigt auch die anderen
Enden dieser Flows. Diese **Gegenschnittstellen** stehen zuletzt in kleiner
grauer Schrift: Sie enthalten nur den Verkehr über die gesampelte
Schnittstelle. Die gesampelte Schnittstelle ergibt sich aus der
sFlow-Datenquelle oder dem Feld flowDirection (IPFIX 61); ohne diese
Angaben gilt eine Schnittstelle mit 90 % des Verkehrs eines Geräts als
gesampelt.

![Schnittstellenprüfung: Verkehr jeder Schnittstelle und die Flow-Schätzung neben dem Gerätezähler](images/interfaces.png)

traffic66 verwendet bereits die vom Gerät angewendete Rate, wartet auf
unbekannte Raten, gleicht Exportverluste aus, verteilt lange Flows auf ihre
Minuten und rechnet bei NetFlow/IPFIX 18 Byte Ethernet-Overhead pro Paket
hinzu (`-l2-overhead`).

<a id="7-names-countries-and-threat-lists"></a>

## 7. Namen, Länder und Bedrohungslisten

Klicken Sie auf eine beliebige Adresse und wählen Sie **Benennen…**, oder
verwenden Sie **Inventar**. Namen werden in `inventory.txt` im
Datenverzeichnis gespeichert:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # gemeinsam abgerechnet (Enterprise, MSP)
```

Private Adressbereiche gelten immer als Ihre eigenen. Änderungen werden mit
**Speichern** wirksam, ohne Neustart.

Länder und Netzwerke (AS) funktionieren sofort mit den kostenlosen
Lite-Datenbanken von DB-IP ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), "IP
Geolocation by DB-IP", [db-ip.com](https://db-ip.com)); **Einstellungen**
aktualisiert sie oder übernimmt stattdessen Dateien von MaxMind GeoLite2,
IPinfo Lite oder IPtoASN. Kartenumrisse: [Natural Earth](https://www.naturalearthdata.com).

![Geo & Netze: externer Traffic nach Ländern auf einer Weltkarte](images/geo.png)

Bedrohungslisten werden unter **Einstellungen → Informationsquellen** hochgeladen: eine Datei oder eingefügter Text mit einer Adresse, einem Netz oder einer AS-Nummer (`AS64500`) pro Zeile, oder ein CSV-Export, aus dem die erste Adresse jeder Zeile genommen wird. Eine Liste gilt sofort für die danach eintreffenden Flows und kann eine Notiz und ein Ablaufdatum tragen, nach dem sie nichts mehr trifft. traffic66 lädt nie eine Liste herunter. **Vertrauenswürdige Adressen** auf derselben Seite trifft keine Liste, etwa eigene Scanner oder DNS-Server. Eine Datei in `<data>/threats/<name>.txt` wird auch beim Start gelesen. Treffer erscheinen unter **Threat Intel**, mit Land/Region und Netz (AS) der Gegenseite. **Rückwirkende Suche** durchsucht mit einer Liste die Flow-Datensätze der letzten 30 Tage, sodass auch Kontakte vor dem Hochladen gefunden werden (Enterprise, MSP).

![Threat Intel: ein interner Host, der Daten an eine Adresse aus einer Bedrohungsliste sendet](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. Die Weboberfläche verwenden

Jeder Wert auf jeder Seite ist anklickbar: **Nur dies anzeigen** / **Dies
ausschließen** (Filter gelten für alle Seiten), **Flow-Datensätze
anzeigen**, **Details anzeigen** (eine Seite zu einem Host oder Dienst),
**Benennen…**, **Online nachschlagen**, **Kopieren**.

| Seite | Was sie zeigt |
|---|---|
| Übersicht | Aktuelle Bandbreite, Verkehr im Zeitraum, aktive interne und externe Hosts und wie gut die Flows zu den Gerätezählern passen; Bandbreite nach Anwendung (gesamt, eingehend oder ausgehend) im Vergleich zu gestern oder letzter Woche; Verkehrsrichtung und Protokolle; wichtigste Clients und Dienste; Befunde; Stand der Erfassung |
| TOP | Die 66 größten Verbindungen, nach jeder Spalte sortierbar oder gruppiert nach Anwendung, Netz, Segment, Gerät, Kapselung, VLAN; die 33 größten Talker |
| Traffic-Details | Ringdiagramme: Server und ihre Clients (oder umgekehrt) sowie Dienste |
| Flow-Pfade | Host → Anwendung → Land, oder Client → Dienst → Server, oder nach Netz |
| Schnittstellenprüfung | Jede Schnittstelle im Zeitverlauf gegen ihre Zähler; Namen, Tags, Standard |
| Flow-Datensätze | Die einzelnen Flows, live alle 5 Sekunden oder für einen beliebigen Zeitraum |
| Befunde, Threat Intel | Was Aufmerksamkeit erfordert ([unten](#findings)); Verkehr mit gelisteten Adressen |
| Geo & Netze | Eine Weltkarte nach Ländern, Netzwerke (AS) im Zeitverlauf |
| Integrationen | Befunde an einen Syslog-Collector senden ([unten](#sending-findings-to-a-collector)) und Links für andere Plattformen; mit der Enterprise- und der MSP-Lizenz |
| Einstellungen | Reiter: **Einstellungen** (Geräte, Sampling, Verluste, SNMP, Datenbanken), **Inventar** (Namen), **Konto**, **Registrierung & Kauf** (Installationsnummer, Lizenz, Logo) |
| Offline-pcap-Analyse, Datenbereinigung | Mitschnittdateien ([unten](#9-offline-pcap-terminal-ui-local-capture)); Löschen alter Daten |

Über den Seiten: **Schnittstelle** (alle oder eine gesampelte Schnittstelle;
die Verkehrsseiten zeigen dann nur den Verkehr über diese), der Zeitraum (15
oder 30 Minuten, 1, 6, 12 oder 24 Stunden, 7 oder 30 Tage oder
benutzerdefiniert; die Schaltflächen zeigen 15M, 30M, 1H, 6H, 12H, 1D, 1W,
30D: M Minuten, H Stunden, D Tage, W Wochen), die automatische Aktualisierung
(je nach Zeitraum alle 20 Sekunden bis 5 Minuten) und **Link kopieren** für
genau diese Ansicht. Sprache und Farbschema (Hell, Schwarz, Petrol, Orange,
Mitternacht; die Schaltfläche wechselt zum nächsten) finden Sie oben im Menü
unter dem Logo, zusammen mit Version und Registrierungsstatus. Diagramme enden
dort, wo die Daten vollständig sind: bei NetFlow/IPFIX so spät, wie die Geräte
exportieren (höchstens 2 Minuten). Zeiträume über 6 Stunden beginnen zur
vollen Stunde; eine Schnittstelle über 7 oder 30 Tage liest die Flow-Details,
ist daher langsamer und reicht nur so weit zurück, wie Details aufbewahrt
werden.

![TOP: die 66 größten Verbindungen, nach jeder Spalte sortierbar](images/topn.png)

![Traffic-Details: Server mit ihren Clients und Dienste mit ihren Servern als Ringdiagramme](images/traffic.png)

![Details zu einem Host: die Befunde zu ihm, sein Verkehr, mit wem er kommuniziert, Dienste, Länder und neueste Flows](images/detail.png)

![Flow-Pfade: welcher Host welche Anwendung in Richtung welches Landes nutzt](images/paths.png)

![Übersicht auf Chinesisch](images/overview-zh.png)

<a id="findings"></a>

### Befunde

Alle 5 Minuten über die letzten 10 geprüft; etwas, das eine Stunde andauert,
ist ein einziger, wachsender Befund.

| Befund | Bedeutung |
|---|---|
| Scan, Portscan | Kleine Proben an viele Hosts auf einem Port oder an viele Ports eines Hosts |
| Passwortraten | Viele kurze Verbindungen zu einem Anmeldedienst |
| Lateral Movement | Dateifreigabe oder Fernverwaltung zu internen Hosts, die so etwas nie zuvor angeboten haben |
| Ungewöhnlicher Upload | 100 MB in 10 Minuten an eine neue Adresse, das Dreifache dessen, was zurückkam |
| Flood | Über 20.000 kleine Pakete/s an eine Adresse, das Zehnfache ihrer üblichen Rate |
| Bedrohungsliste | Verkehr mit einer gelisteten Adresse |
| Länder-/Regionenrichtlinie | Verkehr mit einem unter **Einstellungen → Informationsquellen** festgelegten Land bzw. einer Region; eine Verbindung von dort zählt, sobald der interne Host antwortet (Enterprise, MSP) |

Aus dem eigenen Netz haben sie hohe Priorität, aus dem Internet niedrige.
**Erledigt** schließt einen Befund, **Kein Problem** blendet ihn dauerhaft
aus. Lateral Movement und Uploads benötigen einen Tag Verlauf. Durch ein
Sampling von 1:4096 wird der Angriff der Demo vollständig erkannt; sehr
kleine Scans können sich hinter dem Sampling verbergen.

**Verkehrsgrenzen (Enterprise, MSP).** Mit `watch`-Zeilen im Inventar erfahren Sie, wenn eine Produktlinie oder eine einzelne Adresse ihre Grenzen verlässt: `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`. Der Name ist eine Produktlinie oder eine Adresse; `max` und `min` sind Bit pro Sekunde (mit k, M oder G), `surge` und `drop` Prozent über oder unter der gleichen Zeit der Vorwoche, `dir` ist `in`, `out` oder `total` (Standard), `for` die Minuten, die die Grenze halten muss, 5 bis 60 (Standard 10). Jede verletzte Grenze ist ein Fund (hoch bei Untergrenze und Einbruch, mittel bei Obergrenze und Anstieg), der wie die anderen an den Collector geht; bei Erholung folgt ein Fund „wieder innerhalb der Grenzen“. Solange gar keine Flows ankommen, wird nichts gemeldet. Anstieg und Einbruch werden mit dem Median derselben Zeit der letzten vier Wochen verglichen (mindestens eine frühere Woche und eine Basis von mindestens 100 kbit/s sind nötig). Ein Fund nennt, mit wem der Verkehr lief (die Adressen und Ports mit der größten Veränderung), bleibt ein Fund, solange die Grenze verletzt ist, und wird erst geschlossen, wenn der Verkehr mit 10 % Abstand wieder innerhalb liegt; der Fund „wieder innerhalb der Grenzen“ nennt Dauer und Spitze. Der Reiter „Traffic-Grenzen“ der Seite Integrationen zeigt den Stand jeder Regel, schlägt Grenzen aus den letzten 30 Tagen vor und probiert eine Grenze an den letzten 7 Tagen aus (Testen), bevor Sie sie eintragen.

**Mail- und Webhook-Alarme (Enterprise, MSP).** Der Reiter Verkehrsalarme der Seite Integrationen beobachtet von selbst die verkehrsreichsten einzelnen Adressen und schickt eine Mail und einen Webhook, wenn eine davon stark ansteigt oder abfällt, und sonst nichts. Beobachtet werden die Produkt-VIPs (die `vip=`-Adressen der `product`-Zeilen), deren verkehrsreichste Stunde in den letzten 7 Tagen etwa die Schwelle erreichte (Standard 3 Gbit/s); sie werden einmal am Tag neu ausgewählt, die verkehrsreichsten zuerst, höchstens 200. Jede wird als Anstiegs- oder Abfallregel beurteilt: gegen den Median derselben Uhrzeit in den letzten vier Wochen, sodass eine Adresse, die tagsüber viel und nachts wenig Verkehr hat, nur zu den Zeiten beurteilt wird, in denen sie gewöhnlich über der Schwelle liegt. Standard sind ein Anstieg um 100 %, ein Abfall um 50 %, gehalten für 10 Minuten; alle vier Werte lassen sich ändern. Höchstens 30 Nachrichten gehen pro Stunde hinaus (änderbar); Alarme darüber hinaus werden gezählt und in einer Nachricht zusammengefasst, sobald die Stunde es erlaubt. Bei Erholung wird keine Nachricht geschickt. Ein Abfall wird nicht gemeldet, solange ein Gerät, das zu dieser Zeit gewöhnlich exportiert (mindestens 1 % des Verkehrs in denselben Stunden eine Woche zuvor), überhaupt keine Datensätze sendet, damit ein gestoppter Exporter nicht wie fallender Verkehr aussieht. Eine Adresse mit eigener `watch`-Zeile bleibt dieser Zeile überlassen. Mails gehen über Ihren SMTP-Server (TLS, STARTTLS oder keins, mit oder ohne Anmeldung); der Webhook sendet JSON oder die Textnachricht von WeCom, DingTalk, Feishu oder Slack (DingTalk mit Signatur wird nicht unterstützt; verwenden Sie dort die Schlüsselwort- oder IP-Sicherheitseinstellung). **Testen** schickt eine Nachricht auf beiden Wegen. Die Einstellungen liegen in `notify.json` im Datenverzeichnis, nur für den Dienstbenutzer lesbar, da sie das SMTP-Passwort enthält. Mit einem API-Token gelesen, zeigen die Einstellungen nur den Host des Webhooks, und ein Fehler beim Senden nennt nur den Host, da die Adresse eines Chat-Webhooks seinen Schlüssel enthält. Die Metadatenadresse einer Cloud-Maschine (169.254.169.254 und der Rest von 169.254.0.0/16, fd00:ec2::254, 100.100.100.200) wird als Mailserver oder Webhook abgelehnt, auch wenn ein Name dorthin führt, und bei einem Webhook, der mit einer Umleitung antwortet, gilt diese Antwort als Ergebnis: Der Umleitung wird nicht gefolgt. Die Nachrichten sind auf Englisch.

**Geplanter Bericht per Mail (Enterprise, MSP).** Der Reiter Geplanter Bericht der Seite Integrationen schickt die Berichtsseite des vorigen Tages, der vorigen Woche (Montag bis Sonntag) oder des vorigen Monats zu einer gewählten Stunde der Serveruhr per Mail, über den im Reiter Verkehrsalarme eingestellten Mailserver, an eigene Empfänger oder, wenn keine angegeben sind, an die der Alarme. Die Mail ist reiner Text: Summe, Durchschnitt, Spitze und 95. Perzentil des Verkehrs, die Flows und internen Hosts, das 95. Perzentil der 20 verkehrsreichsten Schnittstellen, die wichtigsten Hosts, Anwendungen und Länder/Regionen sowie die Zahl der Befunde nach Schweregrad. Der erste Bericht nach dem Einschalten ist der des nächsten vollständigen Zeitraums. Ein Bericht, der nicht gesendet werden konnte, wird eine halbe Stunde später erneut versucht, und einer, der fällig wurde, während traffic66 gestoppt war, wird beim nächsten Start gesendet, nur für den letzten Zeitraum. **Letzten jetzt senden** schickt sofort den letzten vollständigen Zeitraum. Die Einstellungen liegen in `report-mail.json` im Datenverzeichnis.

![Befunde: jeder Schritt eines Angriffs, erkannt durch 1:4096-sFlow-Sampling](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### Verkehrsstatistik und Nur-Lese-Konten

**Abrechnung** zeigt alle Abrechnungsobjekte nebeneinander: Summenkarten (Gesamt, ein, aus, interner Verkehr, Objektzahl, Vorperiode), ein Verlauf und eine Tabelle, gruppiert nach Produktlinie, IP, Subnetz oder allen Objekten, mit Anteil, Vorperiode, Änderung und 95. Perzentil je Zeile. Das Fenster ist heute, 7 oder 30 Tage, dieser oder letzter Monat oder ein eigener Bereich; die Granularität ist täglich oder monatlich. Zeilen lassen sich suchen, sortieren und öffnen ihre Tagesdetails, Mitgliederaufteilung und eingefrorenen Abrechnungen. Eine Produktlinie sind gemeinsam abgerechnete VIPs: im Inventar `product <Name> vip=203.0.113.10,203.0.113.11` (eine Adresse gehört nur zu einer Linie). Zeilen gruppieren nach Produktlinie, IP-Gruppe (eine `net`-Zeile im Inventar), einzelner IP, Subnetz oder allen Objekten, fünfzig pro Seite. Das Suchfeld öffnet eine Rechnung direkt: eine einzelne IP, mehrere gemeinsam abgerechnete IPs oder einen CIDR-Bereich eingeben; ein Beinahe-Treffer wird mit der nächsten brauchbaren Schreibweise abgelehnt. Ein Mitglied einer Gruppe führt zu dieser einzelnen IP, mit Brotkrumen zurück.

**Exportieren** schreibt dieselben Zahlen als Datei: CSV oder JSON, die ganze Gruppierung oder eine Datei pro Gruppe in einem zip, unter einem eigenen Dateinamen — `{object}`, `{group}`, `{month}`, `{date}`, `{from}` und `{to}` werden gefüllt, ein unbrauchbarer Name wird mit einem Vorschlag abgelehnt. Die Datei trägt ihre Zählbasis (ein + aus, interner Verkehr einmal gezählt, gesampelte Flow-Datensätze, Fenster und Vollständigkeit), damit sie auch außerhalb der Seite sagt, was ihre Zahlen bedeuten. Ein beendeter Monat wird je Produktlinie als **Monatsabrechnung** eingefroren (Stundenwerte, SHA-256, nie umgeschrieben) und unter der Tabelle zum Herunterladen, Drucken und Prüfen gelistet. Die Abrechnung gibt es mit der Enterprise- und der MSP-Lizenz; auch ein ganzes Subnetz lässt sich abrechnen.

**Preise.** Eine Produktlinie kann ihren Preis in ihrer Inventarzeile tragen; die Abrechnungsseite zeigt dann Beträge neben den Mengen: angefallen in diesem Zeitraum, eine Prognose zum Periodenende und die Rechnung der Vorperiode. `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` rechnet das 95. Perzentil der Fünf-Minuten-Samples ab — die höchsten 5 % des Monats beiseitegelegt, jedes Sample liest den höheren Wert von ein- und ausgehend (`dir=max`, die Voreinstellung; daneben `dir=in`, `dir=out`, `dir=sum`) — mit dem Commit als stets abgerechnetem Boden. `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` rechnet das Gesamtvolumen ab (`dir` ist voreingestellt ein+aus), die inklusive Menge frei, der Rest pro GB. `tiers=10TB:10,50TB:8,*:6` (Volumen) oder `tiers=100Mbps:3000,*:2000` (95.) bepreist den Mehrverbrauch in Bändern statt zu einem Preis. `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` rechnet mehrere Produktlinien und einzelne Adressen als eines ab: die Samples werden zuerst zusammengeführt, dann der Wert genommen, Commit oder inklusive Menge geteilt; ein Mitgliedsname schreibt ein Leerzeichen als `_`, und Mitgliedszeilen zeigen keinen eigenen Betrag, nichts wird doppelt abgerechnet. `currency ¥` (oder `currency $ 2`) sagt, wie Beträge geschrieben werden; Yen ohne Dezimalstellen ist die Voreinstellung. Fünf-Minuten-Samples werden nur für bepreiste Objekte 13 Monate gehalten; eine Zeile ohne Abrechnungsfelder zeigt Mengen und ihren 95. Wert, und kein Betrag wird geraten.

**Kundenabrechnung.** Die Seite Kundenabrechnung (in der Navigation, mit den Lizenzen Enterprise und MSP) rechnet Kunden nach Vertrag ab. Ein Kunde hat eine Währung, einen Steuersatz und eine Zeitzone; ein Vertrag nennt die Produkte, die er abrechnet, Beginn und Ende, den Tag, an dem ein Zyklus beginnt, und seine Positionen: eine Messgröße (95. Perzentil, Spitzenwert, Durchschnitt oder Gesamtvolumen), eine Richtung, eine Einheit, ein Minimum, Preisstaffeln, Fixgebühren und Rabatte. Ein Zyklus kann während des Laufs in der Vorschau betrachtet werden. Sobald er beendet ist, wird er eingefroren: Die Rechnung samt den zugrunde liegenden Messwerten wird einmal mit einem SHA-256 geschrieben und nie geändert; eine Korrektur ist eine neue Version, eine Rücknahme eine Stornierung, beide mit einer Begründung. Eine Rechnung, die auf unvollständigen Messwerten beruht, wird nur auf Anforderung eingefroren, mit einer Begründung, die bei ihr bleibt. Das Audit-Protokoll verkettet jede Änderung, und die Seite prüft die Kette und jede Datei. Rechnungen werden als CSV oder JSON exportiert und als A4-Seite gedruckt. Alles liegt im Ordner `billing` des Datenverzeichnisses und geht in eine Sicherung ein.

**Upstream-Kosten.** Administratoren sehen auf derselben Seite eine zweite Reihe von Reitern für das, was die Bandbreite kostet: **Lieferanten**, **Verbindungen**, **Kostenverträge**, **Abrechnungen**, **Marge** und ein eigenes **Audit**-Protokoll. Eine Verbindung ist eine Schnittstelle eines Geräts — der Port eines Upstreams, ein Port an einem Austauschpunkt. Ein Lieferantenvertrag nennt Verbindungen, wo ein Kundenvertrag Produkte nennt, und wird nach denselben Regeln (Messgröße, Richtung, Mindestbetrag, Staffeln, Gebühren, Rabatte) aus den gemessenen Raten der Verbindung berechnet; seine Zyklen werden wie Rechnungen in der Vorschau gezeigt, festgeschrieben, korrigiert und storniert, und ein festgeschriebener zeigt ein Diagramm der gemessenen Raten mit der Perzentil-Marke. Dafür werden die Schnittstellenzähler 13 Monate lang als 5-Minuten-Raten aufbewahrt; ein 5-Minuten-Intervall, das die Zähler zu weniger als der Hälfte abgedeckt haben (der Poller stand, ein Zähler wurde zurückgesetzt), zählt nicht als Messung. **Lieferantenabrechnungen:** Die Rechnung, die der Lieferant für einen Zyklus geschickt hat, lässt sich neben der hier berechneten erfassen; die Differenz wird als Betrag und in Prozent gezeigt (grün unter 1 %, gelb unter 5 %). **Marge** nimmt einen Tag und stellt für jeden Vertragszyklus, der ihn enthält, die Einnahmen der Kunden den Kosten der Lieferanten gegenüber; die Kosten werden nach dem Verkehr verteilt, den jeder Kunde getragen hat, und Kosten, die kein Kundenverkehr getragen hat, erscheinen als nicht zugeordnet. Beträge werden in der Währung des ersten Lieferanten addiert; ein Betrag in einer anderen Währung wird gesondert aufgeführt, nicht umgerechnet. All das liegt im Ordner `cost` des Datenverzeichnisses und ist Teil der Sicherung; wie die Kundenabrechnung braucht es die Enterprise- oder MSP-Lizenz.

Unter **Integrationen** kann der Administrator einem Fachbereich ein Nur-Lese-Konto geben, das an eine VIP oder Produktlinie gebunden ist. Es meldet sich wie jedes Konto an, sieht aber nur die Verkehrsstatistik dieses Objekts: höchstens 14 Tage, höchstens 60 Abfragen pro Minute, keine andere Seite und keine Änderungen. Sein Passwort kann es nicht selbst ändern; der Administrator setzt es zurück. Es kann seine eigenen Zahlen exportieren und die eingefrorenen Abrechnungen seiner Linie herunterladen; der Server engt jede Antwort auf das gebundene Objekt ein, welche Gruppierung auch gefragt wird.

## 9. Offline-pcap, Terminaloberfläche, lokale Erfassung

**Offline-pcap-Analyse** zeigt Paketmitschnitte (pcap, pcapng) mit denselben
Seiten, abgesehen von den Live-Daten: `traffic66 a.pcap b.pcapng` startet
auf 127.0.0.1 und öffnet den Browser (bis zu 3 Dateien, 3 GB; Strg+C löscht
die importierten Daten), oder laden Sie auf dieser Seite bis zu 3 Dateien
mit je 50 MB hoch. Es wird jeweils eine Datei analysiert, jede in einer
eigenen Datenbank: **Analysieren** in der Zeile einer Datei zeigt sie auf
allen Seiten, und die Leiste oben wechselt zu einer anderen. Ausgewertet
werden Flows, nicht Paketinhalte. IP-Fragmente werden nicht zusammengesetzt: Die Fragmente nach dem ersten tragen keine Ports und erscheinen als eigener Flow. Der Zeitraum ergibt sich aus den Zeitstempeln der Pakete selbst; API-Aufrufer übergeben `from` und `to`, die ihn abdecken.

![Offline-Analyse: Mitschnittdateien mit ihren Paketen, Flows und Zeitraum](images/sandbox.png)

**Terminaloberfläche**: `traffic66 tui` auf dem traffic66-Rechner oder
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`.
Drei Seiten: **1 Top** (Clients, Server, Anwendungen, Ports, Netze (AS) und Länder/Regionen nach Rate; ← → wechseln, Enter für Aktionen), **2 Schnittstellen** (Rate, Auslastung und Abgleich je Gerät und Schnittstelle, dazu Sampling und Verlust jedes Geräts; Enter klappt Verlauf und Top-Hosts/-Anwendungen auf) und **3 Suche** (Flow-Datensätze für Filter wie `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1`). Tasten: `/` Filter, Rücktaste/`c` entfernen/leeren, `t` Zeitraum (5 Min. bis 24 Stunden), `u` Bit/s, Bytes oder Pakete/s, `p` Pause, `+`/`-` Aktualisierungsintervall, `w` dieselbe Ansicht im Browser, `?` Hilfe, `q` Beenden; `-lang` wählt die Sprache, `NO_COLOR` schaltet Farben ab.

![Terminaloberfläche: Top](images/tui-top.png)

![Terminaloberfläche: Schnittstellen](images/tui-interfaces.png)

**Lokale Erfassung** bildet Flows aus einer lokalen Schnittstelle, am besten
einem Port, der mit dem Mirror-Port eines Switches verbunden ist:
`traffic66 interfaces` listet sie auf, `-capture eth1` erfasst. Unter
Windows:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux benötigt root oder `setcap cap_net_raw,cap_net_admin+ep`, macOS root,
Windows [Npcap](https://npcap.com). Erfasste Flows stammen vom Gerät
`127.0.0.1`. Die lokale Erfassung hat keine Geräteschnittstellen oder
-zähler, daher hat die **Schnittstellenprüfung** für sie nichts zu
vergleichen.

<a id="sending-findings-to-a-collector"></a>

### Befunde an einen Collector senden

Eine Installation mit Enterprise- oder MSP-Lizenz kann jeden Befund, sobald er zum ersten Mal gesehen wird, an einen Syslog-Collector senden:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` ist `udp`, `tcp` oder `tls`; `-syslog-min-sev` ist der geringste Schweregrad, der gesendet wird; `-syslog-url https://traffic66.example.com` setzt einen Link zum Befund in jede Nachricht. `-syslog-ascii` maskiert alles außerhalb von ASCII, für Collectors, die UTF-8 verstümmeln.

Das Format ist wählbar, denn was sich von selbst parsen lässt, hängt davon ab, was Sie schon betreiben:

| `-syslog-format` | gelesen ohne eigenen Parser von |
|---|---|
| `cef` (Standard) | ArcSight, QRadar, Splunk, Graylog, Elastic, Wazuh |
| `leef` | QRadar, nativ |
| `json` | Elastic und Splunk — die Namen sind Elastic Common Schema |
| `text` | einem Menschen |

Der Umschlag ist in jedem Fall RFC 5424 und trägt die ID des Befunds, seinen Typ und die Sampling-Rate, auch wenn der Text reiner Text ist.

Drei Dinge machen den Feed zählenswert statt nur lesenswert. Der Ereignistyp (`scan`, `brute`, `exfil` …) ist ein festes Wort, das sich nie mit der Formulierung oder Übersetzung ändert, sodass ein danach gruppiertes Dashboard nicht bricht, wenn ein Satz verbessert wird. Ein Befund ist **ein** Ereignis mit einer ID, gesendet beim ersten Auftreten statt bei jedem Erkennungsdurchlauf, sodass eine Nacht Passwortraten ein Vorfall ist und nicht vierzig. Und die Sampling-Rate reist mit jeder Nachricht: traffic66 erkennt auf gesampelten Daten, also sind Byte- und Paketzahlen Schätzungen, und ein Collector, der sie ohne dieses Wissen summiert, erzeugt eine Zahl, die niemand vertreten kann.

<a id="10-options-and-data"></a>

## 10. Optionen und Daten

`traffic66 -h` listet alles auf. Die meistgenutzten:

| Option | Standard | |
|---|---|---|
| `-data` | `traffic66-data` neben dem Programm | Datenverzeichnis |
| `-addr` | `:8066` | Weboberfläche; `127.0.0.1:8066` nur für diesen Rechner |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | UDP-Collectors; leer deaktiviert sie |
| `-retention-days` | `7` | Tage mit Flow-Details; Zusammenfassungen werden 180 Tage aufbewahrt |
| `-min-free` | `auto` | auf dem Datenlaufwerk freizuhaltender Platz; darunter werden die ältesten Flow-Dateien vorzeitig entfernt (Zusammenfassungen bleiben); `0` schaltet ab |
| `-memory` | `0.10` | Anteil des RAM für den Datenbank-Cache |
| `-sampling-wait` | `5m` | wie lange Datensätze auf eine Sampling-Rate warten |
| `-capture` | | lokale Schnittstelle (mehrfach angebbar) |
| `-no-dns` | | keine Reverse-Lookups |

Das Datenverzeichnis enthält `raw/` (Details, eine Datei pro Stunde),
`traffic66.duckdb` (Zusammenfassungen und Zähler), `password`,
`inventory.txt`, `license.json`, Ihr Logo und die Datenbanken. Zur Sicherung dient `traffic66 backup`, zur Wiederherstellung
`traffic66 restore` (siehe §12); zum Upgrade ersetzen Sie die Programmdatei. **Datenbereinigung** löscht Daten, die älter als 7–120
Tage sind, oder alle Daten.
Die Bereinigung entfernt nur Flow-Daten: Die Abrechnungszahlen und die
Upstream-Kosten-Proben bleiben erhalten.

<a id="device-locations"></a>

### Gerätestandorte

Ein Reiter der Inventarseite. Ein Bild davon, woher die Flows kommen: für jedes Gerät, das Flows sendet, der Raum und das Rack, in dem es steht, und für jeden seiner Ports der Carrier und die Leitungs-ID, zu der er hinausgeht. Geräte und Ports erscheinen von selbst aus den Flows; mit Bearbeiten tragen Sie Raum und Rack des Geräts und Carrier und Leitung jedes Ports in einem Formular ein. Es wird einmal ausgefüllt und in `inventory.txt` neben den Namen gespeichert (`device 192.0.2.1 Core router room=Room_1 rack=A03`, `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`; ein Leerzeichen wird als `_` geschrieben). Nichts wird darin nachgeschlagen. Alle Angemeldeten sehen es; der Administrator bearbeitet es.

<a id="licence"></a>

### Lizenz

Source-available unter zwei Standardlizenzen ([LICENSING.md](../LICENSING.md)): der [PolyForm Noncommercial License 1.0.0](../LICENSE.md) für nichtkommerzielle Nutzung (privat, Schulen, gemeinnützige Organisationen, Forschung, Behörden) und der [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md) für die Evaluierung durch ein Unternehmen für weniger als 32 Tage. Jede andere Nutzung, auch der Produktivbetrieb in einem Unternehmen, erfordert eine kommerzielle Lizenz. Es wird nie etwas abgeschaltet. Am Fuß jeder Seite steht die 8-stellige Installationsnummer; senden Sie sie an den Autor und legen Sie die zurückgeschickte `license.json` in das Datenverzeichnis. Kontakt: <route66traffic66@gmail.com>.

Ein Administrator kann sie auch in der Oberfläche einspielen: **Einstellungen
→ Registrierung & Kauf**, den Inhalt von `license.json` einfügen oder die
Datei wählen, dann **Einspielen**. Sie wird geprüft, bevor etwas geschrieben
wird; eine abgelehnte Lizenz nennt den Grund.

<a id="11-security-troubleshooting"></a>

**Editionen.** Standard entfernt das Testversions-Zeichen und macht den Produktivbetrieb rechtmäßig; außerdem erlaubt es 10 Konten. Enterprise fügt die Seiten Befunde, Verkehrsstatistik, Schnittstellenprüfung und Inventar hinzu, dazu Nur-Lese-Konten, eingebettete Diagramme, ein eigenes Logo, Syslog-Ausgabe und die Anmeldung über LDAP / AD. MSP fügt White Label hinzu. Lokale Web-Konten: nicht registriert 3, mit Standard 10, mit Enterprise und MSP beliebig viele; schreibgeschützte Konten und LDAP-/AD-Anmeldungen zählen nicht.

**White Label.** Mit einer Lizenz, die es enthält (MSP, oder zu einer anderen hinzugefügt), kann ein Administrator unter **Registrierung & Kauf → White Label** den Produktnamen und eine Hilfe-Adresse des Kunden setzen. Alle außer den Administratoren sehen dann diesen Namen statt traffic66 – in den Seiten, im Browsertitel, in eingebetteten Diagrammen und exportierten Dateinamen – und weder Version noch Lizenz noch dieses Handbuch. Programm, Optionen, Dateien, Log und Metriknamen behalten ihre Namen.

## 11. Sicherheit und Fehlerbehebung

Hinter einem Reverse Proxy siehe [Reverse Proxy](#reverse-proxy).

Eine frische Installation liefert die Weboberfläche per HTTPS mit einem
selbstsignierten Zertifikat aus, das sie selbst erzeugt. Eine bereits
bestehende Installation behält beim Upgrade ihr bisheriges Verfahren. In
jedem Fall kann jede Installation, registriert oder nicht, HTTPS selbst
ausliefern:

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls` erzeugt ein Zertifikat für jeden Namen, auf den dieser Rechner antwortet,
legt es im Datenverzeichnis ab, damit es sich zwischen Neustarts nicht ändert,
ersetzt es einen Monat vor Ablauf und gibt beim Start seinen SHA-256-Fingerabdruck
aus. Einem solchen Zertifikat vertraut niemand, daher warnt ein Browser einmal:
Prüfen Sie den Fingerabdruck, oder laden Sie `https://<host>:8066/tls.crt`
herunter und fügen Sie es Ihren vertrauenswürdigen Zertifikaten hinzu. Der
Schlüssel wird, wo das etwas bedeutet, nur für seinen Eigentümer lesbar
geschrieben; unter Windows ist er so privat wie das Datenverzeichnis, das auch
die Passwortdatei daneben schützt. Ein vorgeschalteter Proxy geht ebenso, wenn
Sie das Zertifikat lieber dort halten: Lassen Sie die Weboberfläche auf diesem
Rechner (`-addr 127.0.0.1:8066`) hinter `caddy reverse-proxy
--from traffic66.example.com --to 127.0.0.1:8066`, oder erreichen Sie sie über
einen SSH-Tunnel. Vermeiden sollten Sie reines HTTP auf allen Schnittstellen,
das Passwort und Sitzungscookie im Klartext über das Netz schickt. Erlauben Sie
die UDP-Ports nur von Ihren Geräten. SNMP-Communities werden im Klartext
gespeichert; verwenden Sie nur lesende.

HTTPS lässt sich auch in der Seite einschalten: **Einstellungen → SSL-Zertifikat**. Ein selbstsigniertes Zertifikat (hier erstellt, ein Jahr gültig, erneuert sich selbst) und ein hochgeladenes Zertifikat sind in jeder Installation kostenlos; automatische Let's-Encrypt-Zertifikate sind eine Registrierungsfunktion. Derselbe Port antwortet dann auf HTTP und HTTPS, und HTTP kann auf HTTPS umgeleitet werden. Automatische Zertifikate brauchen diesen Server aus dem öffentlichen Internet erreichbar: Die Domain muss auf ihn zeigen und die Ports 80 und 443 müssen ihn erreichen (hinter NAT weiterleiten) — sonst kann die Stelle die Domain nicht prüfen, dann ein selbstsigniertes oder hochgeladenes Zertifikat verwenden. HTTPS in der Seite auszuschalten entfernt das gespeicherte Zertifikat und den Schlüssel. Sind die `-tls`-Optionen gegeben, gelten sie, und die Seite zeigt nur das verwendete Zertifikat. Eine frische Installation startet mit HTTPS und einem selbstsignierten Zertifikat; auf Klartext-HTTP schaltet man in Einstellungen → SSL-Zertifikat um, oder man startet mit `-http`, um Klartext für diesen Lauf zu erzwingen. Eine bestehende Installation behält beim Upgrade ihr bisheriges Verfahren.

| Symptom | Abhilfe |
|---|---|
| "Warte auf die Sampling-Rate" | Sampler-Optionen exportieren oder `unsampled` in der Gerätezeile |
| Niedriger als die Zähler | Nicht gesampelte Schnittstellen, Verluste oder ein Active Timeout über 60 s |
| Höher als die Zähler | Derselbe Verkehr wird an zwei Schnittstellen oder Geräten gesampelt |
| Passwort vergessen | `traffic66 passwd` auf dem traffic66-Rechner |
| `Conflicting lock is held` | Eine andere traffic66-Instanz verwendet dieses Datenverzeichnis |
| `address already in use` | Andere Ports mit `-addr` oder `-listen` wählen |
| Windows: "Der Computer wurde durch Windows geschützt" | **Weitere Informationen** → **Trotzdem ausführen** |

Aus dem Quellcode bauen: Go 1.26 und ein C-Compiler, dann `CGO_ENABLED=1 go build ./cmd/traffic66`.

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. Installieren, aktualisieren, Reverse Proxy, Überwachung

Wie man einen Download prüft, ohne Datenverlust aktualisiert, traffic66 hinter nginx, Caddy oder Traefik betreibt und mit Prometheus überwacht.

<a id="verify-a-download"></a>

### Einen Download prüfen

Jede Version hat eine Datei `SHA256SUMS`, eine Liste der enthaltenen Software (`traffic66-sbom.cdx.json`, CycloneDX) und einen Herkunftsnachweis von GitHub Actions, der belegt, dass das Archiv aus dem Quellcode dieses Repositorys gebaut wurde. Im Ordner mit den Downloads:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell): `Get-FileHash traffic66-windows-amd64.zip` gibt den Hash aus; er muss der Zeile dieser Datei in `SHA256SUMS` entsprechen. `gh attestation verify` braucht die GitHub CLI und ist optional.

<a id="upgrade-and-roll-back"></a>

### Aktualisieren und zurückkehren

Stoppen Sie traffic66, sichern Sie das Datenverzeichnis, ersetzen Sie die Programmdatei und starten Sie es wieder. Als Linux-Dienst:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**Sicherung.** Bei gestopptem traffic66 schreibt `traffic66 backup` das Datenverzeichnis als eine `.tar.gz` mit einer SHA-256 für jede Datei und liest sie zurück, bevor sie behalten wird. `-no-raw` lässt die Flow-Details weg, die den Großteil der Größe ausmachen; die Zusammenfassungen und damit vergangene Summen und Abrechnungszahlen bleiben in der Datenbank. `traffic66 restore -check FILE` prüft einen Schnappschuss jederzeit. `traffic66 restore FILE` stellt ihn in das Standard-Datenverzeichnis wieder her, wenn es leer ist (`-data DIR` nur für ein eigenes Verzeichnis); mit `-force` wird ein Verzeichnis, das etwas enthält, beiseitegelegt, nie gelöscht. Bewahren Sie Schnappschüsse auf einem anderen Laufwerk oder Rechner auf.

**Sicherung nach S3 im laufenden Betrieb.** Mit `-s3-bucket` sichert sich traffic66 nach Amazon S3, oder mit `-s3-endpoint` in einen S3-kompatiblen Speicher (die meisten selbst betriebenen brauchen zusätzlich `-s3-path-style`), ohne anzuhalten: Die Datenbank wird so kopiert, wie sie zu einem Zeitpunkt war, während die Erfassung weiterläuft, und die Kopie wird mit den kleinen Dateien (Benutzer, Lizenz, Abrechnung, Zertifikate) als eine `.tar.gz` gesendet. Jede Flow-Datei wird einmal gesendet; eine spätere Sicherung nennt die Dateien, die der Speicher schon hat, statt sie erneut zu senden, sodass eine Sicherung nach der ersten die Datenbank und die seither abgeschlossenen Stunden sendet. Die Kopie der Datenbank braucht für die Dauer einer Sicherung etwa ihre Größe an freiem Platz auf dem Datenlaufwerk, zusätzlich zu dem, was der Platzwächter freihält (`-min-free`); ohne diesen Platz wird die Sicherung nicht begonnen. Sicherungen werden ab der neuesten im Bucket gezählt, sodass ein Neustart keine verschiebt; ein Start allein macht keine, daher wartet eine überfällige ab dem Start ein ganzes `-s3-every`, und eine fehlgeschlagene wird nach einer halben Stunde erneut versucht. Jede Installation braucht einen eigenen Ordner (`-s3-prefix`): Eine Sicherung in einen Ordner, dessen letzte Sicherung von einer anderen Installation stammt, wird abgelehnt. Die Zugangsdaten kommen aus `AWS_ACCESS_KEY_ID` und `AWS_SECRET_ACCESS_KEY` (und `AWS_SESSION_TOKEN` für temporäre). Standardmäßig wird einmal am Tag gesichert und die neuesten 30 werden behalten: `-s3-every` ändert den Abstand (`0` sichert nicht), `-s3-keep N` behält die neuesten N (`0` alle); ältere werden gelöscht, und mit ihnen jedes Objekt, das keine behaltene Sicherung braucht. Flow-Dateien im Archivverzeichnis werden nur mit `-s3-archive` gesendet; eine Wiederherstellung legt sie dann in den Ordner `archive` des Datenverzeichnisses, wo traffic66 sie findet. Eine Sicherung enthält, was das Datenverzeichnis enthält, unverschlüsselt: darunter die Passwort-Hashes, die Lizenz, das SMTP-Passwort und den Webhook der Alarme und den privaten Schlüssel des HTTPS-Zertifikats; verwenden Sie einen Bucket, den nur diese Installation lesen kann, mit Verschlüsselung im Ruhezustand, und einen `https://`-Endpunkt (bei einem reinen `http://`-Endpunkt auf einem anderen Rechner warnen der Start und `traffic66 restore`, dass die Sicherungen unverschlüsselt über das Netz gehen). `-s3-sse AES256` lässt den Speicher jede Sicherung mit selbst verwalteten Schlüsseln verschlüsseln, `-s3-sse aws:kms` mit einem KMS-Schlüssel (`-s3-sse-kms-key` oder der Standard des Kontos); ohne die Option gilt die Vorgabe des Buckets, die bei Amazon S3 AES256 ist. Ein selbst betriebener Speicher lehnt das ab, wenn er keine Verschlüsselung eingerichtet hat. Ist `TRAFFIC66_S3_PASSPHRASE` gesetzt, verschlüsselt traffic66 jede Sicherung auf dieser Maschine, bevor sie gesendet wird (AES-256-GCM, mit einem aus der Passphrase abgeleiteten Schlüssel), sodass der Speicher nichts Lesbares enthält; nur die Dateiliste einer Sicherung bleibt lesbar. Sobald ein Ordner verschlüsselte Sicherungen enthält, wird eine Sicherung ohne Passphrase oder mit einer anderen abgelehnt, und `traffic66 restore` braucht dieselbe Variable. Bewahren Sie die Passphrase außerhalb dieser Maschine auf: ohne sie lassen sich die Sicherungen nicht wiederherstellen. Nach dem Einschalten wird jede Flow-Datei noch einmal verschlüsselt gesendet. `traffic66 restore -s3-bucket BUCKET -s3-list` listet die Sicherungen; `traffic66 restore -s3-bucket BUCKET` stellt die neueste (`-s3-backup NAME` eine andere) in ein leeres Datenverzeichnis wieder her und prüft jede Datei gegen ihre SHA-256, bevor etwas an seinen Platz kommt.

Zum Zurückrollen stoppen Sie traffic66, setzen das alte Programm zurück und stellen die Sicherung wieder her. Eine Version rät nie bei Daten, die in einem neueren Format geschrieben wurden: Sie hält mit einer Meldung an, die die schreibende Version nennt. Starten Sie sie mit einem anderen `-data`-Verzeichnis, oder gehen Sie zur neueren Version zurück. Jeder Start protokolliert, wann die Daten zuletzt von einer anderen Version geschrieben wurden.

Nach einem Stromausfall oder `kill -9` baut der nächste Start die Zusammenfassungen der letzten Stunden aus den Flow-Details neu auf, sodass die Ansichten über 24 Stunden und länger nichts verlieren, und protokolliert das.

<a id="reverse-proxy"></a>

### Reverse Proxy

traffic66 lehnt Anmeldungen und Änderungen von einer Seite ab, deren Adresse nicht zu der Adresse passt, die traffic66 sieht, damit keine andere Website in Ihrem Namen handeln kann. Hinter einem Reverse Proxy lassen Sie den Proxy den Hostnamen des Browsers weitergeben (Header `Host`, `X-Forwarded-Host` oder `Forwarded`), oder nennen Sie traffic66 seine öffentliche Adresse:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

Der Standardport (`:443` für https, `:80` für http) darf geschrieben oder weggelassen werden. traffic66 muss an der Wurzel seines Hostnamens liegen, nicht unter einem Pfad wie `/traffic66/`. Wird eine Anfrage aus diesem Grund abgelehnt, sagen das die Anmeldeseite und die anderen Seiten, statt „falsches Passwort“. Lassen Sie die Weboberfläche auf diesem Rechner (`-addr 127.0.0.1:8066`), damit sie nur über den Proxy erreicht wird.

Fehlgeschlagene Anmeldungen werden pro Konto und pro Client-Adresse gezählt: Fünf Fehler in einer Minute sperren dieses eine Konto von dieser einen Adresse für eine Minute, und kein anderes Konto. Bei direkter Verbindung ist die Client-Adresse die Adresse, von der die Verbindung kommt. Hinter einem Proxy kommt jede Verbindung vom Proxy selbst, also nennen Sie den Proxy mit `-trusted-proxies` und lassen ihn `X-Forwarded-For` weitergeben. traffic66 liest diesen Header vom Ende her, wo jeder Proxy die Adresse anfügt, von der er erreicht wurde: Die letzte Adresse, die keiner der genannten Proxys ist, ist der Client, sodass einer Adresse, die der Client selbst in den Header geschrieben hat, nicht geglaubt wird:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

Einzelne Adressen und CIDR-Bereiche gehen beide, durch Kommas getrennt (`-trusted-proxies 127.0.0.1,10.0.0.0/8`). Ohne die Option kann traffic66 die Benutzer hinter dem Proxy nicht unterscheiden: Fehlgeschlagene Anmeldungen an einem Konto von irgendwo hinter dem Proxy summieren sich unter der Adresse des Proxys, und das Ratenlimit eines Nur-Lese-Kontos teilen sich alle dahinter. Nennen Sie nur Proxys, die Sie kontrollieren — dem Header eines vertrauenswürdigen Gegenübers wird ungeprüft geglaubt, sodass ein Gegenüber, das nicht wirklich Ihr Proxy ist, jede beliebige Client-Adresse nennen könnte. Von jedem anderen Gegenüber wird der Header ignoriert, weshalb die Option standardmäßig aus ist.

Das Schema wird ebenso weitergegeben. Ein Proxy, der HTTPS beendet und per reinem HTTP weiterleitet, sagt das mit `X-Forwarded-Proto: https`; traffic66 markiert dann das Sitzungscookie als Secure, sendet HSTS, wenn sein Zertifikat vertrauenswürdig ist, und lässt die Anfrage durch, wenn Striktes HTTPS eingeschaltet ist (Einstellungen → SSL-Zertifikat). Diesem Header wird von einem Proxy auf demselben Rechner (einer Loopback-Adresse wie `127.0.0.1`) und von den in `-trusted-proxies` genannten geglaubt, und von keinem anderen Gegenüber. `X-Forwarded-Host` und `Forwarded` werden nur von denselben Proxys geglaubt, und bei einem Header mit mehreren Werten zählt der letzte: Ihn hat der Proxy vor traffic66 angefügt. Ein Proxy auf einem anderen Rechner wird daher dort genannt.

**nginx** (die Vorgabe `proxy_set_header Host $proxy_host;` sendet die interne Adresse, also setzen Sie ihn):

```
server {
    listen 443 ssl;
    server_name traffic66.example.com;
    ssl_certificate     /etc/ssl/traffic66.crt;
    ssl_certificate_key /etc/ssl/traffic66.key;
    client_max_body_size 200m;
    location / {
        proxy_pass http://127.0.0.1:8066;
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

**Caddy** gibt den Hostnamen von selbst weiter und holt ein Zertifikat dafür:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** gibt den Hostnamen von selbst weiter (`passHostHeader` ist standardmäßig an); dynamische Konfiguration für den File-Provider:

```
http:
  routers:
    traffic66:
      rule: Host(`traffic66.example.com`)
      entryPoints: [websecure]
      tls: {}
      service: traffic66
  services:
    traffic66:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:8066
```

<a id="monitoring"></a>

### Überwachung

`/metrics` liefert den Zustand von traffic66 selbst im Prometheus-Format: empfangene, abgelehnte und verworfene Datensätze, Datagramme pro Collector-Port, Schreibfehler und Plattenbelegung. Wie der Rest der Web-Oberfläche braucht es eine Anmeldung; geben Sie Prometheus einen eigenen Benutzer (`traffic66 passwd -user prometheus`) und dessen Passwort:

```
scrape_configs:
  - job_name: traffic66
    scheme: https
    basic_auth:
      username: prometheus
      password: '…'
    static_configs:
      - targets: ['traffic66.example.com']
```

<a id="command-line-help"></a>

### Hilfe auf der Kommandozeile

`traffic66 help` listet die Befehle; `traffic66 help <command>` oder `traffic66 <command> -h` zeigt die Optionen eines Befehls mit Beispielen.

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
