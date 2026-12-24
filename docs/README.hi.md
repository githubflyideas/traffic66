[English](../README.md) | [中文](README.zh.md) | **हिन्दी** | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — NetFlow, sFlow और IPFIX कलेक्टर तथा ट्रैफ़िक एनालाइज़र

**▶ [लाइव डेमो (केवल पढ़ने के लिए, नमूना डेटा)](https://githubflyideas.github.io/traffic66/demo/)**

sFlow, NetFlow और IPFIX के लिए flow analytics, एक ही प्रोग्राम में: bandwidth
कौन इस्तेमाल कर रहा है, ट्रैफ़िक कहाँ जा रहा है, और क्या आँकड़े डिवाइसों के
अपने interface counters से मेल खाते हैं — web UI में भी और terminal UI में भी।

आपका ट्रैफ़िक डेटा आपके अपने सर्वर पर ही रहता है: कोई टेलीमेट्री नहीं, कहीं कुछ अपलोड नहीं होता।

एक ही प्रोग्राम, और कुछ इंस्टॉल नहीं करना: कोई डेटाबेस सर्वर नहीं, कोई Docker नहीं। छोटी मशीन पर चलता है। x86-64 बिल्ड पुरानी वर्चुअल मशीनों समेत हर 64-बिट x86 CPU पर चलता है; हर रिलीज़ प्रकाशित होने से पहले एम्युलेट किए गए बेसलाइन CPU पर जाँची जाती है।

Web UI और terminal UI 16 भाषाओं में।

- **ट्रैफ़िक अलर्ट (Enterprise, MSP):** सबसे व्यस्त पतों में से किसी का ट्रैफ़िक अचानक बढ़ने या घटने पर मेल और वेबहुक (JSON, WeCom, DingTalk, Feishu या Slack)।
- **निर्धारित रिपोर्ट (Enterprise, MSP):** पिछले दिन, हफ़्ते या महीने की रिपोर्ट चुने हुए समय पर ईमेल से।
- **S3 बैकअप:** traffic66 बिना रुके Amazon S3 या S3-संगत स्टोर पर अपना बैकअप लेता है; पासफ़्रेज़ सेट करने पर हर बैकअप इस मशीन से निकलने से पहले एन्क्रिप्ट हो जाता है।

## क्विक स्टार्ट

1. अपने सिस्टम का आर्काइव डाउनलोड करें: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. खोलें और प्रोग्राम चलाएँ:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` खोलें और `traffic66.exe` चलाएँ (डबल-क्लिक भी चलेगा)।

macOS: पहले उस फ़ोल्डर में `xattr -dr com.apple.quarantine .` चलाएँ।

आर्काइव वाले फ़ोल्डर में `SHA256SUMS` डाउनलोड करके जाँच करें: `sha256sum -c SHA256SUMS --ignore-missing`; अपग्रेड, वापसी और रिवर्स प्रॉक्सी के लिए [मैनुअल](MANUAL.hi.md#12-install-upgrade-reverse-proxy-monitoring) देखें।

फिर:

- Web UI: `https://<सर्वर IP>:8066`। यह सभी नेटवर्क इंटरफ़ेस पर सुनता है।
- साइन इन: यूज़र `admin`, पासवर्ड `traffic66`। पहली बार साइन इन पर नया पासवर्ड सेट करना होता है।
- डिवाइसों को सर्वर IP पर भेजने को कहें: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (सभी इंटरफ़ेस; हर पोर्ट हर प्रोटोकॉल लेता है)।
- शुरू करने के तुरंत बाद कुछ देर डेटा न दिखना सामान्य है: डिवाइस अपने पहले पैकेट के कुछ सेकंड बाद **सेटिंग्स** में दिखता है, और चार्ट लगभग एक मिनट पीछे चलते हैं। NetFlow v9/IPFIX को पहले डिवाइस का टेम्पलेट चाहिए; जिस डिवाइस ने अभी सैंपलिंग दर नहीं भेजी, उसके रिकॉर्ड अधिकतम 5 मिनट (`-sampling-wait`) रोके जाते हैं, फिर 1:1 गिने जाते हैं।
- आवश्यकताएँ: कुछ इंस्टॉल नहीं करना। वेब UI को सीधे इंटरनेट पर न खोलें: इसे आंतरिक नेटवर्क में या HTTPS वाले रिवर्स प्रॉक्सी के पीछे रखें। HTTPS पेज से भी चालू किया जा सकता है (सेटिंग्स → SSL प्रमाणपत्र): स्व-हस्ताक्षरित और अपलोड किए प्रमाणपत्र मुफ़्त हैं; स्वचालित Let's Encrypt प्रमाणपत्र पंजीकृत सुविधा है और इसके लिए डोमेन इसी सर्वर की ओर इशारा करे तथा पोर्ट 80 व 443 यहाँ तक पहुँचें। नई स्थापना स्व-हस्ताक्षरित प्रमाणपत्र के साथ HTTPS पर शुरू होती है; सादे HTTP पर सेटिंग्स → SSL प्रमाणपत्र से बदलें, या इस रन के लिए `-http` से शुरू करके सादा HTTP बाध्य करें। मौजूदा स्थापना अपग्रेड पर अपना वर्तमान तरीका बनाए रखती है। ब्राउज़र स्व-हस्ताक्षरित प्रमाणपत्र की चेतावनी देगा; फिर भी आगे बढ़ें।

## अपने डिवाइस यहाँ भेजें

192.168.1.10 की जगह traffic66 चलाने वाली मशीन का पता लिखें। गीगाबिट लिंक पर 1:1000 sampling अच्छा आरंभ है; छोटी लिंक या firewall पर, डिवाइस दे तो बिना sampling भेजें। ये हर vendor के दस्तावेज़ के उदाहरण हैं; अपने firmware version से मिलाकर देखें।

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

**pfSense**: softflowd पैकेज इंस्टॉल करें, **Services > softflowd** में interface चुनें, host 192.168.1.10, port 2055, version 9। pfSense Plus पर **Firewall > Packet Flow Data (pflow)** भी है।

**OPNsense**: **Reporting > NetFlow** में interface चुनें, version 9, destination 192.168.1.10:2055, Apply दबाएँ।

## आम कमांड

सामान्य उपयोग में कोई पैरामीटर नहीं चाहिए: बस `./traffic66` चलाएँ। नीचे के विकल्प सिर्फ़ विशेष स्थितियों के लिए हैं।

- `./traffic66`  
  ऊपर के डिफ़ॉल्ट के साथ शुरू करें।

- `./traffic66 -addr :9000`  
  Web UI 8066 की जगह पोर्ट 9000 पर।

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  collector पोर्ट बदलें (यहाँ NetFlow 9995 पर)।

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  सभी इंटरफ़ेस की जगह सिर्फ़ एक IP पते पर सुनें।

- `./traffic66 -data /var/lib/traffic66`  
  डेटा दूसरी डायरेक्टरी में रखें (डिफ़ॉल्ट: प्रोग्राम के पास `traffic66-data`)।
- `./traffic66 -min-free auto`  
  डेटा डिस्क पर खाली जगह रखें; सबसे पुराना flow detail पहले हटता है, सारांश रहते हैं (`0` से बंद)।

- `./traffic66 passwd`  
  admin पासवर्ड सेट या रीसेट करें (`-data` इस्तेमाल हो तो `-data DIR` जोड़ें)।

- `traffic66.exe interfaces`  
  Windows: नेटवर्क कार्ड की सूची (नाम और नंबर)।

- `traffic66.exe -capture Wi-Fi`  
  Windows: इस PC का अपना ट्रैफ़िक उस कार्ड पर देखें (नाम या नंबर)। Npcap (npcap.com) चाहिए।

- `./traffic66 interfaces`  
  Linux, macOS: नेटवर्क कार्ड की सूची।

- `sudo ./traffic66 -capture eth0`  
  Linux: इस मशीन का अपना ट्रैफ़िक eth0 पर देखें (macOS: `-capture en0`)।

- `./traffic66 tui`  
  traffic66 मशीन पर Terminal UI।

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  रिमोट traffic66 से जुड़ा Terminal UI।

- `./traffic66 demo`  
  सिम्युलेटेड डिवाइसों के साथ आज़माएँ। पहली बार चलाने पर यह पहले एक दिन का और पिछले सप्ताह के उसी दिन का सिम्युलेटेड इतिहास बनाता है (कुछ सेकंड, धीमी डिस्क पर ज़्यादा), फिर वेब UI खोलता है।

- `./traffic66 backup`  
  डेटा डायरेक्टरी का बैकअप (पहले traffic66 रोकें; जाँचा हुआ स्नैपशॉट)।

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  चलते हुए S3 पर बैकअप (मैनुअल देखें; `TRAFFIC66_S3_PASSPHRASE` एन्क्रिप्ट करता है)।

- `./traffic66 restore फ़ाइल`  
  स्नैपशॉट बहाल करें (`-check फ़ाइल` केवल जाँचता है)। कस्टम डेटा डायरेक्टरी हो तभी `-data डायरेक्टरी` जोड़ें।

## स्क्रीनशॉट

<img src="images/overview.png" alt="सारांश" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="बिलिंग" width="100%">

<img src="images/geo.png" alt="भूगोल और नेटवर्क" width="49%"> <img src="images/interfaces.png" alt="इंटरफ़ेस मिलान" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Flow paths" width="49%"> <img src="images/findings.png" alt="Findings" width="49%">

## पूरा मैनुअल

web UI के मेनू में **सहायता**। GitHub पर: [MANUAL.hi.md](MANUAL.hi.md)

16 भाषाएँ। गैर-व्यावसायिक उपयोग मुफ़्त; कंपनी 32 दिन से कम मूल्यांकन कर सकती है, उसके बाद commercial licence चाहिए ([लाइसेंस](../LICENSING.md))।

- **मुफ़्त**: गैर-व्यावसायिक उपयोग (निजी, स्कूल, धर्मार्थ संस्थाएँ, शोध, सरकार) और कंपनी द्वारा 32 दिन से कम का मूल्यांकन। अन्य किसी भी उपयोग के लिए commercial licence चाहिए। विवरण: [LICENSING.md](../LICENSING.md)।

| | मुफ़्त | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Flow संग्रह, सारांश, TOP, ट्रैफ़िक विवरण, flow रिकॉर्ड, flow पथ, भूगोल और नेटवर्क, खतरा जानकारी, ऑफ़लाइन pcap | ✓ | ✓ | ✓ | ✓ |
| चलते हुए S3 पर बैकअप (वैकल्पिक: इस मशीन से निकलने से पहले एन्क्रिप्शन) | ✓ | ✓ | ✓ | ✓ |
| खाते | 3 | 10 | असीमित | असीमित |
| रिपोर्ट और पेज | "traffic66 अपंजीकृत" का निशान | बिना निशान | बिना निशान | बिना निशान |
| कंपनी का प्रोडक्शन उपयोग | – (केवल मूल्यांकन, 32 दिन से कम) | ✓ | ✓ | ✓ |
| संदिग्ध गतिविधियाँ, बिलिंग (उत्पाद लाइन, बिलिंग पूल, IP समूह या एकल IP के अनुसार; राशि सहित 95वाँ प्रतिशतक व मात्रा मूल्य; निर्यात, मासिक विवरण), इंटरफ़ेस जाँच, इन्वेंटरी | – | – | ✓ | ✓ |
| ग्राहक बिलिंग (ग्राहक, अनुबंध, फ़्रीज़ किए गए इनवॉइस) और अपस्ट्रीम लागत (आपूर्तिकर्ता, लिंक, लागत अनुबंध, मार्जिन, आपूर्तिकर्ता विवरण) | – | – | ✓ | ✓ |
| केवल-पढ़ने वाले खाते, एम्बेड चार्ट, अपना लोगो | – | – | ✓ | ✓ |
| LDAP / Active Directory से साइन इन, SIEM को syslog | – | – | ✓ | ✓ |
| मेल और वेबहुक से ट्रैफ़िक अलर्ट, ईमेल से निर्धारित रिपोर्ट | – | – | ✓ | ✓ |
| व्हाइट लेबल (आपका अपना उत्पाद नाम) | – | – | – | ✓ |
| कीमत | मुफ़्त | संपर्क करें | संपर्क करें | संपर्क करें |

सदस्यता या स्थायी लाइसेंस। खरीदने के लिए, हर पेज के नीचे दिखने वाला इंस्टॉलेशन नंबर route66traffic66@gmail.com पर भेजें।
