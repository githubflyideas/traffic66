[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | **اردو** | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

<div dir="rtl">

# traffic66 — NetFlow، sFlow اور IPFIX کلیکٹر اور ٹریفک اینالائزر

**▶ [لائیو ڈیمو (صرف پڑھنے کے لیے، نمونہ ڈیٹا)](https://githubflyideas.github.io/traffic66/demo/)**

sFlow، NetFlow اور IPFIX کے لیے flow analytics، ایک ہی پروگرام میں: bandwidth
کون استعمال کر رہا ہے، ٹریفک کہاں جا رہی ہے، اور کیا اعداد ڈیوائسز کے اپنے
interface counters سے میل کھاتے ہیں — web UI اور terminal UI میں۔

آپ کا ٹریفک ڈیٹا آپ کے اپنے سرور پر ہی رہتا ہے: کوئی ٹیلی میٹری نہیں، کہیں کچھ اپ لوڈ نہیں ہوتا۔

ایک ہی پروگرام، اور کچھ انسٹال نہیں کرنا: کوئی ڈیٹا بیس سرور نہیں، کوئی Docker نہیں۔ چھوٹی مشین پر چلتا ہے۔ x86-64 بلڈ پرانی ورچوئل مشینوں سمیت ہر 64-بٹ x86 CPU پر چلتی ہے؛ ہر ریلیز شائع ہونے سے پہلے ایمولیٹ کیے گئے بیس لائن CPU پر جانچی جاتی ہے۔

Web UI اور terminal UI 16 زبانوں میں۔

- **ٹریفک الرٹس (Enterprise، MSP):** سب سے مصروف پتوں میں سے کسی کا ٹریفک اچانک بڑھے یا گرے تو میل اور ویب ہک (JSON، WeCom، DingTalk، Feishu یا Slack)۔
- **طے شدہ رپورٹس (Enterprise، MSP):** پچھلے دن، ہفتے یا مہینے کی رپورٹ چنے ہوئے وقت پر ای میل سے۔
- **S3 بیک اپ:** traffic66 بغیر رکے Amazon S3 یا S3 مطابقت والے اسٹور پر اپنا بیک اپ لیتا ہے؛ پاس فریز مقرر کرنے پر ہر بیک اپ اس مشین سے نکلنے سے پہلے انکرپٹ ہو جاتا ہے۔

## فوری آغاز

1. اپنے سسٹم کا آرکائیو ڈاؤن لوڈ کریں: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. کھول کر پروگرام چلائیں:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` کھولیں اور `traffic66.exe` چلائیں (ڈبل کلک بھی کافی ہے)۔

macOS: پہلے اس فولڈر میں `xattr -dr com.apple.quarantine .` چلائیں۔

آرکائیو والے فولڈر میں `SHA256SUMS` ڈاؤن لوڈ کر کے جانچیں: `sha256sum -c SHA256SUMS --ignore-missing`؛ اپ گریڈ، واپسی اور ریورس پراکسی کے لیے [دستی](MANUAL.ur.md#12-install-upgrade-reverse-proxy-monitoring) دیکھیں۔

پھر:

- ویب UI: `https://<سرور IP>:8066`۔ یہ تمام نیٹ ورک انٹرفیسز پر سنتا ہے۔
- سائن اِن: صارف `admin`، پاس ورڈ `traffic66`۔ پہلی بار سائن اِن پر نیا پاس ورڈ رکھنا ہوتا ہے۔
- آلات کو سرور IP پر بھیجنے دیں: sFlow UDP 6343، NetFlow v5/v9 UDP 2055، IPFIX UDP 4739 (تمام انٹرفیسز؛ ہر پورٹ ہر پروٹوکول لیتا ہے)۔
- شروع کرنے کے فوراً بعد کچھ دیر ڈیٹا نہ ہونا معمول ہے: ڈیوائس اپنے پہلے پیکٹ کے چند سیکنڈ بعد **ترتیبات** میں نظر آتی ہے، اور چارٹ تقریباً ایک منٹ پیچھے رہتے ہیں۔ NetFlow v9/IPFIX کو پہلے ڈیوائس کا ٹیمپلیٹ چاہیے؛ جس ڈیوائس نے ابھی سیمپلنگ ریٹ نہیں بھیجا اس کے ریکارڈ زیادہ سے زیادہ 5 منٹ (`-sampling-wait`) روکے جاتے ہیں، پھر 1:1 شمار ہوتے ہیں۔
- ضروریات: کچھ انسٹال نہیں کرنا۔ ویب UI کو براہِ راست انٹرنیٹ پر نہ کھولیں: اسے اندرونی نیٹ ورک میں یا HTTPS والے ریورس پراکسی کے پیچھے رکھیں۔ HTTPS صفحے سے بھی آن کیا جا سکتا ہے (ترتیبات ← SSL سرٹیفکیٹ): خود دستخط شدہ اور اپ لوڈ کردہ سرٹیفکیٹ مفت ہیں؛ خودکار Let's Encrypt سرٹیفکیٹ رجسٹرڈ سہولت ہے اور اس کے لیے ڈومین اسی سرور کی طرف اشارہ کرے اور پورٹ 80 اور 443 یہاں تک پہنچیں۔ نئی تنصیب خود دستخط شدہ سرٹیفکیٹ کے ساتھ HTTPS پر شروع ہوتی ہے؛ سادہ HTTP پر ترتیبات ← SSL سرٹیفکیٹ سے بدلیں، یا اس رن کے لیے `-http` سے شروع کر کے سادہ HTTP مجبور کریں۔ موجودہ تنصیب اپ گریڈ پر اپنا موجودہ طریقہ برقرار رکھتی ہے۔ براؤزر خود دستخط شدہ سرٹیفکیٹ کی وارننگ دے گا؛ پھر بھی آگے بڑھیں۔

## اپنے آلات یہاں بھیجیں

192.168.1.10 کی جگہ traffic66 چلانے والی مشین کا پتہ لکھیں۔ گیگابٹ لنک پر 1:1000 sampling اچھا آغاز ہے؛ چھوٹی لنک یا firewall پر، آلہ دے تو بغیر sampling بھیجیں۔ یہ ہر vendor کی دستاویزات کی مثالیں ہیں؛ اپنے firmware version سے ملا کر دیکھیں۔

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

**pfSense**: softflowd پیکج انسٹال کریں، **Services > softflowd** میں interface منتخب کریں، host 192.168.1.10، port 2055، version 9۔ pfSense Plus پر **Firewall > Packet Flow Data (pflow)** بھی ہے۔

**OPNsense**: **Reporting > NetFlow** میں interface منتخب کریں، version 9، destination 192.168.1.10:2055، Apply دبائیں۔

## عام کمانڈز

عام استعمال کے لیے کوئی پیرامیٹر درکار نہیں: بس `./traffic66` چلائیں۔ نیچے کے اختیارات صرف خاص صورتوں کے لیے ہیں۔

- `./traffic66`  
  اوپر کی ڈیفالٹ ترتیب سے شروع کریں۔

- `./traffic66 -addr :9000`  
  ویب UI پورٹ 8066 کی جگہ 9000 پر۔

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  کلیکٹر پورٹس بدلیں (یہاں NetFlow کو 9995 پر)۔

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  تمام انٹرفیسز کی جگہ صرف ایک IP پتے پر سنیں۔

- `./traffic66 -data /var/lib/traffic66`  
  ڈیٹا دوسری ڈائریکٹری میں رکھیں (ڈیفالٹ: پروگرام کے ساتھ `traffic66-data`)۔
- `./traffic66 -min-free auto`  
  ڈیٹا ڈسک پر خالی جگہ برقرار رکھیں؛ سب سے پرانی flow تفصیل پہلے ہٹتی ہے، خلاصے رہتے ہیں (`0` سے بند)۔

- `./traffic66 passwd`  
  admin پاس ورڈ سیٹ یا ری سیٹ کریں (`-data` استعمال ہو تو `-data DIR` لگائیں)۔

- `traffic66.exe interfaces`  
  Windows: نیٹ ورک کارڈز کی فہرست (نام اور نمبر)۔

- `traffic66.exe -capture Wi-Fi`  
  Windows: اس PC کی اپنی ٹریفک اس کارڈ پر دیکھیں (نام یا نمبر)۔ Npcap (npcap.com) درکار۔

- `./traffic66 interfaces`  
  Linux، macOS: نیٹ ورک کارڈز کی فہرست۔

- `sudo ./traffic66 -capture eth0`  
  Linux: اس مشین کی اپنی ٹریفک eth0 پر دیکھیں (macOS: `-capture en0`)۔

- `./traffic66 tui`  
  traffic66 مشین پر ٹرمینل UI۔

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  دور کے traffic66 سے جڑا ٹرمینل UI۔

- `./traffic66 demo`  
  فرضی آلات کے ساتھ آزمائیں۔ پہلی بار چلانے پر پہلے ایک دن اور پچھلے ہفتے کے اسی دن کی فرضی تاریخ بنتی ہے (چند سیکنڈ، سست ڈسک پر زیادہ)، پھر ویب UI کھلتا ہے۔

- `./traffic66 backup`  
  ڈیٹا ڈائریکٹری کا بیک اپ (پہلے traffic66 روکیں؛ جانچا ہوا سنیپ شاٹ)۔

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  چلتے ہوئے S3 پر بیک اپ (دستی دیکھیں؛ `TRAFFIC66_S3_PASSPHRASE` انکرپٹ کرتا ہے)۔

- `./traffic66 restore فائل`  
  سنیپ شاٹ بحال کریں (`-check فائل` صرف جانچتا ہے)۔ حسبِ ضرورت ڈیٹا ڈائریکٹری ہو تو ہی `-data ڈائریکٹری` لگائیں۔

## اسکرین شاٹس

<img src="images/overview.png" alt="جائزہ" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="بلنگ" width="100%">

<img src="images/geo.png" alt="مقامات اور نیٹ ورک" width="49%"> <img src="images/interfaces.png" alt="انٹرفیس جانچ" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Flow paths" width="49%"> <img src="images/findings.png" alt="Findings" width="49%">

## مکمل دستی

ویب UI کے مینو میں **مدد**۔ GitHub پر: [MANUAL.ur.md](MANUAL.ur.md)

16 زبانیں۔ غیر تجارتی استعمال مفت؛ کمپنی 32 دن سے کم جانچ کر سکتی ہے، اس کے بعد تجارتی لائسنس درکار ہے ([لائسنس](../LICENSING.md))۔

- **مفت**: غیر تجارتی استعمال (ذاتی، اسکول، خیراتی ادارے، تحقیق، حکومت) اور کمپنی کی 32 دن سے کم جانچ۔ کسی بھی دوسرے استعمال کے لیے تجارتی لائسنس درکار ہے۔ تفصیل: [LICENSING.md](../LICENSING.md)۔

| | مفت | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Flow جمع کرنا، جائزہ، TOP، ٹریفک کی تفصیل، flow ریکارڈ، flow راستے، جغرافیہ اور نیٹ ورک، خطرات کی معلومات، آف لائن pcap | ✓ | ✓ | ✓ | ✓ |
| چلتے ہوئے S3 پر بیک اپ (اختیاری: اس مشین سے نکلنے سے پہلے انکرپشن) | ✓ | ✓ | ✓ | ✓ |
| اکاؤنٹس | 3 | 10 | لامحدود | لامحدود |
| رپورٹس اور صفحات | "traffic66 رجسٹرڈ نہیں" کا نشان | بغیر نشان | بغیر نشان | بغیر نشان |
| کمپنی کا پروڈکشن استعمال | – (صرف جانچ، 32 دن سے کم) | ✓ | ✓ | ✓ |
| مشتبہ سرگرمیاں، بلنگ (پروڈکٹ لائن، بلنگ پول، IP گروپ یا واحد IP کے مطابق؛ رقم سمیت 95واں صدک و حجم قیمت؛ ایکسپورٹ، ماہانہ اسٹیٹمنٹس)، انٹرفیس جانچ، انوینٹری | – | – | ✓ | ✓ |
| کسٹمر بلنگ (کسٹمرز، معاہدے، منجمد انوائسز) اور اپ اسٹریم لاگت (سپلائرز، لنکس، لاگت کے معاہدے، مارجن، سپلائر اسٹیٹمنٹس) | – | – | ✓ | ✓ |
| صرف پڑھنے والے اکاؤنٹس، ایمبیڈ چارٹس، اپنا لوگو | – | – | ✓ | ✓ |
| LDAP / Active Directory سے سائن اِن، SIEM کو syslog | – | – | ✓ | ✓ |
| میل اور ویب ہک سے ٹریفک الرٹس، ای میل سے طے شدہ رپورٹ | – | – | ✓ | ✓ |
| وائٹ لیبل (آپ کا اپنا پروڈکٹ نام) | – | – | – | ✓ |
| قیمت | مفت | رابطہ کریں | رابطہ کریں | رابطہ کریں |

سبسکرپشن یا مستقل لائسنس۔ خریدنے کے لیے، ہر صفحے کے نیچے دکھایا گیا انسٹالیشن نمبر route66traffic66@gmail.com پر بھیجیں۔

</div>
