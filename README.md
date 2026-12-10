**English** | [中文](docs/README.zh.md) | [हिन्दी](docs/README.hi.md) | [Español](docs/README.es.md) | [العربية](docs/README.ar.md) | [Français](docs/README.fr.md) | [বাংলা](docs/README.bn.md) | [Português](docs/README.pt.md) | [Bahasa Indonesia](docs/README.id.md) | [اردو](docs/README.ur.md) | [Русский](docs/README.ru.md) | [Deutsch](docs/README.de.md) | [日本語](docs/README.ja.md) | [Tiếng Việt](docs/README.vi.md) | [한국어](docs/README.ko.md) | [繁體中文](docs/README.zh-tw.md)

# traffic66

<br>

### ▶ [Live demo (read-only, sample data)](https://githubflyideas.github.io/traffic66/demo/)

<br>

A single-binary NetFlow / sFlow / IPFIX collector and traffic analyzer for IPv4 and IPv6, with a web UI and a terminal UI in 16 languages.

Your traffic data stays on your own server: no telemetry, nothing is uploaded anywhere.

<img src="docs/images/overview.png" alt="Overview" width="100%">

Just download and run

```bash
# Linux x86_64 (also: linux-arm64, darwin-amd64, darwin-arm64 .tar.gz, windows-amd64.zip)
wget https://github.com/githubflyideas/traffic66/releases/latest/download/traffic66-linux-amd64.tar.gz
wget https://github.com/githubflyideas/traffic66/releases/latest/download/SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
tar -zxvf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64

# run, then open http://localhost:8066  (admin / traffic66, change at first login)
./traffic66

# capture this machine's traffic (names from: ./traffic66 interfaces)
sudo ./traffic66 -capture eth0

# run in background
nohup ./traffic66 > traffic66.log 2>&1 &

# change the admin password
./traffic66 passwd
```

Windows: unzip `traffic66-windows-amd64.zip`, install [Npcap](https://npcap.com/#download) for local capture, then in an admin `cmd` in that folder run `traffic66.exe -capture Wi-Fi` (names from `traffic66.exe interfaces`).

Upgrade, roll back and reverse proxy: [manual](docs/MANUAL.md#12-install-upgrade-reverse-proxy-monitoring).

Devices: send sFlow to UDP 6343, NetFlow v5/v9 to UDP 2055, IPFIX to UDP 4739 on this host.

Nothing to install. Keep the web UI on an internal network or behind a reverse proxy with HTTPS; don't expose it directly to the internet.

## Screenshots

Billing by product line, billing pool, IP group or single IP: 95th-percentile and volume pricing with accrued amounts, a period-end forecast, export and monthly statements.

<img src="docs/images/billing.png" alt="Billing" width="100%">

<img src="docs/images/topn.png" alt="TOP" width="49%">

<img src="docs/images/geo.png" alt="Geo & networks" width="49%"> <img src="docs/images/interfaces.png" alt="Interface check" width="49%">

<img src="docs/images/tui-top.png" alt="TUI" width="49%">

## Parameters

Normal use needs no parameters: just run `./traffic66`. The options below are only for special cases.

```bash
./traffic66 -capture eth0                     # capture a local interface (name or number)
./traffic66 -addr :9000                       # web UI port / bind address (default :8066)
./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739   # collector ports
./traffic66 -data /var/lib/traffic66          # data directory (default: traffic66-data next to the program)
./traffic66 -min-free auto                    # keep free space on the data disk; oldest flow detail is removed first, summaries stay (0 turns it off)
./traffic66 interfaces                        # list capturable interfaces
./traffic66 passwd                            # set the admin password
./traffic66 tui                               # terminal UI (remote: -server http://IP:8066)
./traffic66 demo                              # simulated devices; the first start builds one day of sample history plus the same day last week (a few seconds, longer on slow disks), then opens the web UI
./traffic66 backup                            # checked snapshot of the data directory (stop traffic66 first)
./traffic66 restore FILE                      # restore a snapshot (add -data DIR only for a custom data directory; -check FILE only checks it)
```

macOS: run `xattr -dr com.apple.quarantine .` in the folder first. PowerShell: use `.\traffic66.exe`.

## FAQ

**No data?** Check the device exports to this host and port, and the firewall allows that UDP port. NetFlow v9/IPFIX need a template first and long flows appear at the active timeout: set both to 60 s on the device. Right after start, expect a short wait: a device shows in **Settings** within seconds, charts trail by about a minute, and records from a device that has not sent its sampling rate are held up to 5 minutes (`-sampling-wait`), then counted as 1:1.

**Interface name?** `./traffic66 interfaces`

**Forgot the password?** Stop traffic66 and run `./traffic66 passwd` (add `-data DIR` if used).

## Manual

Web UI: **Help** in the menu. GitHub: [MANUAL.md](docs/MANUAL.md)

## Licence

- **Free**: noncommercial use (personal, schools, charities, research, government), and a company's evaluation of less than 32 days. Every other use needs a commercial licence. Details: [LICENSING.md](LICENSING.md).

| | Free | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Collecting flows, Overview, TOP, traffic details, flow records, flow paths, Geo & networks, threat intel, offline pcap | ✓ | ✓ | ✓ | ✓ |
| Accounts | 3 | 10 | unlimited | unlimited |
| Reports and pages | “traffic66 UNREGISTERED” mark | clean | clean | clean |
| Production use by a company | – (evaluation only, under 32 days) | ✓ | ✓ | ✓ |
| Findings, Billing (by product line, billing pool, IP group or single IP; 95th-percentile and volume pricing with amounts, export, monthly statements), Interface check, Inventory | – | – | ✓ | ✓ |
| Customer billing (customers, contracts, frozen invoices) and upstream cost (suppliers, links, cost contracts, margin, supplier statements) | – | – | ✓ | ✓ |
| Read-only accounts, embedded charts, your own logo | – | – | ✓ | ✓ |
| LDAP / Active Directory sign-in, syslog to a SIEM | – | – | ✓ | ✓ |
| White label (your own product name) | – | – | – | ✓ |
| Price | free | contact us | contact us | contact us |

Subscription or perpetual licence. To buy, send the installation number shown at the foot of every page to route66traffic66@gmail.com.
