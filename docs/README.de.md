[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | **Deutsch** | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — NetFlow-, sFlow- und IPFIX-Collector und Traffic-Analyzer

**▶ [Live-Demo (nur lesen, Beispieldaten)](https://githubflyideas.github.io/traffic66/demo/)**

Flow-Analyse für sFlow, NetFlow und IPFIX in einem einzigen Programm: wer
die Bandbreite nutzt, wohin der Verkehr geht und ob die Zahlen mit den
Schnittstellenzählern der Geräte selbst übereinstimmen, in einer
Weboberfläche und einer Terminaloberfläche.

Ihre Verkehrsdaten bleiben auf Ihrem eigenen Server: keine Telemetrie, nichts wird irgendwohin hochgeladen.

Ein Programm, sonst nichts zu installieren: kein Datenbankserver, kein Docker. Läuft auf einer kleinen Maschine. Die x86-64-Builds laufen auf jeder 64-Bit-x86-CPU, auch in älteren virtuellen Maschinen; jede Version wird vor der Veröffentlichung auf einer emulierten Basis-CPU geprüft.

Web- und Terminaloberfläche in 16 Sprachen.

- **Verkehrsalarme (Enterprise, MSP):** Mail und Webhook (JSON, WeCom, DingTalk, Feishu oder Slack), wenn eine der verkehrsreichsten Adressen stark ansteigt oder abfällt.
- **Geplante Berichte (Enterprise, MSP):** der Bericht des vorigen Tages, der vorigen Woche oder des vorigen Monats per Mail, zu einer gewählten Stunde.
- **S3-Sicherung:** traffic66 sichert sich im laufenden Betrieb nach Amazon S3 oder in einen S3-kompatiblen Speicher; mit gesetzter Passphrase wird jede Sicherung verschlüsselt, bevor sie diese Maschine verlässt.

## Schnellstart

1. Archiv für Ihr System herunterladen: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Entpacken und das Programm starten:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` entpacken und `traffic66.exe` starten (Doppelklick genügt).

macOS: zuerst im Ordner `xattr -dr com.apple.quarantine .` ausführen.

`SHA256SUMS` in denselben Ordner wie das Archiv herunterladen und dann prüfen: `sha256sum -c SHA256SUMS --ignore-missing`; Aktualisieren, Zurückkehren und Reverse Proxy stehen im [Handbuch](MANUAL.de.md#12-install-upgrade-reverse-proxy-monitoring).

Dann:

- Weboberfläche: `https://<Server-IP>:8066`. Sie lauscht auf allen Netzwerkschnittstellen.
- Anmelden: Benutzer `admin`, Passwort `traffic66`. Bei der ersten Anmeldung setzen Sie ein neues Passwort.
- Geräte an die Server-IP senden lassen: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (alle Schnittstellen; jeder Port nimmt jedes Protokoll).
- Direkt nach dem Start ist es normal, dass noch nichts zu sehen ist: Ein Gerät erscheint Sekunden nach seinem ersten Paket unter **Einstellungen**, die Diagramme folgen etwa eine Minute später. NetFlow v9/IPFIX brauchen zuerst das Template des Geräts; Datensätze eines Geräts, das seine Sampling-Rate noch nicht gemeldet hat, werden bis zu 5 Minuten zurückgehalten (`-sampling-wait`) und danach als 1:1 gezählt.
- Voraussetzungen: nichts zu installieren. Die Weboberfläche nicht direkt ins Internet stellen: im internen Netz betreiben oder hinter einem Reverse Proxy mit HTTPS. HTTPS lässt sich auch in der Seite selbst einschalten (Einstellungen → SSL-Zertifikat): selbstsignierte und hochgeladene Zertifikate sind kostenlos; automatische Let's-Encrypt-Zertifikate sind eine Registrierungsfunktion und brauchen die Domain auf diesen Server zeigend sowie die Ports 80 und 443 ihn erreichend. Eine frische Installation startet mit HTTPS und einem selbstsignierten Zertifikat; auf Klartext-HTTP schaltet man in Einstellungen → SSL-Zertifikat um, oder man startet mit `-http`, um Klartext für diesen Lauf zu erzwingen. Eine bestehende Installation behält beim Upgrade ihr bisheriges Verfahren. Der Browser warnt vor dem selbstsignierten Zertifikat; fahren Sie einfach fort.

## Geräte hierher zeigen lassen

Ersetzen Sie 192.168.1.10 durch die Adresse der Maschine, auf der traffic66 läuft. Abtastung 1:1000 ist ein guter Anfang auf Gigabit-Strecken; auf einer kleinen Strecke oder einer Firewall ohne Abtastung senden, wenn das Gerät es erlaubt. Beispiele aus der Dokumentation der Hersteller; mit Ihrer Firmware-Version abgleichen.

**VyOS** (sFlow, UDP 6343)

```
set system sflow interface eth0
set system sflow sampling-rate 1000
set system sflow polling 30
set system sflow server 192.168.1.10 port 6343
commit
```

**MikroTik RouterOS** (NetFlow v9, UDP 2055)

```
/ip traffic-flow set enabled=yes interfaces=all active-flow-timeout=1m inactive-flow-timeout=15s
/ip traffic-flow target add dst-address=192.168.1.10 port=2055 version=9 v9-template-timeout=1m
```

**Cisco IOS / IOS XE** (NetFlow v9, UDP 2055)

```
flow record TRAFFIC66
 match ipv4 source address
 match ipv4 destination address
 match transport source-port
 match transport destination-port
 match ip protocol
 match interface input
 collect counter bytes long
 collect counter packets long
 collect timestamp sys-uptime first
 collect timestamp sys-uptime last
flow exporter TRAFFIC66
 destination 192.168.1.10
 transport udp 2055
 template data timeout 60
flow monitor TRAFFIC66
 record TRAFFIC66
 exporter TRAFFIC66
 cache timeout active 60
 cache timeout inactive 15
interface GigabitEthernet0/1
 ip flow monitor TRAFFIC66 input
```

**FortiGate** (NetFlow v9, UDP 2055; FortiOS 7.2 and later)

```
config system netflow
    set active-flow-timeout 60
    set inactive-flow-timeout 15
    set template-tx-timeout 60
    config collectors
        edit 1
            set collector-ip 192.168.1.10
            set collector-port 2055
        next
    end
end
config system interface
    edit "wan1"
        set netflow-sampler both
    next
end
```

**pfSense**: softflowd-Paket installieren und unter **Services > softflowd** Schnittstelle, Host 192.168.1.10, Port 2055, Version 9 wählen. Bei pfSense Plus gibt es auch **Firewall > Packet Flow Data (pflow)**.

**OPNsense**: unter **Reporting > NetFlow** Schnittstellen, Version 9 und Ziel 192.168.1.10:2055 wählen, dann Apply.

## Häufige Befehle

Für den normalen Betrieb sind keine Parameter nötig: einfach `./traffic66` starten. Die folgenden Optionen sind nur für besondere Fälle.

- `./traffic66`  
  Mit den Standardwerten oben starten.

- `./traffic66 -addr :9000`  
  Weboberfläche auf Port 9000 statt 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  Collector-Ports ändern (hier NetFlow auf 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  Nur auf einer IP-Adresse lauschen statt auf allen Schnittstellen.

- `./traffic66 -data /var/lib/traffic66`  
  Daten in einem anderen Verzeichnis ablegen (Standard: `traffic66-data` neben dem Programm).
- `./traffic66 -min-free auto`  
  Freien Platz auf der Datenfestplatte erhalten; die ältesten Flow-Details werden zuerst entfernt, Zusammenfassungen bleiben (`0` schaltet es aus).

- `./traffic66 passwd`  
  admin-Passwort setzen oder zurücksetzen (mit `-data DIR`, falls verwendet).

- `traffic66.exe interfaces`  
  Windows: Netzwerkkarten auflisten (Name und Nummer).

- `traffic66.exe -capture Wi-Fi`  
  Windows: den eigenen Verkehr dieses PCs auf der Karte analysieren (Name oder Nummer). Benötigt Npcap (npcap.com).

- `./traffic66 interfaces`  
  Linux, macOS: Netzwerkkarten auflisten.

- `sudo ./traffic66 -capture eth0`  
  Linux: eigenen Verkehr auf eth0 analysieren (macOS: `-capture en0`).

- `./traffic66 tui`  
  Terminaloberfläche auf dem traffic66-Rechner.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  Terminaloberfläche zu einem entfernten traffic66.

- `./traffic66 demo`  
  Mit simulierten Geräten ausprobieren. Der erste Start erzeugt zunächst einen Tag simulierter Historie und denselben Tag der Vorwoche (wenige Sekunden, auf langsamen Datenträgern länger) und öffnet dann die Weboberfläche.

- `./traffic66 backup`  
  Datenverzeichnis sichern (traffic66 vorher anhalten; geprüfter Snapshot).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  Im laufenden Betrieb nach S3 sichern (siehe Handbuch; `TRAFFIC66_S3_PASSPHRASE` verschlüsselt).

- `./traffic66 restore DATEI`  
  Snapshot wiederherstellen (`-check DATEI` prüft nur). `-data VERZEICHNIS` nur bei einem eigenen Datenverzeichnis ergänzen.

## Bildschirmfotos

<img src="images/overview.png" alt="Übersicht" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="Abrechnung" width="100%">

<img src="images/geo.png" alt="Geo & Netze" width="49%"> <img src="images/interfaces.png" alt="Schnittstellenprüfung" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Flow-Pfade" width="49%"> <img src="images/findings.png" alt="Funde" width="49%">

## Vollständiges Handbuch

In der Weboberfläche: **Hilfe** im Menü. Auf GitHub: [MANUAL.de.md](MANUAL.de.md)

16 Sprachen. Kostenlos für nichtkommerzielle Nutzung; Unternehmen können weniger als 32 Tage evaluieren, danach ist eine kommerzielle Lizenz nötig ([Lizenz](../LICENSING.md)).

- **Kostenlos**: nichtkommerzielle Nutzung (privat, Schulen, gemeinnützige Organisationen, Forschung, Behörden) und die Evaluierung durch ein Unternehmen für weniger als 32 Tage. Jede andere Nutzung erfordert eine kommerzielle Lizenz. Details: [LICENSING.md](../LICENSING.md).

| | Kostenlos | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Flow-Erfassung, Übersicht, TOP, Verkehrsdetails, Flow-Datensätze, Flow-Pfade, Geo & Netze, Bedrohungsdaten, Offline-pcap | ✓ | ✓ | ✓ | ✓ |
| Sicherung nach S3 im laufenden Betrieb (optional verschlüsselt, bevor sie diese Maschine verlässt) | ✓ | ✓ | ✓ | ✓ |
| Konten | 3 | 10 | unbegrenzt | unbegrenzt |
| Berichte und Seiten | Zeichen „traffic66 NICHT REGISTRIERT“ | ohne Zeichen | ohne Zeichen | ohne Zeichen |
| Produktivbetrieb in Unternehmen | – (nur Evaluierung, unter 32 Tagen) | ✓ | ✓ | ✓ |
| Befunde, Abrechnung (nach Produktlinie, Abrechnungspool, IP-Gruppe oder einzelner IP; 95.-Perzentil- und Volumenpreise mit Beträgen; Export, Monatsabrechnungen), Schnittstellenprüfung, Inventar | – | – | ✓ | ✓ |
| Kundenabrechnung (Kunden, Verträge, festgeschriebene Rechnungen) und Upstream-Kosten (Lieferanten, Leitungen, Kostenverträge, Marge, Lieferantenabrechnungen) | – | – | ✓ | ✓ |
| Nur-Lese-Konten, eingebettete Diagramme, eigenes Logo | – | – | ✓ | ✓ |
| Anmeldung über LDAP / Active Directory, Syslog an ein SIEM | – | – | ✓ | ✓ |
| Verkehrsalarme per Mail und Webhook, geplanter Bericht per Mail | – | – | ✓ | ✓ |
| White Label (Ihr eigener Produktname) | – | – | – | ✓ |
| Preis | kostenlos | auf Anfrage | auf Anfrage | auf Anfrage |

Abonnement oder unbefristete Lizenz. Zum Kauf senden Sie die Installationsnummer aus der Fußzeile jeder Seite an route66traffic66@gmail.com.
