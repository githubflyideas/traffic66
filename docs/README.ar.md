[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | **العربية** | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

<div dir="rtl">

# traffic66 — مُجمِّع ومحلّل حركة NetFlow وsFlow وIPFIX

**▶ [عرض حي (للقراءة فقط، بيانات نموذجية)](https://githubflyideas.github.io/traffic66/demo/)**

تحليل تدفقات sFlow وNetFlow وIPFIX في برنامج واحد: من يستهلك عرض النطاق،
وإلى أين تذهب الحركة، وهل تتطابق الأرقام مع عدّادات الواجهات في الأجهزة
نفسها، في واجهة ويب وواجهة طرفية.

تبقى بيانات حركة المرور على خادمك أنت: لا قياس عن بُعد، ولا يُرفع شيء إلى أي مكان.

برنامج واحد، ولا شيء آخر لتثبيته: لا خادم قاعدة بيانات، لا Docker. يعمل على جهاز صغير. تعمل إصدارات x86-64 على أي معالج x86 ‏64-بت، بما في ذلك الأجهزة الافتراضية القديمة؛ ويُتحقق من كل إصدار على معالج أساسي مُحاكى قبل نشره.

واجهة الويب وواجهة الطرفية بـ 16 لغة.

- **تنبيهات الحركة (Enterprise وMSP):** بريد وWebhook ‏(JSON أو WeCom أو DingTalk أو Feishu أو Slack) عندما يرتفع أحد أكثر العناوين ازدحامًا أو ينخفض بشدة.
- **التقارير المجدولة (Enterprise وMSP):** تقرير اليوم أو الأسبوع أو الشهر السابق بالبريد، في ساعة مختارة.
- **النسخ الاحتياطي إلى S3:** ينسخ traffic66 نفسه احتياطيًا إلى Amazon S3 أو مخزن متوافق مع S3 دون أن يتوقف؛ ومع تعيين عبارة مرور تُشفَّر كل نسخة قبل أن تغادر هذا الجهاز.

## بدء سريع

1. نزّل أرشيف نظامك من: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. فك الضغط وشغّل البرنامج:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

ويندوز: فك ضغط `traffic66-windows-amd64.zip` وشغّل `traffic66.exe` (يكفي النقر المزدوج).

macOS: شغّل أولًا `xattr -dr com.apple.quarantine .` داخل المجلد.

نزّل `SHA256SUMS` في المجلد نفسه الذي فيه الأرشيف، ثم تحقق منه: `sha256sum -c SHA256SUMS --ignore-missing`؛ الترقية والرجوع والوكيل العكسي في [الدليل](MANUAL.ar.md#12-install-upgrade-reverse-proxy-monitoring).

ثم:

- واجهة الويب: `https://<IP الخادم>:8066`، وتستمع على كل واجهات الشبكة.
- تسجيل الدخول: المستخدم `admin` وكلمة المرور `traffic66`. يُطلب تعيين كلمة مرور جديدة عند أول دخول.
- وجّه أجهزتك إلى IP الخادم: sFlow على UDP 6343 وNetFlow v5/v9 على UDP 2055 وIPFIX على UDP 4739 (كل الواجهات؛ كل منفذ يقبل كل البروتوكولات).
- من الطبيعي ألا تظهر بيانات لبرهة بعد التشغيل مباشرة: يظهر الجهاز في **الإعدادات** بعد ثوانٍ من أول حزمة، وتتأخر الرسوم البيانية نحو دقيقة. يحتاج NetFlow v9/IPFIX أولًا إلى قالب الجهاز؛ وسجلات الجهاز الذي لم يرسل معدّل أخذ العيّنات بعد تُحتجز حتى 5 دقائق (`-sampling-wait`) ثم تُحتسب 1:1.
- المتطلبات: دون أي تثبيت إضافي. لا تعرض واجهة الويب على الإنترنت مباشرة: استخدمها داخل الشبكة الداخلية أو خلف وكيل عكسي مع HTTPS. يمكن تشغيل HTTPS من الصفحة نفسها (الإعدادات ← شهادة SSL): الشهادات الموقعة ذاتياً والمرفوعة مجانية؛ أما شهادات Let's Encrypt التلقائية فهي ميزة التسجيل وتحتاج أن يشير النطاق إلى هذا الخادم وأن يصل إليه المنفذان 80 و443. يبدأ التثبيت الجديد بـ HTTPS مع شهادة موقعة ذاتيًا؛ بدّل إلى HTTP بنص صريح في الإعدادات ← شهادة SSL، أو شغّل بـ `-http` لفرض النص الصريح في هذا التشغيل. التثبيت القائم يحتفظ بوضعه الحالي عند الترقية. سيحذّر المتصفح بشأن الشهادة الموقعة ذاتيًا؛ تابع على أي حال.

## وجّه أجهزتك إلى هنا

استبدل 192.168.1.10 بعنوان الجهاز الذي يشغّل traffic66. أخذ عينة 1:1000 بداية جيدة على روابط الجيجابت؛ وعلى رابط صغير أو جدار ناري أرسل دون عينات إن سمح الجهاز. هذه أمثلة من وثائق كل مصنّع؛ قارنها مع إصدار البرنامج الثابت لديك.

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

**pfSense**: ثبّت حزمة softflowd وفي **Services > softflowd** اختر الواجهة والمضيف 192.168.1.10 والمنفذ 2055 والإصدار 9. وفي pfSense Plus يوجد أيضًا **Firewall > Packet Flow Data (pflow)**.

**OPNsense**: في **Reporting > NetFlow** اختر الواجهات والإصدار 9 والوجهة 192.168.1.10:2055 ثم اضغط Apply.

## أوامر شائعة

لا يحتاج الاستخدام العادي إلى أي معلمات: شغّل `./traffic66` فقط. الخيارات التالية للحالات الخاصة فقط.

- `./traffic66`  
  التشغيل بالإعدادات الافتراضية أعلاه.

- `./traffic66 -addr :9000`  
  واجهة الويب على المنفذ 9000 بدل 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  تغيير منافذ المجمّعات (هنا NetFlow على 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  الاستماع على عنوان IP واحد بدل كل الواجهات.

- `./traffic66 -data /var/lib/traffic66`  
  حفظ البيانات في مجلد آخر (الافتراضي: `traffic66-data` بجانب البرنامج).
- `./traffic66 -min-free auto`  
  إبقاء مساحة خالية على قرص البيانات؛ تُزال أقدم تفاصيل التدفق أولًا وتبقى الملخصات (`0` للإيقاف).

- `./traffic66 passwd`  
  تعيين كلمة مرور admin أو إعادة تعيينها (أضف `-data DIR` إن كنت تستخدمه).

- `traffic66.exe interfaces`  
  ويندوز: سرد بطاقات الشبكة (الاسم والرقم).

- `traffic66.exe -capture Wi-Fi`  
  ويندوز: تحليل حركة هذا الحاسوب نفسه على تلك البطاقة (الاسم أو الرقم). يتطلب Npcap (npcap.com).

- `./traffic66 interfaces`  
  لينكس وmacOS: سرد بطاقات الشبكة.

- `sudo ./traffic66 -capture eth0`  
  لينكس: تحليل حركة هذا الجهاز على eth0 (macOS: `-capture en0`).

- `./traffic66 tui`  
  الواجهة الطرفية على جهاز traffic66.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  الواجهة الطرفية متصلة بـ traffic66 بعيد.

- `./traffic66 demo`  
  التجربة بأجهزة محاكاة. عند التشغيل الأول يُنشئ أولًا سجلًا محاكى ليوم كامل واليوم نفسه من الأسبوع الماضي (بضع ثوانٍ، وأطول على الأقراص البطيئة) ثم يفتح واجهة الويب.

- `./traffic66 backup`  
  نسخة احتياطية من مجلد البيانات (أوقف traffic66 أولًا؛ لقطة مُتحقق منها).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  النسخ الاحتياطي إلى S3 أثناء التشغيل (انظر الدليل؛ `TRAFFIC66_S3_PASSPHRASE` يشفّر).

- `./traffic66 restore الملف`  
  استعادة لقطة (`-check الملف` للفحص فقط). أضف `-data المجلد` فقط عند استخدام مجلد بيانات مخصص.

## لقطات الشاشة

<img src="images/overview.png" alt="نظرة عامة" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="الفوترة" width="100%">

<img src="images/geo.png" alt="الجغرافيا والشبكات" width="49%"> <img src="images/interfaces.png" alt="مطابقة الواجهات" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="مسارات التدفق" width="49%"> <img src="images/findings.png" alt="النتائج" width="49%">

## الدليل الكامل

في واجهة الويب: **المساعدة** في القائمة. وعلى GitHub: [MANUAL.ar.md](MANUAL.ar.md)

16 لغة. مجاني للاستخدام غير التجاري؛ ويمكن للشركة التقييم لأقل من 32 يومًا، ثم تحتاج إلى ترخيص تجاري ([الترخيص](../LICENSING.md)).

- **مجانًا**: الاستخدام غير التجاري (الشخصي والمدارس والجمعيات الخيرية والبحث والجهات الحكومية) وتقييم الشركة لأقل من 32 يومًا. أي استخدام آخر يحتاج إلى ترخيص تجاري. التفاصيل: [LICENSING.md](../LICENSING.md).

| | مجاني | Standard | Enterprise | MSP |
|---|---|---|---|---|
| جمع التدفقات، النظرة العامة، TOP، تفاصيل الحركة، سجلات التدفق، مسارات التدفق، الجغرافيا والشبكات، معلومات التهديدات، pcap دون اتصال | ✓ | ✓ | ✓ | ✓ |
| النسخ الاحتياطي إلى S3 أثناء التشغيل (تشفير اختياري قبل مغادرة هذا الجهاز) | ✓ | ✓ | ✓ | ✓ |
| الحسابات | 3 | 10 | غير محدودة | غير محدودة |
| التقارير والصفحات | علامة «traffic66 غير مسجّل» | بلا علامة | بلا علامة | بلا علامة |
| الاستخدام الإنتاجي لدى الشركات | – (للتقييم فقط، أقل من 32 يومًا) | ✓ | ✓ | ✓ |
| الاكتشافات، الفوترة (حسب خط المنتج أو تجميعة الفوترة أو مجموعة IP أو IP واحد؛ تسعير المئوي 95 والحجم مع المبالغ، تصدير، كشوف شهرية)، مطابقة الواجهات، الجرد | – | – | ✓ | ✓ |
| فوترة العملاء (العملاء، العقود، الفواتير المجمّدة) وتكلفة المنبع (المورّدون، الروابط، عقود التكلفة، الهامش، كشوف المورّدين) | – | – | ✓ | ✓ |
| حسابات للقراءة فقط، رسوم مضمّنة، شعارك الخاص | – | – | ✓ | ✓ |
| تسجيل الدخول عبر LDAP / Active Directory، وsyslog إلى SIEM | – | – | ✓ | ✓ |
| تنبيهات الحركة بالبريد والـ Webhook، تقرير مجدول بالبريد | – | – | ✓ | ✓ |
| العلامة البيضاء (اسم منتجك الخاص) | – | – | – | ✓ |
| السعر | مجاني | تواصل معنا | تواصل معنا | تواصل معنا |

ترخيص باشتراك أو دائم. للشراء، أرسل رقم التثبيت الظاهر أسفل كل صفحة إلى route66traffic66@gmail.com.

</div>
