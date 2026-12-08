[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | **العربية** | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

<div dir="rtl">

# traffic66 — مُجمِّع ومحلّل حركة NetFlow وsFlow وIPFIX

تحليل تدفقات sFlow وNetFlow وIPFIX في برنامج واحد: من يستهلك عرض النطاق،
وإلى أين تذهب الحركة، وهل تتطابق الأرقام مع عدّادات الواجهات في الأجهزة
نفسها، في واجهة ويب وواجهة طرفية.

بديل ذاتي الاستضافة لـ ntopng وElastiFlow وpmacct مع Grafana، أو لوحدات
تحليل التدفقات في PRTG وSolarWinds NTA، لمراقبة الشبكة (network monitoring)
ومراقبة عرض النطاق (bandwidth monitoring) وأكثر المضيفين استهلاكًا
(top talkers) واكتشاف DDoS والمسح وتحليل ملفات pcap، دون Elasticsearch أو
Kafka أو قاعدة بيانات منفصلة.

- ملف تنفيذي واحد لأنظمة Windows وLinux وmacOS؛ لا قاعدة بيانات تحتاج إلى تثبيت، ويعمل دون اتصال بالإنترنت.
- تبقى بيانات حركة المرور على خادمك أنت: لا قياس عن بُعد، ولا يُرسل شيء إلينا أو إلى أي سحابة. لا يتصل traffic66 إلا بما تضبطه أنت (محلّل DNS لديك، وSNMP إلى أجهزتك، وخادم syslog أو LDAP لديك)، أو عندما تنقر لتحديث قاعدة البيانات الجغرافية.
- sFlow v5 وNetFlow v5/v9 وIPFIX على أي منفذ UDP، أو التقاط محلي من واجهة.
- يقارن أرقامه بعدّادات الواجهات (sFlow أو SNMP) ويشرح سبب الاختلاف.
- يكتشف عمليات المسح وتخمين كلمات المرور والتحرك الجانبي وعمليات الرفع غير المعتادة والإغراق وحركة قوائم التهديدات، حتى عبر أخذ العينات.
- يحلّل `traffic66 capture.pcap` ملفات التقاط الحزم دون أي إعداد.
- 16 لغة. مجاني للاستخدام غير التجاري؛ ويمكن للشركة التقييم لأقل من 32 يومًا، ثم تحتاج إلى ترخيص تجاري ([الترخيص](#licence)).

![نظرة عامة: الاكتشافات المفتوحة، واستهلاك عرض النطاق حسب التطبيق مقارنةً بالوقت نفسه أمس، وأبرز العملاء والخدمات](images/overview.png)

<sub>جميع لقطات الشاشة مأخوذة من `traffic66 demo`، وهي شبكة شركة محاكاة.</sub>

<a id="contents"></a>

## المحتويات

1. [بدء سريع](#1-quick-start)
2. [أمثلة](#2-examples)
3. [المستخدمون وكلمات المرور](#3-users-and-passwords)
4. [إرسال التدفقات من أجهزتك](#4-send-flows-from-your-devices)
5. [التحقق من وصول التدفقات](#5-check-that-flows-arrive)
6. [الواجهات والعدّادات](#6-interfaces-and-counters)
7. [الأسماء والدول وقوائم التهديدات](#7-names-countries-and-threat-lists)
8. [استخدام واجهة الويب](#8-using-the-web-ui)
9. [تحليل pcap دون اتصال، الواجهة الطرفية، الالتقاط المحلي](#9-offline-pcap-terminal-ui-local-capture)
10. [الخيارات والبيانات](#10-options-and-data)
11. [الأمان واستكشاف الأخطاء](#11-security-troubleshooting)
12. [التثبيت والترقية والوكيل العكسي والمراقبة](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. بدء سريع

1. نزّل أرشيف نظامك من: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. فك الضغط وشغّل البرنامج:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

ويندوز: فك ضغط `traffic66-windows-amd64.zip` وشغّل `traffic66.exe` (يكفي النقر المزدوج).

macOS: شغّل أولًا `xattr -dr com.apple.quarantine .` داخل المجلد.

ثم:

- واجهة الويب: `http://<IP الخادم>:8066`، وتستمع على كل واجهات الشبكة.
- تسجيل الدخول: المستخدم `admin` وكلمة المرور `traffic66`. يُطلب تعيين كلمة مرور جديدة عند أول دخول.
- وجّه أجهزتك إلى IP الخادم: sFlow على UDP 6343 وNetFlow v5/v9 على UDP 2055 وIPFIX على UDP 4739 (كل الواجهات؛ كل منفذ يقبل كل البروتوكولات).

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. أمثلة

<a id="command-cheat-sheet"></a>

### ملخص الأوامر

| المهمة | الأمر |
|---|---|
| جمع sFlow على 6343 وNetFlow v5/v9 على 2055 وIPFIX على 4739 (افتراضي) | `./traffic66` |
| sFlow فقط، UDP 6343 | `./traffic66 -listen sflow=:6343` |
| NetFlow v5/v9 على 2055 وIPFIX على 4739 فقط | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| منافذ UDP أخرى | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| المجمّعات على عنوان IP واحد | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| واجهة الويب على IP ومنفذ محددين | `./traffic66 -addr 10.0.0.5:8080` |
| واجهة الويب على هذا الجهاز فقط | `./traffic66 -addr 127.0.0.1:8066` |
| واجهة الويب عبر HTTPS | `./traffic66 -tls` |
| مجلد البيانات | `./traffic66 -data /var/lib/traffic66` |
| الاحتفاظ بتفاصيل 7 أيام | `./traffic66 -retention-days 7` |
| الذاكرة: 20% من RAM لقاعدة البيانات | `./traffic66 -memory 0.20` |
| سرد بطاقات الشبكة للالتقاط المحلي | `./traffic66 interfaces` |
| التقاط بطاقة هذا الجهاز (لينكس) | `sudo ./traffic66 -capture eth0 -listen ""` |
| التقاط بطاقة هذا الجهاز (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| التقاط بطاقة هذا الجهاز (ويندوز، يتطلب Npcap) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| تعيين كلمة مرور admin أو إعادة تعيينها (أضف ‎-data DIR إن استُخدم) | `./traffic66 passwd` |
| كلمة مرور عشوائية لـ admin تُطبع | `./traffic66 passwd -generate` |
| إضافة مستخدم أو تغيير كلمة مروره | `./traffic66 passwd -user alice` |
| سرد المستخدمين | `./traffic66 passwd -list` |
| كلمة مرور لهذا التشغيل فقط (سكربتات، حاويات) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| الواجهة الطرفية على جهاز traffic66 | `./traffic66 tui` |
| الواجهة الطرفية إلى خادم بعيد | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| لغة الواجهة الطرفية | `./traffic66 tui -lang ja` |
| تحليل ملف التقاط | `./traffic66 capture.pcap` |
| إرسال تدفقات اختبار إلى مجمّع | `./traffic66 simulate -to 192.0.2.50` |
| عرض توضيحي بأجهزة محاكاة | `./traffic66 demo` |
| كل الخيارات | `./traffic66 serve -h` |

لغة واجهة الويب: أسفل القائمة (لا يوجد خيار). البقية: `traffic66 serve -h`.

<a id="device-configuration"></a>

### إعداد الأجهزة

`192.0.2.50` هو traffic66 و`192.0.2.1` الجهاز؛ المهل ومعدلات أخذ العينات: [القسم 4](#4-send-flows-from-your-devices).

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

### فتح الجدار الناري

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

### واجهة الويب على هذا الجهاز فقط، عبر SSH

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### كخدمة: لينكس (systemd)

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

يُنصح برفع مخزن الاستقبال UDP في النواة (السطر الأول) حتى لا تُسقط النواة مخططات التدفق تحت الحمل:

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### كخدمة: ويندوز

```
$a = New-ScheduledTaskAction -Execute 'C:\traffic66\traffic66.exe' -Argument '-data C:\traffic66\traffic66-data'
$s = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName traffic66 -Action $a -Trigger (New-ScheduledTaskTrigger -AtStartup) -Settings $s -User 'NT AUTHORITY\SYSTEM' -RunLevel Highest
Start-ScheduledTask -TaskName traffic66
```

### كخدمة: macOS

فك الضغط في `/usr/local/traffic66`، وأزل علامة الحجر، وشغّل `traffic66 passwd -data "/Library/Application Support/traffic66"`، ثم ابدأه من LaunchDaemon تكون `ProgramArguments` فيه البرنامج و`-data` وذلك المجلد، مع `RunAtLoad` و`KeepAlive`.

<a id="3-users-and-passwords"></a>

## 3. المستخدمون وكلمات المرور

يُسجَّل الدخول في التثبيت الجديد بـ `admin` / `traffic66`، ويطلب أول تسجيل
دخول كلمة مرور جديدة قبل عرض أي شيء آخر (يحتفظ العرض التجريبي بـ `traffic66`).
بعد ذلك تُغيّر كلمة مرورك من **الحساب** أسفل القائمة؛ ومن هناك أيضًا يضيف
المسؤول (`admin`) المستخدمين ويحذفهم ويعيد تعيين كلمات مرورهم. يمكن أيضًا تسجيل الدخول بحساب
LDAP / Active Directory ([أدناه](#تسجيل-الدخول-عبر-ldap--active-directory)).

يُحفظ المستخدمون بصيغة تجزئات مملّحة في `password` داخل دليل البيانات. ويمكن
فعل الشيء نفسه بأمر واحد على جهاز traffic66 (أضف `-data …` إن كان traffic66
يعمل به):

| المطلوب | الأمر |
|---|---|
| تغيير كلمة مرور `admin` | `traffic66 passwd` |
| إضافة `alice` أو تغيير كلمة مرورها | `traffic66 passwd -user alice` |
| حذف `alice` | `traffic66 passwd -user alice -delete` |
| عرض المستخدمين | `traffic66 passwd -list` |

تُطبَّق التغييرات فورًا. باستثناء إدارة المستخدمين، لجميع المستخدمين
الصلاحيات نفسها. للسكربتات والحاويات، يقبل `TRAFFIC66_PASSWORD=…` (أو `-password`) المستخدم `-user` فقط
بكلمة المرور تلك طوال ذلك التشغيل. خمس كلمات مرور خاطئة خلال دقيقة تحظر
العنوان لمدة دقيقة.

يفعل الخيار `-password` الشيء نفسه لتشغيل واحد، لكنه مهجور: كلمة المرور في سطر الأوامر تظهر في قائمة العمليات، فاستخدم `TRAFFIC66_PASSWORD` أو ملف كلمات المرور بدلًا من ذلك. وينطبق الأمر نفسه على `traffic66 tui -password`.

<a id="4-send-flows-from-your-devices"></a>

### تسجيل الدخول عبر LDAP / Active Directory

يمكن للتثبيتات التي تملك ترخيص Enterprise أو MSP أن تتيح للأشخاص الدخول بحساب الدليل. اضبطها بصفتك `admin` من **الإعدادات ← المصادقة الخارجية**، أو من سطر الأوامر:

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

تُحفظ الإعدادات المحفوظة من الصفحة في `ldap.json` داخل مجلد البيانات (لا يقرؤه إلا مستخدم traffic66 لأنه يحوي كلمة مرور حساب الخدمة) وتتقدم بعدها على الخيارات. يجري **اختبار** تسجيل دخول خطوة بخطوة ويبيّن أين توقف. كل الخيارات في [الدليل الإنجليزي](MANUAL.md#signing-in-with-ldap--active-directory).

- الاسم المطابق لحساب محلي يعني دائمًا الحساب المحلي. يبقى `admin` محليًا ويستطيع الدخول حتى لو تعطل الدليل.
- من يُعطَّل في الدليل أو يُخرج من المجموعة يفقد جلسته خلال خمس دقائق. إذا تعذّر الوصول إلى الدليل تستمر الجلسات.
- مسؤولو الدليل يغيّرون إعدادات التثبيت، لكن لا يديرون الحسابات المحلية ولا إعدادات الدليل.
- إذا انتهى الترخيص يتوقف الدخول عبر الدليل، وتستمر الحسابات المحلية وكل ما عداها. رموز API ومصادقة Basic للحسابات المحلية فقط.

## 4. إرسال التدفقات من أجهزتك

`192.0.2.50` هو traffic66، و`192.0.2.1` هو الجهاز. اضبط مهلة التدفق النشط على
60 ثانية، ودع أجهزة NetFlow/IPFIX تصدّر خيارات أخذ العينات، وخذ العينات من
**كل واجهة في اتجاه الدخول** (أو من واجهات الحافة فقط): بذلك تُحسب كل حزمة مرة
واحدة. نسب sFlow: نحو 1:1000 لـ 1 Gb/s، و1:4096 لـ 10 Gb/s، و1:8192 لـ
40/100 Gb/s.

إعدادات Cisco وHuawei وH3C وJuniper وArista وMikroTik وsoftflowd: [أمثلة ← إعداد الأجهزة](#device-configuration).

<a id="5-check-that-flows-arrive"></a>

## 5. التحقق من وصول التدفقات

تسرد **الإعدادات** خلال ثوانٍ كل جهاز يرسل أي شيء: البروتوكول، ومعدّل أخذ
العينات، والفقد، والواجهات التي يأخذ منها العينات، وما يجب إصلاحه حين لا تكون
الحالة خضراء. يُقسَم فقد sFlow إلى فقد في الطريق (ارفع `net.core.rmem_max` إن
أظهر `netstat -su` أخطاء في المخزن المؤقت) وعينات أسقطها الجهاز نفسه.

بعد التشغيل مباشرة يكون الانتظار القصير طبيعيًا: تتأخر الرسوم البيانية نحو دقيقة، وتنتظر بيانات NetFlow v9/IPFIX قالب الجهاز، وتُحتجز سجلات الجهاز الذي لم يرسل معدّل أخذ العيّنات بعد حتى 5 دقائق (`-sampling-wait`) ثم تُحتسب 1:1 ويُشار إليها هنا.

![الإعدادات: كل جهاز مع البروتوكول وأخذ العينات والفقد وما يجب إصلاحه](images/sources.png)

جهاز مفقود؟ شغّل `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739`: إن لم يظهر شيء فالمشكلة في التوجيه أو جدار ناري أو إعداد
الجهاز؛ وإن ظهرت حزم ولا شيء في **الإعدادات** فالسبب الجدار الناري المحلي أو
`-listen`. يختبر `traffic66 simulate -to 192.0.2.50` من جهاز آخر المسارَ
بأجهزة محاكاة.

<a id="6-interfaces-and-counters"></a>

## 6. الواجهات والعدّادات

أرقام التدفقات تقديرات (العينات × معدّل أخذ العينات). تقارنها **مطابقة الواجهات**
بعدّادات واجهات الجهاز (عدّادات sFlow، أو SNMP عبر سطر `snmp` في الأسماء)
وتشرح سبب الاختلاف: واجهات لا تؤخذ منها عينات، أو الحركة نفسها مأخوذة بالعينات
مرتين، أو فقد في الطريق، أو معدّل أخذ عينات غير معروف. لكل واجهة مخطط bits/s
ومخطط packets/s، الدخول بالأخضر والخروج بالأزرق، والعدّادات بخط متقطع.

في كل صف، يضبط **✎** اسمًا ووسمًا قصيرًا (مثل *uplink*)، ويجعلها **☆** الواجهة
الافتراضية (★) التي تُفتح عليها الصفحات.

الجهاز الذي يأخذ العينات من بعض الواجهات فقط يُظهر أيضًا الأطراف الأخرى لتلك
التدفقات. تُدرَج **واجهات الطرف الآخر** هذه في الآخر بخط أصغر رمادي: لا تحمل إلا
الحركة المارّة عبر الواجهة المأخوذ منها العينات. تُعرف الواجهة المأخوذ منها
العينات من مصدر بيانات sFlow أو من الحقل flowDirection (IPFIX 61)؛ وبدونه،
الواجهة الموجودة في 90% من حركة الجهاز.

![مطابقة الواجهات: حركة كل واجهة، وتقدير التدفقات بجوار عدّاد الجهاز](images/interfaces.png)

يستخدم traffic66 أصلًا المعدّل الذي طبّقه الجهاز، وينتظر المعدّلات غير
المعروفة، ويعوّض فقد التصدير، ويوزّع التدفقات الطويلة على دقائقها، ويضيف 18 بايت
لكل حزمة من حمل Ethernet الإضافي إلى NetFlow/IPFIX (`-l2-overhead`).

<a id="7-names-countries-and-threat-lists"></a>

## 7. الأسماء والدول وقوائم التهديدات

انقر على أي عنوان واختر **تسمية…**، أو استخدم **السجل**.
تُحفظ الأسماء في `inventory.txt` داخل دليل البيانات:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # تُحتسب معًا (Enterprise، MSP)
```

النطاقات الخاصة تُعدّ دائمًا لك. تُطبَّق التغييرات عند **حفظ**، دون إعادة تشغيل.

تعمل الدول والشبكات (AS) فورًا بقاعدتَي DB-IP Lite المجانيتين
([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)، "IP
Geolocation by DB-IP"، [db-ip.com](https://db-ip.com))؛ وتحدّثهما **الإعدادات**،
أو تقبل بدلًا منهما ملفات MaxMind GeoLite2 أو IPinfo Lite أو IPtoASN. حدود
الخريطة: [Natural Earth](https://www.naturalearthdata.com).

![الجغرافيا والشبكات: الحركة الخارجية حسب الدولة على خريطة العالم](images/geo.png)

تُرفع قوائم التهديدات من **الإعدادات ← مصادر المعلومات**: ملف أو نص ملصوق فيه عنوان أو شبكة أو رقم AS (`AS64500`) في كل سطر، أو ملف CSV مُصدَّر يُؤخذ منه أول عنوان في كل سطر. تُطبَّق القائمة فورًا على التدفقات التي تصل بعدها، ويمكن أن تحمل ملاحظة وتاريخ انتهاء تتوقف بعده عن المطابقة. لا يقوم traffic66 بتنزيل أي قائمة. لا تطابق أي قائمة **العناوين الموثوقة** في الصفحة نفسها، مثل الماسحات أو خوادم DNS الخاصة بكم. ويُقرأ أيضًا عند التشغيل أي ملف موضوع في `<data>/threats/<name>.txt`. تظهر التطابقات في **معلومات التهديدات** مع البلد/المنطقة والشبكة (AS) للطرف البعيد. يطبّق **بحث بأثر رجعي** القائمة على سجلات التدفق لآخر 30 يومًا، فتظهر أيضًا الاتصالات السابقة للرفع (Enterprise، MSP).

![معلومات التهديدات: مضيف داخلي يرسل بيانات إلى عنوان مدرج في قائمة تهديدات](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. استخدام واجهة الويب

كل قيمة في كل صفحة قابلة للنقر: **اعرض هذا فقط** / **استبعد هذا** (تنطبق
المرشّحات على كل الصفحات)، **اعرض سجلات تدفقه**، **عرض التفاصيل** (صفحة عن مضيف
أو خدمة واحدة)، **تسمية…**، **ابحث عنه على الإنترنت**، **نسخ**.

| الصفحة | ما تعرضه |
|---|---|
| نظرة عامة | عرض النطاق الحالي، والحركة خلال النطاق الزمني، والمضيفون الداخليون والبعيدون النشطون، ومدى تطابق التدفقات مع عدّادات الأجهزة؛ عرض النطاق حسب التطبيق (الإجمالي أو الوارد أو الصادر) مقارنةً بأمس أو بالأسبوع الماضي؛ اتجاه الحركة والبروتوكولات؛ أبرز العملاء والخدمات؛ الاكتشافات؛ حالة الجمع |
| TOP | أعلى 66 محادثة، قابلة للفرز حسب أي عمود، أو مجمّعة حسب التطبيق أو الشبكة أو المقطع أو الجهاز أو التغليف أو VLAN؛ أكثر 33 طرفًا نشاطًا |
| تفاصيل الحركة | مخططات حلقية: الخوادم وعملاؤها (أو العكس)، والخدمات |
| مسارات الحركة | مضيف ← تطبيق ← دولة، أو عميل ← خدمة ← خادم، أو حسب الشبكة |
| مطابقة الواجهات | كل واجهة عبر الزمن مقابل عدّاداتها؛ الأسماء والوسوم والواجهة الافتراضية |
| سجلات التدفق | التدفقات الفردية، مباشرةً كل 5 ثوانٍ أو لأي نطاق زمني |
| الاكتشافات، معلومات التهديدات | ما يحتاج إلى انتباه ([أدناه](#findings))؛ الحركة مع العناوين المدرجة |
| الجغرافيا والشبكات | خريطة العالم حسب الدولة، والشبكات (AS) عبر الزمن |
| التكاملات | إرسال الاكتشافات إلى مجمّع syslog ([أدناه](#sending-findings-to-a-collector)) وروابط للمنصات الأخرى؛ مع ترخيصَي Enterprise وMSP |
| الإعدادات | علامات التبويب: **الإعدادات** (الأجهزة، وأخذ العينات، والفقد، وSNMP، وقواعد البيانات)، و**السجل** (الأسماء)، و**الحساب**، و**التسجيل والشراء** (رقم التثبيت، والترخيص، والشعار) |
| تحليل pcap دون اتصال، تنظيف البيانات | ملفات الالتقاط ([أدناه](#9-offline-pcap-terminal-ui-local-capture))؛ حذف البيانات القديمة |

فوق الصفحات: **الواجهة** (الكل، أو واجهة واحدة مأخوذ منها العينات؛ عندها لا
تعرض صفحات الحركة إلا الحركة المارّة عبرها)، والنطاق الزمني (15 أو 30 دقيقة،
أو 1 أو 6 أو 12 أو 24 ساعة، أو 7 أو 30 يومًا، أو مخصص؛ وتظهر الأزرار 15M, 30M,
1H, 6H, 12H, 1D, 1W, 30D: ‏M دقائق، H ساعات، D أيام، W أسابيع)، وتحديث تلقائي
(كل 20 ثانية إلى 5 دقائق حسب النطاق)، و**نسخ الرابط** للعرض الحالي بالضبط.
اللغة وسمة الألوان (فاتح، أسود، فيروزي، برتقالي، منتصف الليل؛ ينتقل الزر إلى
السمة التالية) في أعلى القائمة تحت الشعار، مع الإصدار وحالة التسجيل. تنتهي
المخططات حيث تكتمل البيانات: مع NetFlow/IPFIX بقدر تأخر الأجهزة في التصدير
(دقيقتان كحد أقصى). النطاقات التي تزيد على 6 ساعات تبدأ عند ساعة كاملة؛ واجهة
واحدة على مدى 7 أو 30 يومًا تقرأ تفاصيل التدفقات، لذا فهي أبطأ ولا تمتد إلا
بقدر ما تُحفظ التفاصيل.

![TOP: أعلى 66 محادثة، مرتّبة حسب أي عمود](images/topn.png)

![تفاصيل الحركة: الخوادم مع عملائها، والخدمات مع خوادمها، في مخططات حلقية](images/traffic.png)

![تفاصيل مضيف واحد: الاكتشافات المتعلقة به، وحركته، ومن يتواصل معه، والخدمات، والدول، وأحدث التدفقات](images/detail.png)

![مسارات الحركة: أي مضيف يستخدم أي تطبيق نحو أي دولة](images/paths.png)

![النظرة العامة باللغة الصينية](images/overview-zh.png)

<a id="findings"></a>

### الاكتشافات

يُفحص آخر 10 دقائق كل 5 دقائق؛ والشيء الذي يستمر ساعة هو اكتشاف واحد يكبر.

| الاكتشاف | معناه |
|---|---|
| مسح، مسح المنافذ | مجسّات صغيرة إلى مضيفات كثيرة على منفذ واحد، أو إلى منافذ كثيرة لمضيف واحد |
| تخمين كلمات المرور | اتصالات قصيرة كثيرة بخدمة تسجيل دخول |
| تحرك جانبي | مشاركة ملفات أو إدارة عن بُعد إلى مضيفات داخلية لم تقدّم ذلك من قبل |
| رفع غير معتاد | 100 MB في 10 دقائق إلى عنوان جديد، ثلاثة أضعاف ما عاد |
| إغراق | أكثر من 20,000 حزمة صغيرة في الثانية إلى عنوان واحد، عشرة أضعاف معدله المعتاد |
| قائمة التهديدات | حركة مع عنوان مدرج |
| سياسة البلدان/المناطق | حركة مع بلد/منطقة محددة في **الإعدادات ← مصادر المعلومات**؛ ويُحتسب الاتصال القادم منها متى ردّ عليه المضيف الداخلي (Enterprise، MSP) |

من داخل شبكتك تكون خطورتها عالية، ومن الإنترنت منخفضة. يغلق **تمت المعالجة**
الاكتشاف، ويُسكته **ليست مشكلة** نهائيًا. يحتاج التحرك الجانبي والرفع إلى سجلّ
يوم كامل. عبر أخذ عينات بنسبة 1:4096 يُكتشف هجوم العرض التوضيحي كاملًا؛ أما
عمليات المسح الصغيرة جدًا فقد تختبئ خلف أخذ العينات.

**حدود الحركة (Enterprise وMSP).** أضِف أسطر `watch` إلى الجرد لتُبلَّغ عندما يخرج خطّ منتج أو عنوان واحد عن حدوده: `watch Shop min=20M drop=50% for=10m` و`watch 203.0.113.10 dir=in max=2G`. الاسم هو خطّ منتج أو عنوان؛ `max` و`min` بوحدة بت في الثانية (مع k أو M أو G)؛ `surge` و`drop` نسبتان مئويتان فوق أو تحت الوقت نفسه قبل أسبوع؛ `dir` هو `in` أو `out` أو `total` (الافتراضي)؛ `for` عدد الدقائق التي يجب أن يستمر فيها الحد، من 5 إلى 60 (الافتراضي 10). كل حد يُخرَق يعطي اكتشافًا واحدًا (مرتفع للحد الأدنى والهبوط، متوسط للحد الأعلى والقفزة) يُرسَل إلى المجمّع كغيره، ويتبعه اكتشاف «عاد ضمن الحدود» عند التعافي. لا يُقال شيء ما دامت التدفقات لا تصل إطلاقًا. تُقارَن القفزة أو الهبوط بوسيط الوقت نفسه في الأسابيع الأربعة الأخيرة (يلزم أسبوع سابق واحد على الأقل وخط أساس لا يقل عن 100 كيلوبت/ث). يذكر الاكتشاف مع من كانت الحركة (العناوين والمنافذ الأكثر تغيّرًا)، ويبقى اكتشافًا واحدًا ما دام الحد مخرومًا، ولا يُغلق إلا بعد أن تعود الحركة بهامش 10٪؛ ويذكر اكتشاف «عاد ضمن الحدود» مدة الخرق وذروته. يعرض تبويب «حدود الحركة» في صفحة التكاملات حالة كل قاعدة، وتقترح حدودًا من آخر 30 يومًا، وتجرّب حدًا على آخر 7 أيام (اختبار) قبل إضافته.

![الاكتشافات: كل خطوة من هجوم، اكتُشفت عبر أخذ عينات sFlow بنسبة 1:4096](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### إحصاءات الحركة والحسابات للقراءة فقط

تعرض صفحة **الفوترة** كل كائنات الفوترة جنبًا إلى جنب: بطاقات ملخص (المجموع، الوارد، الصادر، الحركة الداخلية، عدد الكائنات، الفترة السابقة)، واتجاه، وجدول مجمّع حسب خط المنتج أو VIP أو الشبكة الفرعية أو كل الكائنات، مع الحصة والفترة السابقة والتغير والمئوي 95 في كل صف. النافذة هي اليوم أو 7 أو 30 يومًا أو هذا الشهر أو الشهر الماضي أو نطاق حر؛ والتفصيل يومي أو شهري. يمكن بحث الصفوف وترتيبها، واختيار صف يفتح تفاصيله اليومية وتقسيم الأعضاء وكشوفه المجمدة. خط المنتج هو عناوين VIP تُحتسب معًا: في السجل `product <الاسم> vip=203.0.113.10,203.0.113.11` (العنوان ينتمي إلى خط واحد فقط).

**التصدير** يكتب الأرقام نفسها في ملف: CSV أو JSON، التجميع كله أو ملف لكل مجموعة في zip، باسم ملف تختاره — تُملأ `{object}` و`{group}` و`{month}` و`{date}` و`{from}` و`{to}`، والاسم غير القابل للاستخدام يُرفض مع اقتراح. يحمل الملف أساس حسابه (الوارد + الصادر، الحركة الداخلية مرة واحدة، سجلات التدفق المأخوذة بالعيّنات، النافذة واكتمالها)، ليظل معنى أرقامه واضحًا خارج الصفحة. يُجمَّد الشهر المنتهي أيضًا لكل خط منتج بوصفه **كشفًا شهريًا** (أرقام بالساعة، SHA-256، لا يُعاد كتابته أبدًا)، ويُدرج تحت الجدول للتنزيل والطباعة والتحقق. الفوترة متاحة مع ترخيصَي Enterprise وMSP؛ ويمكن احتساب شبكة فرعية كاملة أيضًا.

في صفحة **التكاملات** يمكن للمسؤول أن يعطي جهة عمل حسابًا للقراءة فقط مرتبطًا بعنوان VIP أو خط منتجات. يسجّل الدخول كأي حساب، لكنه لا يرى إلا إحصاءات حركة ذلك العنصر: نافذة 14 يومًا على الأكثر، و60 استعلامًا في الدقيقة على الأكثر، ولا صفحات أخرى ولا تعديلات. لا يستطيع تغيير كلمة مروره بنفسه؛ يعيد المسؤول تعيينها. يمكنه تصدير أرقامه وتنزيل الكشوف المجمدة لخطه؛ ويضيّق الخادم كل إجابة إلى الكائن المرتبط، مهما كان التجميع المطلوب.

## 9. تحليل pcap دون اتصال، الواجهة الطرفية، الالتقاط المحلي

يعرض **تحليل pcap دون اتصال** ملفات التقاط الحزم (pcap وpcapng) بالصفحات نفسها،
بمعزل عن البيانات الحية: يبدأ `traffic66 a.pcap b.pcapng` على 127.0.0.1 ويفتح
المتصفح (حتى 3 ملفات، 3 GB؛ يحذف Ctrl+C البيانات المستوردة)، أو ارفع حتى 3
ملفات بحجم 50 MB في تلك الصفحة. يُحلَّل ملف واحد في كل مرة، ولكل ملف قاعدة
بيانات خاصة به: يعرض **تحليل** في صف الملف بياناته في كل الصفحات، ويبدّل
الشريط في الأعلى إلى ملف آخر. يعمل على التدفقات، لا على محتوى الحزم.

![التحليل دون اتصال: ملفات الالتقاط مع حزمها وتدفقاتها ووقتها](images/sandbox.png)

**الواجهة الطرفية**: `traffic66 tui` على جهاز traffic66، أو
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`.
ثلاث صفحات: **1 الأعلى** (العملاء والخوادم والتطبيقات والمنافذ والشبكات (AS) والدول/المناطق حسب المعدل؛ ← → للتبديل، وEnter للإجراءات)، و**2 الواجهات** (المعدل والاستخدام والمطابقة لكل جهاز وواجهة، مع أخذ العينات والفقد لكل جهاز؛ Enter يعرض الاتجاه وأعلى المضيفين/التطبيقات)، و**3 بحث** (سجلات التدفق لعوامل تصفية مثل `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1`). المفاتيح: `/` تصفية، Backspace/`c` إزالة/مسح، `t` النطاق الزمني (5 دقائق إلى 24 ساعة)، `u` بت/ث أو بايت أو حزم/ث، `p` إيقاف مؤقت، `+`/`-` فترة التحديث، `w` فتح العرض نفسه في المتصفح، `?` مساعدة، `q` خروج؛ `-lang` يختار اللغة و`NO_COLOR` يلغي الألوان.

![الواجهة الطرفية: الأعلى](images/tui-top.png)

![الواجهة الطرفية: الواجهات](images/tui-interfaces.png)

**الالتقاط المحلي** يبني التدفقات من واجهة محلية، ويُفضَّل منفذ موصول بمنفذ
المرآة في مبدّل: يسردها `traffic66 interfaces`، ويلتقط `-capture eth1`. على
Windows:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

يحتاج Linux إلى root أو `setcap cap_net_raw,cap_net_admin+ep`، وmacOS إلى
root، وWindows إلى [Npcap](https://npcap.com). تأتي التدفقات الملتقطة من
الجهاز `127.0.0.1`. لا واجهات ولا عدّادات جهاز للالتقاط المحلي، لذا ليس لدى
**مطابقة الواجهات** ما تقارنه فيه.

<a id="sending-findings-to-a-collector"></a>

### إرسال النتائج إلى مُجمِّع

يمكن للتثبيت الذي يملك ترخيص Enterprise أو MSP أن يرسل كل نتيجة إلى مُجمِّع syslog عند ظهورها أول مرة:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` هو `udp` أو `tcp` أو `tls`؛ و`-syslog-min-sev` أدنى خطورة تستحق الإرسال؛ و`-syslog-url https://traffic66.example.com` يضع في كل رسالة رابطًا إلى النتيجة. يهرّب `-syslog-ascii` كل ما هو خارج ASCII، للمُجمِّعات التي تفسد UTF-8.

الصيغة اختيار، لأن ما يُحلَّل تلقائيًا يعتمد على ما تشغّله بالفعل:

| `-syslog-format` | يقرؤها دون كتابة محلّل |
|---|---|
| `cef` (افتراضي) | ArcSight، QRadar، Splunk، Graylog، Elastic، Wazuh |
| `leef` | QRadar، أصليًا |
| `json` | Elastic وSplunk — الأسماء وفق Elastic Common Schema |
| `text` | إنسان |

الغلاف RFC 5424 في كل الأحوال، ويحمل معرّف النتيجة ونوعها ومعدل أخذ العينات حتى عندما يكون المتن نصًا عاديًا.

ثلاثة أمور تجعل هذه الرسائل جديرة بالعدّ لا بالقراءة فقط. نوع الحدث (`scan`، `brute`، `exfil` …) كلمة ثابتة لا تتغير بتغير الصياغة أو الترجمة، فلا تتعطل لوحة مجمّعة حسبه عند تحسين جملة. والنتيجة حدث **واحد** بمعرّف واحد، يُرسل عند ظهورها أول مرة لا مع كل جولة كشف، فليلة من تخمين كلمات المرور حادثة واحدة لا أربعون. ومعدل أخذ العينات يرافق كل رسالة: يكشف traffic66 على بيانات مأخوذة بالعينات، فأعداد البايتات والحزم تقديرات، والمُجمِّع الذي يجمعها دون أن يعلم ذلك ينتج رقمًا لا يستطيع أحد الدفاع عنه.

<a id="10-options-and-data"></a>

## 10. الخيارات والبيانات

يسرد `traffic66 -h` كل شيء. الأكثر استخدامًا:

| الخيار | الافتراضي | |
|---|---|---|
| `-data` | `traffic66-data` بجوار البرنامج | دليل البيانات |
| `-addr` | `:8066` | واجهة الويب؛ `127.0.0.1:8066` لهذا الجهاز فقط |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | مستقبِلات UDP؛ القيمة الفارغة تعطّلها |
| `-retention-days` | `7` | أيام تفاصيل التدفقات؛ تُحفظ الملخصات 180 يوم |
| `-min-free` | `auto` | المساحة الحرة المحفوظة على قرص البيانات؛ دونها تُحذف أقدم ملفات التدفق مبكرًا (تبقى الملخصات)؛ `0` يعطّلها |
| `-memory` | `0.10` | حصة الذاكرة لذاكرة قاعدة البيانات المؤقتة |
| `-sampling-wait` | `5m` | مدة انتظار السجلات لمعدّل أخذ العينات |
| `-capture` | | واجهة محلية (قابل للتكرار) |
| `-no-dns` | | بلا استعلامات عكسية |

يحوي دليل البيانات `raw/` (التفاصيل، ملف لكل ساعة)، و`traffic66.duckdb`
(الملخصات والعدّادات)، و`password`، و`inventory.txt`، و`license.json`، وشعارك
وقواعد البيانات. للنسخ الاحتياطي استخدم `traffic66 backup` وللاستعادة `traffic66 restore` (انظر القسم 12)؛ وللترقية استبدل ملف البرنامج. يحذف **تنظيف البيانات** البيانات الأقدم من 7–120 يومًا، أو كلها.

<a id="device-locations"></a>

### مواقع الأجهزة

تبويب في صفحة الجرد. صورة لمصدر التدفقات: لكل جهاز يرسل تدفقات، الغرفة والخزانة التي يقف فيها، ولكل منفذ من منافذه مزوّد الخدمة ومعرّف الدائرة الذي يخرج إليه. تظهر الأجهزة والمنافذ وحدها من التدفقات؛ انقر «تعديل» لكتابة غرفة الجهاز وخزانته ومزوّد كل منفذ ودائرته في نموذج واحد. يُملأ مرة واحدة ويُحفظ في `inventory.txt` بجانب الأسماء (`device 192.0.2.1 Core router room=Room_1 rack=A03`، `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`؛ تُكتب المسافة `_`). لا يُبحث فيه عن شيء. يراه كل من سجّل الدخول، ويعدّله المسؤول.

<a id="licence"></a>

### الترخيص

متاح المصدر بموجب ترخيصين قياسيين ([LICENSING.md](../LICENSING.md)): [PolyForm Noncommercial License 1.0.0](../LICENSE.md) للاستخدام غير التجاري (الشخصي والمدارس والجمعيات الخيرية والبحث والجهات الحكومية)، و[PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md) لتقييم الشركة لأقل من 32 يومًا. أي استخدام آخر، بما فيه الاستخدام الإنتاجي في الشركات، يحتاج إلى ترخيص تجاري. لا يُعطَّل أي شيء أبدًا. يعرض أسفل كل صفحة رقم التثبيت المكوّن من 8 أرقام؛ أرسله إلى المؤلف، وضع ملف `license.json` الذي تتلقاه في دليل البيانات. للتواصل: <route66traffic66@gmail.com>.

يمكن للمسؤول أيضًا تثبيته من الصفحة: **الإعدادات ← التسجيل والشراء**، الصق
محتوى `license.json` أو اختر الملف، ثم **تثبيت**. يُتحقق منه قبل كتابة أي شيء؛
وإذا رُفض يُذكر السبب.

<a id="11-security-troubleshooting"></a>

**الإصدارات.** يزيل Standard علامة النسخة التقييمية ويجعل الاستخدام الإنتاجي مشروعًا، ويسمح كذلك بـ 10 حسابات. ويضيف Enterprise صفحات الاكتشافات وإحصاءات الحركة ومطابقة الواجهات والجرد، وحسابات القراءة فقط، والرسوم المضمّنة، وشعارك الخاص، وإخراج syslog، وتسجيل الدخول عبر LDAP / AD. ويضيف MSP العلامة البيضاء. الحسابات المحلية على الويب: 3 دون تسجيل، و10 مع Standard، ودون حد مع Enterprise وMSP؛ ولا تُحتسب حسابات القراءة فقط ولا تسجيلات الدخول عبر LDAP / AD.

**العلامة البيضاء.** مع ترخيص يشملها (MSP، أو مضافة إلى ترخيص آخر)، يستطيع المسؤول ضبط اسم منتج العميل وعنوان المساعدة من **التسجيل والشراء ← العلامة البيضاء**. عندها يرى الجميع عدا المسؤولين هذا الاسم بدل traffic66 — في الصفحات وعنوان المتصفح والرسوم المضمّنة وأسماء الملفات المصدّرة — ولا يرون الإصدار أو الترخيص أو هذا الدليل. يبقى اسم البرنامج وخياراته وملفاته وسجله وأسماء المقاييس كما هي.

## 11. الأمان واستكشاف الأخطاء

خلف وكيل عكسي، انظر [الوكيل العكسي](#reverse-proxy).

واجهة الويب HTTP عادي: على الشبكات غير الموثوقة استخدم `-addr 127.0.0.1:8066`
خلف وكيل TLS (`caddy reverse-proxy --from traffic66.example.com --to
127.0.0.1:8066`) أو نفق SSH. اسمح بمنافذ UDP من أجهزتك فقط. تُخزَّن مجتمعات
SNMP نصًا صريحًا؛ استخدم مجتمعات للقراءة فقط.

| العَرَض | الحل |
|---|---|
| "waiting for the sampling rate" | صدّر خيارات أخذ العينات، أو `unsampled` في سطر الجهاز |
| أقل من العدّادات | واجهات لا تؤخذ منها عينات، أو فقد، أو مهلة تدفق نشط أطول من 60 ثانية |
| أعلى من العدّادات | الحركة نفسها مأخوذة بالعينات على واجهتين أو جهازين |
| نسيت كلمة المرور | `traffic66 passwd` على جهاز traffic66 |
| `Conflicting lock is held` | نسخة أخرى من traffic66 تستخدم دليل البيانات هذا |
| `address already in use` | اختر منافذ أخرى بـ `-addr` أو `-listen` |
| Windows "protected your PC" | **More info** (مزيد من المعلومات) → **Run anyway** (التشغيل على أي حال) |

البناء من المصدر: Go 1.26 ومترجم C، ثم `CGO_ENABLED=1 go build ./cmd/traffic66`.

</div>

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. التثبيت والترقية والوكيل العكسي والمراقبة

كيف تتحقق من ملف منزّل، وترقّي دون فقد بيانات، وتضع traffic66 خلف nginx أو Caddy أو Traefik، وتراقبه باستخدام Prometheus.

<a id="verify-a-download"></a>

### التحقق من ملف منزّل

يأتي كل إصدار مع ملف `SHA256SUMS`، وقائمة بالبرمجيات المضمّنة (`traffic66-sbom.cdx.json`، بصيغة CycloneDX)، وشهادة مصدر البناء من GitHub Actions التي تثبت أن الأرشيف بُني من شيفرة هذا المستودع. في المجلد الذي فيه التنزيلات:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell): يطبع `Get-FileHash traffic66-windows-amd64.zip` قيمة التجزئة، ويجب أن تساوي سطر ذلك الملف في `SHA256SUMS`. يحتاج `gh attestation verify` إلى GitHub CLI وهو اختياري.

<a id="upgrade-and-roll-back"></a>

### الترقية والرجوع

أوقف traffic66، وخذ نسخة احتياطية من مجلد البيانات، واستبدل ملف البرنامج، ثم شغّله من جديد. كخدمة على Linux:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**النسخ الاحتياطي.** والبرنامج متوقف، يكتب `traffic66 backup` مجلد البيانات في ملف `.tar.gz` واحد مع SHA-256 لكل ملف، ثم يقرؤه مرة أخرى قبل الاحتفاظ به. يستثني `-no-raw` تفاصيل التدفقات وهي معظم الحجم؛ وتبقى الملخصات في قاعدة البيانات، ومعها المجاميع السابقة وأرقام الفوترة. يفحص `traffic66 restore -check الملف` لقطةً في أي وقت. ويستعيدها `traffic66 restore الملف` (أضف `-data المجلد` فقط عند استخدام مجلد بيانات مخصص) إلى مجلد فارغ؛ ومع `-force` يُنقل المجلد غير الفارغ جانبًا ولا يُحذف أبدًا. احتفظ باللقطات على قرص آخر أو جهاز آخر.

للرجوع، أوقف traffic66 وأعد البرنامج القديم واستعد النسخة الاحتياطية. لا يخمّن أي إصدار بيانات مكتوبة بصيغة أحدث: بل يتوقف برسالة تذكر الإصدار الذي كتبها. شغّله بمجلد `-data` آخر، أو عد إلى الإصدار الأحدث. يسجّل كل تشغيل إذا كانت البيانات قد كتبها آخر مرة إصدار آخر.

بعد انقطاع الكهرباء أو `kill -9`، يعيد التشغيل التالي بناء ملخصات الساعات الأخيرة من تفاصيل التدفقات، فلا ينقص شيء من عروض 24 ساعة وأطول، ويسجّل ذلك.

<a id="reverse-proxy"></a>

### الوكيل العكسي

يرفض traffic66 تسجيل الدخول والتغييرات من صفحة لا يطابق عنوانها العنوان الذي يراه traffic66، حتى لا يتصرف موقع آخر باسمك. خلف وكيل عكسي، اجعل الوكيل يمرر اسم المضيف الذي يستخدمه المتصفح (ترويسة `Host` أو `X-Forwarded-Host` أو `Forwarded`)، أو أخبر traffic66 بعنوانه العام:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

يمكن كتابة المنفذ الافتراضي (`:443` لـ https و`:80` لـ http) أو حذفه. يجب أن يكون traffic66 في جذر اسم المضيف، لا تحت مسار مثل `/traffic66/`. عندما يُرفض طلب لهذا السبب، تقول صفحة الدخول والصفحات الأخرى ذلك بدلًا من «كلمة المرور غير صحيحة». أبقِ واجهة الويب على هذا الجهاز فقط (`-addr 127.0.0.1:8066`) كي لا يُوصل إليها إلا عبر الوكيل.

**nginx** (الإعداد الافتراضي `proxy_set_header Host $proxy_host;` يرسل العنوان الداخلي، لذا اضبطه):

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

**Caddy** يمرر اسم المضيف من تلقاء نفسه ويحصل على شهادة له:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** يمرر اسم المضيف من تلقاء نفسه (`passHostHeader` مفعّل افتراضيًا)؛ إعداد ديناميكي لمزوّد الملفات:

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

### المراقبة

يقدّم `/metrics` حالة traffic66 نفسه بصيغة Prometheus: السجلات المستلمة والمرفوضة والمسقطة، والرزم لكل منفذ تجميع، وأخطاء الكتابة، واستخدام القرص. يتطلب تسجيل الدخول مثل بقية واجهة الويب؛ أنشئ لـ Prometheus مستخدمًا خاصًا (`traffic66 passwd -user prometheus`) وضع كلمة مروره:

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

### المساعدة في سطر الأوامر

يعرض `traffic66 help` الأوامر؛ ويعرض `traffic66 help <الأمر>` أو `traffic66 <الأمر> -h` خيارات الأمر مع أمثلة.

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
