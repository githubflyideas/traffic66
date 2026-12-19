[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | **বাংলা** | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — NetFlow, sFlow ও IPFIX কালেক্টর এবং ট্রাফিক অ্যানালাইজার

**▶ [লাইভ ডেমো (শুধু পড়ার জন্য, নমুনা ডেটা)](https://githubflyideas.github.io/traffic66/demo/)**

sFlow, NetFlow ও IPFIX-এর জন্য flow analytics, একটিমাত্র প্রোগ্রামে: কে
bandwidth ব্যবহার করছে, ট্রাফিক কোথায় যাচ্ছে, আর সংখ্যাগুলো ডিভাইসের নিজের
interface counter-এর সাথে মেলে কি না — web UI ও terminal UI-তে।

আপনার ট্রাফিক ডেটা আপনার নিজের সার্ভারেই থাকে: কোনো টেলিমেট্রি নেই, কোথাও কিছু আপলোড হয় না।

একটাই প্রোগ্রাম, আর কিছু ইনস্টল করতে হয় না: ডেটাবেস সার্ভার নেই, Docker নেই। ছোট মেশিনেই চলে। x86-64 বিল্ড পুরনো ভার্চুয়াল মেশিনসহ যেকোনো 64-বিট x86 CPU-তে চলে; প্রতিটি রিলিজ প্রকাশের আগে এমুলেট করা বেসলাইন CPU-তে যাচাই করা হয়।

Web UI ও terminal UI 16টি ভাষায়।

- **ট্রাফিক সতর্কতা (Enterprise, MSP):** সবচেয়ে ব্যস্ত ঠিকানাগুলোর কোনোটির ট্রাফিক হঠাৎ বাড়লে বা কমলে মেল ও ওয়েবহুক (JSON, WeCom, DingTalk, Feishu বা Slack)।
- **নির্ধারিত রিপোর্ট (Enterprise, MSP):** আগের দিন, সপ্তাহ বা মাসের রিপোর্ট বেছে নেওয়া সময়ে ইমেলে।
- **S3 ব্যাকআপ:** traffic66 না থেমেই Amazon S3 বা S3-সামঞ্জস্যপূর্ণ স্টোরে নিজের ব্যাকআপ নেয়; পাসফ্রেজ সেট করলে প্রতিটি ব্যাকআপ এই মেশিন ছাড়ার আগেই এনক্রিপ্ট হয়।

## দ্রুত শুরু

1. আপনার সিস্টেমের আর্কাইভ ডাউনলোড করুন: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. খুলে প্রোগ্রামটি চালান:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` খুলে `traffic66.exe` চালান (ডাবল-ক্লিকেও হয়)।

macOS: আগে ফোল্ডারে `xattr -dr com.apple.quarantine .` চালান।

আর্কাইভের একই ফোল্ডারে `SHA256SUMS` ডাউনলোড করে যাচাই করুন: `sha256sum -c SHA256SUMS --ignore-missing`; আপগ্রেড, ফিরে যাওয়া ও রিভার্স প্রক্সির জন্য [ম্যানুয়াল](MANUAL.bn.md#12-install-upgrade-reverse-proxy-monitoring) দেখুন।

তারপর:

- Web UI: `https://<সার্ভার IP>:8066`। এটি সব নেটওয়ার্ক ইন্টারফেসে শোনে।
- সাইন ইন: ইউজার `admin`, পাসওয়ার্ড `traffic66`। প্রথম সাইন-ইনে নতুন পাসওয়ার্ড দিতে হয়।
- ডিভাইসগুলোকে সার্ভার IP-তে পাঠাতে দিন: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (সব ইন্টারফেস; প্রতিটি পোর্ট সব প্রোটোকল নেয়)।
- চালুর ঠিক পরে কিছুক্ষণ ডেটা না থাকা স্বাভাবিক: ডিভাইস প্রথম প্যাকেটের কয়েক সেকেন্ড পরে **সেটিংস**-এ দেখা যায়, চার্ট প্রায় এক মিনিট পিছিয়ে থাকে। NetFlow v9/IPFIX-এর আগে ডিভাইসের টেমপ্লেট লাগে; যে ডিভাইস এখনও স্যাম্পলিং হার পাঠায়নি তার রেকর্ড সর্বোচ্চ ৫ মিনিট (`-sampling-wait`) ধরে রাখা হয়, তারপর 1:1 ধরে গোনা হয়।
- প্রয়োজনীয়তা: কিছু ইনস্টল করতে হয় না। ওয়েব UI সরাসরি ইন্টারনেটে খুলে দেবেন না: অভ্যন্তরীণ নেটওয়ার্কে বা HTTPS সহ রিভার্স প্রক্সির পিছনে রাখুন। HTTPS পেজ থেকেই চালু করা যায় (সেটিংস → SSL সার্টিফিকেট): স্ব-স্বাক্ষরিত ও আপলোড করা সার্টিফিকেট ফ্রি; স্বয়ংক্রিয় Let's Encrypt সার্টিফিকেট নিবন্ধিত সুবিধা এবং এর জন্য ডোমেইন এই সার্ভারের দিকে নির্দেশ করবে ও 80 ও 443 পোর্ট এখানে পৌঁছাবে। নতুন ইনস্টলেশন স্ব-স্বাক্ষরিত সার্টিফিকেটসহ HTTPS-এ শুরু হয়; সাধারণ HTTP-তে যেতে সেটিংস → SSL সার্টিফিকেট থেকে বদলান, অথবা এই রানের জন্য `-http` দিয়ে শুরু করে সাধারণ HTTP বাধ্য করুন। বিদ্যমান ইনস্টলেশন আপগ্রেডে বর্তমান পদ্ধতিই রাখে। ব্রাউজার স্ব-স্বাক্ষরিত সার্টিফিকেট নিয়ে সতর্ক করবে; তবু এগিয়ে যান।

## ডিভাইসগুলো এখানে পাঠান

192.168.1.10-এর জায়গায় traffic66 চালানো মেশিনের ঠিকানা লিখুন। গিগাবিট লিংকে 1:1000 sampling ভালো শুরু; ছোট লিংক বা firewall-এ ডিভাইস দিলে sampling ছাড়া পাঠান। এগুলো প্রতিটি vendor-এর নথির উদাহরণ; আপনার firmware version-এর সঙ্গে মিলিয়ে দেখুন।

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

**pfSense**: softflowd প্যাকেজ ইনস্টল করুন, **Services > softflowd**-এ interface বেছে নিন, host 192.168.1.10, port 2055, version 9। pfSense Plus-এ **Firewall > Packet Flow Data (pflow)**-ও আছে।

**OPNsense**: **Reporting > NetFlow**-এ interface বেছে নিন, version 9, destination 192.168.1.10:2055, Apply চাপুন।

## সাধারণ কমান্ড

সাধারণ ব্যবহারে কোনো প্যারামিটার লাগে না: শুধু `./traffic66` চালান। নিচের অপশনগুলো শুধু বিশেষ ক্ষেত্রের জন্য।

- `./traffic66`  
  উপরের ডিফল্টে চালু করুন।

- `./traffic66 -addr :9000`  
  Web UI 8066-এর বদলে পোর্ট 9000-এ।

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  collector পোর্ট বদলান (এখানে NetFlow 9995-এ)।

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  সব ইন্টারফেসের বদলে শুধু একটি IP-তে শুনুন।

- `./traffic66 -data /var/lib/traffic66`  
  ডেটা অন্য ডিরেক্টরিতে রাখুন (ডিফল্ট: প্রোগ্রামের পাশে `traffic66-data`)।
- `./traffic66 -min-free auto`  
  ডেটা ডিস্কে খালি জায়গা রাখুন; সবচেয়ে পুরোনো flow detail আগে সরানো হয়, সারসংক্ষেপ থাকে (`0` দিলে বন্ধ)।

- `./traffic66 passwd`  
  admin পাসওয়ার্ড সেট বা রিসেট (`-data` থাকলে `-data DIR` যোগ করুন)।

- `traffic66.exe interfaces`  
  Windows: নেটওয়ার্ক কার্ডের তালিকা (নাম ও নম্বর)।

- `traffic66.exe -capture Wi-Fi`  
  Windows: ওই কার্ডে এই PC-র নিজের ট্রাফিক বিশ্লেষণ (নাম বা নম্বর)। Npcap (npcap.com) লাগে।

- `./traffic66 interfaces`  
  Linux, macOS: নেটওয়ার্ক কার্ডের তালিকা।

- `sudo ./traffic66 -capture eth0`  
  Linux: eth0-তে এই মেশিনের নিজের ট্রাফিক বিশ্লেষণ (macOS: `-capture en0`)।

- `./traffic66 tui`  
  traffic66 মেশিনে Terminal UI।

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  দূরের traffic66-এর সাথে যুক্ত Terminal UI।

- `./traffic66 demo`  
  সিমুলেটেড ডিভাইস দিয়ে চেষ্টা করুন। প্রথমবার চালু হলে আগে এক দিনের এবং গত সপ্তাহের একই দিনের সিমুলেটেড ইতিহাস তৈরি হয় (কয়েক সেকেন্ড, ধীর ডিস্কে বেশি), তারপর ওয়েব UI খোলে।

- `./traffic66 backup`  
  ডেটা ডিরেক্টরির ব্যাকআপ (আগে traffic66 বন্ধ করুন; যাচাই করা স্ন্যাপশট)।

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  চলমান অবস্থায় S3-এ ব্যাকআপ (ম্যানুয়াল দেখুন; `TRAFFIC66_S3_PASSPHRASE` এনক্রিপ্ট করে)।

- `./traffic66 restore ফাইল`  
  স্ন্যাপশট ফিরিয়ে আনুন (`-check ফাইল` শুধু যাচাই করে)। কাস্টম ডেটা ডিরেক্টরি ব্যবহার করলেই শুধু `-data ডিরেক্টরি` যোগ করুন।

## স্ক্রিনশট

<img src="images/overview.png" alt="সারসংক্ষেপ" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="বিলিং" width="100%">

<img src="images/geo.png" alt="ভূগোল ও নেটওয়ার্ক" width="49%"> <img src="images/interfaces.png" alt="ইন্টারফেস মিলানো" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Flow paths" width="49%"> <img src="images/findings.png" alt="Findings" width="49%">

## সম্পূর্ণ ম্যানুয়াল

web UI-এর মেনুতে **সহায়তা**। GitHub-এ: [MANUAL.bn.md](MANUAL.bn.md)

16টি ভাষা। অবাণিজ্যিক ব্যবহার বিনামূল্যে; কোম্পানি 32 দিনের কম মূল্যায়ন করতে পারে, তারপর বাণিজ্যিক লাইসেন্স লাগে ([লাইসেন্স](../LICENSING.md))।

- **বিনামূল্যে**: অবাণিজ্যিক ব্যবহার (ব্যক্তিগত, স্কুল, দাতব্য সংস্থা, গবেষণা, সরকার) এবং কোম্পানির 32 দিনের কম মূল্যায়ন। অন্য যেকোনো ব্যবহারের জন্য বাণিজ্যিক লাইসেন্স লাগে। বিস্তারিত: [LICENSING.md](../LICENSING.md)।

| | বিনামূল্যে | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Flow সংগ্রহ, সারসংক্ষেপ, TOP, ট্রাফিকের বিস্তারিত, flow রেকর্ড, flow পথ, ভৌগোলিক ও নেটওয়ার্ক, হুমকির তথ্য, অফলাইন pcap | ✓ | ✓ | ✓ | ✓ |
| চলমান অবস্থায় S3-এ ব্যাকআপ (ঐচ্ছিক: এই মেশিন ছাড়ার আগে এনক্রিপশন) | ✓ | ✓ | ✓ | ✓ |
| অ্যাকাউন্ট | 3 | 10 | সীমাহীন | সীমাহীন |
| রিপোর্ট ও পেজ | "traffic66 নিবন্ধিত নয়" চিহ্ন | চিহ্ন ছাড়া | চিহ্ন ছাড়া | চিহ্ন ছাড়া |
| কোম্পানির প্রোডাকশন ব্যবহার | – (শুধু মূল্যায়ন, 32 দিনের কম) | ✓ | ✓ | ✓ |
| সন্দেহজনক কার্যকলাপ, বিলিং (পণ্য লাইন, বিলিং পুল, IP গ্রুপ বা একক IP অনুযায়ী; পরিমাণসহ 95তম পার্সেন্টাইল ও ভলিউম মূল্য; রপ্তানি, মাসিক বিবরণী), ইন্টারফেস যাচাই, ইনভেন্টরি | – | – | ✓ | ✓ |
| গ্রাহক বিলিং (গ্রাহক, চুক্তি, চূড়ান্ত করা ইনভয়েস) ও আপস্ট্রিম খরচ (সরবরাহকারী, লিংক, খরচের চুক্তি, মার্জিন, সরবরাহকারীর বিবরণী) | – | – | ✓ | ✓ |
| শুধু-পড়ার অ্যাকাউন্ট, এমবেড করা চার্ট, নিজের লোগো | – | – | ✓ | ✓ |
| LDAP / Active Directory দিয়ে সাইন ইন, SIEM-এ syslog | – | – | ✓ | ✓ |
| মেল ও ওয়েবহুকে ট্রাফিক সতর্কতা, ইমেলে নির্ধারিত রিপোর্ট | – | – | ✓ | ✓ |
| হোয়াইট লেবেল (আপনার নিজের পণ্যের নাম) | – | – | – | ✓ |
| মূল্য | বিনামূল্যে | যোগাযোগ করুন | যোগাযোগ করুন | যোগাযোগ করুন |

সাবস্ক্রিপশন বা স্থায়ী লাইসেন্স। কিনতে, প্রতিটি পেজের নিচে দেখানো ইনস্টলেশন নম্বর route66traffic66@gmail.com-এ পাঠান।
