[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | **اردو** | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

<div dir="rtl">

# traffic66 — NetFlow، sFlow اور IPFIX کلیکٹر اور ٹریفک اینالائزر

sFlow، NetFlow اور IPFIX کے لیے flow analytics، ایک ہی پروگرام میں: bandwidth
کون استعمال کر رہا ہے، ٹریفک کہاں جا رہی ہے، اور کیا اعداد ڈیوائسز کے اپنے
interface counters سے میل کھاتے ہیں — web UI اور terminal UI میں۔

ntopng، ElastiFlow، Grafana کے ساتھ pmacct، یا PRTG اور SolarWinds NTA کے
flow modules کا self-hosted متبادل — نیٹ ورک مانیٹرنگ (network monitoring)،
bandwidth مانیٹرنگ (bandwidth monitoring)، سب سے زیادہ ٹریفک والے hosts
(top talkers)، DDoS اور scan کی نشاندہی، اور pcap تجزیے کے لیے، بغیر
Elasticsearch، Kafka یا الگ database کے۔

- Windows، Linux اور macOS کے لیے ایک ہی executable؛ کوئی database انسٹال نہیں کرنا، offline بھی چلتا ہے۔
- آپ کا ٹریفک ڈیٹا آپ کے اپنے سرور پر ہی رہتا ہے: کوئی ٹیلی میٹری نہیں، ہمیں یا کسی کلاؤڈ کو کچھ نہیں بھیجا جاتا۔ traffic66 صرف وہیں جڑتا ہے جہاں آپ ترتیب دیں (آپ کا DNS ریزولور، آپ کے آلات سے SNMP، آپ کا syslog یا LDAP سرور)، یا جب آپ جغرافیائی ڈیٹا بیس اپ ڈیٹ کرنے پر کلک کریں۔
- کسی بھی UDP port پر sFlow v5، NetFlow v5/v9 اور IPFIX، یا کسی interface سے local capture۔
- اپنے اعداد کو interface counters (sFlow یا SNMP) سے ملا کر جانچتا ہے اور بتاتا ہے کہ فرق کیوں ہے۔
- scans، پاس ورڈ کا اندازہ، lateral movement، غیر معمولی uploads، floods اور threat list والی ٹریفک ڈھونڈتا ہے، sampling کے باوجود بھی۔
- `traffic66 capture.pcap` بغیر کسی سیٹ اپ کے پیکٹ کیپچر کا تجزیہ کرتا ہے۔
- 16 زبانیں۔ غیر تجارتی استعمال مفت؛ کمپنی 32 دن سے کم جانچ کر سکتی ہے، اس کے بعد تجارتی لائسنس درکار ہے ([لائسنس](#licence))۔

![جائزہ: کھلی مشتبہ سرگرمیاں، کل اسی وقت کے مقابلے میں application کے حساب سے bandwidth، سرفہرست clients اور services](images/overview.png)

<sub>تمام اسکرین شاٹس `traffic66 demo` سے لیے گئے ہیں، ایک simulated کمپنی نیٹ ورک۔</sub>

<a id="contents"></a>

## فہرست

1. [فوری آغاز](#1-quick-start)
2. [مثالیں](#2-examples)
3. [یوزرز اور پاس ورڈ](#3-users-and-passwords)
4. [اپنی ڈیوائسز سے flows بھیجیں](#4-send-flows-from-your-devices)
5. [جانچیں کہ flows پہنچ رہے ہیں](#5-check-that-flows-arrive)
6. [Interfaces اور counters](#6-interfaces-and-counters)
7. [نام، ممالک اور threat lists](#7-names-countries-and-threat-lists)
8. [web UI کا استعمال](#8-using-the-web-ui)
9. [آف لائن pcap، terminal UI، local capture](#9-offline-pcap-terminal-ui-local-capture)
10. [آپشنز اور ڈیٹا](#10-options-and-data)
11. [سکیورٹی اور مسائل کا حل](#11-security-troubleshooting)
12. [انسٹال، اپ گریڈ، ریورس پراکسی، نگرانی](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. فوری آغاز

1. اپنے سسٹم کا آرکائیو ڈاؤن لوڈ کریں: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. کھول کر پروگرام چلائیں:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` کو ان زِپ کریں اور `traffic66.exe` چلائیں۔ ڈبل کلک سے چلانے پر یہ نوٹیفکیشن ایریا کے ایک آئیکن کے پیچھے چلتا ہے: براؤزر ویب UI پر کھلتا ہے، لاگ ڈیٹا ڈائریکٹری میں `traffic66.log` میں جاتا ہے، اور آئیکن کے مینو میں **باہر نکلیں** اسے صاف طریقے سے روکتا ہے۔ ٹرمینل سے چلانے پر یہ اسی ٹرمینل میں چلتا ہے اور Ctrl+C اسے روکتا ہے۔

macOS: پہلے اس فولڈر میں `xattr -dr com.apple.quarantine .` چلائیں۔

پھر:

- ویب UI: `http://<سرور IP>:8066`۔ یہ تمام نیٹ ورک انٹرفیسز پر سنتا ہے۔
- سائن اِن: صارف `admin`، پاس ورڈ `traffic66`۔ پہلی بار سائن اِن پر نیا پاس ورڈ رکھنا ہوتا ہے۔
- آلات کو سرور IP پر بھیجنے دیں: sFlow UDP 6343، NetFlow v5/v9 UDP 2055، IPFIX UDP 4739 (تمام انٹرفیسز؛ ہر پورٹ ہر پروٹوکول لیتا ہے)۔
- **Linux، اختیاری:** شروع کرنے کے لیے سسٹم میں کوئی تبدیلی ضروری نہیں۔ اگر بعد میں لوڈ کے وقت `netstat -su` میں ریسیو بفر کی غلطیاں بڑھتی دکھائی دیں تو `net.core.rmem_max` بڑھانے سے مدد مل سکتی ہے؛ کمانڈ نیچے Linux سروس کی مثال میں ہے۔

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. مثالیں

<a id="command-cheat-sheet"></a>

### کمانڈز کا خلاصہ

| کام | کمانڈ |
|---|---|
| sFlow 6343، NetFlow v5/v9 2055، IPFIX 4739 جمع کریں (ڈیفالٹ) | `./traffic66` |
| صرف sFlow، UDP 6343 | `./traffic66 -listen sflow=:6343` |
| صرف NetFlow v5/v9 (2055) اور IPFIX (4739) | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| دوسرے UDP پورٹس | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| کلیکٹرز ایک IP پر | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| ویب UI مخصوص IP اور پورٹ پر | `./traffic66 -addr 10.0.0.5:8080` |
| ویب UI صرف اسی مشین پر | `./traffic66 -addr 127.0.0.1:8066` |
| ویب UI بذریعہ HTTPS | نئی تنصیب پر بطور طے شدہ آن؛ `./traffic66 -tls` اسے لازمی کرتا ہے |
| ویب UI سادہ HTTP پر | `./traffic66 -http` |
| ڈیٹا ڈائریکٹری | `./traffic66 -data /var/lib/traffic66` |
| flow تفصیل 7 دن رکھیں | `./traffic66 -retention-days 7` |
| میموری: ڈیٹابیس کے لیے RAM کا 20% | `./traffic66 -memory 0.20` |
| لوکل کیپچر کے لیے نیٹ ورک کارڈز کی فہرست | `./traffic66 interfaces` |
| اس مشین کا NIC کیپچر کریں (Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| اس مشین کا NIC کیپچر کریں (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| اس مشین کا NIC کیپچر کریں (Windows، Npcap درکار) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| admin پاس ورڈ سیٹ/ری سیٹ کریں (‎-data DIR ہو تو شامل کریں) | `./traffic66 passwd` |
| admin کا بے ترتیب پاس ورڈ سیٹ کر کے دکھائیں | `./traffic66 passwd -generate` |
| صارف شامل کریں یا پاس ورڈ بدلیں | `./traffic66 passwd -user alice` |
| صارفین کی فہرست | `./traffic66 passwd -list` |
| صرف اس رن کا پاس ورڈ (اسکرپٹس، کنٹینرز) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| traffic66 مشین پر ٹرمینل UI | `./traffic66 tui` |
| ریموٹ سرور سے ٹرمینل UI | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| ٹرمینل UI کی زبان | `./traffic66 tui -lang ja` |
| کیپچر فائل کا تجزیہ | `./traffic66 capture.pcap` |
| کلیکٹر کو آزمائشی flows بھیجیں | `./traffic66 simulate -to 192.0.2.50` |
| فرضی آلات کے ساتھ ڈیمو | `./traffic66 demo` |
| تمام اختیارات | `./traffic66 serve -h` |

ویب UI کی زبان: مینو کے نیچے (کوئی فلیگ نہیں)۔ باقی: `traffic66 serve -h`۔

<a id="device-configuration"></a>

### آلات کی ترتیب

`192.0.2.50` traffic66 ہے، `192.0.2.1` آلہ؛ ٹائم آؤٹ اور سیمپلنگ ریٹ: [حصہ 4](#4-send-flows-from-your-devices)۔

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

### فائر وال کھولیں

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

کلیکٹر پورٹس صرف ان آلات سے کھولیں جو اس سرور کو ڈیٹا بھیجتے ہیں۔

کلیکٹر محدود مقدار میں اسٹیٹ رکھتا ہے۔ تمام NetFlow اور IPFIX ایکسپورٹرز کو ملا کر وہ زیادہ سے زیادہ 100,000 ٹیمپلیٹس، 1,048,576 ٹیمپلیٹ فیلڈز اور اپنے ٹیمپلیٹ کے منتظر 32 MB ڈیٹا سیٹس رکھتا ہے، اور سیمپلنگ ریٹ کے منتظر زیادہ سے زیادہ 250,000 ریکارڈز رکھتا ہے؛ ایک ایکسپورٹر سیشن زیادہ سے زیادہ 512 ٹیمپلیٹس رکھتا ہے، اور ایک سورس ایڈریس زیادہ سے زیادہ 256 آبزرویشن ڈومینز کھول سکتا ہے۔ ٹیبل میں 10,000 ایکسپورٹرز سماتے ہیں (sFlow ایجنٹس: 10,000، ایک سورس ایڈریس سے زیادہ سے زیادہ 1,024)۔ ٹیبل بھر جانے پر، جس ایکسپورٹر نے کوئی ریکارڈ نہیں بھیجا وہ نئے ایکسپورٹر کے لیے اپنی جگہ چھوڑ دیتا ہے، اور 10 منٹ سے زیادہ خاموش رہنے والا ایکسپورٹر بھی ایسا ہی کرتا ہے۔ جو ایکسپورٹرز ریکارڈ بھیجتے رہتے ہیں وہ اپنی جگہ برقرار رکھتے ہیں۔

### ویب UI صرف اسی مشین پر، SSH کے ذریعے

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### سروس کے طور پر: Linux (systemd)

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

[فوری آغاز](#1-quick-start) میں ریسیو بفر والی تجویز یہاں بھی لاگو ہے — اس کے بغیر لوڈ کے وقت کرنل فلو ڈیٹاگرام گرا سکتا ہے:

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # should print 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### سروس کے طور پر: Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66 Windows سروس کے طور پر چلتا ہے: `Stop-Service traffic66` اور Windows بند ہونے پر یہ ٹھیک طرح رکتا ہے، اور لاگ ڈیٹا ڈائریکٹری کی `traffic66.log` میں جاتا ہے۔ پہلے شیڈولڈ ٹاسک کے طور پر سیٹ کی گئی انسٹالیشن چلتی رہتی ہے، لیکن ٹاسک روکنے سے پروگرام فوراً بند ہو جاتا ہے؛ بدلنے کے لیے `Unregister-ScheduledTask -TaskName traffic66` چلائیں اور پھر اوپر کی سطریں۔

### سروس کے طور پر: macOS

`/usr/local/traffic66` میں کھولیں، quarantine فلیگ ہٹائیں، `traffic66 passwd -data "/Library/Application Support/traffic66"` چلائیں، اور ایسے LaunchDaemon سے شروع کریں جس کے `ProgramArguments` پروگرام، `-data` اور وہ ڈائریکٹری ہوں، `RunAtLoad` اور `KeepAlive` کے ساتھ۔

<a id="3-users-and-passwords"></a>

## 3. یوزرز اور پاس ورڈ

نئی installation میں `admin` / `traffic66` سے سائن اِن ہوتا ہے، اور پہلا سائن اِن
کچھ اور دکھانے سے پہلے نیا پاس ورڈ مانگتا ہے (demo `traffic66` ہی رکھتا ہے)۔ اس
کے بعد menu کے نیچے **اکاؤنٹ** میں آپ اپنا پاس ورڈ بدلتے ہیں؛ administrator
(`admin`) وہیں یوزرز شامل اور حذف بھی کرتا ہے اور ان کے پاس ورڈ reset کرتا ہے۔
LDAP / Active Directory اکاؤنٹ سے بھی سائن اِن کیا جا سکتا ہے ([نیچے](#ldap--active-directory-سے-سائن-ان))۔

یوزرز data directory میں `password` کے اندر salted hashes کی صورت میں رکھے جاتے
ہیں۔ یہی کام traffic66 مشین پر ایک command سے بھی کیا جا سکتا ہے (اگر traffic66
`-data …` کے ساتھ چلتا ہے تو وہ بھی شامل کریں):

| کام | Command |
|---|---|
| `admin` کا پاس ورڈ بدلنا | `traffic66 passwd` |
| `alice` کو شامل کرنا یا اس کا پاس ورڈ بدلنا | `traffic66 passwd -user alice` |
| `alice` کو حذف کرنا | `traffic66 passwd -user alice -delete` |
| یوزرز کی فہرست | `traffic66 passwd -list` |

تبدیلیاں فوراً لاگو ہوتی ہیں۔ صارفین کے انتظام کے علاوہ تمام صارفین کے
اختیارات یکساں ہیں۔ اسکرپٹس اور کنٹینرز کے لیے `TRAFFIC66_PASSWORD=…` (یا `-password`) اس رن میں صرف اسی پاس ورڈ کے ساتھ `-user`
قبول کرتا ہے؛ پاس ورڈ فائل کے اکاؤنٹ جوں کے توں رہتے ہیں مگر استعمال نہیں ہوتے،
اور صارفین اور پاس ورڈ نہ ویب UI سے بدلے جا سکتے ہیں نہ `/api/users` سے (یہ `409 accounts_fixed`
جواب دیتے ہیں)۔ ایک منٹ میں پانچ غلط پاس ورڈ اس پتے کو ایک منٹ کے لیے روک دیتے ہیں۔

`-password` اختیار بھی ایک بار چلانے کے لیے یہی کام کرتا ہے، لیکن یہ متروک (deprecated) ہے: کمانڈ لائن پر لکھا پاس ورڈ پروسیس فہرست میں نظر آتا ہے، اس لیے `TRAFFIC66_PASSWORD` یا پاس ورڈ فائل استعمال کریں۔ یہی بات `traffic66 tui -password` پر بھی لاگو ہوتی ہے۔

<a id="4-send-flows-from-your-devices"></a>

### LDAP / Active Directory سے سائن اِن

Enterprise یا MSP لائسنس والی تنصیبات میں لوگ اپنے ڈائریکٹری اکاؤنٹ سے سائن اِن کر سکتے ہیں۔ اسے `admin` کے طور پر **ترتیبات ← بیرونی تصدیق** میں یا کمانڈ لائن پر سیٹ کریں:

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

| اختیار | |
|---|---|
| `-ldap` | `ldaps://host` (پورٹ 636)، یا `ldap://host` (389)، جسے StartTLS سے خفیہ کیا جاتا ہے |
| `-ldap-bind-dn` | ایک سروس اکاؤنٹ جو لوگوں اور گروپس کو پڑھ سکے؛ اس کا پاس ورڈ `-ldap-bind-password-file`، `-ldap-bind-password-cmd` یا `TRAFFIC66_LDAP_PASSWORD` سے |
| `-ldap-base` | لوگوں کو کہاں تلاش کیا جائے |
| `-ldap-group` | ارکان سائن اِن کر سکتے ہیں؛ خالی چھوڑنے پر صارف فلٹر جسے بھی پائے اسے آنے دیتا ہے |
| `-ldap-admin-group` | ارکان منتظم کے طور پر سائن اِن کرتے ہیں |
| `-ldap-preset` | `ad` (طے شدہ) یا `openldap`: نیچے کے فلٹرز |
| `-ldap-user-filter`، `-ldap-group-filter`، `-ldap-name-attr` | پری سیٹ کے فلٹرز بدلنے کے لیے |
| `-ldap-ca` | ڈائریکٹری کے سرٹیفکیٹ کے لیے ایک PEM سرٹیفکیٹ اتھارٹی، جب سسٹم والی اسے نہ ڈھانپے |
| `-ldap-insecure` | StartTLS کے بغیر `ldap://` کی اجازت؛ تب پاس ورڈ بغیر خفیہ کاری کے نیٹ ورک پر جاتے ہیں |

صفحے پر محفوظ کی گئی ترتیبات ڈیٹا ڈائریکٹری میں `ldap.json` میں رکھی جاتی ہیں (صرف traffic66 کا صارف پڑھ سکتا ہے، کیونکہ اس میں سروس اکاؤنٹ کا پاس ورڈ ہے) اور تب سے اختیارات پر غالب رہتی ہیں۔ صفحے پر **آزمائش** کچھ بھی محفوظ کرنے سے پہلے سائن اِن کو قدم بہ قدم چلاتی ہے (کنکشن، سروس اکاؤنٹ، صارف کی تلاش، پاس ورڈ، گروپس) اور دکھاتی ہے کہ وہ کہاں رکتا ہے۔

سائن اِن یوں ہوتا ہے: سروس اکاؤنٹ لکھے گئے نام سے ملنے والا واحد اندراج تلاش کرتا ہے (AD پر `sAMAccountName` یا `userPrincipalName`، OpenLDAP پر `uid`؛ غیر فعال AD اکاؤنٹ نہیں ملتے)، traffic66 اس اندراج کے طور پر bind کر کے پاس ورڈ جانچتا ہے، پھر گروپس میں اس شخص کو دیکھتا ہے۔ AD گروپس کتنے ہی گہرے نیسٹڈ ہوں، گنے جاتے ہیں۔ دو بار ملا نام، خالی پاس ورڈ، اور کسی بھی گروپ میں نہ ہونے والا شخص رد کیے جاتے ہیں۔

- جو نام مقامی اکاؤنٹ بھی ہے اس کا مطلب ہمیشہ مقامی اکاؤنٹ ہے؛ ڈائریکٹری سے پوچھا نہیں جاتا۔ `admin` مقامی ہی رہتا ہے، اور ڈائریکٹری بند ہونے پر اندر آنے کا راستہ یہی ہے۔
- ڈائریکٹری صارفین اسی نام سے سائن اِن کرتے ہیں جو ڈائریکٹری میں ان کا ہے، اس لیے `Alice` اور `alice@corp.example` ایک ہی شخص ہیں۔
- جسے غیر فعال کیا جائے یا گروپ سے نکالا جائے، اس کا سیشن پانچ منٹ کے اندر ختم ہو جاتا ہے۔ اگر ڈائریکٹری تک نہ پہنچا جا سکے تو سیشن چلتے رہتے ہیں اور نئے سائن اِن کو یہ بتایا جاتا ہے۔
- ڈائریکٹری منتظمین تنصیب بدل سکتے ہیں، مگر مقامی اکاؤنٹ یا ڈائریکٹری ترتیبات نہیں: وہ مقامی `admin` کے پاس رہتی ہیں۔
- لائسنس ختم ہونے پر ڈائریکٹری سے سائن اِن رک جاتا ہے؛ مقامی اکاؤنٹ اور باقی سب کچھ چلتا رہتا ہے۔
- پروگرام جن طریقوں سے سائن اِن کرتا ہے (API ٹوکن، Basic auth) وہ مقامی اکاؤنٹس کے لیے ہیں۔

## 4. اپنی ڈیوائسز سے flows بھیجیں

`192.0.2.50` traffic66 ہے، `192.0.2.1` ڈیوائس۔ active timeout کو 60 سیکنڈ پر
رکھیں، NetFlow/IPFIX ڈیوائسز کو اپنے sampler options export کرنے دیں، اور
**ہر interface کو inbound** sample کریں (یا صرف edge interfaces): اس طرح ہر
packet ایک ہی بار گنا جاتا ہے۔ sFlow rates: 1 Gb/s کے لیے تقریباً 1:1000،
10 Gb/s کے لیے 1:4096، 40/100 Gb/s کے لیے 1:8192۔

Cisco، Huawei، H3C، Juniper، Arista، MikroTik اور softflowd کی ترتیب: [مثالیں ← آلات کی ترتیب](#device-configuration)۔

<a id="5-check-that-flows-arrive"></a>

## 5. جانچیں کہ flows پہنچ رہے ہیں

**ترتیبات** ہر اس ڈیوائس کو چند سیکنڈ میں دکھاتی ہیں جو کچھ بھی بھیجتی ہے:
protocol، sampling rate، loss، وہ interfaces جنہیں وہ sample کرتی ہے، اور status
سبز نہ ہو تو کیا ٹھیک کرنا ہے۔ sFlow کا loss دو حصوں میں بٹا ہوتا ہے: راستے میں
ضائع (اگر `netstat -su` buffer errors دکھائے تو `net.core.rmem_max` بڑھائیں)
اور وہ samples جو ڈیوائس نے خود گرا دیے۔

شروع کرنے کے فوراً بعد تھوڑا انتظار معمول ہے: چارٹ تقریباً ایک منٹ پیچھے رہتے ہیں، NetFlow v9/IPFIX ڈیٹا ڈیوائس کے ٹیمپلیٹ کا انتظار کرتا ہے، اور جس ڈیوائس نے ابھی سیمپلنگ ریٹ نہیں بھیجا اس کے ریکارڈ زیادہ سے زیادہ 5 منٹ (`-sampling-wait`) روکے جاتے ہیں، پھر 1:1 شمار ہو کر یہاں نشان زد ہوتے ہیں۔

![ترتیبات: ہر ڈیوائس، اس کا protocol، sampling، loss اور کیا ٹھیک کرنا ہے](images/sources.png)

کوئی ڈیوائس غائب ہے؟ `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739` چلائیں: وہاں کچھ نہ ہو تو مسئلہ routing، کسی firewall یا
ڈیوائس کی configuration میں ہے؛ packets وہاں ہوں مگر **ترتیبات** میں کچھ نہ ہو
تو local firewall یا `-listen`۔ کسی دوسری مشین سے
`traffic66 simulate -to 192.0.2.50` simulated ڈیوائسز کے ساتھ راستہ جانچتا ہے۔

<a id="6-interfaces-and-counters"></a>

## 6. Interfaces اور counters

Flow کے اعداد اندازے ہیں (samples × sampling rate)۔ **انٹرفیس جانچ** انہیں
ڈیوائس کے interface counters سے ملاتی ہے (sFlow counters، یا نام میں `snmp`
لائن کے ذریعے SNMP) اور بتاتی ہے کہ فرق کیوں ہے: interfaces sample نہیں ہو رہے،
ایک ہی ٹریفک دو بار sample ہوئی، راستے میں loss، یا sampling rate نامعلوم۔ ہر
interface کا ایک bits/s اور ایک packets/s chart ہے، ingress سبز اور egress
نیلا، counters ڈیشڈ لکیروں میں۔

ہر row پر **✎** ایک نام اور ایک مختصر ٹیگ (جیسے *uplink*) دیتا ہے اور **☆** اسے
ڈیفالٹ interface (★) بناتا ہے، جس پر صفحات کھلتے ہیں۔

جو ڈیوائس صرف کچھ interfaces sample کرتی ہے وہ ان flows کے دوسرے سرے بھی دکھاتی
ہے۔ یہ **مخالف سرے کے انٹرفیس** آخر میں چھوٹے سرمئی حروف میں دکھائے جاتے ہیں: ان
میں صرف وہ ٹریفک ہوتی ہے جو سیمپل والے interface سے گزری۔ سیمپل والا interface
sFlow کے data source یا flowDirection field (IPFIX 61) سے معلوم ہوتا ہے؛ اس کے
بغیر، وہ interface جو ڈیوائس کی 90% ٹریفک میں ہو۔

![انٹرفیس جانچ: ہر interface کی ٹریفک، اور ڈیوائس کے counter کے ساتھ flow کا اندازہ](images/interfaces.png)

traffic66 پہلے ہی وہ rate استعمال کرتا ہے جو ڈیوائس نے لاگو کیا، نامعلوم rates کا
انتظار کرتا ہے، export loss کی تلافی کرتا ہے، لمبے flows کو ان کے منٹوں پر بانٹتا
ہے اور NetFlow/IPFIX میں ہر packet پر 18 bytes کا Ethernet overhead جوڑتا ہے
(`-l2-overhead`)۔

<a id="7-names-countries-and-threat-lists"></a>

## 7. نام، ممالک اور threat lists

کسی بھی address پر کلک کر کے **نام دیں…** چنیں، یا **رجسٹر** استعمال
کریں۔ نام data directory میں `inventory.txt` میں رکھے جاتے ہیں:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # ایک ساتھ بل ہونے والی لائن (Enterprise, MSP)
```

private ranges ہمیشہ آپ کی ہوتی ہیں۔ تبدیلیاں **محفوظ کریں** پر لاگو ہوتی ہیں،
restart کی ضرورت نہیں۔

ممالک اور نیٹ ورکس (AS) شروع سے DB-IP کے مفت Lite ڈیٹابیس کے ساتھ کام کرتے ہیں
([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)، "IP
Geolocation by DB-IP"، [db-ip.com](https://db-ip.com))؛ **ترتیبات** انہیں اپ
ڈیٹ کرتی ہیں، یا ان کی جگہ MaxMind GeoLite2، IPinfo Lite یا IPtoASN فائلیں لیتی
ہیں۔ نقشے کی سرحدیں: [Natural Earth](https://www.naturalearthdata.com)۔

![مقامات اور نیٹ ورک: دنیا کے نقشے پر ملک کے لحاظ سے بیرونی ٹریفک](images/geo.png)

خطرہ فہرستیں **ترتیبات ← انٹیلیجنس ذرائع** میں اپ لوڈ کی جاتی ہیں: فائل یا چسپاں متن، فی سطر ایک پتہ، نیٹ ورک یا AS نمبر (`AS64500`)، یا CSV برآمد، جس کی ہر سطر کا پہلا پتہ لیا جاتا ہے۔ فہرست اپ لوڈ کے بعد آنے والے فلو پر فوراً لاگو ہوتی ہے، اور اس میں نوٹ اور میعاد کی تاریخ ہو سکتی ہے جس کے بعد وہ میل نہیں کھاتی۔ traffic66 کبھی کوئی فہرست ڈاؤن لوڈ نہیں کرتا۔ اسی صفحے کے **قابل اعتماد پتے** کسی فہرست سے میل نہیں کھاتے، جیسے آپ کے اپنے اسکینر یا DNS سرور۔ `<data>/threats/<name>.txt` میں رکھی فائل بھی آغاز پر پڑھی جاتی ہے۔ matches **خطرے کی معلومات** پر دوسری طرف کے ملک/خطے اور نیٹ ورک (AS) کے ساتھ نظر آتے ہیں۔ **ماضی کی تلاش** ایک فہرست سے پچھلے 30 دنوں کے فلو ریکارڈز تلاش کرتی ہے، اس لیے اپ لوڈ سے پہلے کے رابطے بھی ملتے ہیں (Enterprise، MSP)۔

![خطرے کی معلومات: ایک internal host جو threat list کے ایک address کو ڈیٹا بھیج رہا ہے](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. web UI کا استعمال

ہر صفحے کی ہر value پر کلک کیا جا سکتا ہے: **صرف یہ دکھائیں** / **اسے خارج
کریں** (filters ہر صفحے پر لاگو ہوتے ہیں)، **اس کے فلو ریکارڈ دکھائیں**،
**تفصیل دیکھیں** (ایک host یا service کے بارے میں صفحہ)، **نام دیں…**، **آن
لائن معلوم کریں**، **کاپی کریں**۔

| صفحہ | کیا دکھاتا ہے |
|---|---|
| جائزہ | موجودہ bandwidth، منتخب مدت کی ٹریفک، فعال اندرونی اور بیرونی hosts، اور flows کا ڈیوائس counters سے میل؛ application کے حساب سے bandwidth (کل، اندر آنے والی یا باہر جانے والی) کل یا پچھلے ہفتے کے مقابلے میں؛ ٹریفک کی سمت اور protocols؛ سرفہرست clients اور services؛ مشتبہ سرگرمیاں؛ جمع کرنے کی حالت |
| TOP | سرفہرست 66 conversations، کسی بھی column سے sort ہونے والی، یا application، نیٹ ورک، segment، ڈیوائس، encapsulation، VLAN کے لحاظ سے گروپ؛ سب سے فعال 33 hosts |
| ٹریفک کی تفصیل | Ring charts: servers اور ان کے clients (یا الٹا)، اور services |
| ٹریفک کے راستے | host ← application ← ملک، یا client ← service ← server، یا نیٹ ورک کے لحاظ سے |
| انٹرفیس جانچ | وقت کے ساتھ ہر interface اپنے counters کے مقابلے میں؛ نام، ٹیگ، ڈیفالٹ |
| فلو ریکارڈ | انفرادی flows، ہر 5 سیکنڈ میں لائیو یا کسی بھی وقت کی حد کے لیے |
| مشتبہ سرگرمی، خطرے کی معلومات | کس چیز پر توجہ چاہیے ([نیچے](#findings))؛ فہرست والے addresses کے ساتھ ٹریفک |
| مقامات اور نیٹ ورک | ملک کے لحاظ سے دنیا کا نقشہ، وقت کے ساتھ نیٹ ورکس (AS) |
| انٹیگریشنز | مشتبہ سرگرمیاں syslog collector کو بھیجنا ([نیچے](#sending-findings-to-a-collector)) اور دوسرے پلیٹ فارمز کے لیے لنک؛ Enterprise اور MSP لائسنس میں |
| ترتیبات | ٹیبز: **ترتیبات** (ڈیوائسز، sampling، loss، SNMP، ڈیٹابیس)، **رجسٹر** (نام)، **اکاؤنٹ**، **رجسٹریشن اور خریداری** (تنصیب نمبر، لائسنس، لوگو) |
| آف لائن pcap تجزیہ، ڈیٹا کی صفائی | کیپچر فائلیں ([نیچے](#9-offline-pcap-terminal-ui-local-capture))؛ پرانا ڈیٹا حذف کرنا |

صفحات کے اوپر: **انٹرفیس** (سب، یا ایک سیمپل والا interface؛ تب ٹریفک کے صفحات
صرف اس سے گزرنے والی ٹریفک دکھاتے ہیں)، وقت کی حد (15 یا 30 منٹ، 1، 6، 12 یا
24 گھنٹے، 7 یا 30 دن، یا اپنی مرضی؛ بٹنوں پر 15M, 30M, 1H, 6H, 12H, 1D, 1W,
30D لکھا ہے: ‏M منٹ، H گھنٹے، D دن، W ہفتے)، خودکار refresh (وقت کی حد کے
مطابق ہر 20 سیکنڈ سے 5 منٹ پر) اور بالکل موجودہ view کے لیے **لنک کاپی کریں**۔
زبان اور رنگوں کی تھیم (ہلکا، سیاہ، فیروزی، نارنجی، آدھی رات؛ بٹن اگلی تھیم پر
لے جاتا ہے) menu میں اوپر، لوگو کے نیچے ہیں، ساتھ ورژن اور رجسٹریشن کی حالت۔
Charts وہاں ختم ہوتے ہیں جہاں ڈیٹا مکمل ہو: NetFlow/IPFIX کے ساتھ اتنی دیر
پہلے جتنی دیر سے ڈیوائسز export کرتی ہیں (زیادہ سے زیادہ 2 منٹ)۔ 6 گھنٹے سے
لمبی حدیں پورے گھنٹے سے شروع ہوتی ہیں؛ 7 یا 30 دن کے لیے ایک interface flow
detail پڑھتا ہے، اس لیے سست ہوتا ہے اور صرف اتنا پیچھے جاتا ہے جتنی دیر detail
رکھی جاتی ہے۔

![TOP: سرفہرست 66 conversations، کسی بھی column کے لحاظ سے ترتیب دی گئیں](images/topn.png)

![ٹریفک کی تفصیل: servers اپنے clients کے ساتھ، اور services اپنے servers کے ساتھ، ring charts کی صورت میں](images/traffic.png)

![ایک host کی تفصیل: اس کے بارے میں مشتبہ سرگرمیاں، اس کی ٹریفک، وہ کس سے بات کرتا ہے، services، ممالک اور تازہ ترین flows](images/detail.png)

![ٹریفک کے راستے: کون سا host کس ملک کی طرف کون سی application استعمال کرتا ہے](images/paths.png)

![چینی زبان میں جائزہ](images/overview-zh.png)

<a id="findings"></a>

### مشتبہ سرگرمی

ہر 5 منٹ پر پچھلے 10 منٹ جانچے جاتے ہیں؛ جو چیز ایک گھنٹہ چلے وہ ایک ہی اندراج
ہے جو بڑھتا رہتا ہے۔

| سرگرمی | اس کا مطلب |
|---|---|
| اسکین، پورٹ اسکین | ایک port پر بہت سے hosts کو، یا ایک host کے بہت سے ports کو چھوٹے probes |
| پاس ورڈ کا اندازہ | کسی login service سے بہت سے مختصر connections |
| لیٹرل موومنٹ | ایسے internal hosts سے file sharing یا remote administration جنہوں نے پہلے کبھی یہ پیش نہیں کیا |
| غیر معمولی اپ لوڈ | ایک نئے address کو 10 منٹ میں 100 MB، واپس آنے والے کا تین گنا |
| فلڈ | ایک address پر فی سیکنڈ 20,000+ چھوٹے packets، اس کی معمول کی رفتار کا دس گنا |
| خطرے کی فہرست | فہرست والے address کے ساتھ ٹریفک |
| ملک/خطہ پالیسی | **ترتیبات ← انٹیلیجنس ذرائع** میں مقرر ملک/خطے کے ساتھ ٹریفک؛ وہاں سے آنے والا کنکشن تب گنا جاتا ہے جب اندرونی ہوسٹ اس کا جواب دے (Enterprise، MSP) |

آپ کے نیٹ ورک کے اندر سے ہوں تو یہ زیادہ شدت کی ہوتی ہیں، انٹرنیٹ سے کم۔
**نمٹا دیا** اندراج بند کرتا ہے، **مسئلہ نہیں** اسے ہمیشہ کے لیے خاموش کر دیتا
ہے۔ لیٹرل موومنٹ اور اپ لوڈ کے لیے ایک دن کی تاریخ چاہیے۔ 1:4096 sampling کے
باوجود ڈیمو کا حملہ پورا پکڑا جاتا ہے؛ بہت چھوٹے scans sampling کے پیچھے چھپ
سکتے ہیں۔

**ٹریفک کی حدیں (Enterprise، MSP)۔** انوینٹری میں `watch` لائنیں شامل کریں تاکہ کوئی پروڈکٹ لائن یا ایک پتہ اپنی حد سے باہر جائے تو اطلاع ملے: `watch Shop min=20M drop=50% for=10m`، `watch 203.0.113.10 dir=in max=2G`۔ نام پروڈکٹ لائن یا پتہ ہے؛ `max` اور `min` بٹ فی سیکنڈ ہیں (k، M یا G کے ساتھ)؛ `surge` اور `drop` ایک ہفتہ پہلے کے اسی وقت سے کتنے فیصد اوپر یا نیچے؛ `dir` یا تو `in`، `out` یا `total` (طے شدہ)؛ `for` وہ منٹ جتنی دیر حد ٹوٹی رہنی چاہیے، 5 سے 60 (طے شدہ 10)۔ ہر ٹوٹی ہوئی حد ایک دریافت ہے (نچلی حد اور گراوٹ کے لیے اعلیٰ، بالائی حد اور اچھال کے لیے درمیانی)، جو دوسروں کی طرح کلیکٹر کو جاتی ہے، اور بحال ہونے پر «حد کے اندر واپس» دریافت آتی ہے۔ جب تک کوئی فلو آ ہی نہ رہا ہو، کچھ نہیں کہا جاتا۔ اچھال یا گراوٹ کو پچھلے چار ہفتوں کے اسی وقت کے وسطانی سے جانچا جاتا ہے (کم از کم ایک پچھلا ہفتہ اور کم از کم 100 kbit/s کی بنیاد درکار ہے)۔ دریافت بتاتی ہے کہ ٹریفک کن کے ساتھ تھا (سب سے زیادہ بدلنے والے پتے اور پورٹس)، حد ٹوٹی رہنے تک ایک ہی دریافت رہتی ہے، اور 10% گنجائش کے ساتھ لوٹنے پر ہی بند ہوتی ہے؛ «حد کے اندر واپس» دریافت میں دورانیہ اور چوٹی درج ہوتی ہے۔ انٹیگریشنز کے صفحے کا «ٹریفک کی حدیں» ٹیب ہر اصول کی حالت دکھاتا ہے، پچھلے 30 دنوں سے حدیں تجویز کرتا ہے، اور شامل کرنے سے پہلے پچھلے 7 دنوں پر آزمانے دیتا ہے (آزمائش)۔

**میل اور ویب ہک الرٹس (Enterprise، MSP)۔** انٹیگریشنز کے صفحے کا «ٹریفک الرٹس» ٹیب خود بخود سب سے مصروف واحد پتوں پر نظر رکھتا ہے اور جب ان میں سے کسی کا ٹریفک اچانک بڑھے یا گرے تو ایک میل اور ایک ویب ہک بھیجتا ہے، اور کچھ نہیں۔ نگرانی ان پروڈکٹ VIPs (`product` لائنوں کے `vip=` پتے) کی ہوتی ہے جن کا پچھلے 7 دنوں کا مصروف ترین گھنٹہ تقریباً حد تک پہنچا (طے شدہ 3 Gbit/s)؛ انہیں دن میں ایک بار دوبارہ چنا جاتا ہے، مصروف ترین پہلے، زیادہ سے زیادہ 200۔ ہر پتے کو اضافے یا کمی کے اصول کے طور پر پرکھا جاتا ہے: پچھلے چار ہفتوں میں اسی وقت کے وسطانیہ سے موازنہ کر کے، تاکہ دن میں مصروف اور رات میں خاموش پتہ صرف انہی گھنٹوں میں پرکھا جائے جب وہ عموماً حد سے اوپر رہتا ہے۔ طے شدہ 100 % کا اضافہ، 50 % کی کمی، 10 منٹ تک برقرار؛ چاروں قدریں بدلی جا سکتی ہیں۔ ایک گھنٹے میں زیادہ سے زیادہ 30 پیغامات جاتے ہیں (بدلا جا سکتا ہے)؛ اس سے زیادہ الرٹس گنے جاتے ہیں اور گھنٹے میں گنجائش ہونے پر ایک پیغام میں سمیٹے جاتے ہیں۔ بحالی پر کوئی پیغام نہیں بھیجا جاتا۔ جب تک کوئی آلہ جو عموماً اس وقت برآمد کرتا ہے (ایک ہفتہ پہلے انہی گھنٹوں میں ٹریفک کا کم از کم 1 %) بالکل کوئی ریکارڈ نہیں بھیجتا، کمی کی اطلاع نہیں دی جاتی، تاکہ رکا ہوا ایکسپورٹر گرتے ٹریفک جیسا نہ لگے۔ جس پتے کی اپنی `watch` لائن ہو اسے اسی لائن پر چھوڑ دیا جاتا ہے۔ میل آپ کے SMTP سرور سے جاتی ہے (TLS، STARTTLS یا کوئی نہیں، لاگ اِن کے ساتھ یا بغیر)؛ ویب ہک JSON بھیجتا ہے، یا WeCom، DingTalk، Feishu یا Slack کا ٹیکسٹ پیغام (دستخط والا DingTalk معاون نہیں؛ اس کی کلیدی لفظ یا IP سیکیورٹی ترتیب استعمال کریں)۔ **آزمائش** دونوں راستوں سے ایک ایک پیغام بھیجتی ہے۔ ترتیبات ڈیٹا ڈائریکٹری میں `notify.json` میں رکھی جاتی ہیں، جسے صرف سروس صارف پڑھ سکتا ہے، کیونکہ اس میں SMTP پاس ورڈ ہے۔ API ٹوکن سے پڑھنے پر ترتیبات میں ویب ہک کا صرف ہوسٹ دکھتا ہے، اور اسے بھیجنے کی غلطی بھی صرف ہوسٹ بتاتی ہے، کیونکہ چیٹ ویب ہک کے پتے میں اس کی کلید ہوتی ہے۔ کلاؤڈ مشین کا میٹا ڈیٹا پتہ (169.254.169.254 اور 169.254.0.0/16 کا باقی حصہ، fd00:ec2::254، 100.100.100.200) میل سرور یا ویب ہک کے طور پر رد کیا جاتا ہے، تب بھی جب کوئی نام وہاں لے جائے، اور جو ویب ہک ری ڈائریکٹ سے جواب دے اس کا وہی جواب نتیجہ مانا جاتا ہے: ری ڈائریکٹ کی پیروی نہیں ہوتی۔ پیغامات انگریزی میں ہیں۔

**ای میل سے طے شدہ رپورٹ (Enterprise، MSP)۔** انٹیگریشنز کے صفحے کا «طے شدہ رپورٹ» ٹیب پچھلے دن، ہفتے (پیر سے اتوار) یا مہینے کا رپورٹ صفحہ سرور کی گھڑی کے چنے ہوئے گھنٹے پر، «ٹریفک الرٹس» ٹیب میں طے شدہ میل سرور سے، اپنے وصول کنندگان کو یا، کوئی نہ دیا ہو تو، الرٹس کے وصول کنندگان کو میل کرتا ہے۔ میل سادہ متن ہے: ٹریفک کا کل، اوسط، چوٹی اور 95واں پرسنٹائل، فلو اور اندرونی ہوسٹ، 20 مصروف ترین انٹرفیسز کا 95واں پرسنٹائل، سرفہرست ہوسٹ، ایپلیکیشنز اور ممالک/علاقے، اور شدت کے لحاظ سے نتائج کی تعداد۔ آن کرنے کے بعد پہلی رپورٹ اگلے مکمل عرصے کی ہوتی ہے۔ جو رپورٹ نہ بھیجی جا سکی اسے آدھے گھنٹے بعد دوبارہ آزمایا جاتا ہے، اور جو traffic66 کے رکے رہنے کے دوران واجب ہوئی وہ دوبارہ شروع ہونے پر بھیجی جاتی ہے، صرف تازہ ترین عرصے کی۔ **تازہ ترین ابھی بھیجیں** آخری مکمل عرصہ فوراً بھیجتا ہے۔ ترتیبات ڈیٹا ڈائریکٹری میں `report-mail.json` میں رکھی جاتی ہیں۔

![مشتبہ سرگرمی: ایک حملے کا ہر مرحلہ، 1:4096 sFlow sampling کے باوجود پکڑا گیا](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### ٹریفک کے اعداد و شمار اور صرف پڑھنے والے اکاؤنٹ

**بلنگ** صفحہ تمام بلنگ آبجیکٹس ساتھ ساتھ دکھاتا ہے: خلاصہ کارڈز (کل، اندر آنے والا، باہر جانے والا، اندرونی ٹریفک، آبجیکٹس کی تعداد، پچھلا دورانیہ)، رجحان، اور پروڈکٹ لائن، IP، سب نیٹ یا تمام آبجیکٹس کے حساب سے گروپ شدہ جدول، ہر قطار میں حصہ، پچھلا دورانیہ، تبدیلی اور 95واں پرسنٹائل۔ ونڈو آج، 7 یا 30 دن، یہ مہینہ، پچھلا مہینہ یا اپنی مرضی کی حد ہے؛ دانے داری روزانہ یا ماہانہ ہے۔ قطاریں تلاش اور ترتیب دی جا سکتی ہیں، اور قطار منتخب کرنے سے اس کی روزانہ تفصیل، ارکان کی تقسیم اور منجمد اسٹیٹمنٹس کھلتے ہیں۔ پروڈکٹ لائن وہ VIP ہیں جن کا بل ایک ساتھ بنتا ہے: رجسٹر میں `product <نام> vip=203.0.113.10,203.0.113.11` (ایک پتا صرف ایک لائن کا ہوتا ہے)۔ قطاریں پروڈکٹ لائن، IP گروپ (انوینٹری کی `net` قطار)، واحد IP، سب نیٹ یا تمام اشیاء کے مطابق گروپ ہوتی ہیں، فی صفحہ پچاس۔ تلاش خانہ بل براہ راست کھولتا ہے: واحد IP، اکٹھے بل کیے گئے کئی IP، یا CIDR حد لکھیں؛ تقریباً درست اندراج قریب ترین قابل استعمال ہجے کے ساتھ مسترد ہوتا ہے۔ گروپ کے رکن کو چننے سے اس واحد IP تک جاتے ہیں، بریڈ کرمب سے واپس آ سکتے ہیں۔

**ایکسپورٹ** وہی اعداد فائل میں لکھتا ہے: CSV یا JSON، پوری گروپ بندی یا ہر گروپ کی الگ فائل zip میں، اپنی پسند کے فائل نام کے ساتھ — `{object}`، `{group}`، `{month}`، `{date}`، `{from}` اور `{to}` بھر دیے جاتے ہیں، اور ناقابلِ استعمال نام تجویز کے ساتھ مسترد کر دیا جاتا ہے۔ فائل اپنی گنتی کی بنیاد ساتھ رکھتی ہے (اندر + باہر، اندرونی ٹریفک ایک بار، sampled flow records، ونڈو اور اس کی تکمیل)، تاکہ صفحے سے باہر بھی اعداد کا مطلب واضح رہے۔ ختم شدہ مہینہ ہر پروڈکٹ لائن کے لیے **ماہانہ اسٹیٹمنٹ** کے طور پر منجمد بھی ہوتا ہے (گھنٹہ وار اعداد، SHA-256، کبھی دوبارہ نہیں لکھا جاتا)، جدول کے نیچے ڈاؤن لوڈ، پرنٹ اور جانچ کے لیے درج ہوتا ہے۔ بلنگ Enterprise اور MSP لائسنس میں شامل ہے؛ پورے سب نیٹ کا بل بھی بن سکتا ہے۔

**قیمت بندی۔** پروڈکٹ لائن اپنی انوینٹری لائن پر قیمت رکھ سکتی ہے، اور بلنگ صفحہ پھر حجم کے ساتھ رقمیں دکھاتا ہے: اس مدت کا واجب، مدت کے اختتام کی پیش گوئی، پچھلی مدت کا بل۔ `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` پانچ منٹ نمونوں کے 95ویں صدک کا بل بناتا ہے — مہینے کے بلند ترین 5٪ الگ رکھے جاتے ہیں، ہر نمونہ آنے اور جانے میں بڑے کو پڑھتا ہے (`dir=max` ڈیفالٹ؛ ساتھ ہی `dir=in`، `dir=out`، `dir=sum`) — عہد ہمیشہ بل ہونے والی کم از کم حد ہے۔ `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` کل حجم کا بل بناتا ہے (`dir` ڈیفالٹ آنے+جانے)، شامل حجم مفت اور باقی فی GB۔ `tiers=10TB:10,50TB:8,*:6` (حجم) یا `tiers=100Mbps:3000,*:2000` (95) اضافی کو ایک قیمت کے بجائے بینڈ میں قیمت دیتا ہے۔ `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` کئی پروڈکٹ لائنوں اور اکیلے پتوں کا ایک ساتھ بل بناتا ہے: نمونے پہلے ملائے جاتے ہیں، پھر قدر لی جاتی ہے، اور عہد یا شامل حجم بانٹا جاتا ہے؛ رکن کا نام جگہ کو `_` لکھتا ہے، اور رکن لائنیں اپنی رقم نہیں دکھاتیں، کچھ بھی دو بار بل نہیں ہوتا۔ `currency ¥` (یا `currency $ 2`) بتاتا ہے کہ رقمیں کیسے لکھی جائیں؛ اعشاریہ کے بغیر ین ڈیفالٹ ہے۔ پانچ منٹ نمونے صرف قیمت والے اشیاء کے لیے 13 ماہ رکھے جاتے ہیں؛ بلنگ فیلڈ کے بغیر لائن حجم اور اپنی 95 قدر دکھاتی ہے، اور کوئی رقم اندازے سے نہیں بنائی جاتی۔

**کسٹمر بلنگ۔** کسٹمر بلنگ صفحہ (نیویگیشن میں، Enterprise اور MSP لائسنسوں کے ساتھ) کسٹمرز کو معاہدے کے مطابق بل بناتا ہے۔ کسٹمر کی ایک کرنسی، ایک ٹیکس شرح اور ایک ٹائم زون ہوتا ہے؛ معاہدہ ان پروڈکٹس کے نام لیتا ہے جن کا وہ بل بناتا ہے، اس کی ابتدا اور اختتام، وہ دن جب سائیکل شروع ہوتا ہے، اور اس کی لائنیں: ایک پیمانہ (95ویں صدک، چوٹی، اوسط یا کل حجم)، ایک سمت، ایک اکائی، ایک کم از کم حد، قیمت کے درجے، مقررہ فیسیں اور رعایتیں۔ سائیکل کے چلتے ہوئے اس کا پیش منظر دیکھا جا سکتا ہے۔ ختم ہو جانے پر وہ منجمد ہو جاتا ہے: بل، ان پیمائشوں کے ساتھ جن پر وہ قائم ہے، ایک ہی بار SHA-256 کے ساتھ لکھا جاتا ہے اور کبھی نہیں بدلتا؛ درستی ایک نیا ورژن ہے، واپسی ایک منسوخی، دونوں وجہ کے ساتھ۔ نامکمل پیمائشوں پر مبنی بل صرف درخواست پر منجمد ہوتا ہے، ایک وجہ کے ساتھ جو اس کے ساتھ رہتی ہے۔ آڈٹ لاگ ہر تبدیلی کو زنجیر میں جوڑتا ہے، اور صفحہ زنجیر اور ہر فائل کی جانچ کرتا ہے۔ بل CSV یا JSON میں برآمد ہوتے ہیں اور A4 صفحے کے طور پر چھپتے ہیں۔ سب کچھ ڈیٹا ڈائریکٹری کے `billing` فولڈر میں رکھا جاتا ہے اور بیک اپ میں شامل ہوتا ہے۔

**اپ اسٹریم لاگت۔** منتظمین کو اسی صفحے پر بینڈوڈتھ کی لاگت کے لیے ٹیبز کی دوسری قطار نظر آتی ہے: **سپلائرز**، **لنکس**، **لاگت کے کنٹریکٹس**، **اسٹیٹمنٹس**، **مارجن** اور ان کا اپنا **آڈٹ** لاگ۔ لنک ایک ڈیوائس کا ایک انٹرفیس ہوتا ہے، جیسے اپ اسٹریم کا پورٹ یا ایکسچینج پوائنٹ کا پورٹ۔ سپلائر کنٹریکٹ وہاں لنکس کا نام لیتا ہے جہاں کسٹمر کنٹریکٹ پروڈکٹس کا، اور اس کی قیمت انہی اصولوں (پیمائش کا طریقہ، سمت، کم از کم، درجے، فیس، رعایت) کے ساتھ لنک کے پیمائش شدہ ریٹس سے طے ہوتی ہے؛ اس کے سائیکل انوائسز کی طرح پیشگی دیکھے، منجمد، درست اور منسوخ کیے جاتے ہیں، اور منجمد سائیکل پیمائش شدہ ریٹس کا چارٹ پرسنٹائل کے نشان کے ساتھ دکھاتا ہے۔ اسی کے لیے انٹرفیس کاؤنٹرز 5 منٹ کے ریٹس کی صورت میں 13 مہینے رکھے جاتے ہیں؛ جس 5 منٹ کے وقفے کو کاؤنٹرز نے آدھے سے کم ڈھانپا ہو (پولر بند تھا، کاؤنٹر ری سیٹ ہوا) وہ پیمائش کے طور پر استعمال نہیں ہوتا۔ **سپلائر کا بل:** سپلائر نے کسی سائیکل کے لیے جو بل بھیجا وہ یہاں حساب کیے گئے بل کے ساتھ درج کیا جا سکتا ہے، اور فرق رقم اور فیصد میں دکھایا جاتا ہے (1% سے کم سبز، 5% سے کم پیلا)۔ **مارجن** ایک دن لیتا ہے اور اس دن والے ہر کنٹریکٹ سائیکل کے لیے صارفین کی آمدنی کو سپلائرز کی لاگت کے سامنے رکھتا ہے؛ لاگت صارفین میں اس ٹریفک کے حساب سے بانٹی جاتی ہے جو ہر ایک نے اٹھائی، اور جو لاگت کسی صارف کی ٹریفک نے نہیں اٹھائی وہ غیر مختص دکھائی جاتی ہے۔ رقمیں پہلے سپلائر کی کرنسی میں جمع ہوتی ہیں؛ کسی اور کرنسی کی رقم الگ درج ہوتی ہے، تبدیل نہیں کی جاتی۔ یہ سب ڈیٹا ڈائریکٹری کے `cost` فولڈر میں رہتا ہے اور بیک اپ میں شامل ہوتا ہے؛ کسٹمر بلنگ کی طرح اس کے لیے Enterprise یا MSP لائسنس درکار ہے۔

**انٹیگریشنز** میں administrator کسی business ٹیم کو ایک VIP یا product line سے بندھا صرف پڑھنے والا اکاؤنٹ دے سکتا ہے۔ یہ کسی بھی اکاؤنٹ کی طرح sign in کرتا ہے، لیکن صرف اسی object کے ٹریفک کے اعداد و شمار دیکھتا ہے: زیادہ سے زیادہ 14 دن، ایک منٹ میں زیادہ سے زیادہ 60 queries، کوئی اور صفحہ نہیں اور کوئی تبدیلی نہیں۔ یہ اپنا password خود نہیں بدل سکتا؛ administrator اسے reset کرتا ہے۔ یہ اپنے اعداد ایکسپورٹ کر سکتا ہے اور اپنی لائن کی منجمد اسٹیٹمنٹس ڈاؤن لوڈ کر سکتا ہے؛ سرور ہر جواب کو بندھے ہوئے آبجیکٹ تک محدود رکھتا ہے، چاہے کوئی بھی گروپ بندی مانگی جائے۔

## 9. آف لائن pcap، terminal UI، local capture

**آف لائن pcap تجزیہ** پیکٹ کیپچر (pcap، pcapng) کو انہی صفحات پر دکھاتا ہے، لائیو
ڈیٹا سے الگ: `traffic66 a.pcap b.pcapng` 127.0.0.1 پر شروع ہوتا ہے اور browser
کھولتا ہے (زیادہ سے زیادہ 3 فائلیں، 3 GB؛ Ctrl+C امپورٹ شدہ ڈیٹا حذف کر دیتا
ہے)، یا اسی صفحے پر 50 MB تک کی 3 فائلیں اپ لوڈ کریں۔ ایک وقت میں ایک فائل کا
تجزیہ ہوتا ہے، ہر فائل اپنے الگ ڈیٹابیس میں: کسی فائل کی قطار پر
**تجزیہ کریں** اسے ہر صفحے پر دکھاتا ہے، اور اوپر کی پٹی دوسری فائل پر بدل دیتی
ہے۔ یہ flows پر کام کرتا ہے، پیکٹ کے مواد پر نہیں۔ IP فریگمنٹس دوبارہ جوڑے نہیں جاتے: پہلے کے بعد والے فریگمنٹس میں پورٹ نہیں ہوتے اور وہ الگ فلو کے طور پر دکھتے ہیں۔ وقت کی حد پیکٹوں کے اپنے ٹائم اسٹیمپ سے آتی ہے؛ API کال کرنے والے اسے ڈھانپنے والے `from` اور `to` بھیجتے ہیں۔

![آف لائن تجزیہ: کیپچر فائلیں، ان کے پیکٹ، فلو اور وقت](images/sandbox.png)

**Terminal UI**: traffic66 مشین پر `traffic66 tui`، یا
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`۔
تین صفحات: **1 ٹاپ** (کلائنٹ، سرور، ایپلیکیشنز، پورٹس، نیٹ ورکس (AS) اور ممالک/علاقے شرح کے لحاظ سے؛ ← → بدلیں، Enter اعمال)، **2 انٹرفیس** (ہر آلے اور انٹرفیس کی شرح، استعمال اور مطابقت، ساتھ ہر آلے کی سیمپلنگ اور نقصان؛ Enter رجحان اور سرفہرست ہوسٹ/ایپس کھولتا ہے) اور **3 تلاش** (`ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1` جیسے فلٹرز سے فلو ریکارڈ)۔ کلیدیں: `/` فلٹر، Backspace/`c` ہٹائیں/صاف، `t` وقت کی حد (5 منٹ سے 24 گھنٹے)، `u` بٹ/س، بائٹس یا پیکٹ/س، `p` روکیں، `+`/`-` ریفریش وقفہ، `w` وہی منظر براؤزر میں، `?` مدد، `q` باہر؛ `-lang` زبان چنتا ہے اور `NO_COLOR` رنگ بند کرتا ہے۔

![Terminal UI: ٹاپ](images/tui-top.png)

![Terminal UI: انٹرفیس](images/tui-interfaces.png)

**Local capture** ایک local interface سے flows بناتا ہے، بہترین ہے کہ وہ کسی
switch کے mirror port سے جڑا port ہو: `traffic66 interfaces` ان کی فہرست دیتا
ہے، `-capture eth1` capture کرتا ہے۔ Windows پر:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux کو root یا `setcap cap_net_raw,cap_net_admin+ep` چاہیے، macOS کو root،
Windows کو [Npcap](https://npcap.com)۔ capture شدہ flows ڈیوائس `127.0.0.1` سے
آتے ہیں۔ Local capture میں ڈیوائس کے interfaces یا counters نہیں ہوتے، اس لیے
**انٹرفیس جانچ** کے پاس اس کے لیے موازنہ کرنے کو کچھ نہیں ہے۔

<a id="sending-findings-to-a-collector"></a>

### نتائج کلیکٹر کو بھیجنا

Enterprise یا MSP لائسنس والی انسٹالیشن ہر نتیجہ پہلی بار نظر آتے ہی syslog کلیکٹر کو بھیج سکتی ہے:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` `udp`، `tcp` یا `tls` ہے؛ `-syslog-min-sev` بھیجنے کے لائق کم سے کم شدت ہے؛ `-syslog-url https://traffic66.example.com` ہر پیغام میں نتیجے کا لنک ڈالتا ہے۔ `-syslog-ascii` ASCII سے باہر سب کچھ ایسکیپ کرتا ہے، ان کلیکٹرز کے لیے جو UTF-8 خراب کرتے ہیں۔

فارمیٹ چنا جا سکتا ہے، کیونکہ کیا خود بخود پارس ہوتا ہے یہ اس پر منحصر ہے کہ آپ پہلے سے کیا چلاتے ہیں:

| `-syslog-format` | بغیر پارسر لکھے پڑھتے ہیں |
|---|---|
| `cef` (ڈیفالٹ) | ArcSight، QRadar، Splunk، Graylog، Elastic، Wazuh |
| `leef` | QRadar، براہ راست |
| `json` | Elastic اور Splunk — نام Elastic Common Schema کے ہیں |
| `text` | ایک انسان |

ہر صورت میں بیرونی لفافہ RFC 5424 ہوتا ہے، اور اس میں نتیجے کی ID، اس کی قسم اور سیمپلنگ کی شرح ہوتی ہے، چاہے متن سادہ ہو۔

تین باتیں اس فیڈ کو صرف پڑھنے نہیں، گننے کے لائق بناتی ہیں۔ واقعے کی قسم (`scan`، `brute`، `exfil` …) ایک مستقل لفظ ہے جو الفاظ یا ترجمے کے ساتھ کبھی نہیں بدلتا، اس لیے اس سے گروپ کیا گیا ڈیش بورڈ کسی جملے کی بہتری پر نہیں ٹوٹتا۔ ایک نتیجہ ایک ID والا **ایک** واقعہ ہے، جو ہر جانچ پر نہیں بلکہ پہلی بار نظر آنے پر بھیجا جاتا ہے، اس لیے ایک رات کا پاس ورڈ اندازہ ایک واقعہ ہے، چالیس نہیں۔ اور سیمپلنگ کی شرح ہر پیغام کے ساتھ جاتی ہے: traffic66 سیمپل شدہ ڈیٹا پر پہچان کرتا ہے، اس لیے بائٹ اور پیکٹ کی گنتی اندازے ہیں، اور جو کلیکٹر یہ جانے بغیر انہیں جمع کرے وہ ایسا عدد بناتا ہے جس کا کوئی دفاع نہیں کر سکتا۔

<a id="10-options-and-data"></a>

## 10. آپشنز اور ڈیٹا

`traffic66 -h` سب کچھ دکھاتا ہے۔ سب سے زیادہ استعمال ہونے والے:

| آپشن | ڈیفالٹ | |
|---|---|---|
| `-data` | پروگرام کے ساتھ `traffic66-data` | data directory |
| `-addr` | `:8066` | web UI؛ صرف اس مشین کے لیے `127.0.0.1:8066` |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | UDP collectors؛ خالی ہو تو بند |
| `-retention-days` | `7` | flow detail کے دن؛ summaries 180 دن رکھی جاتی ہیں |
| `-min-free` | `auto` | ڈیٹا ڈسک پر رکھی جانے والی خالی جگہ؛ اس سے کم ہونے پر سب سے پرانی فلو فائلیں پہلے ہٹائی جاتی ہیں (خلاصے برقرار)؛ `0` بند کرتا ہے |
| `-memory` | `0.10` | database cache کے لیے RAM کا حصہ |
| `-sampling-wait` | `5m` | records کتنی دیر sampling rate کا انتظار کریں |
| `-capture` | | local interface (بار بار دیا جا سکتا ہے) |
| `-no-dns` | | کوئی reverse lookup نہیں |

data directory میں `raw/` (detail، ہر گھنٹے کی ایک فائل)، `traffic66.duckdb`
(summaries اور counters)، `password`، `inventory.txt`، `license.json`، آپ کا
لوگو اور ڈیٹابیس ہوتے ہیں۔ بیک اپ کے لیے `traffic66 backup` اور بحالی کے لیے `traffic66 restore` چلائیں (§12 دیکھیں)؛ اپ گریڈ کے لیے پروگرام فائل بدل دیں۔ **ڈیٹا کی صفائی** 7–120 دن سے پرانا ڈیٹا، یا سارا
ڈیٹا حذف کرتی ہے۔
صفائی صرف فلو ڈیٹا حذف کرتی ہے: بلنگ کے اعداد و شمار اور اپ اسٹریم لاگت کے سیمپل برقرار رہتے ہیں۔

<a id="device-locations"></a>

### آلات کے مقامات

انوینٹری صفحے کا ایک ٹیب۔ فلو کہاں سے آتے ہیں اس کی تصویر: فلو بھیجنے والے ہر آلے کا کمرہ اور ریک، اور اس کے ہر پورٹ کا کیریئر اور سرکٹ ID جس سے وہ باہر جاتا ہے۔ آلات اور پورٹ فلو سے خود ظاہر ہوتے ہیں؛ Edit پر کلک کر کے ایک ہی فارم میں آلے کا کمرہ اور ریک اور ہر پورٹ کا کیریئر اور سرکٹ لکھیں۔ یہ ایک بار بھرا جاتا ہے اور ناموں کے ساتھ `inventory.txt` میں رکھا جاتا ہے (`device 192.0.2.1 Core router room=Room_1 rack=A03`، `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`؛ خالی جگہ `_` لکھی جاتی ہے)۔ اس میں کچھ تلاش نہیں کیا جاتا۔ سائن اِن کرنے والے سب دیکھتے ہیں؛ منتظم اسے بدلتا ہے۔

<a id="licence"></a>

### لائسنس

دو معیاری لائسنسوں کے تحت source available ([LICENSING.md](../LICENSING.md)): غیر تجارتی استعمال (ذاتی، اسکول، خیراتی ادارے، تحقیق، حکومت) کے لیے [PolyForm Noncommercial License 1.0.0](../LICENSE.md)، اور کمپنی کی 32 دن سے کم جانچ کے لیے [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md)۔ کمپنی کے production استعمال سمیت کسی بھی دوسرے استعمال کے لیے تجارتی لائسنس درکار ہے۔ کچھ بھی کبھی بند نہیں کیا جاتا۔ ہر صفحے کے نیچے installation نمبر دکھتا ہے؛ اسے مصنف کو بھیجیں، اور جو `license.json` واپس ملے اسے data directory میں رکھیں۔ رابطہ: <route66traffic66@gmail.com>۔

ایڈمن اسے صفحے سے بھی نصب کر سکتا ہے: **ترتیبات ← رجسٹریشن اور خریداری**،
`license.json` کا مواد چسپاں کریں یا فائل منتخب کریں، پھر **نصب کریں**۔ کچھ
لکھنے سے پہلے اس کی جانچ ہوتی ہے؛ رد ہونے پر وجہ بتائی جاتی ہے۔

<a id="11-security-troubleshooting"></a>

**ایڈیشن۔** Standard تشخیصی نشان ہٹاتا ہے اور پروڈکشن استعمال کو قانونی بناتا ہے؛ ساتھ ہی 10 اکاؤنٹس کی اجازت دیتا ہے۔ Enterprise مشتبہ سرگرمیاں، ٹریفک کے اعداد و شمار، انٹرفیس جانچ اور انوینٹری کے صفحات، صرف پڑھنے والے اکاؤنٹس، ایمبیڈ چارٹس، اپنا لوگو، syslog آؤٹ پٹ اور LDAP / AD سائن اِن شامل کرتا ہے۔ MSP وائٹ لیبل شامل کرتا ہے۔ مقامی ویب اکاؤنٹس: غیر رجسٹرڈ میں 3، Standard میں 10، Enterprise اور MSP میں لامحدود؛ صرف پڑھنے والے اکاؤنٹس اور LDAP / AD سائن ان شمار نہیں ہوتے۔

**وائٹ لیبل۔** جس لائسنس میں یہ شامل ہو (MSP، یا کسی دوسرے لائسنس میں شامل کیا گیا)، اس میں منتظم **رجسٹریشن اور خریداری ← وائٹ لیبل** میں گاہک کا پروڈکٹ نام اور مدد کا پتہ رکھ سکتا ہے۔ پھر منتظمین کے سوا سب کو traffic66 کی جگہ یہی نام دکھتا ہے — صفحات، براؤزر کے عنوان، ایمبیڈ چارٹس اور برآمد شدہ فائلوں کے ناموں میں — اور ورژن، لائسنس اور یہ دستی نہیں دکھتے۔ پروگرام، آپشنز، فائلیں، لاگ اور میٹرک کے نام وہی رہتے ہیں۔

## 11. سکیورٹی اور مسائل کا حل

ریورس پراکسی کے پیچھے، [ریورس پراکسی](#reverse-proxy) دیکھیں۔

نئی تنصیب ویب UI کو HTTPS پر اپنے بنائے ہوئے خود دستخط شدہ سرٹیفکیٹ سے پیش کرتی ہے۔ پہلے سے موجود تنصیب اپ گریڈ ہونے پر اپنی موجودہ اسکیم برقرار رکھتی ہے۔ دونوں صورتوں میں کوئی بھی تنصیب، رجسٹرڈ ہو یا نہیں، خود HTTPS پیش کر سکتی ہے:

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls` اس مشین کے ہر اس نام کے لیے سرٹیفکیٹ بناتا ہے جس پر یہ جواب دیتی ہے، اسے ڈیٹا ڈائریکٹری میں رکھتا ہے تاکہ ری اسٹارٹ کے درمیان نہ بدلے، میعاد ختم ہونے سے ایک مہینہ پہلے بدل دیتا ہے، اور شروع ہونے پر اس کا SHA-256 فنگر پرنٹ چھاپتا ہے۔ ایسے سرٹیفکیٹ پر کوئی بھروسا نہیں کرتا، اس لیے براؤزر ایک بار خبردار کرتا ہے: فنگر پرنٹ جانچیں، یا `https://<host>:8066/tls.crt` ڈاؤن لوڈ کر کے اپنے قابلِ اعتماد سرٹیفکیٹس میں شامل کریں۔ کلید وہاں، جہاں اس کا مطلب بنتا ہے، صرف اس کے مالک کے پڑھنے کے قابل لکھی جاتی ہے؛ Windows پر یہ ڈیٹا ڈائریکٹری جتنی نجی ہے، جو ساتھ رکھی پاس ورڈ فائل کی بھی حفاظت کرتی ہے۔ اگر آپ سرٹیفکیٹ پراکسی پر رکھنا پسند کریں تو آگے پراکسی بھی چلے گی: ویب UI کو اسی مشین پر (`-addr 127.0.0.1:8066`) `caddy reverse-proxy --from traffic66.example.com --to 127.0.0.1:8066` کے پیچھے رکھیں، یا SSH ٹنل سے پہنچیں۔ جس سے بچنا چاہیے وہ ہر انٹرفیس پر سادہ HTTP ہے، جو پاس ورڈ اور سیشن کوکی کو نیٹ ورک پر کھلے عام بھیجتا ہے۔ UDP پورٹس صرف اپنے آلات سے کھولیں۔ SNMP community سادہ متن میں رکھی جاتی ہیں؛ صرف پڑھنے والی استعمال کریں۔

HTTPS صفحے سے بھی آن کیا جا سکتا ہے: **ترتیبات ← SSL سرٹیفکیٹ**۔ خود دستخط شدہ سرٹیفکیٹ (یہیں بنا، ایک سال کارآمد، خود تجدید ہوتا ہے) اور اپ لوڈ کردہ سرٹیفکیٹ ہر انسٹالیشن پر مفت ہیں؛ خودکار Let's Encrypt سرٹیفکیٹ رجسٹرڈ سہولت ہے۔ پھر وہی پورٹ HTTP اور HTTPS دونوں کا جواب دیتی ہے، اور HTTP کو HTTPS پر بھیجا جا سکتا ہے۔ خودکار سرٹیفکیٹ کے لیے ضروری ہے کہ یہ سرور عوامی انٹرنیٹ سے قابلِ رسائی ہو: ڈومین اسی کی طرف اشارہ کرے اور پورٹ 80 اور 443 یہاں تک پہنچیں (NAT کے پیچھے ہو تو پورٹ فارورڈ کریں) — نہ ہو سکے تو اتھارٹی ڈومین کی جانچ نہیں کر سکتی، اس لیے خود دستخط شدہ یا اپ لوڈ کردہ سرٹیفکیٹ استعمال کریں۔ صفحے میں HTTPS بند کرنے سے محفوظ سرٹیفکیٹ اور کلید حذف ہو جاتی ہے۔ `-tls` فلیگ دیے ہوں تو وہی غالب ہیں اور صفحہ صرف زیرِ استعمال سرٹیفکیٹ دکھاتا ہے۔ نئی تنصیب خود دستخط شدہ سرٹیفکیٹ کے ساتھ HTTPS پر شروع ہوتی ہے؛ سادہ HTTP پر ترتیبات ← SSL سرٹیفکیٹ سے بدلیں، یا اس رن کے لیے `-http` سے شروع کر کے سادہ HTTP مجبور کریں۔ موجودہ تنصیب اپ گریڈ پر اپنا موجودہ طریقہ برقرار رکھتی ہے۔

| علامت | حل |
|---|---|
| "waiting for the sampling rate" | sampler options export کریں، یا device لائن میں `unsampled` |
| counters سے کم | interfaces sample نہیں ہو رہے، loss، یا active timeout 60 s سے زیادہ |
| counters سے زیادہ | ایک ہی ٹریفک دو interfaces یا ڈیوائسز پر sample ہو رہی ہے |
| پاس ورڈ بھول گئے | traffic66 مشین پر `traffic66 passwd` |
| `Conflicting lock is held` | کوئی دوسرا traffic66 یہ data directory استعمال کر رہا ہے |
| `address already in use` | `-addr` یا `-listen` سے دوسرے ports چنیں |
| Windows "protected your PC" | **More info** (مزید معلومات) → **Run anyway** (پھر بھی چلائیں) |

سورس سے بِلڈ: Go 1.26 اور ایک C compiler، پھر `CGO_ENABLED=1 go build ./cmd/traffic66`۔

</div>

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. انسٹال، اپ گریڈ، ریورس پراکسی، نگرانی

ڈاؤن لوڈ کی جانچ، ڈیٹا کھوئے بغیر اپ گریڈ، traffic66 کو nginx، Caddy یا Traefik کے پیچھے رکھنا، اور Prometheus سے اس کی نگرانی کا طریقہ۔

<a id="verify-a-download"></a>

### ڈاؤن لوڈ کی جانچ

ہر ریلیز کے ساتھ ایک `SHA256SUMS` فائل، شامل سافٹ ویئر کی فہرست (`traffic66-sbom.cdx.json`، CycloneDX) اور GitHub Actions کا بِلڈ ماخذ ثبوت آتا ہے، جو ثابت کرتا ہے کہ آرکائیو اسی ریپوزٹری کے سورس سے بنا ہے۔ ڈاؤن لوڈ والے فولڈر میں:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell): `Get-FileHash traffic66-windows-amd64.zip` ہیش دکھاتا ہے؛ یہ `SHA256SUMS` میں اس فائل کی سطر کے برابر ہونا چاہیے۔ `gh attestation verify` کے لیے GitHub CLI درکار ہے اور یہ اختیاری ہے۔

<a id="upgrade-and-roll-back"></a>

### اپ گریڈ اور واپسی

traffic66 روکیں، ڈیٹا ڈائریکٹری کا بیک اپ لیں، پروگرام فائل بدلیں اور دوبارہ شروع کریں۔ Linux سروس کے طور پر:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**بیک اپ۔** traffic66 رکا ہو تو `traffic66 backup` ڈیٹا ڈائریکٹری کو ایک `.tar.gz` کے طور پر لکھتا ہے، ہر فائل کے لیے SHA-256 کے ساتھ، اور رکھنے سے پہلے اسے واپس پڑھ کر جانچتا ہے۔ `-no-raw` فلو کی تفصیل چھوڑ دیتا ہے، جو حجم کا زیادہ تر حصہ ہے؛ خلاصے، اور یوں پچھلے کل اور بلنگ کے اعداد، ڈیٹا بیس میں رہتے ہیں۔ `traffic66 restore -check FILE` کسی بھی وقت اسنیپ شاٹ جانچتا ہے۔ `traffic66 restore FILE` اسے طے شدہ ڈیٹا ڈائریکٹری میں بحال کرتا ہے جب وہ خالی ہو (`-data DIR` صرف حسبِ ضرورت ڈائریکٹری کے لیے شامل کریں)؛ `-force` کے ساتھ جس ڈائریکٹری میں کچھ ہو اسے ایک طرف ہٹا دیا جاتا ہے، کبھی حذف نہیں کیا جاتا۔ اسنیپ شاٹس کسی دوسری ڈسک یا مشین پر رکھیں۔

**چلتے ہوئے S3 پر بیک اپ۔** `-s3-bucket` کے ساتھ traffic66 بغیر رکے اپنا بیک اپ Amazon S3 پر، یا `-s3-endpoint` کے ساتھ کسی S3 مطابقت والے اسٹور پر لیتا ہے (زیادہ تر خود میزبانی والے اسٹورز کو `-s3-path-style` بھی چاہیے): جمع آوری جاری رہتے ہوئے ڈیٹا بیس کو ایک لمحے کی حالت میں کاپی کیا جاتا ہے، اور وہ کاپی چھوٹی فائلوں (صارفین، لائسنس، بلنگ، سرٹیفکیٹس) کے ساتھ ایک `.tar.gz` کے طور پر بھیجی جاتی ہے۔ ہر فلو فائل ایک بار بھیجی جاتی ہے؛ بعد کا بیک اپ اسٹور میں پہلے سے موجود فائلوں کو دوبارہ بھیجنے کے بجائے ان کے نام بتاتا ہے، اس لیے پہلے کے بعد ایک بیک اپ ڈیٹا بیس اور تب سے بند ہوئے گھنٹے بھیجتا ہے۔ بیک اپ کے دوران ڈیٹا بیس کی کاپی کو ڈیٹا ڈسک پر تقریباً اپنے حجم جتنی خالی جگہ چاہیے، اس کے اوپر جو ڈسک گارڈ خالی رکھتا ہے (`-min-free`)؛ وہ جگہ نہ ہو تو بیک اپ شروع نہیں ہوتا۔ بیک اپ بکٹ کے تازہ ترین بیک اپ سے گنے جاتے ہیں، اس لیے ری اسٹارٹ سے کوئی ٹلتا نہیں؛ صرف شروع ہونے سے کوئی بیک اپ نہیں لیا جاتا، اس لیے واجب الادا بیک اپ شروع سے پورا `-s3-every` انتظار کرتا ہے، اور ناکام بیک اپ آدھے گھنٹے بعد دوبارہ آزمایا جاتا ہے۔ ہر تنصیب کو اپنا فولڈر چاہیے (`-s3-prefix`): ایسے فولڈر میں بیک اپ، جس کا تازہ ترین بیک اپ کسی دوسری تنصیب کا ہو، رد کیا جاتا ہے۔ اسناد `AWS_ACCESS_KEY_ID` اور `AWS_SECRET_ACCESS_KEY` سے آتی ہیں (اور عارضی کے لیے `AWS_SESSION_TOKEN`)۔ طے شدہ طور پر روزانہ ایک بیک اپ لیا جاتا ہے اور تازہ ترین 30 رکھے جاتے ہیں: `-s3-every` وقفہ بدلتا ہے (`0` کوئی نہیں)، اور `-s3-keep N` تازہ ترین N رکھتا ہے (`0` سب)؛ پرانے حذف ہوتے ہیں، اور ان کے ساتھ ہر وہ آبجیکٹ بھی جس کی کسی رکھے گئے بیک اپ کو ضرورت نہیں۔ آرکائیو ڈائریکٹری کی فلو فائلیں صرف `-s3-archive` کے ساتھ بھیجی جاتی ہیں؛ بحالی پر وہ ڈیٹا ڈائریکٹری کے `archive` فولڈر میں رکھی جاتی ہیں، جہاں traffic66 انہیں پاتا ہے۔ بیک اپ میں وہی ہوتا ہے جو ڈیٹا ڈائریکٹری میں ہے، بغیر خفیہ کاری: ان میں پاس ورڈ ہیش، لائسنس، الرٹس کا SMTP پاس ورڈ اور ویب ہک، اور HTTPS سرٹیفکیٹ کی نجی کلید بھی ہیں؛ ایسا بکٹ استعمال کریں جسے صرف یہی تنصیب پڑھ سکے، ذخیرے پر خفیہ کاری کے ساتھ، اور `https://` اینڈ پوائنٹ (دوسری مشین پر سادہ `http://` اینڈ پوائنٹ کے ساتھ آغاز اور `traffic66 restore` خبردار کرتے ہیں کہ بیک اپ بغیر خفیہ کاری کے نیٹ ورک پار کرتے ہیں)۔ `-s3-sse AES256` اسٹور سے ہر بیک اپ اس کی اپنی منظم کلیدوں سے خفیہ کرواتا ہے، `-s3-sse aws:kms` ایک KMS کلید سے (`-s3-sse-kms-key`، یا اکاؤنٹ کی طے شدہ)؛ اس کے بغیر بکٹ کی طے شدہ ترتیب لاگو ہوتی ہے، جو Amazon S3 پر AES256 ہے۔ خود میزبانی والا اسٹور انہیں رد کرتا ہے جب تک اس میں خفیہ کاری سیٹ نہ ہو۔ `TRAFFIC66_S3_PASSPHRASE` سیٹ کرنے پر traffic66 ہر بیک اپ کو بھیجنے سے پہلے اسی مشین پر خفیہ کرتا ہے (AES-256-GCM، کلید پاس فریز سے بنتی ہے)، اس لیے اسٹور میں کچھ بھی پڑھنے کے قابل نہیں رہتا؛ صرف بیک اپ کی فائلوں کی فہرست پڑھی جا سکتی ہے۔ جب کسی فولڈر میں خفیہ بیک اپ ہوں تو پاس فریز کے بغیر یا کسی اور پاس فریز کے ساتھ بیک اپ رد ہو جاتا ہے، اور `traffic66 restore` کو بھی یہی متغیر چاہیے۔ پاس فریز اس مشین کے علاوہ کہیں اور رکھیں: اس کے بغیر بیک اپ بحال نہیں ہو سکتے۔ خفیہ کاری آن کرنے پر ہر فلو فائل ایک بار پھر خفیہ ہو کر بھیجی جاتی ہے۔ `traffic66 restore -s3-bucket BUCKET -s3-list` بیک اپس کی فہرست دکھاتا ہے؛ `traffic66 restore -s3-bucket BUCKET` تازہ ترین (`-s3-backup NAME` کوئی اور) ایک خالی ڈیٹا ڈائریکٹری میں بحال کرتا ہے، کچھ بھی جگہ پر رکھنے سے پہلے ہر فائل کو اس کے SHA-256 سے جانچتے ہوئے۔

واپس جانے کے لیے traffic66 روکیں، پرانا پروگرام واپس رکھیں اور بیک اپ بحال کریں۔ کوئی ورژن نئے فارمیٹ میں لکھے ڈیٹا کا اندازہ نہیں لگاتا: وہ اس ورژن کا نام بتانے والے پیغام کے ساتھ رک جاتا ہے جس نے اسے لکھا۔ اسے کسی دوسری `-data` ڈائریکٹری کے ساتھ شروع کریں، یا نئے ورژن پر لوٹیں۔ ہر آغاز لاگ کرتا ہے کہ ڈیٹا آخری بار کب کسی دوسرے ورژن نے لکھا تھا۔

بجلی جانے یا `kill -9` کے بعد اگلا آغاز فلو کی تفصیل سے پچھلے چند گھنٹوں کے خلاصے دوبارہ بناتا ہے، تاکہ 24 گھنٹے اور اس سے طویل مناظر کچھ نہ کھوئیں، اور یہ لاگ کرتا ہے۔

<a id="reverse-proxy"></a>

### ریورس پراکسی

traffic66 ایسے صفحے سے آئے سائن اِن اور تبدیلیاں رد کرتا ہے جس کا پتہ اس پتے سے نہیں ملتا جو traffic66 دیکھتا ہے، تاکہ کوئی دوسری ویب سائٹ آپ کے نام پر کام نہ کر سکے۔ ریورس پراکسی کے پیچھے پراکسی کو براؤزر کا ہوسٹ نام آگے بھیجنے دیں (`Host`، `X-Forwarded-Host` یا `Forwarded` ہیڈر)، یا traffic66 کو اس کا عوامی پتہ بتائیں:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

طے شدہ پورٹ (https کے لیے `:443`، http کے لیے `:80`) لکھا بھی جا سکتا ہے اور چھوڑا بھی۔ traffic66 کو اپنے ہوسٹ نام کی جڑ پر ہونا چاہیے، `/traffic66/` جیسے راستے کے نیچے نہیں۔ جب اس وجہ سے درخواست رد ہوتی ہے تو سائن اِن صفحہ اور باقی صفحات "غلط پاس ورڈ" کے بجائے یہی بتاتے ہیں۔ ویب UI کو اسی مشین پر رکھیں (`-addr 127.0.0.1:8066`) تاکہ اس تک صرف پراکسی سے پہنچا جائے۔

ناکام سائن اِن ہر اکاؤنٹ اور ہر کلائنٹ پتے کے حساب سے گنے جاتے ہیں: ایک منٹ میں پانچ ناکامیاں اس ایک پتے سے اس ایک اکاؤنٹ کو ایک منٹ کے لیے بند کر دیتی ہیں، اور کسی دوسرے اکاؤنٹ کو نہیں۔ براہِ راست جڑنے پر کلائنٹ پتہ وہ پتہ ہے جہاں سے کنکشن آتا ہے۔ پراکسی کے پیچھے ہر کنکشن پراکسی ہی سے آتا ہے، اس لیے `-trusted-proxies` سے پراکسی کا نام دیں اور اسے `X-Forwarded-For` آگے بھیجنے دیں۔ traffic66 اس ہیڈر کو آخر سے پڑھتا ہے، جہاں ہر پراکسی وہ پتہ جوڑتا ہے جہاں سے اس تک پہنچا گیا: آخری پتہ جو نامزد پراکسیوں میں سے کوئی نہیں، وہی کلائنٹ ہے، اس لیے کلائنٹ کے خود ہیڈر میں لکھے پتے پر بھروسا نہیں کیا جاتا:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

واحد پتے اور CIDR رینجز دونوں چلتی ہیں، کوما سے الگ (`-trusted-proxies 127.0.0.1,10.0.0.0/8`)۔ اس کے بغیر traffic66 پراکسی کے پیچھے کے صارفین میں فرق نہیں کر پاتا: پراکسی کے پیچھے کہیں سے بھی ایک اکاؤنٹ پر ناکام سائن اِن پراکسی کے پتے کے کھاتے میں جڑتے جاتے ہیں، اور صرف پڑھنے والے اکاؤنٹ کی شرح کی حد اس کے پیچھے سب بانٹتے ہیں۔ صرف انہی پراکسیوں کا نام دیں جو آپ کے قابو میں ہوں — قابلِ اعتماد ساتھی کے ہیڈر پر بغیر جانچ بھروسا کیا جاتا ہے، اس لیے جو ساتھی دراصل آپ کی پراکسی نہیں وہ کوئی بھی کلائنٹ پتہ بتا سکتا ہے۔ ہر دوسرے ساتھی کا ہیڈر نظر انداز کیا جاتا ہے، اسی لیے یہ بطور طے شدہ بند ہے۔

اسکیم بھی اسی طرح آگے بھیجی جاتی ہے۔ جو پراکسی HTTPS ختم کر کے سادہ HTTP سے آگے بھیجتی ہے، وہ `X-Forwarded-Proto: https` سے یہ بتاتی ہے؛ تب traffic66 سیشن کوکی کو Secure نشان زد کرتا ہے، سرٹیفکیٹ قابلِ اعتماد ہو تو HSTS بھیجتا ہے، اور سخت HTTPS آن ہونے پر (ترتیبات ← SSL سرٹیفکیٹ) درخواست کو گزرنے دیتا ہے۔ اس ہیڈر پر اسی مشین کی پراکسی (`127.0.0.1` جیسے لوپ بیک پتے) اور `-trusted-proxies` میں نامزد پراکسیوں سے بھروسا کیا جاتا ہے، اور کسی دوسرے ساتھی سے نہیں۔ `X-Forwarded-Host` اور `Forwarded` پر بھی صرف انہی پراکسیوں سے بھروسا ہوتا ہے، اور کئی قدروں والے ہیڈر میں آخری قدر گنی جاتی ہے: وہی traffic66 کے آگے والی پراکسی نے جوڑی ہے۔ اس لیے دوسری مشین کی پراکسی کا نام وہاں دیا جاتا ہے۔

**nginx** (طے شدہ `proxy_set_header Host $proxy_host;` اندرونی پتہ بھیجتا ہے، اس لیے اسے سیٹ کریں):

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

**Caddy** ہوسٹ نام خود آگے بھیجتا ہے اور اس کے لیے سرٹیفکیٹ لے آتا ہے:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** ہوسٹ نام خود آگے بھیجتا ہے (`passHostHeader` بطور طے شدہ آن ہے)؛ file پرووائیڈر کے لیے ڈائنامک کنفیگریشن:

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

### نگرانی

`/metrics` traffic66 کی اپنی حالت Prometheus فارمیٹ میں دیتا ہے: موصول، رد اور چھوڑے گئے ریکارڈ، ہر کلیکٹر پورٹ پر ڈیٹاگرام، لکھنے کی خرابیاں اور ڈسک کا استعمال۔ باقی ویب UI کی طرح اس کے لیے سائن اِن ضروری ہے؛ Prometheus کو الگ صارف دیں (`traffic66 passwd -user prometheus`) اور اس کا پاس ورڈ ڈالیں:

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

### کمانڈ لائن مدد

`traffic66 help` کمانڈز کی فہرست دیتا ہے؛ `traffic66 help <command>` یا `traffic66 <command> -h` کسی کمانڈ کے اختیارات مثالوں کے ساتھ دکھاتا ہے۔

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
