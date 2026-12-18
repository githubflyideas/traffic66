[English](MANUAL.md) | [中文](MANUAL.zh.md) | **हिन्दी** | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — NetFlow, sFlow और IPFIX कलेक्टर तथा ट्रैफ़िक एनालाइज़र

sFlow, NetFlow और IPFIX के लिए flow analytics, एक ही प्रोग्राम में: bandwidth
कौन इस्तेमाल कर रहा है, ट्रैफ़िक कहाँ जा रहा है, और क्या आँकड़े डिवाइसों के
अपने interface counters से मेल खाते हैं — web UI में भी और terminal UI में भी।

ntopng, ElastiFlow, Grafana के साथ pmacct, या PRTG और SolarWinds NTA के flow
modules का self-hosted विकल्प — नेटवर्क मॉनिटरिंग (network monitoring),
bandwidth मॉनिटरिंग (bandwidth monitoring), सबसे ज़्यादा ट्रैफ़िक वाले hosts
(top talkers), DDoS और scan की पहचान, और pcap विश्लेषण के लिए, बिना
Elasticsearch, Kafka या अलग database के।

- Windows, Linux और macOS के लिए एक ही executable; कोई database इंस्टॉल नहीं करना, offline भी चलता है।
- आपका ट्रैफ़िक डेटा आपके अपने सर्वर पर ही रहता है: कोई टेलीमेट्री नहीं, हमें या किसी क्लाउड को कुछ नहीं भेजा जाता। traffic66 केवल वहीं कनेक्ट करता है जहाँ आप सेट करते हैं (आपका DNS रिज़ॉल्वर, आपके उपकरणों से SNMP, आपका syslog या LDAP सर्वर), या जब आप भू-डेटाबेस अपडेट करने के लिए क्लिक करते हैं।
- किसी भी UDP port पर sFlow v5, NetFlow v5/v9 और IPFIX, या किसी interface से local capture।
- अपने आँकड़ों को interface counters (sFlow या SNMP) से मिलाकर जाँचता है और बताता है कि फ़र्क़ क्यों है।
- scans, पासवर्ड का अनुमान, lateral movement, असामान्य uploads, floods और threat list वाला ट्रैफ़िक ढूँढता है, sampling के बावजूद भी।
- `traffic66 capture.pcap` बिना किसी सेटअप के पैकेट कैप्चर का विश्लेषण करता है।
- 16 भाषाएँ। गैर-व्यावसायिक उपयोग मुफ़्त; कंपनी 32 दिन से कम मूल्यांकन कर सकती है, उसके बाद commercial licence चाहिए ([लाइसेंस](#licence))।

![सारांश: खुली संदिग्ध गतिविधियाँ, कल इसी समय की तुलना में application के हिसाब से bandwidth, top clients और services](images/overview.png)

<sub>सभी स्क्रीनशॉट `traffic66 demo` से लिए गए हैं, एक simulated कंपनी नेटवर्क।</sub>

<a id="contents"></a>

## विषय-सूची

1. [क्विक स्टार्ट](#1-quick-start)
2. [उदाहरण](#2-examples)
3. [यूज़र और पासवर्ड](#3-users-and-passwords)
4. [अपने डिवाइसों से flows भेजें](#4-send-flows-from-your-devices)
5. [जाँचें कि flows पहुँच रहे हैं](#5-check-that-flows-arrive)
6. [Interfaces और counters](#6-interfaces-and-counters)
7. [नाम, देश और threat lists](#7-names-countries-and-threat-lists)
8. [web UI का इस्तेमाल](#8-using-the-web-ui)
9. [ऑफ़लाइन pcap, terminal UI, local capture](#9-offline-pcap-terminal-ui-local-capture)
10. [विकल्प और डेटा](#10-options-and-data)
11. [सुरक्षा और समस्या निवारण](#11-security-troubleshooting)
12. [इंस्टॉल, अपग्रेड, रिवर्स प्रॉक्सी, निगरानी](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. क्विक स्टार्ट

1. अपने सिस्टम का आर्काइव डाउनलोड करें: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. खोलें और प्रोग्राम चलाएँ:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` खोलें और `traffic66.exe` चलाएँ (डबल-क्लिक भी चलेगा)।

macOS: पहले उस फ़ोल्डर में `xattr -dr com.apple.quarantine .` चलाएँ।

फिर:

- Web UI: `http://<सर्वर IP>:8066`। यह सभी नेटवर्क इंटरफ़ेस पर सुनता है।
- साइन इन: यूज़र `admin`, पासवर्ड `traffic66`। पहली बार साइन इन पर नया पासवर्ड सेट करना होता है।
- डिवाइसों को सर्वर IP पर भेजने को कहें: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (सभी इंटरफ़ेस; हर पोर्ट हर प्रोटोकॉल लेता है)।

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. उदाहरण

<a id="command-cheat-sheet"></a>

### कमांड चीट शीट

| काम | कमांड |
|---|---|
| sFlow 6343, NetFlow v5/v9 2055, IPFIX 4739 लें (डिफ़ॉल्ट) | `./traffic66` |
| सिर्फ़ sFlow, UDP 6343 | `./traffic66 -listen sflow=:6343` |
| सिर्फ़ NetFlow v5/v9 (2055) और IPFIX (4739) | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| दूसरे UDP पोर्ट | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| collectors एक ही IP पर | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Web UI किसी IP और पोर्ट पर | `./traffic66 -addr 10.0.0.5:8080` |
| Web UI सिर्फ़ इसी मशीन पर | `./traffic66 -addr 127.0.0.1:8066` |
| Web UI HTTPS पर | `./traffic66 -tls` |
| डेटा डायरेक्टरी | `./traffic66 -data /var/lib/traffic66` |
| flow विवरण 7 दिन रखें | `./traffic66 -retention-days 7` |
| मेमोरी: डेटाबेस के लिए 20% RAM | `./traffic66 -memory 0.20` |
| लोकल कैप्चर के लिए नेटवर्क कार्ड सूची | `./traffic66 interfaces` |
| इसी मशीन का NIC कैप्चर करें (Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| इसी मशीन का NIC कैप्चर करें (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| इसी मशीन का NIC कैप्चर करें (Windows, Npcap चाहिए) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| admin पासवर्ड सेट/रीसेट करें (-data DIR हो तो जोड़ें) | `./traffic66 passwd` |
| admin का रैंडम पासवर्ड सेट करके दिखाएँ | `./traffic66 passwd -generate` |
| यूज़र जोड़ें या पासवर्ड बदलें | `./traffic66 passwd -user alice` |
| यूज़र सूची | `./traffic66 passwd -list` |
| सिर्फ़ इस रन के लिए पासवर्ड (स्क्रिप्ट, कंटेनर) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| traffic66 मशीन पर Terminal UI | `./traffic66 tui` |
| रिमोट सर्वर से Terminal UI | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| Terminal UI की भाषा | `./traffic66 tui -lang ja` |
| कैप्चर फ़ाइल का विश्लेषण | `./traffic66 capture.pcap` |
| collector को परीक्षण flows भेजें | `./traffic66 simulate -to 192.0.2.50` |
| सिम्युलेटेड डिवाइसों वाला डेमो | `./traffic66 demo` |
| सभी विकल्प | `./traffic66 serve -h` |

Web UI की भाषा: मेनू के नीचे (कोई फ़्लैग नहीं)। बाकी: `traffic66 serve -h`।

<a id="device-configuration"></a>

### डिवाइस कॉन्फ़िगरेशन

`192.0.2.50` traffic66 है, `192.0.2.1` डिवाइस; timeout और sampling rate: [सेक्शन 4](#4-send-flows-from-your-devices)।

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

### फ़ायरवॉल खोलें

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

कलेक्टर पोर्ट केवल उन डिवाइसों से खोलें जो इस सर्वर को डेटा भेजते हैं।

कलेक्टर सीमित मात्रा में स्टेट रखता है। सभी NetFlow और IPFIX एक्सपोर्टर को मिलाकर वह अधिकतम 1,00,000 टेम्पलेट, 10,48,576 टेम्पलेट फ़ील्ड और अपने टेम्पलेट की प्रतीक्षा कर रहे 32 MB डेटा सेट रखता है, और सैंपलिंग रेट की प्रतीक्षा कर रहे अधिकतम 2,50,000 रिकॉर्ड रखता है; एक एक्सपोर्टर सत्र अधिकतम 512 टेम्पलेट रखता है, और एक सोर्स एड्रेस अधिकतम 256 ऑब्ज़र्वेशन डोमेन खोल सकता है। तालिका में 10,000 एक्सपोर्टर आते हैं (sFlow एजेंट: 10,000, एक सोर्स एड्रेस से अधिकतम 1,024)। तालिका भर जाने पर, जिस एक्सपोर्टर ने कोई रिकॉर्ड नहीं भेजा वह नए एक्सपोर्टर के लिए अपनी जगह छोड़ देता है, और 10 मिनट से अधिक समय से चुप रहने वाला एक्सपोर्टर भी। जो एक्सपोर्टर रिकॉर्ड भेजते रहते हैं वे अपनी जगह बनाए रखते हैं।

### Web UI सिर्फ़ इसी मशीन पर, SSH से

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### सर्विस के रूप में: Linux (systemd)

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

सलाह: लोड के समय कर्नेल flow datagram न गिराए, इसके लिए कर्नेल का UDP receive buffer बढ़ाएँ (पहली पंक्ति):

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### सर्विस के रूप में: Windows

```
$a = New-ScheduledTaskAction -Execute 'C:\traffic66\traffic66.exe' -Argument '-data C:\traffic66\traffic66-data'
$s = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName traffic66 -Action $a -Trigger (New-ScheduledTaskTrigger -AtStartup) -Settings $s -User 'NT AUTHORITY\SYSTEM' -RunLevel Highest
Start-ScheduledTask -TaskName traffic66
```

### सर्विस के रूप में: macOS

`/usr/local/traffic66` में खोलें, quarantine फ़्लैग हटाएँ, `traffic66 passwd -data "/Library/Application Support/traffic66"` चलाएँ, और ऐसे LaunchDaemon से शुरू करें जिसके `ProgramArguments` प्रोग्राम, `-data` और वह डायरेक्टरी हों, `RunAtLoad` और `KeepAlive` के साथ।

<a id="3-users-and-passwords"></a>

## 3. यूज़र और पासवर्ड

नए installation में `admin` / `traffic66` से साइन इन होता है, और पहला साइन इन
कुछ भी और दिखाने से पहले नया पासवर्ड माँगता है (demo `traffic66` ही रखता है)।
इसके बाद menu के नीचे **खाता** में आप अपना पासवर्ड बदलते हैं; administrator
(`admin`) वहीं यूज़र्स जोड़ और हटा भी सकता है और उनके पासवर्ड reset कर सकता है।
LDAP / Active Directory खाते से भी साइन इन किया जा सकता है ([नीचे](#ldap--active-directory-स-सइन-इन))।

यूज़र data directory में `password` में salted hashes के रूप में रखे जाते हैं।
यही काम traffic66 मशीन पर एक command से भी किया जा सकता है (जब traffic66
`-data …` के साथ चलता है तो उसे जोड़ें):

| काम | Command |
|---|---|
| `admin` का पासवर्ड बदलें | `traffic66 passwd` |
| `alice` जोड़ें या उसका पासवर्ड बदलें | `traffic66 passwd -user alice` |
| `alice` को हटाएँ | `traffic66 passwd -user alice -delete` |
| यूज़र्स की सूची देखें | `traffic66 passwd -list` |

बदलाव तुरंत लागू होते हैं। यूज़र्स के प्रबंधन को छोड़कर सभी यूज़र्स के अधिकार
एक जैसे हैं। scripts और containers के लिए `TRAFFIC66_PASSWORD=…` (या `-password`) उस run के लिए केवल
`-user` को उसी पासवर्ड के साथ स्वीकार करता है। एक मिनट में पाँच ग़लत पासवर्ड
होने पर उस address को एक मिनट के लिए block कर दिया जाता है।

`-password` विकल्प भी यही करता है, लेकिन यह अप्रचलित (deprecated) है: कमांड लाइन पर लिखा पासवर्ड प्रोसेस सूची में दिखता है, इसलिए `TRAFFIC66_PASSWORD` या पासवर्ड फ़ाइल का उपयोग करें। यही बात `traffic66 tui -password` पर भी लागू होती है।

<a id="4-send-flows-from-your-devices"></a>

### LDAP / Active Directory से साइन इन

Enterprise या MSP लाइसेंस वाले इंस्टॉलेशन में लोग अपने डायरेक्टरी खाते से साइन इन कर सकते हैं। इसे `admin` के रूप में **सेटिंग्स → बाहरी प्रमाणीकरण** में या कमांड लाइन पर सेट करें:

```
# Active Directory
TRAFFIC66_LDAP_PASSWORD='…' traffic66 serve \
  -ldap ldaps://dc1.corp.example \
  -ldap-bind-dn "CN=svc-traffic66,OU=Service,DC=corp,DC=example" \
  -ldap-base "DC=corp,DC=example" \
  -ldap-group "CN=NetOps,OU=Groups,DC=corp,DC=example" \
  -ldap-admin-group "CN=NetOps-Admins,OU=Groups,DC=corp,DC=example"

# OpenLDAP: -ldap-preset openldap
```

पेज पर सहेजी गई सेटिंग डेटा डायरेक्टरी में `ldap.json` में रहती हैं (इसमें सेवा खाते का पासवर्ड है, इसलिए केवल traffic66 का उपयोगकर्ता इसे पढ़ सकता है) और उसके बाद विकल्पों पर भारी पड़ती हैं। **परीक्षण** साइन इन को चरण दर चरण चलाता है और बताता है कि वह कहाँ रुका। सभी विकल्प [अंग्रेज़ी मैनुअल](MANUAL.md#signing-in-with-ldap--active-directory) में हैं।

- जो नाम स्थानीय खाता भी है, वह हमेशा स्थानीय खाता ही है। `admin` स्थानीय रहता है और डायरेक्टरी बंद होने पर भी साइन इन कर सकता है।
- डायरेक्टरी में अक्षम किया गया या समूह से हटाया गया व्यक्ति पाँच मिनट के भीतर अपना सत्र खो देता है। डायरेक्टरी तक न पहुँच पाने पर सत्र चलते रहते हैं।
- डायरेक्टरी के व्यवस्थापक इंस्टॉलेशन बदल सकते हैं, पर स्थानीय खाते और डायरेक्टरी सेटिंग नहीं।
- लाइसेंस समाप्त होने पर डायरेक्टरी से साइन इन रुक जाता है; स्थानीय खाते और बाकी सब चलता रहता है। API टोकन और Basic auth केवल स्थानीय खातों के लिए हैं।

## 4. अपने डिवाइसों से flows भेजें

`192.0.2.50` traffic66 है, `192.0.2.1` डिवाइस। active timeout 60 सेकंड रखें,
NetFlow/IPFIX डिवाइसों को उनके sampler options export करने दें, और **हर
interface को inbound** sample करें (या केवल edge interfaces को): तब हर packet
एक ही बार गिना जाता है। sFlow rates: 1 Gb/s के लिए लगभग 1:1000, 10 Gb/s के
लिए 1:4096, 40/100 Gb/s के लिए 1:8192।

Cisco, Huawei, H3C, Juniper, Arista, MikroTik और softflowd का कॉन्फ़िगरेशन: [उदाहरण → डिवाइस कॉन्फ़िगरेशन](#device-configuration)।

<a id="5-check-that-flows-arrive"></a>

## 5. जाँचें कि flows पहुँच रहे हैं

**सेटिंग्स** कुछ ही सेकंड में हर उस डिवाइस को दिखाता है जो कुछ भी भेजता है:
protocol, sampling rate, loss, वह कौन-से interfaces sample करता है, और status
हरा न हो तो क्या ठीक करना है। sFlow loss को दो हिस्सों में बाँटा जाता है:
रास्ते में loss (अगर `netstat -su` में buffer errors दिखें तो
`net.core.rmem_max` बढ़ाएँ) और वे samples जो ख़ुद डिवाइस ने छोड़ दिए।

शुरू करने के तुरंत बाद थोड़ा इंतज़ार सामान्य है: चार्ट लगभग एक मिनट पीछे रहते हैं, NetFlow v9/IPFIX डेटा डिवाइस के टेम्पलेट की प्रतीक्षा करता है, और जिस डिवाइस ने अभी सैंपलिंग दर नहीं भेजी उसके रिकॉर्ड अधिकतम 5 मिनट (`-sampling-wait`) रोके जाते हैं, फिर 1:1 गिने जाते हैं और यहाँ चिह्नित होते हैं।

![सेटिंग्स: हर डिवाइस, उसका protocol, sampling, loss और क्या ठीक करना है](images/sources.png)

कोई डिवाइस नहीं दिख रहा? `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739` चलाएँ: वहाँ कुछ नहीं है तो समस्या routing, किसी firewall या
डिवाइस के configuration में है; packets वहाँ हैं पर **सेटिंग्स** में कुछ नहीं, तो
local firewall या `-listen`। किसी दूसरी मशीन से `traffic66 simulate -to 192.0.2.50`
simulated डिवाइसों से रास्ता टेस्ट करता है।

<a id="6-interfaces-and-counters"></a>

## 6. Interfaces और counters

Flow के आँकड़े अनुमान होते हैं (samples × sampling rate)। **इंटरफ़ेस मिलान**
उन्हें डिवाइस के interface counters (sFlow counters, या नाम में एक `snmp` लाइन
के ज़रिए SNMP) से मिलाता है और बताता है कि फ़र्क़ क्यों है: interfaces sample
नहीं हो रहे, एक ही ट्रैफ़िक दो बार sample हुआ, रास्ते में loss, या अज्ञात
sampling rate। हर interface का एक bits/s chart और एक packets/s chart होता है,
ingress हरा और egress नीला, counters dashed।

हर row पर **✎** एक नाम और एक छोटा टैग (जैसे *uplink*) सेट करता है, और **☆**
उसे डिफ़ॉल्ट interface (★) बनाता है, जिस पर पेज खुलते हैं।

जो डिवाइस केवल कुछ interfaces sample करता है, वह उन flows के दूसरे सिरे भी
दिखाता है। ये **सामने वाले इंटरफ़ेस** सबसे आख़िर में छोटे धूसर अक्षरों में
दिखते हैं: उनमें केवल सैंपल किए गए interface से होकर गया ट्रैफ़िक होता है।
सैंपल किया गया interface sFlow के data source या flowDirection field (IPFIX
61) से पता चलता है; इसके बिना, वह interface जो डिवाइस के 90% ट्रैफ़िक में है।

![इंटरफ़ेस मिलान: हर interface का ट्रैफ़िक, और डिवाइस के counter के बगल में flow का अनुमान](images/interfaces.png)

traffic66 पहले से डिवाइस द्वारा लगाया गया rate इस्तेमाल करता है, अज्ञात rates
का इंतज़ार करता है, export loss की भरपाई करता है, लंबे flows को उनके मिनटों में
बाँटता है, और NetFlow/IPFIX में हर packet पर 18 bytes का Ethernet overhead
जोड़ता है (`-l2-overhead`)।

<a id="7-names-countries-and-threat-lists"></a>

## 7. नाम, देश और threat lists

किसी भी address पर क्लिक करें और **नाम दें…** चुनें, या **इन्वेंटरी**
इस्तेमाल करें। नाम data directory में `inventory.txt` में रखे जाते हैं:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # एक साथ बिल होने वाली लाइन (Enterprise, MSP)
```

Private ranges हमेशा आपके माने जाते हैं। बदलाव **सहेजें** पर लागू होते हैं,
restart की ज़रूरत नहीं।

देश और नेटवर्क (AS) DB-IP के मुफ़्त Lite databases के साथ शुरू से ही काम करते
हैं ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), "IP
Geolocation by DB-IP", [db-ip.com](https://db-ip.com)); **सेटिंग्स** उन्हें
अपडेट करता है, या उनकी जगह MaxMind GeoLite2, IPinfo Lite या IPtoASN फ़ाइलें
लेता है। मानचित्र की सीमाएँ: [Natural Earth](https://www.naturalearthdata.com)।

![भूगोल और नेटवर्क: विश्व मानचित्र पर देश के अनुसार बाहरी ट्रैफ़िक](images/geo.png)

खतरा सूचियाँ **सेटिंग्स → इंटेलिजेंस स्रोत** में अपलोड की जाती हैं: फ़ाइल या चिपकाया गया पाठ, प्रति पंक्ति एक पता, नेटवर्क या AS नंबर (`AS64500`), या CSV निर्यात, जिसकी हर पंक्ति का पहला पता लिया जाता है। सूची अपलोड के बाद आने वाले फ़्लो पर तुरंत लागू होती है, और उसमें टिप्पणी और समाप्ति तिथि हो सकती है, जिसके बाद वह मेल नहीं खाती। traffic66 कभी कोई सूची डाउनलोड नहीं करता। उसी पृष्ठ के **विश्वसनीय पते** किसी सूची से मेल नहीं खाते, जैसे आपके अपने स्कैनर या DNS सर्वर। `<data>/threats/<name>.txt` में रखी फ़ाइल भी स्टार्ट-अप पर पढ़ी जाती है। Matches **ख़तरे की जानकारी** पर दूसरी ओर के देश/क्षेत्र और नेटवर्क (AS) के साथ दिखते हैं। **पूर्वव्यापी खोज** किसी सूची से पिछले 30 दिनों के फ़्लो रिकॉर्ड खोजती है, इसलिए अपलोड से पहले के संपर्क भी मिलते हैं (Enterprise, MSP)।

![ख़तरे की जानकारी: एक internal host जो threat list के किसी address को डेटा भेज रहा है](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. web UI का इस्तेमाल

हर पेज की हर value पर क्लिक किया जा सकता है: **केवल यही दिखाएँ** / **इसे
हटाएँ** (filters हर पेज पर लागू होते हैं), **इसके फ़्लो रिकॉर्ड देखें**,
**विवरण देखें** (किसी एक host या service के बारे में पेज), **नाम दें…**,
**ऑनलाइन खोजें**, **कॉपी करें**।

| पेज | क्या दिखाता है |
|---|---|
| सारांश | मौजूदा bandwidth, चुनी गई अवधि का ट्रैफ़िक, सक्रिय आंतरिक और बाहरी hosts, और flows का डिवाइस counters से मेल; application के हिसाब से bandwidth (कुल, अंदर आने वाला या बाहर जाने वाला) कल या पिछले हफ़्ते की तुलना में; ट्रैफ़िक की दिशा और protocols; top clients और services; संदिग्ध गतिविधियाँ; संग्रह की स्थिति |
| TOP | top 66 conversations, किसी भी column से sort होने वाली, या application, नेटवर्क, segment, डिवाइस, encapsulation, VLAN के अनुसार समूह; top 33 सबसे सक्रिय hosts |
| ट्रैफ़िक विवरण | Ring charts: servers और उनके clients (या उल्टा), और services |
| ट्रैफ़िक के रास्ते | Host → application → देश, या client → service → server, या नेटवर्क के अनुसार |
| इंटरफ़ेस मिलान | समय के साथ हर interface, उसके counters की तुलना में; नाम, टैग, डिफ़ॉल्ट |
| फ़्लो रिकॉर्ड | अलग-अलग flows, हर 5 सेकंड पर live या किसी भी समय-सीमा के लिए |
| संदिग्ध गतिविधि, ख़तरे की जानकारी | किस पर ध्यान देना है ([नीचे](#findings)); सूचीबद्ध addresses के साथ ट्रैफ़िक |
| भूगोल और नेटवर्क | देश के अनुसार विश्व मानचित्र, समय के साथ नेटवर्क (AS) |
| इंटीग्रेशन | संदिग्ध गतिविधियाँ syslog collector को भेजना ([नीचे](#sending-findings-to-a-collector)) और दूसरे प्लेटफ़ॉर्म के लिए लिंक; Enterprise और MSP लाइसेंस में |
| सेटिंग्स | टैब: **सेटिंग्स** (डिवाइस, sampling, loss, SNMP, databases), **इन्वेंटरी** (नाम), **खाता**, **पंजीकरण और ख़रीद** (इंस्टॉलेशन नंबर, लाइसेंस, लोगो) |
| ऑफ़लाइन pcap विश्लेषण, डेटा सफ़ाई | कैप्चर फ़ाइलें ([नीचे](#9-offline-pcap-terminal-ui-local-capture)); पुराना डेटा हटाना |

पेजों के ऊपर: **इंटरफ़ेस** (सभी, या एक सैंपल interface; तब ट्रैफ़िक पेज सिर्फ़
उससे होकर गुज़रने वाला ट्रैफ़िक दिखाते हैं), समय-सीमा (15 या 30 मिनट, 1, 6, 12
या 24 घंटे, 7 या 30 दिन, या कस्टम; बटन पर 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D
लिखा है: M मिनट, H घंटे, D दिन, W सप्ताह), अपने-आप refresh (समय-सीमा के अनुसार
हर 20 सेकंड से 5 मिनट पर), और ठीक इसी view के लिए **लिंक कॉपी करें**। भाषा और
रंग थीम (हल्का, काला, फ़िरोज़ी, नारंगी, मिडनाइट; बटन अगली थीम पर ले जाता है)
menu में ऊपर, लोगो के नीचे हैं, साथ में संस्करण और पंजीकरण की स्थिति। Charts
वहीं तक जाते हैं जहाँ तक डेटा पूरा है: NetFlow/IPFIX के साथ उतनी देर तक जितनी
देर से डिवाइस export करते हैं (ज़्यादा से ज़्यादा 2 मिनट)। 6 घंटे से लंबी
ranges पूरे घंटे से शुरू होती हैं; 7 या 30 दिन के लिए एक interface flow detail
पढ़ता है, इसलिए वह धीमा है और उतना ही पीछे जाता है जितने समय तक detail रखा
जाता है।

![TOP: top 66 conversations, किसी भी column से sort होने वाली](images/topn.png)

![ट्रैफ़िक विवरण: ring charts के रूप में servers अपने clients के साथ, और services अपने servers के साथ](images/traffic.png)

![एक host का विवरण: उसके बारे में मिली संदिग्ध गतिविधियाँ, उसका ट्रैफ़िक, वह किससे बात करता है, services, देश और नवीनतम flows](images/detail.png)

![ट्रैफ़िक के रास्ते: कौन-सा host किस देश की ओर किस application का इस्तेमाल करता है](images/paths.png)

![चीनी में सारांश](images/overview-zh.png)

<a id="findings"></a>

### संदिग्ध गतिविधि

हर 5 मिनट पर पिछले 10 मिनट की जाँच होती है; जो चीज़ एक घंटे तक चलती है वह एक
ही प्रविष्टि है जो बढ़ती जाती है।

| गतिविधि | मतलब |
|---|---|
| स्कैन, पोर्ट स्कैन | एक port पर कई hosts को, या एक host के कई ports को छोटे probes |
| पासवर्ड का अनुमान | किसी login service से कई छोटे connections |
| लेटरल मूवमेंट | ऐसे internal hosts से file sharing या remote administration जिन्होंने पहले कभी वह नहीं दिया |
| असामान्य अपलोड | 10 मिनट में किसी नए address को 100 MB, जो वापस आया उसका तीन गुना |
| फ़्लड | एक address पर 20,000+ छोटे packets/s, उसकी सामान्य दर का दस गुना |
| ख़तरा सूची | किसी सूचीबद्ध address के साथ ट्रैफ़िक |
| देश/क्षेत्र नीति | **सेटिंग्स → इंटेलिजेंस स्रोत** में निर्धारित देश/क्षेत्र के साथ ट्रैफ़िक; वहाँ से आया कनेक्शन तभी गिना जाता है जब आंतरिक होस्ट उसका उत्तर दे (Enterprise, MSP) |

आपके नेटवर्क के अंदर से हों तो उच्च, इंटरनेट से हों तो निम्न। **निपटा दिया**
प्रविष्टि को बंद करता है, **कोई समस्या नहीं** उसे हमेशा के लिए चुप कर देता है।
लेटरल मूवमेंट और uploads के लिए एक दिन का इतिहास चाहिए। 1:4096 sampling के
बावजूद डेमो का हमला पूरा पकड़ा जाता है; बहुत छोटे scans sampling के पीछे छिप
सकते हैं।

**ट्रैफ़िक सीमाएँ (Enterprise, MSP)।** इन्वेंटरी में `watch` पंक्तियाँ जोड़ें, ताकि किसी प्रोडक्ट लाइन या एक पते के सीमा से बाहर जाने पर सूचना मिले: `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`। नाम प्रोडक्ट लाइन या पता है; `max` और `min` बिट प्रति सेकंड हैं (k, M या G के साथ); `surge` और `drop` एक सप्ताह पहले के उसी समय से कितने प्रतिशत ऊपर या नीचे; `dir` है `in`, `out` या `total` (डिफ़ॉल्ट); `for` वह मिनट जितनी देर सीमा टूटी रहनी चाहिए, 5 से 60 (डिफ़ॉल्ट 10)। हर टूटी सीमा एक निष्कर्ष है (निचली सीमा और गिरावट के लिए उच्च, ऊपरी सीमा और उछाल के लिए मध्यम), जो दूसरों की तरह कलेक्टर को जाता है, और ठीक होने पर «सीमा में लौटा» निष्कर्ष आता है। जब तक कोई फ़्लो आता ही नहीं, कुछ नहीं कहा जाता। उछाल या गिरावट को पिछले चार सप्ताह के उसी समय की माध्यिका से आँका जाता है (कम से कम एक पिछला सप्ताह और कम से कम 100 kbit/s का आधार चाहिए)। निष्कर्ष बताता है कि ट्रैफ़िक किनके साथ था (सबसे ज़्यादा बदले पते और पोर्ट), सीमा टूटे रहने तक एक ही निष्कर्ष रहता है, और 10% की गुंजाइश के साथ लौटने पर ही बंद होता है; «सीमा के भीतर वापस» निष्कर्ष अवधि और शिखर बताता है। इंटीग्रेशन पृष्ठ का «ट्रैफ़िक सीमाएँ» टैब हर नियम की स्थिति दिखाता है, पिछले 30 दिनों से सीमाएँ सुझाता है, और जोड़ने से पहले पिछले 7 दिनों पर आज़माने देता है (परीक्षण)।

![संदिग्ध गतिविधि: एक हमले का हर चरण, 1:4096 sFlow sampling के बावजूद पकड़ा गया](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### ट्रैफ़िक आँकड़े और read-only खाते

**बिलिंग** पेज सभी बिलिंग ऑब्जेक्ट साथ-साथ दिखाता है: सारांश कार्ड (कुल, अंदर, बाहर, आंतरिक ट्रैफ़िक, ऑब्जेक्ट संख्या, पिछली अवधि), रुझान, और उत्पाद लाइन, IP, सबनेट या सभी ऑब्जेक्ट के अनुसार समूहबद्ध तालिका, हर पंक्ति में हिस्सा, पिछली अवधि, बदलाव और 95वाँ प्रतिशतक। विंडो आज, 7 या 30 दिन, यह महीना, पिछला महीना या अपनी सीमा है; ग्रैन्युलैरिटी दैनिक या मासिक है। पंक्तियाँ खोजी और क्रमबद्ध की जा सकती हैं, और पंक्ति चुनने से उसका दैनिक विवरण, सदस्य विभाजन और जमे हुए विवरण खुलते हैं। उत्पाद लाइन वे VIP हैं जिनका बिल एक साथ बनता है: इन्वेंटरी में `product <नाम> vip=203.0.113.10,203.0.113.11` (एक पता सिर्फ़ एक लाइन का होता है)। पंक्तियाँ उत्पाद लाइन, IP समूह (इन्वेंटरी की `net` पंक्ति), एकल IP, सबनेट या सभी ऑब्जेक्ट के अनुसार समूहित होती हैं, प्रति पृष्ठ पचास। खोज बॉक्स एक बिल सीधे खोलता है: एकल IP, एक साथ बिल किए गए कई IP, या CIDR श्रेणी लिखें; लगभग सही प्रविष्टि निकटतम चलने वाली वर्तनी के साथ अस्वीकार होती है। समूह का सदस्य चुनने पर उस एकल IP तक पहुँचते हैं, ब्रेडक्रम्ब से वापस आ सकते हैं।

**निर्यात** वही आँकड़े फ़ाइल में लिखता है: CSV या JSON, पूरा समूह या प्रति समूह एक फ़ाइल zip में, अपने चुने फ़ाइल नाम के साथ — `{object}`, `{group}`, `{month}`, `{date}`, `{from}` और `{to}` भर दिए जाते हैं, और न चलने वाला नाम सुझाव के साथ ठुकरा दिया जाता है। फ़ाइल अपनी गिनती का आधार साथ रखती है (अंदर + बाहर, आंतरिक ट्रैफ़िक एक बार, sampled flow records, विंडो और उसकी पूर्णता), ताकि पेज से बाहर भी आँकड़ों का मतलब स्पष्ट रहे। ख़त्म हुआ महीना हर उत्पाद लाइन के लिए **मासिक विवरण** के रूप में जमा भी होता है (घंटेवार आँकड़े, SHA-256, कभी दोबारा नहीं लिखा जाता), तालिका के नीचे डाउनलोड, प्रिंट और जाँच के लिए सूचीबद्ध। बिलिंग Enterprise और MSP लाइसेंस में शामिल है; पूरे सबनेट का बिल भी बन सकता है।

**इंटीग्रेशन** में administrator किसी business टीम को एक VIP या product line से बँधा read-only खाता दे सकता है। यह किसी भी खाते की तरह sign in करता है, पर सिर्फ़ उसी object के ट्रैफ़िक आँकड़े देखता है: ज़्यादा से ज़्यादा 14 दिन की window, एक मिनट में ज़्यादा से ज़्यादा 60 queries, कोई और पेज नहीं और कोई बदलाव नहीं। यह अपना password ख़ुद नहीं बदल सकता; administrator उसे reset करता है। यह अपने आँकड़े निर्यात कर सकता है और अपनी लाइन के जमे हुए विवरण डाउनलोड कर सकता है; सर्वर हर उत्तर को बंधे ऑब्जेक्ट तक सीमित रखता है, चाहे कोई भी समूह माँगा जाए।

## 9. ऑफ़लाइन pcap, terminal UI, local capture

**ऑफ़लाइन pcap विश्लेषण** पैकेट कैप्चर (pcap, pcapng) को उन्हीं पेजों पर
दिखाता है, लाइव डेटा से अलग: `traffic66 a.pcap b.pcapng` 127.0.0.1 पर शुरू
होकर browser खोलता है (अधिकतम 3 फ़ाइलें, 3 GB; Ctrl+C आयात किया डेटा मिटा देता
है), या उस पेज पर 50 MB तक की अधिकतम 3 फ़ाइलें अपलोड करें। एक समय में एक
फ़ाइल का विश्लेषण होता है, हर फ़ाइल अपने अलग database में: किसी फ़ाइल की
पंक्ति पर **विश्लेषण करें** उसे हर पेज पर दिखाता है, और ऊपर की पट्टी दूसरी
फ़ाइल पर बदल देती है। यह flows पर काम करता है, पैकेट की सामग्री पर नहीं।

![ऑफ़लाइन विश्लेषण: कैप्चर फ़ाइलें, उनके पैकेट, फ़्लो और समय](images/sandbox.png)

**Terminal UI**: traffic66 मशीन पर `traffic66 tui`, या
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`।
तीन पेज: **1 टॉप** (क्लाइंट, सर्वर, ऐप्लिकेशन, पोर्ट, नेटवर्क (AS) और देश/क्षेत्र दर के क्रम में; ← → बदलें, Enter क्रियाएँ), **2 इंटरफ़ेस** (हर डिवाइस और इंटरफ़ेस की दर, उपयोग और मिलान, साथ में हर डिवाइस की सैंपलिंग और हानि; Enter ट्रेंड और टॉप होस्ट/ऐप खोलता है) और **3 खोज** (`ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1` जैसे फ़िल्टर से फ़्लो रिकॉर्ड)। कुंजियाँ: `/` फ़िल्टर, Backspace/`c` हटाएँ/साफ़, `t` अवधि (5 मिनट से 24 घंटे), `u` बिट/से, बाइट या पैकेट/से, `p` रोकें, `+`/`-` रीफ़्रेश अंतराल, `w` वही दृश्य ब्राउज़र में, `?` मदद, `q` बाहर; `-lang` भाषा चुनता है और `NO_COLOR` रंग बंद करता है।

![Terminal UI: टॉप](images/tui-top.png)

![Terminal UI: इंटरफ़ेस](images/tui-interfaces.png)

**Local capture** किसी local interface से flows बनाता है, सबसे अच्छा किसी
switch के mirror port से जुड़ा port: `traffic66 interfaces` उनकी सूची देता है,
`-capture eth1` capture करता है। Windows पर:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux को root या `setcap cap_net_raw,cap_net_admin+ep` चाहिए, macOS को root,
Windows को [Npcap](https://npcap.com)। Capture किए गए flows डिवाइस `127.0.0.1`
से आते हैं। Local capture में डिवाइस के interfaces या counters नहीं होते,
इसलिए **इंटरफ़ेस मिलान** के पास इसके लिए तुलना करने को कुछ नहीं है।

<a id="sending-findings-to-a-collector"></a>

### निष्कर्ष कलेक्टर को भेजना

Enterprise या MSP लाइसेंस वाला इंस्टॉलेशन हर निष्कर्ष को पहली बार दिखते ही syslog कलेक्टर को भेज सकता है:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` `udp`, `tcp` या `tls` है; `-syslog-min-sev` भेजने लायक सबसे कम गंभीरता है; `-syslog-url https://traffic66.example.com` हर संदेश में निष्कर्ष का लिंक जोड़ता है। `-syslog-ascii` ASCII के बाहर का सब कुछ एस्केप करता है, उन कलेक्टरों के लिए जो UTF-8 बिगाड़ते हैं।

फ़ॉर्मैट चुना जा सकता है, क्योंकि क्या अपने-आप पार्स होता है यह इस पर निर्भर है कि आप पहले से क्या चलाते हैं:

| `-syslog-format` | बिना पार्सर लिखे पढ़ते हैं |
|---|---|
| `cef` (डिफ़ॉल्ट) | ArcSight, QRadar, Splunk, Graylog, Elastic, Wazuh |
| `leef` | QRadar, मूल रूप से |
| `json` | Elastic और Splunk — नाम Elastic Common Schema के हैं |
| `text` | एक व्यक्ति |

हर हाल में बाहरी आवरण RFC 5424 होता है, और उसमें निष्कर्ष की ID, उसका प्रकार और सैंपलिंग दर रहती है, भले ही मुख्य भाग सादा पाठ हो।

तीन बातें इस फ़ीड को सिर्फ़ पढ़ने नहीं, गिनने लायक बनाती हैं। घटना का प्रकार (`scan`, `brute`, `exfil` …) एक स्थिर शब्द है जो शब्दों या अनुवाद के साथ कभी नहीं बदलता, इसलिए उससे समूहित डैशबोर्ड किसी वाक्य के सुधरने पर नहीं टूटता। एक निष्कर्ष एक ID वाली **एक** घटना है, जो हर जाँच पर नहीं बल्कि पहली बार दिखने पर भेजी जाती है, इसलिए एक रात का पासवर्ड-अनुमान एक घटना है, चालीस नहीं। और सैंपलिंग दर हर संदेश के साथ जाती है: traffic66 सैंपल किए गए डेटा पर पहचान करता है, इसलिए बाइट और पैकेट संख्याएँ अनुमान हैं, और जो कलेक्टर यह जाने बिना उन्हें जोड़ता है वह ऐसी संख्या बनाता है जिसका कोई बचाव नहीं कर सकता।

<a id="10-options-and-data"></a>

## 10. विकल्प और डेटा

`traffic66 -h` सब कुछ सूचीबद्ध करता है। सबसे ज़्यादा इस्तेमाल होने वाले:

| विकल्प | डिफ़ॉल्ट | |
|---|---|---|
| `-data` | प्रोग्राम के बगल में `traffic66-data` | data directory |
| `-addr` | `:8066` | web UI; केवल इसी मशीन के लिए `127.0.0.1:8066` |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | UDP collectors; ख़ाली हो तो बंद |
| `-retention-days` | `7` | flow detail के दिन; summaries 180 दिन रखी जाती हैं |
| `-min-free` | `auto` | डेटा डिस्क पर बनाए रखी जाने वाली खाली जगह; इससे कम होने पर सबसे पुरानी फ़्लो फ़ाइलें पहले हटाई जाती हैं (सारांश बने रहते हैं); `0` बंद करता है |
| `-memory` | `0.10` | database cache के लिए RAM का हिस्सा |
| `-sampling-wait` | `5m` | records sampling rate का कितनी देर इंतज़ार करें |
| `-capture` | | local interface (दोहराया जा सकता है) |
| `-no-dns` | | कोई reverse lookup नहीं |

data directory में `raw/` (detail, हर घंटे की एक फ़ाइल), `traffic66.duckdb`
(summaries और counters), `password`, `inventory.txt`, `license.json`, आपका
लोगो और databases रहते हैं। बैकअप के लिए `traffic66 backup` और बहाली के लिए `traffic66 restore` चलाएँ (§12 देखें);
अपग्रेड के लिए प्रोग्राम फ़ाइल बदलें। **डेटा सफ़ाई** 7–120 दिन से पुराना डेटा,
या पूरा डेटा, हटाता है।
सफ़ाई केवल फ़्लो डेटा हटाती है: बिलिंग के आँकड़े और अपस्ट्रीम लागत के सैंपल बने रहते हैं।

<a id="device-locations"></a>

### डिवाइस के स्थान

इन्वेंटरी पेज का एक टैब। फ़्लो कहाँ से आते हैं इसकी तस्वीर: फ़्लो भेजने वाले हर डिवाइस का कमरा और रैक, और उसके हर पोर्ट का कैरियर और सर्किट ID जिससे वह बाहर जाता है। डिवाइस और पोर्ट फ़्लो से अपने-आप दिखते हैं; Edit पर क्लिक करके एक ही फ़ॉर्म में डिवाइस का कमरा और रैक तथा हर पोर्ट का कैरियर और सर्किट भरें। इसे एक बार भरा जाता है और नामों के साथ `inventory.txt` में रखा जाता है (`device 192.0.2.1 Core router room=Room_1 rack=A03`, `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`; खाली जगह `_` लिखी जाती है)। इसमें कुछ भी खोजा नहीं जाता। साइन-इन किए सभी लोग इसे देखते हैं; व्यवस्थापक इसे बदलता है।

<a id="licence"></a>

### लाइसेंस

दो मानक licences के तहत source available ([LICENSING.md](../LICENSING.md)): गैर-व्यावसायिक उपयोग (निजी, स्कूल, धर्मार्थ संस्थाएँ, शोध, सरकार) के लिए [PolyForm Noncommercial License 1.0.0](../LICENSE.md), और कंपनी द्वारा 32 दिन से कम के मूल्यांकन के लिए [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md)। कंपनी के production use सहित अन्य किसी भी उपयोग के लिए commercial licence चाहिए। कभी कुछ बंद नहीं होता। हर पेज के नीचे installation number दिखता है; उसे लेखक को भेजें, और जो `license.json` वापस मिले उसे data directory में रखें। संपर्क: <route66traffic66@gmail.com>।

एडमिन इसे पेज से भी स्थापित कर सकता है: **सेटिंग्स → पंजीकरण और ख़रीद**,
`license.json` की सामग्री चिपकाएँ या फ़ाइल चुनें, फिर **स्थापित करें**। कुछ भी
लिखने से पहले इसकी जाँच होती है; अस्वीकार होने पर कारण बताया जाता है।

<a id="11-security-troubleshooting"></a>

**मूल्य निर्धारण।** उत्पाद लाइन अपनी इन्वेंटरी पंक्ति पर कीमत रख सकती है, और बिलिंग पृष्ठ तब मात्राओं के साथ राशियाँ दिखाता है: इस अवधि का देय, अवधि अंत का अनुमान, पिछली अवधि का बिल। `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` पाँच-मिनट नमूनों के 95वें प्रतिशतक का बिल बनाता है — महीने के उच्चतम 5% अलग रखे जाते हैं, प्रत्येक नमूना आने और जाने में बड़े को पढ़ता है (`dir=max` डिफ़ॉल्ट; साथ ही `dir=in`, `dir=out`, `dir=sum`) — प्रतिबद्धता हमेशा बिल होने वाला न्यूनतम है। `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` कुल मात्रा का बिल बनाता है (`dir` डिफ़ॉल्ट आने+जाने), शामिल मात्रा मुफ़्त और शेष प्रति GB। `tiers=10TB:10,50TB:8,*:6` (मात्रा) या `tiers=100Mbps:3000,*:2000` (95) अधिकता को एक कीमत के बजाय बैंड में मूल्य देता है। `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` कई उत्पाद लाइनों और एकल पतों का एक साथ बिल बनाता है: नमूने पहले मिलाए जाते हैं, फिर मान लिया जाता है, और प्रतिबद्धता या शामिल मात्रा साझा होती है; सदस्य का नाम स्थान को `_` लिखता है, और सदस्य पंक्तियाँ अपनी राशि नहीं दिखातीं, कुछ भी दो बार बिल नहीं होता। `currency ¥` (या `currency $ 2`) बताता है कि राशियाँ कैसे लिखी जाएँ; दशमलव रहित येन डिफ़ॉल्ट है। पाँच-मिनट नमूने केवल मूल्य-निर्धारित वस्तुओं के लिए 13 महीने रखे जाते हैं; बिलिंग फ़ील्ड रहित पंक्ति मात्राएँ और अपना 95 मान दिखाती है, और कोई राशि अनुमानित नहीं की जाती।

**ग्राहक बिलिंग।** ग्राहक बिलिंग पृष्ठ (नेविगेशन में, Enterprise और MSP लाइसेंस के साथ) ग्राहकों का बिल अनुबंध के अनुसार बनाता है। ग्राहक की एक मुद्रा, एक कर दर और एक समय क्षेत्र होता है; अनुबंध उन उत्पादों के नाम देता है जिनका वह बिल बनाता है, उसकी शुरुआत और समाप्ति, वह दिन जब चक्र शुरू होता है, और उसकी पंक्तियाँ: एक माप (95वाँ प्रतिशतक, शिखर, औसत या कुल मात्रा), एक दिशा, एक इकाई, एक न्यूनतम, मूल्य स्तर, निश्चित शुल्क और छूट। चक्र चलते समय उसका पूर्वावलोकन किया जा सकता है। समाप्त होने पर वह फ़्रीज़ हो जाता है: बिल, अपने आधार वाले मापों के साथ, SHA-256 के साथ एक ही बार लिखा जाता है और कभी नहीं बदलता; सुधार एक नया संस्करण है, वापसी एक रद्दीकरण, दोनों कारण के साथ। अधूरे मापों पर टिका बिल केवल अनुरोध पर फ़्रीज़ होता है, एक कारण के साथ जो उसके साथ रहता है। ऑडिट लॉग हर बदलाव को शृंखला में जोड़ता है, और पृष्ठ शृंखला तथा हर फ़ाइल की जाँच करता है। बिल CSV या JSON में निर्यात होते हैं और A4 पृष्ठ के रूप में छपते हैं। सब कुछ डेटा डायरेक्टरी के `billing` फ़ोल्डर में रखा जाता है और बैकअप में जाता है।

**अपस्ट्रीम लागत।** एडमिनिस्ट्रेटर को उसी पेज पर बैंडविड्थ की लागत के लिए टैब की दूसरी पंक्ति दिखती है: **सप्लायर**, **लिंक**, **लागत अनुबंध**, **विवरण**, **मार्जिन** और उनका अपना **ऑडिट** लॉग। लिंक एक डिवाइस का एक इंटरफ़ेस है — अपस्ट्रीम का पोर्ट, एक्सचेंज का पोर्ट। सप्लायर अनुबंध वहाँ लिंक का नाम लेता है जहाँ ग्राहक अनुबंध प्रोडक्ट का, और उसकी कीमत उन्हीं नियमों (माप, दिशा, न्यूनतम, स्लैब, शुल्क, छूट) से लिंक की मापी गई दरों पर तय होती है; उसके चक्र इनवॉइस की तरह पहले से देखे, फ़्रीज़, सुधारे और रद्द किए जाते हैं, और फ़्रीज़ किया गया चक्र मापी गई दरों का चार्ट पर्सेंटाइल के निशान के साथ दिखाता है। इसके लिए इंटरफ़ेस काउंटर 5 मिनट की दरों के रूप में 13 महीने रखे जाते हैं; जिस 5 मिनट के अंतराल को काउंटरों ने आधे से कम कवर किया हो (पोलर बंद था, काउंटर रीसेट हुआ) उसे माप नहीं माना जाता। **सप्लायर का बिल:** सप्लायर ने किसी चक्र के लिए जो बिल भेजा उसे यहाँ गणना किए गए बिल के बगल में दर्ज किया जा सकता है, और अंतर रकम और प्रतिशत में दिखता है (1% से कम हरा, 5% से कम पीला)। **मार्जिन** एक दिन लेता है और उस दिन वाले हर अनुबंध चक्र के लिए ग्राहकों की आय को सप्लायरों की लागत के सामने रखता है; लागत ग्राहकों में उस ट्रैफ़िक के हिसाब से बाँटी जाती है जो हर एक ने ढोया, और जो लागत किसी ग्राहक के ट्रैफ़िक ने नहीं ढोई वह आवंटित नहीं के रूप में दिखती है। रकमें पहले सप्लायर की मुद्रा में जोड़ी जाती हैं; दूसरी मुद्रा की रकम अलग दिखाई जाती है, बदली नहीं जाती। यह सब डेटा डायरेक्टरी के `cost` फ़ोल्डर में रहता है और बैकअप में शामिल होता है; ग्राहक बिलिंग की तरह इसके लिए Enterprise या MSP लाइसेंस चाहिए।

**संस्करण।** Standard मूल्यांकन का निशान हटाता है और प्रोडक्शन उपयोग को वैध बनाता है; साथ ही 10 खाते उपयोग किए जा सकते हैं। Enterprise संदिग्ध गतिविधियाँ, ट्रैफ़िक आँकड़े, इंटरफ़ेस जाँच और इन्वेंटरी पेज, केवल-पढ़ने वाले खाते, एम्बेड चार्ट, अपना लोगो, syslog आउटपुट और LDAP / AD साइन इन जोड़ता है। MSP व्हाइट लेबल जोड़ता है। स्थानीय वेब खाते: अपंजीकृत में 3, Standard में 10, Enterprise और MSP में असीमित; केवल-पढ़ने वाले खाते और LDAP / AD साइन-इन नहीं गिने जाते।

**व्हाइट लेबल।** जिस लाइसेंस में यह शामिल है (MSP, या किसी दूसरे लाइसेंस में जोड़ा गया), उसमें व्यवस्थापक **पंजीकरण और ख़रीद → व्हाइट लेबल** में ग्राहक का उत्पाद नाम और सहायता पता सेट कर सकता है। तब व्यवस्थापकों के अलावा सभी को traffic66 की जगह यही नाम दिखता है — पेजों, ब्राउज़र शीर्षक, एम्बेड किए गए चार्ट और निर्यात फ़ाइलों के नामों में — और संस्करण, लाइसेंस व यह मैनुअल नहीं दिखते। प्रोग्राम, विकल्प, फ़ाइलें, लॉग और मीट्रिक नाम वही रहते हैं।

## 11. सुरक्षा और समस्या निवारण

रिवर्स प्रॉक्सी के पीछे, [रिवर्स प्रॉक्सी](#reverse-proxy) देखें।

web UI सादा HTTP है: अविश्वसनीय नेटवर्कों पर `-addr 127.0.0.1:8066` को किसी
TLS proxy (`caddy reverse-proxy --from traffic66.example.com --to
127.0.0.1:8066`) या SSH tunnel के पीछे इस्तेमाल करें। UDP ports को केवल अपने
डिवाइसों से अनुमति दें। SNMP communities सादे टेक्स्ट में रहती हैं; read-only
communities इस्तेमाल करें।

HTTPS पेज से भी चालू किया जा सकता है: **सेटिंग्स → SSL प्रमाणपत्र**। स्व-हस्ताक्षरित प्रमाणपत्र (यहीं बना, एक वर्ष मान्य, स्वयं नवीनीकृत) और अपलोड किया प्रमाणपत्र हर इंस्टॉलेशन पर मुफ़्त हैं; स्वचालित Let's Encrypt प्रमाणपत्र पंजीकृत सुविधा है। फिर वही पोर्ट HTTP और HTTPS दोनों का उत्तर देता है, और HTTP को HTTPS पर भेजा जा सकता है। स्वचालित प्रमाणपत्र के लिए यह सर्वर सार्वजनिक इंटरनेट से पहुँच योग्य होना चाहिए: डोमेन इसी की ओर इशारा करे और पोर्ट 80 व 443 यहाँ तक पहुँचें (NAT के पीछे हो तो पोर्ट फ़ॉरवर्ड करें) — न हो सके तो प्राधिकरण डोमेन की जाँच नहीं कर सकता, इसलिए स्व-हस्ताक्षरित या अपलोड किया प्रमाणपत्र उपयोग करें। पेज में HTTPS बंद करने से संग्रहीत प्रमाणपत्र और कुंजी हट जाती है। `-tls` फ़्लैग दिए हों तो वही मान्य हैं और पेज केवल उपयोग में प्रमाणपत्र दिखाता है। नई स्थापना स्व-हस्ताक्षरित प्रमाणपत्र के साथ HTTPS पर शुरू होती है; सादे HTTP पर सेटिंग्स → SSL प्रमाणपत्र से बदलें, या इस रन के लिए `-http` से शुरू करके सादा HTTP बाध्य करें। मौजूदा स्थापना अपग्रेड पर अपना वर्तमान तरीका बनाए रखती है।

| लक्षण | समाधान |
|---|---|
| "waiting for the sampling rate" | sampler options export करें, या डिवाइस की line पर `unsampled` |
| counters से कम | interfaces sample नहीं हो रहे, loss, या 60 s से लंबा active timeout |
| counters से ज़्यादा | वही ट्रैफ़िक दो interfaces या दो डिवाइसों पर sample हो रहा है |
| पासवर्ड भूल गए | traffic66 मशीन पर `traffic66 passwd` |
| `Conflicting lock is held` | कोई दूसरा traffic66 यही data directory इस्तेमाल कर रहा है |
| `address already in use` | `-addr` या `-listen` से दूसरे ports चुनें |
| Windows: "Windows protected your PC" (Windows ने आपके PC को सुरक्षित किया) | **More info** (अधिक जानकारी) → **Run anyway** (फिर भी चलाएँ) |

सोर्स से बिल्ड करें: Go 1.26 और एक C compiler, फिर `CGO_ENABLED=1 go build ./cmd/traffic66`।

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. इंस्टॉल, अपग्रेड, रिवर्स प्रॉक्सी, निगरानी

डाउनलोड की जाँच कैसे करें, डेटा खोए बिना अपग्रेड कैसे करें, traffic66 को nginx, Caddy या Traefik के पीछे कैसे रखें, और Prometheus से उस पर नज़र कैसे रखें।

<a id="verify-a-download"></a>

### डाउनलोड की जाँच

हर रिलीज़ के साथ एक `SHA256SUMS` फ़ाइल, शामिल सॉफ़्टवेयर की सूची (`traffic66-sbom.cdx.json`, CycloneDX) और GitHub Actions का बिल्ड-उद्गम प्रमाण आता है, जो साबित करता है कि आर्काइव इसी रिपॉज़िटरी के सोर्स से बना है। डाउनलोड वाले फ़ोल्डर में:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell): `Get-FileHash traffic66-windows-amd64.zip` हैश दिखाता है; यह `SHA256SUMS` में उस फ़ाइल की पंक्ति के बराबर होना चाहिए। `gh attestation verify` के लिए GitHub CLI चाहिए और यह वैकल्पिक है।

<a id="upgrade-and-roll-back"></a>

### अपग्रेड और वापसी

traffic66 रोकें, डेटा डायरेक्टरी का बैकअप लें, प्रोग्राम फ़ाइल बदलें और फिर शुरू करें। Linux सेवा के रूप में:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**बैकअप।** traffic66 रुका होने पर `traffic66 backup` डेटा डायरेक्टरी को एक `.tar.gz` में लिखता है, हर फ़ाइल का SHA-256 दर्ज करता है और रखने से पहले उसे वापस पढ़कर जाँचता है। `-no-raw` फ़्लो विवरण (आकार का बड़ा हिस्सा) छोड़ देता है; सारांश डेटाबेस में रहते हैं, इसलिए पिछले योग और बिलिंग के आँकड़े बने रहते हैं। `traffic66 restore -check फ़ाइल` किसी भी समय स्नैपशॉट जाँचता है। `traffic66 restore फ़ाइल` (कस्टम डेटा डायरेक्टरी हो तभी `-data डायरेक्टरी` जोड़ें।) उसे खाली डायरेक्टरी में बहाल करता है; `-force` से भरी डायरेक्टरी को एक तरफ़ हटा दिया जाता है, कभी मिटाया नहीं जाता। स्नैपशॉट किसी दूसरी डिस्क या मशीन पर रखें।

वापस जाने के लिए traffic66 रोकें और पुराना प्रोग्राम वापस रखें और बैकअप बहाल करें। कोई संस्करण नए फ़ॉर्मैट में लिखे डेटा का अनुमान नहीं लगाता: वह रुककर बताता है कि किस संस्करण ने उसे लिखा। उसे किसी दूसरी `-data` डायरेक्टरी के साथ चलाएँ, या नए संस्करण पर लौटें। अगर डेटा पिछली बार किसी दूसरे संस्करण ने लिखा था, तो हर शुरुआत यह लॉग करती है।

बिजली जाने या `kill -9` के बाद, अगली शुरुआत फ़्लो विवरण से पिछले कुछ घंटों के सारांश फिर से बनाती है, ताकि 24 घंटे और लंबे दृश्यों में कुछ कम न हो, और इसे लॉग करती है।

<a id="reverse-proxy"></a>

### Docker

traffic66 को कंटेनर की ज़रूरत नहीं, पर एक बनाया जा सकता है: सोर्स में `tools/docker/Dockerfile` आधिकारिक रिलीज़ आर्काइव से इमेज बनाता है, जिसे इस्तेमाल से पहले उस रिलीज़ की `SHA256SUMS` से मिलाया जाता है। इमेज में केवल प्रोग्राम फ़ाइल होती है, जो बिना विशेषाधिकार वाले उपयोगकर्ता के रूप में चलती है; डेटा डायरेक्टरी `/data` पर लगा वॉल्यूम है।

```
docker build --build-arg VERSION=2.29.0 -t traffic66:2.29.0 tools/docker
docker run -d --name traffic66 --restart unless-stopped --network host \
  -v traffic66-data:/data traffic66:2.29.0
docker logs traffic66        # पहला साइन-इन और सर्टिफ़िकेट का फ़िंगरप्रिंट
```

Linux पर `--network host` का उपयोग करें। traffic66 एक्सपोर्टरों को उनके पैकेट के स्रोत पते से अलग पहचानता है, और पब्लिश किए गए पोर्ट उसे Docker के अपने पते के पीछे छिपा सकते हैं (macOS और Windows पर Docker Desktop हमेशा ऐसा करता है)। जहाँ होस्ट नेटवर्क इस्तेमाल न हो सके, वहाँ पोर्ट पब्लिश करें (`-p 8066:8066 -p 2055:2055/udp -p 6343:6343/udp -p 4739:4739/udp`) और जाँचें कि हर एक्सपोर्टर अपने ही पते से दिखे। विकल्प इमेज के नाम के बाद लिखे जाते हैं, जैसे `traffic66 serve` के बाद (`… traffic66:2.29.0 -addr 127.0.0.1:8066`); `TRAFFIC66_PASSWORD` और `AWS_` वेरिएबल `-e` से दिए जाते हैं। बाकी कमांड उसी वॉल्यूम पर दूसरे कंटेनर में चलती हैं:

```
docker run --rm -it -v traffic66-data:/data --entrypoint /usr/local/bin/traffic66 traffic66:2.29.0 passwd -data /data
```

`backup` और `restore` के लिए traffic66 रुका होना चाहिए (पहले `docker stop traffic66`)। अपग्रेड के लिए नए संस्करण की इमेज बनाएँ और उसी वॉल्यूम पर उससे नया कंटेनर शुरू करें। रिलीज़ डाउनलोड का मिरर हो तो `--build-arg RELEASES=https://mirror.example.com/traffic66` वहाँ से लेता है (`v2.29.0/` के नीचे वही फ़ाइलें); चेकसम तब भी जाँचे जाते हैं। `GET /healthz` डेटाबेस के जवाब देते रहने तक 200 लौटाता है, ऑर्केस्ट्रेटर की जाँच के लिए।

### रिवर्स प्रॉक्सी

अगर पेज का पता traffic66 को दिखने वाले पते से मेल नहीं खाता, तो traffic66 साइन-इन और बदलाव अस्वीकार करता है, ताकि कोई दूसरी वेबसाइट आपके नाम से काम न कर सके। रिवर्स प्रॉक्सी के पीछे, प्रॉक्सी से ब्राउज़र का होस्ट नाम आगे भेजवाएँ (`Host`, `X-Forwarded-Host` या `Forwarded` हेडर), या traffic66 को उसका सार्वजनिक पता बताएँ:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

डिफ़ॉल्ट पोर्ट (https के लिए `:443`, http के लिए `:80`) लिखें या छोड़ दें, दोनों चलेगा। traffic66 अपने होस्ट नाम की जड़ पर होना चाहिए, `/traffic66/` जैसे पाथ के नीचे नहीं। इस कारण कोई अनुरोध अस्वीकार हो तो साइन-इन पेज और बाकी पेज "पासवर्ड ग़लत" कहने के बजाय यही कारण बताते हैं। वेब UI को इसी मशीन तक रखें (`-addr 127.0.0.1:8066`), ताकि उस तक सिर्फ़ प्रॉक्सी से पहुँचा जा सके।

स्कीम भी इसी तरह आगे दी जाती है। जो प्रॉक्सी HTTPS समाप्त करके सादे HTTP में आगे भेजता है, वह यह `X-Forwarded-Proto: https` से बताता है; तब traffic66 सेशन कुकी को Secure चिह्नित करता है, सर्टिफ़िकेट भरोसेमंद हो तो HSTS भेजता है, और “सख़्त HTTPS” (सेटिंग्स → SSL सर्टिफ़िकेट) चालू होने पर अनुरोध को जाने देता है। यह हेडर केवल उसी मशीन के प्रॉक्सी (`127.0.0.1` जैसा लूपबैक पता) और `-trusted-proxies` में दिए प्रॉक्सी से माना जाता है, किसी और से नहीं। इसलिए दूसरी मशीन का प्रॉक्सी वहाँ लिखा जाता है।

**nginx** (डिफ़ॉल्ट `proxy_set_header Host $proxy_host;` अंदरूनी पता भेजता है, इसलिए इसे सेट करें):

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
    }
}
```

**Caddy** होस्ट नाम खुद आगे भेजता है और उसके लिए सर्टिफ़िकेट लेता है:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** होस्ट नाम खुद आगे भेजता है (`passHostHeader` डिफ़ॉल्ट रूप से चालू); फ़ाइल प्रोवाइडर के लिए डायनेमिक कॉन्फ़िगरेशन:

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

### निगरानी

`/metrics` traffic66 की अपनी हालत Prometheus फ़ॉर्मैट में देता है: मिले, अस्वीकार और छोड़े गए रिकॉर्ड, हर कलेक्टर पोर्ट पर डेटाग्राम, लिखने की त्रुटियाँ और डिस्क उपयोग। बाकी वेब UI की तरह इसके लिए साइन-इन चाहिए; Prometheus को अलग उपयोगकर्ता दें (`traffic66 passwd -user prometheus`) और उसका पासवर्ड डालें:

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

### कमांड-लाइन मदद

`traffic66 help` कमांड की सूची देता है; `traffic66 help <कमांड>` या `traffic66 <कमांड> -h` उस कमांड के विकल्प उदाहरणों के साथ दिखाता है।

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
