[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | **日本語** | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — NetFlow・sFlow・IPFIX コレクター兼トラフィックアナライザー

sFlow・NetFlow・IPFIX のフロー分析を 1 つのプログラムで行います。誰が帯域を使っているか、トラフィックがどこへ流れているか、その数値が機器自身のインターフェースカウンターと一致しているかを、Web UI とターミナル UI で表示します。

ntopng、ElastiFlow、pmacct と Grafana の組み合わせ、あるいは PRTG や SolarWinds NTA のフローモジュールに代わる、セルフホスト型の選択肢です。ネットワーク監視（network monitoring）、帯域監視（bandwidth monitoring）、トップトーカー（top talkers）、DDoS・スキャン検知、pcap 分析に使え、Elasticsearch、Kafka、別途のデータベースは不要です。

- Windows・Linux・macOS それぞれ実行ファイル 1 つ。データベースのインストールは不要で、オフラインで動作します。
- トラフィックデータは自社のサーバーから出ません。テレメトリはなく、開発元やクラウドへは何も送りません。traffic66 が外部に接続するのは、設定した接続先（DNS リゾルバー、SNMP で読む機器、syslog や LDAP サーバー）と、地理データベースの更新をクリックしたときだけです。
- sFlow v5、NetFlow v5/v9、IPFIX を任意の UDP ポートで受信。インターフェースでのローカルキャプチャにも対応。
- 自身の数値をインターフェースカウンター（sFlow または SNMP）と照合し、ずれの理由を示します。
- スキャン、パスワード総当たり、横展開、不審なアップロード、フラッド、脅威リストとの通信を、サンプリング越しでも見つけます。
- `traffic66 capture.pcap` で、設定なしにパケットキャプチャを分析できます。
- 16 言語に対応。非商用の利用は無料。企業は 32 日未満の評価が無料で、その後は商用ライセンスが必要です（[ライセンス](#licence)）。

![概要：未対応の検知、アプリケーション別の帯域と昨日の同じ時刻との比較、上位のクライアントとサービス](images/overview.png)

<sub>スクリーンショットはすべて、模擬的な社内ネットワークである `traffic66 demo` で撮影したものです。</sub>

<a id="contents"></a>

## 目次

1. [クイックスタート](#1-quick-start)
2. [例](#2-examples)
3. [ユーザーとパスワード](#3-users-and-passwords)
4. [機器からフローを送る](#4-send-flows-from-your-devices)
5. [フローの受信を確認する](#5-check-that-flows-arrive)
6. [インターフェースとカウンター](#6-interfaces-and-counters)
7. [名前、国・地域、脅威リスト](#7-names-countries-and-threat-lists)
8. [Web UI の使い方](#8-using-the-web-ui)
9. [オフライン pcap、ターミナル UI、ローカルキャプチャ](#9-offline-pcap-terminal-ui-local-capture)
10. [オプションとデータ](#10-options-and-data)
11. [セキュリティとトラブルシューティング](#11-security-troubleshooting)
12. [インストール、アップグレード、リバースプロキシ、監視](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. クイックスタート

1. お使いのシステム用のアーカイブをダウンロード： [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 展開してプログラムを実行：

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows：`traffic66-windows-amd64.zip` を展開し `traffic66.exe` を実行します。ダブルクリックで起動すると通知領域のアイコンの裏で動き、ブラウザーが Web UI を開き、ログはデータディレクトリの `traffic66.log` に書かれ、アイコンのメニューの **終了** できれいに止まります。ターミナルから起動するとそのターミナルで動き、Ctrl+C で止まります。

macOS：先にそのフォルダで `xattr -dr com.apple.quarantine .` を実行。

その後：

- Web UI：`http://<サーバーIP>:8066`。すべてのネットワークインターフェースで待ち受けます。
- サインイン：ユーザー `admin`、パスワード `traffic66`。初回サインイン時に新しいパスワードを設定します。
- 機器の送信先をサーバー IP に：sFlow UDP 6343、NetFlow v5/v9 UDP 2055、IPFIX UDP 4739（全インターフェース。どのポートも全プロトコルを受信）。
- **Linux（任意）：** 始めるのにシステムの変更は要りません。後で負荷がかかったときに `netstat -su` で受信バッファーのエラーが増えていくようなら、`net.core.rmem_max` を上げると改善することがあります。コマンドは下の Linux サービスの例にあります。

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. 例

<a id="command-cheat-sheet"></a>

### コマンド早見表

| 用途 | コマンド |
|---|---|
| sFlow 6343・NetFlow v5/v9 2055・IPFIX 4739 を収集（既定） | `./traffic66` |
| sFlow のみ、UDP 6343 | `./traffic66 -listen sflow=:6343` |
| NetFlow v5/v9（2055）と IPFIX（4739）のみ | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| 別の UDP ポート | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| コレクタを 1 つの IP にバインド | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Web UI を指定の IP とポートで | `./traffic66 -addr 10.0.0.5:8080` |
| Web UI をこのマシンだけに | `./traffic66 -addr 127.0.0.1:8066` |
| Web UI を HTTPS で | 新規インストールでは既定で有効。`./traffic66 -tls` で強制 |
| Web UI を平文の HTTP で | `./traffic66 -http` |
| データディレクトリ | `./traffic66 -data /var/lib/traffic66` |
| フロー詳細を 7 日保持 | `./traffic66 -retention-days 7` |
| メモリ：RAM の 20% をデータベースに | `./traffic66 -memory 0.20` |
| ローカルキャプチャ用の NIC 一覧 | `./traffic66 interfaces` |
| このマシンの NIC をキャプチャ（Linux） | `sudo ./traffic66 -capture eth0 -listen ""` |
| このマシンの NIC をキャプチャ（macOS） | `sudo ./traffic66 -capture en0 -listen ""` |
| このマシンの NIC をキャプチャ（Windows、Npcap が必要） | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| admin のパスワードを設定・リセット（-data 使用時は付ける） | `./traffic66 passwd` |
| admin にランダムなパスワードを設定して表示 | `./traffic66 passwd -generate` |
| ユーザーの追加・パスワード変更 | `./traffic66 passwd -user alice` |
| ユーザー一覧 | `./traffic66 passwd -list` |
| この起動だけのパスワード（スクリプト、コンテナ） | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| traffic66 のマシンでターミナル UI | `./traffic66 tui` |
| リモートサーバーにターミナル UI で接続 | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| ターミナル UI の言語 | `./traffic66 tui -lang ja` |
| キャプチャファイルを解析 | `./traffic66 capture.pcap` |
| コレクタにテストフローを送信 | `./traffic66 simulate -to 192.0.2.50` |
| 模擬機器でデモ | `./traffic66 demo` |
| 全オプション | `./traffic66 serve -h` |

Web UI の言語はメニュー下部で切り替え（フラグなし）。その他：`traffic66 serve -h`。

<a id="device-configuration"></a>

### 機器の設定

`192.0.2.50` が traffic66、`192.0.2.1` が機器です。タイムアウトとサンプリングレートは[第 4 章](#4-send-flows-from-your-devices)。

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

### ファイアウォールを開ける

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

コレクターのポートは、このサーバーへエクスポートする機器からのみ許可してください。

コレクターが保持する状態の量には上限があります。NetFlow と IPFIX のすべてのエクスポーターを合計して、テンプレートは最大 100,000 個、テンプレートフィールドは最大 1,048,576 個、テンプレートを待つデータセットは最大 32 MB、サンプリングレートを待つレコードは最大 250,000 件まで保持します。1 つのエクスポーターセッションが保持できるテンプレートは最大 512 個で、1 つの送信元アドレスが開けるオブザベーションドメインは最大 256 個です。テーブルには 10,000 台のエクスポーターを登録できます(sFlow エージェントは 10,000 台、1 つの送信元アドレスからは最大 1,024 台)。テーブルが満杯になると、レコードをまだ 1 件も送っていないエクスポーターは新しいエクスポーターに場所を譲り、10 分を超えて無通信のエクスポーターも同様に譲ります。レコードを送り続けているエクスポーターは場所を保持します。

### Web UI はこのマシンだけで、SSH 経由でアクセス

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### サービスとして実行：Linux（systemd）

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

[クイックスタート](#1-quick-start)の受信バッファーの提案はここにも当てはまります。これがないと、負荷が高いときにカーネルがフローのデータグラムを破棄することがあります：

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # should print 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### サービスとして実行：Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66 は Windows サービスとして動きます。`Stop-Service traffic66` でも Windows のシャットダウンでもきれいに止まり、ログはデータディレクトリーの `traffic66.log` に書かれます。以前にスケジュールされたタスクとして設定したインストールもそのまま動きますが、タスクを止めるとプログラムは即座に終了します。切り替えるには `Unregister-ScheduledTask -TaskName traffic66` を実行してから上の行を実行してください。

### サービスとして実行：macOS

`/usr/local/traffic66` に展開し、quarantine 属性を外して `traffic66 passwd -data "/Library/Application Support/traffic66"` を実行し、`ProgramArguments` にプログラム・`-data`・そのディレクトリを指定し `RunAtLoad` と `KeepAlive` を有効にした LaunchDaemon から起動します。

<a id="3-users-and-passwords"></a>

## 3. ユーザーとパスワード

新規インストールでは `admin` / `traffic66` でサインインします。初回のサインインでは、ほかの画面を表示する前に新しいパスワードの設定を求められます（デモは `traffic66` のままです）。以降は、メニュー下部の **アカウント** で自分のパスワードを変更できます。管理者（`admin`）はそこでユーザーの追加・削除とパスワードのリセットも行えます。LDAP / Active Directory のアカウントでもサインインできます（[下記](#ldap--active-directory-でのサインイン)）。

ユーザーはソルト付きハッシュとしてデータディレクトリの `password` に保存されます。同じ操作は traffic66 のマシン上で 1 つのコマンドでも行えます（traffic66 を `-data …` 付きで動かしている場合は同じものを付けます）：

| 操作 | コマンド |
|---|---|
| `admin` のパスワードを変更 | `traffic66 passwd` |
| `alice` を追加、またはパスワードを変更 | `traffic66 passwd -user alice` |
| `alice` を削除 | `traffic66 passwd -user alice -delete` |
| ユーザーの一覧 | `traffic66 passwd -list` |

変更はすぐに反映されます。ユーザー管理を除き、すべてのユーザーの権限は同じです。スクリプトやコンテナでは、`TRAFFIC66_PASSWORD=…`（または `-password`）を指定すると、その実行では `-user` とそのパスワードだけを受け付けます。パスワードファイルのアカウントはそのまま残りますが使われず、ユーザーとパスワードは Web UI からも `/api/users` からも変更できません（`409 accounts_fixed` を返します）。1 分間に 5 回パスワードを間違えると、そのアドレスは 1 分間ブロックされます。

`-password` オプションでも同じことができますが、非推奨です。コマンドライン上のパスワードはプロセス一覧から見えてしまうため、`TRAFFIC66_PASSWORD` かパスワードファイルを使ってください。`traffic66 tui -password` も同様です。

<a id="4-send-flows-from-your-devices"></a>

### LDAP / Active Directory でのサインイン

Enterprise 版または MSP 版のライセンスがあれば、ディレクトリのアカウントでサインインできます。`admin` で **設定 → 外部認証** から設定するか、コマンドラインで指定します。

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

| オプション | |
|---|---|
| `-ldap` | `ldaps://host`（ポート 636）、または StartTLS で暗号化される `ldap://host`（389） |
| `-ldap-bind-dn` | ユーザーとグループを読めるサービスアカウント。パスワードは `-ldap-bind-password-file`、`-ldap-bind-password-cmd` または `TRAFFIC66_LDAP_PASSWORD` から |
| `-ldap-base` | ユーザーを探す場所 |
| `-ldap-group` | メンバーはサインインできる。空ならユーザーフィルターで見つかる全員を許可 |
| `-ldap-admin-group` | メンバーは管理者としてサインインする |
| `-ldap-preset` | `ad`（既定）または `openldap`：下のフィルター |
| `-ldap-user-filter`、`-ldap-group-filter`、`-ldap-name-attr` | プリセットのフィルターを変える |
| `-ldap-ca` | システムの証明書でディレクトリの証明書を検証できないときに使う PEM の認証局 |
| `-ldap-insecure` | StartTLS なしの `ldap://` を許可する。この場合パスワードは暗号化されずにネットワークを流れる |

ページで保存した設定はデータディレクトリの `ldap.json` に保存され（サービスアカウントのパスワードを含むため traffic66 の実行ユーザーだけが読めます）、以後はオプションより優先されます。ページの **テスト** は、何かを保存する前に、サインインを一歩ずつ（接続、サービスアカウント、ユーザーの検索、パスワード、グループ）実行し、どこで止まったかを示します。

サインインの流れ：サービスアカウントが入力された名前に合うエントリーを 1 つだけ探し（AD では `sAMAccountName` または `userPrincipalName`、OpenLDAP では `uid`。無効化された AD アカウントは見つかりません）、traffic66 がそのエントリーとしてバインドしてパスワードを確かめ、それからグループを調べます。AD のグループは何段入れ子になっていても数えます。2 件見つかった名前、空のパスワード、どちらのグループにも属さない人は拒否されます。

- ローカルアカウントと同じ名前は常にローカルアカウントを指し、ディレクトリには問い合わせません。`admin` はローカルのままで、ディレクトリが止まっているときの入口になります。
- ディレクトリのユーザーはディレクトリ上の名前でサインインするため、`Alice` と `alice@corp.example` は同じ人です。
- 無効化された人やグループから外された人は、5 分以内にセッションを失います。ディレクトリに接続できないときは、セッションはそのまま続き、新しいサインインにはその旨が伝えられます。
- ディレクトリの管理者はインストールの設定を変更できますが、ローカルアカウントとディレクトリの設定は変更できません。これらはローカルの `admin` が持ちます。
- ライセンスが切れるとディレクトリでのサインインは止まり、ローカルアカウントとほかの機能はそのまま動きます。
- プログラムが使うサインイン方法（API トークン、Basic 認証）はローカルアカウント専用です。

## 4. 機器からフローを送る

`192.0.2.50` が traffic66、`192.0.2.1` が機器です。アクティブタイムアウトは 60 秒に設定し、NetFlow/IPFIX の機器にはサンプラーオプションをエクスポートさせ、**すべてのインターフェースで受信方向**（またはエッジのインターフェースだけ）をサンプリングしてください。こうすると各パケットが 1 回だけ数えられます。sFlow のレート：1 Gb/s で約 1:1000、10 Gb/s で 1:4096、40/100 Gb/s で 1:8192。

Cisco・Huawei・H3C・Juniper・Arista・MikroTik・softflowd の設定：[例 → 機器の設定](#device-configuration)。

<a id="5-check-that-flows-arrive"></a>

## 5. フローの受信を確認する

**設定** には、何かを送ってきた機器が数秒以内にすべて表示されます：プロトコル、サンプリングレート、ロス、サンプリングしているインターフェース、そしてステータスが緑でないときに何を直せばよいか。sFlow のロスは、途中でのロス（`netstat -su` にバッファーエラーが出ていれば `net.core.rmem_max` を引き上げる）と、機器自身が破棄したサンプルに分けて示されます。

起動直後に少し待つのは正常です。グラフは約 1 分遅れ、NetFlow v9/IPFIX のデータは機器のテンプレートを待ちます。サンプリングレートを未通知の機器のレコードは最長 5 分（`-sampling-wait`）保持され、その後 1:1 として数え、ここに表示します。

![設定：機器ごとのプロトコル、サンプリング、ロス、直すべき点](images/sources.png)

機器が表示されない場合は `sudo tcpdump -ni any udp port 6343 or udp port 2055 or udp port 4739` を実行します。何も見えなければ、ルーティング、ファイアウォール、または機器の設定の問題です。パケットは見えるのに **設定** に何も出なければ、ローカルのファイアウォールか `-listen` の問題です。別のマシンから `traffic66 simulate -to 192.0.2.50` を実行すると、シミュレートした機器で経路をテストできます。

<a id="6-interfaces-and-counters"></a>

## 6. インターフェースとカウンター

フローの数値は推定値です（サンプル数 × サンプリングレート）。**インターフェース照合** はこれを機器のインターフェースカウンター（sFlow カウンター、または **名前** の `snmp` 行による SNMP）と比較し、ずれの理由を示します：サンプリングされていないインターフェース、同じトラフィックの二重サンプリング、途中でのロス、または不明なサンプリングレート。各インターフェースには bits/s と packets/s のグラフがあり、受信は緑、送信は青、カウンターは破線で表示されます。

各行の **✎** は名前と短いタグ（*uplink* など）を設定し、**☆** はそれをデフォルトのインターフェース（★）にします。各ページはこのインターフェースで開きます。

一部のインターフェースだけでサンプリングしている機器では、それらのフローの反対側のインターフェースも表示されます。これらの **対向インターフェース** は最後に小さい灰色の文字で並びます。中身はサンプリング対象のインターフェースを通ったトラフィックだけです。サンプリング対象のインターフェースは sFlow のデータソースか flowDirection フィールド（IPFIX 61）から判断し、それがない場合は機器のトラフィックの 90% が通るインターフェースとみなします。

![インターフェース照合：全インターフェースのトラフィックと、フローの推定値と機器のカウンターの並列表示](images/interfaces.png)

traffic66 はすでに、機器が適用したレートを使い、不明なレートは待ち、エクスポートのロスを補正し、長いフローを各分に按分し、NetFlow/IPFIX にはパケットあたり 18 バイトの Ethernet オーバーヘッドを加算しています（`-l2-overhead`）。

<a id="7-names-countries-and-threat-lists"></a>

## 7. 名前、国・地域、脅威リスト

任意のアドレスをクリックして **名前を付ける…** を選ぶか、**台帳** を使います。名前はデータディレクトリの `inventory.txt` に保存されます：

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # まとめて課金する製品ライン（Enterprise 版、MSP 版）
```

プライベートアドレス範囲は常に自社のものとして扱われます。変更は **保存** で反映され、再起動は不要です。

国・地域とネットワーク（AS）は、DB-IP の無料 Lite データベース（[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)、"IP Geolocation by DB-IP"、[db-ip.com](https://db-ip.com)）により最初から使えます。**設定** で更新したり、代わりに MaxMind GeoLite2、IPinfo Lite、IPtoASN のファイルを使ったりできます。地図の輪郭：[Natural Earth](https://www.naturalearthdata.com)。

![地域とネットワーク：国・地域別の外部トラフィックを示す世界地図](images/geo.png)

脅威リストは **設定 → インテリジェンスソース** でアップロードします。1 行に 1 つのアドレス、ネットワーク、AS 番号（`AS64500`）を書いたファイルか貼り付け、または CSV エクスポート（各行の最初のアドレスを使用）です。リストはアップロード後に届くフローにすぐ適用され、メモと有効期限を付けられます。期限を過ぎると一致しなくなります。traffic66 がリストをダウンロードすることはありません。同じページの **信頼済みアドレス** はどのリストにも一致しません（自社のスキャナーや DNS サーバーなど）。`<data>/threats/<name>.txt` に置いたファイルも起動時に読み込まれます。一致したものは **脅威インテル** に、相手側の国・地域とネットワーク（AS）とともに表示されます。**遡及検索** はリストで直近 30 日のフローレコードを検索するため、アップロード前の通信も見つかります（Enterprise、MSP）。

![脅威インテル：脅威リストに載っているアドレスへデータを送っている内部ホスト](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. Web UI の使い方

どのページのどの値もクリックできます：**これだけ表示** / **これを除外**（フィルターは全ページに適用）、**フローレコードを見る**、**詳細を表示**（1 つのホストまたはサービスのページ）、**名前を付ける…**、**外部サイトで調べる**、**コピー**。

| ページ | 表示内容 |
|---|---|
| 概要 | 現在の帯域幅、期間内のトラフィック、アクティブな内部・外部ホスト、フローと機器カウンターの一致度、アプリケーション別の帯域幅（合計、内向き、外向き）と昨日・先週との比較、トラフィックの方向とプロトコル、上位のクライアントとサービス、検知、収集の状態 |
| TOP | 上位 66 件の会話（どの列でも並べ替え可能）、またはアプリケーション、ネットワーク、セグメント、機器、カプセル化、VLAN でのグループ化、上位 33 の通信相手 |
| トラフィック詳細 | リングチャート：サーバーとそのクライアント（またはその逆）、サービス |
| フローの流れ | ホスト → アプリケーション → 国、またはクライアント → サービス → サーバー、またはネットワーク別 |
| インターフェース照合 | 全インターフェースの推移とカウンターの比較、名前、タグ、デフォルト |
| フローレコード | 個々のフロー。5 秒ごとのリアルタイム表示、または任意の時間範囲 |
| 検知、脅威インテル | 対応が必要なもの（[後述](#findings)）、リスト上のアドレスとの通信 |
| 地域とネットワーク | 国・地域別の世界地図、ネットワーク（AS）の推移 |
| 連携 | 検知を syslog コレクターへ送信（[後述](#sending-findings-to-a-collector)）、外部プラットフォーム用リンク。Enterprise 版と MSP 版で利用可能 |
| 設定 | タブ：**設定**（機器、サンプリング、ロス、SNMP、データベース）、**台帳**（名前）、**アカウント**、**登録と購入**（インストール番号、ライセンス、ロゴ） |
| オフライン pcap 分析、データ削除 | キャプチャファイル（[後述](#9-offline-pcap-terminal-ui-local-capture)）、古いデータの削除 |

ページの上部には、**インターフェース**（すべて、またはサンプリング対象のインターフェース 1 つ。選ぶとトラフィック系のページにはそこを通るトラフィックだけが表示されます）、時間範囲（15 分、30 分、1 時間、6 時間、12 時間、24 時間、7 日、30 日、または任意指定。ボタンの表示は 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D：M 分、H 時間、D 日、W 週）、自動更新（範囲に応じて 20 秒〜5 分ごと）、そして現在の表示そのものへの **リンクをコピー** があります。言語とカラーテーマ（ライト、ブラック、ティール、オレンジ、ミッドナイト。ボタンを押すと次のテーマに切り替わります）は、メニュー上部のロゴの下にあり、バージョンと登録状態も表示されます。グラフはデータが揃っている時点で終わります。NetFlow/IPFIX では機器のエクスポートが遅れる分だけ手前になります（最大 2 分）。6 時間より長い範囲は正時から始まります。1 つのインターフェースで 7 日または 30 日を表示するとフロー明細を読むため、時間がかかり、遡れるのは明細の保存期間までです。

![TOP：上位 66 件の会話、どの列でも並べ替え可能](images/topn.png)

![トラフィック詳細：サーバーとそのクライアント、サービスとそのサーバーのリングチャート](images/traffic.png)

![1 つのホストの詳細：そのホストに関する検知、トラフィック、通信相手、サービス、国、最新のフロー](images/detail.png)

![フローの流れ：どのホストがどの国に向けてどのアプリケーションを使っているか](images/paths.png)

![中国語の概要画面](images/overview-zh.png)

<a id="findings"></a>

### 検知

5 分ごとに直近 10 分間をチェックします。1 時間続く事象は、1 件の検知として育っていきます。

| 検知 | 意味 |
|---|---|
| スキャン、ポートスキャン | 多数のホストの同じポート、または 1 台のホストの多数のポートへの小さなプローブ |
| パスワード総当たり | ログインサービスへの短い接続が多数 |
| 横展開 | それまでファイル共有やリモート管理を提供したことのない内部ホストへの、それらのセッション |
| 不審なアップロード | 新しいアドレスへ 10 分間で 100 MB、戻ってきた量の 3 倍 |
| フラッド | 1 つのアドレスへ毎秒 20,000 個以上の小さなパケット、普段の 10 倍のレート |
| 脅威リスト | リスト上のアドレスとの通信 |
| 国・地域ポリシー | **設定 → インテリジェンスソース** で設定した国・地域との通信。そこからの接続は、内部ホストが応答した場合に数えます（Enterprise、MSP） |

社内ネットワークからなら重大度は高、インターネットからなら低です。**対応済み** は検知を閉じ、**問題なし** は永久に表示しないようにします。横展開と不審なアップロードには 1 日分の履歴が必要です。1:4096 のサンプリング越しでもデモの攻撃はすべて検知されますが、ごく小さなスキャンはサンプリングに隠れることがあります。

**トラフィックの上限・下限（Enterprise、MSP）。** インベントリに `watch` 行を加えると、プロダクトラインや単一アドレスが範囲を外れたときに知らせます：`watch Shop min=20M drop=50% for=10m`、`watch 203.0.113.10 dir=in max=2G`。名前はプロダクトラインかアドレスです。`max`、`min` は bps（k、M、G を付けられます）、`surge`、`drop` は 1 週間前の同じ時刻より何 % 多い・少ないか、`dir` は `in`、`out`、`total`（既定）、`for` は限度を保つ分数で 5〜60（既定 10）です。破られた限度ごとに 1 件の検出（下限と急減は高、上限と急増は中）が他と同様にコレクタへ送られ、戻ると「範囲内に戻りました」が続きます。フローがまったく届かない間は何も言わず。急増・急減は、直近 4 週間の同じ時刻の中央値と比べて判定します（過去の週が 1 週以上と、100 kbit/s 以上の基準が必要です）。検出には、トラフィックの相手（増減が最も大きかったアドレスとポート）が記載され、上限などを破っている間は 1 件のまま続き、10% の余裕をもって戻ってから閉じます。「範囲内に戻りました」には継続時間とピークが載ります。連携ページの「トラフィック上限・下限」タブは各ルールの状態を示し、直近 30 日から値を提案し、追加前に直近 7 日で試せます（テスト）。

**メールと Webhook の通知（Enterprise、MSP）。** 連携ページの「トラフィック通知」タブは、最も混雑している単一アドレスを自動で見張り、そのどれかが急増・急減したときにメールと Webhook を送ります。それ以外は送りません。見張るのは製品 VIP（`product` 行の `vip=` アドレス）のうち、直近 7 日の最も混雑した 1 時間がおおむねしきい値（既定 3 Gbit/s）に達したものです。1 日 1 回、混雑している順に最大 200 件まで選び直されます。それぞれ急増または急減のルールとして、直近 4 週間の同じ時刻の中央値と比べて判定されるため、昼は混雑し夜は静かなアドレスは、ふだんしきい値を超えている時間帯だけ判定されます。既定は急増 100 %、急減 50 %、10 分継続で、4 つの値はすべて変更できます。送るメッセージは 1 時間に最大 30 件（変更可）で、それを超えた通知は数えておき、その時間が許すときに 1 通にまとめて送ります。回復時には何も送りません。ふだんその時刻にエクスポートしている機器（1 週間前の同じ時間帯にトラフィックの 1 % 以上）がレコードをまったく送ってこない間は急減を通知しません。止まったエクスポーターがトラフィック減少に見えないようにするためです。自分の `watch` 行を持つアドレスはその行に任せます。メールはお使いの SMTP サーバー経由で送ります（TLS、STARTTLS、暗号化なし、認証あり・なし）。Webhook は JSON、または WeCom、DingTalk、Feishu、Slack のテキストメッセージを送ります（署名付きの DingTalk には対応していません。キーワードまたは IP のセキュリティ設定を使ってください）。**テスト** で両方の経路に 1 通ずつ送ります。設定はデータディレクトリの `notify.json` に保存され、SMTP パスワードを含むためサービスユーザーだけが読めます。API トークンで読むと、設定には Webhook のホストだけが表示され、送信エラーもホストだけを示します。チャットの Webhook のアドレスにはキーが含まれるためです。クラウドマシンのメタデータアドレス（169.254.169.254 と 169.254.0.0/16 の残り、fd00:ec2::254、100.100.100.200）は、名前がそこを指す場合も含め、メールサーバーや Webhook として拒否されます。リダイレクトで応答する Webhook は、その応答を結果とみなし、リダイレクトはたどりません。メッセージは英語です。

**定期レポートのメール送信（Enterprise、MSP）。** 連携ページの「定期レポート」タブは、前日、前週（月曜〜日曜）または前月のレポートページを、サーバーの時計で選んだ時刻に、「トラフィック通知」タブで設定したメールサーバー経由で、専用の宛先に、指定がなければ通知の宛先に送ります。メールはプレーンテキストで、トラフィックの合計・平均・ピーク・95 パーセンタイル、フロー数と内部ホスト数、最も混雑した 20 インターフェースの 95 パーセンタイル、上位のホスト・アプリケーション・国・地域、重大度別の検知数を載せます。有効にした後の最初のレポートは、次の丸ごとの期間の分です。送れなかったレポートは 30 分後に再送し、traffic66 が止まっている間に期日を迎えたレポートは、再起動時に最新の期間の分だけ送ります。**最新を今すぐ送信** で直近の丸ごとの期間をすぐに送ります。設定はデータディレクトリの `report-mail.json` に保存されます。

![検知：攻撃の各段階を 1:4096 の sFlow サンプリング越しに検知](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### トラフィック統計と読み取り専用アカウント

**請求**ページは全ての請求オブジェクトを並べて表示します：集計カード（合計、受信、送信、内部トラフィック、オブジェクト数、前期）、推移グラフ、そして製品ライン、IP、サブネット、全オブジェクトでグループ化した表（割合、前期、変化、95 パーセンタイル付き）。期間は今日、7 日、30 日、今月、先月、カスタムから選べ、粒度は日別または月別。検索と並び替えができ、行を選ぶと日別詳細、メンバー内訳、凍結済み明細が開きます。製品ラインはまとめて課金する VIP の組で、台帳に `product <名前> vip=203.0.113.10,203.0.113.11` と書きます（1 つのアドレスは 1 つのラインにだけ属します）。 行は製品ライン、IPグループ（台帳の `net` 行）、単一IP、サブネット、全オブジェクトでグループ化でき、1ページ50行です。検索ボックスでは単一IP、まとめて請求する複数IP、CIDR範囲を入力して請求を直接開けます。惜しい入力は、使える最も近い表記を提示して拒否されます。グループのメンバーを選ぶとその単一IPへ掘り下げ、パンくずで戻れます。

**エクスポート**は同じ数字をファイルに書きます：CSV または JSON、グループ全体で 1 ファイル、またはグループごとに分割して zip。ファイル名は自分で決められ、`{object}`、`{group}`、`{month}`、`{date}`、`{from}`、`{to}` が置き換わります。使えない名前は候補と一緒に拒否されます。ファイルには集計の根拠（受信＋送信、内部は 1 回だけ、サンプリングされたフローレコード、期間と完全性）が付き、ページを離れても数字の意味が分かります。終わった月は製品ラインごとに**月次明細**として凍結され（時間別数字、SHA-256、書き換えなし）、表の下にダウンロード・印刷・照合用に並びます。請求は Enterprise 版と MSP 版の機能で、サブネット全体でも課金できます。

**課金。** 製品ラインはインベントリ行に価格を持てます。請求ページには量の横に金額——今期の発生額、期末予測、前期の請求——が表示されます。`product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` は5分サンプルの95パーセンタイルで課金します。月の上位5%を除外し、各サンプルは受信と送信の大きい方を読みます（`dir=max` が既定、ほかに `dir=in`、`dir=out`、`dir=sum`）。`commit` は常に課金される下限です。`product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` は総量で課金し（`dir` の既定は送受信合計）、含まれる量は無料、超過分はGB単位です。`tiers=10TB:10,50TB:8,*:6`（総量）や `tiers=100Mbps:3000,*:2000`（95値）は超過分を段階価格にします。`pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` は複数の製品ラインと単一アドレスをまとめて課金します。サンプルを先に合算してから値を取り、コミットや含まれる量を共有します。メンバー名の空白は `_` と書き、メンバー行には自身の金額を表示しないので二重課金はありません。`currency ¥`（または `currency $ 2`）が金額の表記を決め、既定は小数なしの円です。5分サンプルは価格設定されたオブジェクトだけに13か月保持され、課金フィールドのない行は量と95値だけを表示し、金額は推測しません。

**顧客請求。** 顧客請求ページ（ナビゲーション内、Enterprise と MSP ライセンスで利用可）は、契約に基づいて顧客に請求します。顧客には通貨、税率、タイムゾーンがあります。契約には、請求する製品、開始と終了、サイクルの開始日、そして明細行を定めます。明細行は、測定値（95パーセンタイル、ピーク、平均、総量のいずれか）、方向、単位、最小値、価格段階、固定料金、割引からなります。サイクルは進行中でもプレビューできます。終了すると凍結されます。請求書は根拠となる測定値とともに SHA-256 付きで一度だけ書き込まれ、以後変更されません。訂正は新しいバージョン、取り下げは無効化で、どちらも理由を伴います。不完全な測定値に基づく請求書は、要求があった場合にのみ、理由を添えて凍結され、その理由は請求書とともに残ります。監査ログはすべての変更を連鎖させ、ページはその連鎖とすべてのファイルを検証します。請求書は CSV または JSON でエクスポートでき、A4 の1ページとして印刷できます。すべてはデータディレクトリの `billing` フォルダに保存され、バックアップに含まれます。

**上流コスト。** 管理者には同じページに帯域のコストを扱う 2 列目のタブが表示されます：**サプライヤー**、**リンク**、**コスト契約**、**明細**、**利益率**、そして専用の**監査**ログです。リンクは 1 台の機器の 1 つのインターフェース（上流回線のポート、IX のポートなど）です。サプライヤー契約は、顧客契約が製品を指定するところでリンクを指定し、同じ規則（計測方法、方向、最低料金、段階料金、手数料、割引）でリンクの計測レートから価格を計算します。その周期は請求書と同様にプレビュー、確定、訂正、無効化ができ、確定したものには計測レートのグラフとパーセンタイルの印が付きます。このため、インターフェースカウンターは 5 分ごとのレートとして 13 か月保存されます。カウンターが半分未満しか覆っていない 5 分区間（ポーラーの停止、カウンターのリセット）は計測値として使われません。**サプライヤー請求書：** ある周期にサプライヤーが実際に送ってきた請求額をこちらで計算した請求の横に記録でき、差額が金額とパーセントで表示されます（1% 未満は緑、5% 未満は黄）。**利益率** は日付を 1 つ取り、その日を含む各契約の周期について顧客の収入とサプライヤーのコストを並べます。コストは各顧客が運んだトラフィックで按分され、どの顧客のトラフィックにも割り当てられないコストは未配分として表示されます。金額は最初のサプライヤーの通貨で合計され、別の通貨の金額は換算せずに別に表示されます。これらはすべてデータディレクトリの `cost` フォルダーに保存され、バックアップに含まれます。顧客請求と同様に Enterprise または MSP ライセンスが必要です。

管理者は**連携**で、1 つの VIP または製品ラインに結び付いた読み取り専用アカウントを業務部門に発行できます。ほかのアカウントと同じようにサインインしますが、見られるのはその対象のトラフィック統計だけです（期間は最長 14 日、問い合わせは 1 分あたり最大 60 回、ほかのページと変更は不可）。自分のパスワードは変更できず、管理者がリセットします。自分の数字をエクスポートし、自分のラインの凍結済み明細をダウンロードできます。どのグループ化を頼んでも、サーバーが回答を束縛オブジェクトだけに絞ります。

## 9. オフライン pcap、ターミナル UI、ローカルキャプチャ

**オフライン pcap 分析** は、パケットキャプチャ（pcap、pcapng）をライブデータとは分けて、同じページで表示します。`traffic66 a.pcap b.pcapng` は 127.0.0.1 で起動してブラウザーを開きます（最大 3 ファイル、3 GB。Ctrl+C で取り込んだデータを削除）。そのページで 50 MB までのファイルを最大 3 つアップロードすることもできます。一度に分析するのは 1 ファイルで、それぞれ専用のデータベースに入ります。ファイルの行の **分析** でそのファイルが全ページに表示され、上部のバーで別のファイルに切り替えられます。扱うのはフローで、パケットの中身ではありません。 IP フラグメントは再構成しません。最初より後のフラグメントはポートを持たず、別のフローとして表示されます。時間範囲はパケット自身のタイムスタンプから決まり、API の呼び出しではそれを覆う `from` と `to` を渡します。

![オフライン分析：キャプチャファイルとパケット数、フロー数、時間](images/sandbox.png)

**ターミナル UI**：traffic66 のマシンで `traffic66 tui`、または `TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`。
3 つのページ：**1 トップ**（クライアント・サーバー・アプリケーション・ポート・ネットワーク (AS)・国・地域をレート順に表示、← → で切替、Enter で操作）、**2 インターフェース**（機器・インターフェースごとのレート、使用率、照合、機器のサンプリングと損失。Enter で推移と上位ホスト/アプリを展開）、**3 検索**（`ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1` のような条件でフローレコードを表示）。キー操作：`/` フィルター、Backspace/`c` 削除/解除、`t` 期間（5 分〜24 時間）、`u` bit/s・バイト・パケット/秒、`p` 一時停止、`+`/`-` 更新間隔、`w` 同じ表示をブラウザーで開く、`?` ヘルプ、`q` 終了。`-lang` で言語を、`NO_COLOR` で色なしを選べます。

![ターミナル UI：トップ](images/tui-top.png)

![ターミナル UI：インターフェース](images/tui-interfaces.png)

**ローカルキャプチャ** はローカルのインターフェースからフローを作ります。スイッチのミラーポートにつないだポートが最適です。`traffic66 interfaces` で一覧を表示し、`-capture eth1` でキャプチャします。Windows では：

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux では root か `setcap cap_net_raw,cap_net_admin+ep`、macOS では root、Windows では [Npcap](https://npcap.com) が必要です。キャプチャしたフローは機器 `127.0.0.1` からのものとして表示されます。ローカルキャプチャには機器のインターフェースもカウンターもないため、**インターフェース照合** で比較する対象はありません。

<a id="sending-findings-to-a-collector"></a>

### 検出結果をコレクターへ送る

Enterprise 版または MSP 版のライセンスがあれば、各検出結果を最初に見つかった時点で syslog コレクターへ送れます：

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` は `udp`、`tcp`、`tls` のいずれか、`-syslog-min-sev` は送る最低の重大度です。`-syslog-url https://traffic66.example.com` を付けると各メッセージに検出結果へのリンクが入ります。`-syslog-ascii` は ASCII 以外をすべてエスケープします。UTF-8 を壊すコレクター向けです。

形式は選べます。そのまま解析できるかどうかは、すでに使っているものによるからです：

| `-syslog-format` | パーサーを書かずに読めるもの |
|---|---|
| `cef` （既定） | ArcSight、QRadar、Splunk、Graylog、Elastic、Wazuh |
| `leef` | QRadar（ネイティブ） |
| `json` | Elastic と Splunk — 名前は Elastic Common Schema |
| `text` | 人 |

どの形式でも外側は RFC 5424 で、本文がプレーンテキストでも検出結果の ID、種類、サンプリングレートが入ります。

このフィードが読むだけでなく数えるに値する理由は 3 つあります。イベントの種類（`scan`、`brute`、`exfil` …）は文言や翻訳で変わらない固定の語なので、それでまとめたダッシュボードは文が直されても壊れません。1 つの検出結果は ID を 1 つ持つ**1 つ**のイベントで、検出のたびではなく最初に見つかったときに送られるため、一晩のパスワード推測は 40 件ではなく 1 件の事象です。そしてサンプリングレートが各メッセージに付きます。traffic66 はサンプリングされたデータで検出するので、バイト数とパケット数は推定値です。それを知らずに合計するコレクターは、誰も説明できない数字を出します。

<a id="10-options-and-data"></a>

## 10. オプションとデータ

`traffic66 -h` ですべてを表示します。よく使うもの：

| オプション | デフォルト | |
|---|---|---|
| `-data` | プログラムと同じ場所の `traffic66-data` | データディレクトリ |
| `-addr` | `:8066` | Web UI。`127.0.0.1:8066` でこのマシンからのみ |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | UDP コレクター。空にすると無効 |
| `-retention-days` | `7` | フロー明細の保存日数。集計は 180 日保存 |
| `-min-free` | `auto` | データディスクに残す空き容量。下回ると最も古いフロー明細ファイルを早めに削除します（集計は残ります）。`0` で無効 |
| `-memory` | `0.10` | データベースのキャッシュに使うメモリの割合 |
| `-sampling-wait` | `5m` | レコードがサンプリングレートを待つ時間 |
| `-capture` | | ローカルインターフェース（複数指定可） |
| `-no-dns` | | 逆引きを行わない |

データディレクトリには `raw/`（明細、1 時間ごとに 1 ファイル）、`traffic66.duckdb`（集計とカウンター）、`password`、`inventory.txt`、`license.json`、ロゴ、データベースが入っています。バックアップは `traffic66 backup`、復元は `traffic66 restore` を使います（§12 参照）。アップグレードはプログラムファイルを置き換えます。**データ削除** は 7〜120 日より古いデータ、またはすべてのデータを削除します。削除されるのはフローデータだけで、請求の数値と上流コストのサンプルは残ります。

<a id="device-locations"></a>

### 機器の設置場所

機器一覧ページのタブの 1 つです。フローがどこから来るかを示します：フローを送る各機器の部屋とラック、各ポートの接続先の通信事業者と回線 ID。機器とポートはフローから自動的に現れます。「編集」をクリックすると、機器の部屋とラック、各ポートの事業者と回線を 1 つのフォームで入力できます。入力は一度だけで、名前と一緒に `inventory.txt` に保存されます（`device 192.0.2.1 Core router room=Room_1 rack=A03`、`iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`。空白は `_` と書きます）。これを使って何かを照会することはありません。サインインした全員が見られ、管理者が編集します。

<a id="licence"></a>

### ライセンス

2 つの標準ライセンスのもとでのソースアベイラブルです（[LICENSING.md](../LICENSING.md)）。非商用の利用（個人、学校、慈善団体、研究機関、政府機関）には [PolyForm Noncommercial License 1.0.0](../LICENSE.md)、企業による 32 日未満の評価には [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md) が適用されます。企業の本番利用を含むそれ以外の利用には商用ライセンスが必要です。機能が止まることは一切ありません。各ページの下部に インストール番号が表示されるので、それを作者に送り、返ってきた `license.json` をデータディレクトリに置いてください。連絡先：<route66traffic66@gmail.com>。

管理者は画面から導入することもできます。**設定 → 登録と購入** で `license.json` の内容を貼り付けるかファイルを選び、**導入** を押します。書き込む前に確認され、受け付けられない場合は理由が表示されます。

<a id="11-security-troubleshooting"></a>

**エディション。** Standard は評価版の透かしを消し、本番利用を正式に許諾します。アカウントは 10 件まで使えます。Enterprise は検知、トラフィック統計、インターフェース照合、資産台帳のページ、読み取り専用アカウント、埋め込みグラフ、独自ロゴ、syslog 送信、LDAP / AD サインインを加えます。MSP はさらにホワイトラベルを加えます。ローカルの Web アカウントは、未登録で 3 件、Standard 版で 10 件、Enterprise 版と MSP 版は無制限です。読み取り専用アカウントと LDAP / AD サインインは数えません。

**ホワイトラベル。** ライセンスに含まれている場合（MSP、またはほかのライセンスへの追加）、管理者は **登録と購入 → ホワイトラベル** で顧客の製品名とヘルプのアドレスを設定できます。管理者以外には traffic66 の代わりにその名前が表示され（ページ、ブラウザーのタイトル、埋め込みグラフ、エクスポートしたファイル名）、バージョン、ライセンス、このマニュアルは表示されません。プログラム名、オプション、ファイル、ログ、メトリクス名は変わりません。

## 11. セキュリティとトラブルシューティング

リバースプロキシの後ろに置く場合は[リバースプロキシ](#reverse-proxy)を参照してください。

新規インストールは、自分で作った自己署名証明書を使い HTTPS で Web UI を提供します。既存のインストールはアップグレードしても今のスキームのままです。いずれの場合も、登録の有無にかかわらず、どのインストールでも自分で HTTPS を提供できます：

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls` は、このマシンが応答するすべての名前に対する証明書を作り、再起動しても変わらないようデータディレクトリに保存し、期限の 1 か月前に入れ替え、起動時に SHA-256 フィンガープリントを表示します。このような証明書は誰も信頼していないため、ブラウザーは一度警告します。フィンガープリントを確認するか、`https://<host>:8066/tls.crt` をダウンロードして信頼する証明書に加えてください。鍵は、意味のある環境では所有者だけが読めるように書き込まれます。Windows ではデータディレクトリと同じく非公開で、これは隣のパスワードファイルを守っている仕組みでもあります。証明書をプロキシ側で持ちたい場合は、前段にプロキシを置いても構いません。Web UI をこのマシンだけ（`-addr 127.0.0.1:8066`）にして `caddy reverse-proxy --from traffic66.example.com --to 127.0.0.1:8066` の後ろに置くか、SSH トンネル経由でアクセスします。避けるべきなのは、すべてのインターフェースでの平文 HTTP です。パスワードとセッション Cookie が平文でネットワークを流れます。UDP ポートは自分の機器からだけ許可してください。SNMP コミュニティは平文で保存されるため、読み取り専用のものを使ってください。

HTTPS はページからも有効にできます：**設定 → SSL 証明書**。自己署名証明書（このマシンで作成、1 年有効、自動更新）とアップロードした証明書は、どのインストールでも無料です。自動の Let's Encrypt 証明書は登録機能です。同じポートで HTTP と HTTPS の両方に応答し、HTTP を HTTPS へリダイレクトできます。自動証明書には、このサーバーへインターネットから到達できる必要があります。ドメインがこのサーバーを指し、80 番と 443 番ポートが届くこと（NAT の内側ならポート転送）。できない場合、認証局はドメインを確認できないので、自己署名かアップロードの証明書を使ってください。ページで HTTPS を切ると、保存された証明書と鍵は削除されます。`-tls` フラグが与えられた場合はそちらが優先され、ページは使用中の証明書を表示するだけです。 新規インストールは自己署名証明書でHTTPSが最初から有効です。平文HTTPへは設定 → SSL 証明書で切り替えるか、`-http` で起動してその回だけ平文に固定できます。既存インストールはアップグレードしても現在の方式のままです。

| 症状 | 対処 |
|---|---|
| "waiting for the sampling rate" | サンプラーオプションをエクスポートするか、device 行に `unsampled` を付ける |
| カウンターより小さい | サンプリングされていないインターフェース、ロス、またはアクティブタイムアウトが 60 秒超 |
| カウンターより大きい | 同じトラフィックを 2 つのインターフェースまたは 2 台の機器でサンプリングしている |
| パスワードを忘れた | traffic66 のマシンで `traffic66 passwd` |
| `Conflicting lock is held` | 別の traffic66 がこのデータディレクトリを使っている |
| `address already in use` | `-addr` または `-listen` で別のポートを指定 |
| Windows："Windows によって PC が保護されました" | **詳細情報** → **実行** |

ソースからのビルド：Go 1.26 と C コンパイラーを用意し、`CGO_ENABLED=1 go build ./cmd/traffic66` を実行します。

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. インストール、アップグレード、リバースプロキシ、監視

ダウンロードの確認、データを失わないアップグレード、nginx・Caddy・Traefik の後ろへの配置、Prometheus での監視の方法です。

<a id="verify-a-download"></a>

### ダウンロードの確認

各リリースには `SHA256SUMS` ファイル、含まれるソフトウェアの一覧（`traffic66-sbom.cdx.json`、CycloneDX 形式）、GitHub Actions によるビルド来歴の証明が付いています。証明は、アーカイブがこのリポジトリのソースからビルドされたことを示します。ダウンロードしたフォルダーで次を実行します：

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows（PowerShell）：`Get-FileHash traffic66-windows-amd64.zip` がハッシュを表示します。`SHA256SUMS` のそのファイルの行と一致する必要があります。`gh attestation verify` には GitHub CLI が必要で、任意です。

<a id="upgrade-and-roll-back"></a>

### アップグレードとロールバック

traffic66 を止め、データディレクトリをバックアップし、プログラムファイルを入れ替えて再び起動します。Linux サービスの場合：

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**バックアップ。** traffic66 を止めた状態で `traffic66 backup` を実行すると、データディレクトリを全ファイルの SHA-256 付きの 1 つの `.tar.gz` に書き出し、保存する前に読み戻して確かめます。`-no-raw` はサイズの大半を占めるフロー明細を除きます。集計、つまり過去の合計と請求の数字はデータベースに残ります。`traffic66 restore -check FILE` はいつでもスナップショットを検査します。`traffic66 restore FILE` は、既定のデータディレクトリが空のときにそこへ復元します（独自のディレクトリのときだけ `-data DIR` を付けます）。`-force` を付けると中身のあるディレクトリは脇へ移され、削除はされません。スナップショットは別のディスクか別のマシンに置いてください。

**稼働中の S3 へのバックアップ。** `-s3-bucket` を指定すると、traffic66 は止まらずに Amazon S3、または `-s3-endpoint` で S3 互換ストレージ（セルフホストの多くは `-s3-path-style` も必要）へ自分をバックアップします。収集を続けたままデータベースをある瞬間の状態でコピーし、そのコピーを小さなファイル（ユーザー、ライセンス、請求、証明書）と一緒に 1 つの `.tar.gz` として送ります。フローファイルは 1 回だけ送られ、後のバックアップはストレージにすでにあるファイルを送り直さずに名前で示すため、初回の後はデータベースとその後に確定した時間の分だけを送ります。データベースのコピーには、バックアップの間、ディスク保護が空けておく領域（`-min-free`）に加えてデータベースとほぼ同じ大きさの空き領域がデータディスクに要ります。その空きがなければバックアップは始まりません。バックアップの間隔はバケット内の最新のものから数えるので、再起動で先延ばしになることはありません。起動そのものではバックアップを取らないので、期限を過ぎたものは起動から `-s3-every` だけ待ちます。失敗したものは 30 分後に再試行されます。インストールごとに専用のフォルダー（`-s3-prefix`）が必要で、最新のバックアップが別のインストールのものであるフォルダーへのバックアップは拒否されます。認証情報は `AWS_ACCESS_KEY_ID` と `AWS_SECRET_ACCESS_KEY`（一時的なものは `AWS_SESSION_TOKEN` も）から取ります。既定では 1 日 1 回バックアップを取り、最新の 30 個を残します。`-s3-every` で間隔を変え（`0` で取らない）、`-s3-keep N` で最新の N 個を残します（`0` ですべて残す）。それより古いものは削除し、残すバックアップのどれも必要としないオブジェクトも一緒に消します。アーカイブディレクトリのフローファイルは、`-s3-archive` を指定したときだけ送ります。復元するとデータディレクトリの `archive` フォルダーに置かれ、traffic66 はそこから読みます。バックアップにはデータディレクトリの中身が暗号化されずに入ります。パスワードハッシュ、ライセンス、通知の SMTP パスワードと Webhook、HTTPS 証明書の秘密鍵も含まれます。このインストールだけが読めるバケットを、保存時の暗号化つきで、`https://` のエンドポイントで使ってください（別のマシンの平文 `http://` エンドポイントの場合、起動時と `traffic66 restore` で、バックアップが暗号化されずにネットワークを流れると警告します）。`-s3-sse AES256` はストレージが管理する鍵で、`-s3-sse aws:kms` は KMS の鍵（`-s3-sse-kms-key`、またはアカウントの既定）で、各バックアップをストレージ側で暗号化させます。指定しなければバケットの既定が適用され、Amazon S3 では AES256 です。セルフホストのストレージは、暗号化を設定していなければこれらを拒否します。`TRAFFIC66_S3_PASSPHRASE` を設定すると、traffic66 は各バックアップをこのマシン上で暗号化してから送ります（AES-256-GCM、鍵はパスフレーズから作ります）。ストレージには読める内容が残らず、読めるのはバックアップのファイル一覧だけです。フォルダーに暗号化されたバックアップがあると、パスフレーズなし、または別のパスフレーズでのバックアップは拒否され、`traffic66 restore` にも同じ変数が必要です。パスフレーズはこのマシン以外の場所に保管してください。失うとバックアップを復元できません。暗号化を有効にすると、各フローファイルが暗号化されてもう一度送られます。`traffic66 restore -s3-bucket BUCKET -s3-list` はバックアップを一覧表示し、`traffic66 restore -s3-bucket BUCKET` は最新のもの（別のものは `-s3-backup NAME`）を空のデータディレクトリへ復元します。何かを所定の場所に置く前に、すべてのファイルを SHA-256 で確かめます。

元に戻すには、traffic66 を止め、古いプログラムに戻してバックアップを復元します。新しい形式で書かれたデータを推測で読むことはありません。書いたバージョンを示すメッセージを出して止まります。別の `-data` ディレクトリで起動するか、新しいバージョンに戻してください。起動のたびに、データが最後に別のバージョンで書かれた時刻をログに記録します。

停電や `kill -9` の後は、次の起動時に直近数時間の集計をフロー明細から作り直すため、24 時間以上の表示は何も失わず、そのことをログに記録します。

<a id="reverse-proxy"></a>

### リバースプロキシ

traffic66 は、traffic66 から見えるアドレスと合わないアドレスのページからのサインインや変更を拒否します。ほかの Web サイトがあなたになりすまして操作できないようにするためです。リバースプロキシの後ろでは、ブラウザーのホスト名をプロキシに渡させるか（`Host`、`X-Forwarded-Host` または `Forwarded` ヘッダー）、traffic66 に公開アドレスを伝えてください：

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

既定のポート（https は `:443`、http は `:80`）は書いても省いても構いません。traffic66 はホスト名のルートに置く必要があり、`/traffic66/` のようなパスの下には置けません。この理由で要求が拒否されたときは、サインインページやほかのページが「パスワードが違います」ではなくその旨を表示します。Web UI はこのマシンだけ（`-addr 127.0.0.1:8066`）にして、プロキシ経由でしか届かないようにしてください。

失敗したサインインはアカウントごと、クライアントのアドレスごとに数えます。1 分間に 5 回失敗すると、そのアドレスからのそのアカウントだけが 1 分間ロックされ、ほかのアカウントには影響しません。直接接続ならクライアントのアドレスは接続元のアドレスです。プロキシの後ろではすべての接続がプロキシ自身から来るため、`-trusted-proxies` でプロキシを指定し、プロキシに `X-Forwarded-For` を渡させてください。traffic66 はこのヘッダーを末尾から読みます。各プロキシは自分に届いた接続元のアドレスを末尾に足すので、指定したプロキシのどれでもない最後のアドレスがクライアントです。クライアントが自分でヘッダーに書いたアドレスは信用しません：

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

単一のアドレスも CIDR 範囲も、カンマ区切りで使えます（`-trusted-proxies 127.0.0.1,10.0.0.0/8`）。指定しないと traffic66 はプロキシの後ろのユーザーを区別できず、プロキシの後ろのどこからでも 1 つのアカウントへの失敗がプロキシのアドレスの分として合算され、読み取り専用アカウントのレート制限は後ろにいる全員で共有されます。指定するのは自分が管理しているプロキシだけにしてください。信頼した相手からのヘッダーは確認せずに信用するため、本当はあなたのプロキシでない相手は好きなクライアントアドレスを名乗れてしまいます。ほかの相手からのヘッダーは無視されます。既定で無効なのはこのためです。

スキームも同じように渡されます。HTTPS を終端して平文の HTTP で転送するプロキシは、`X-Forwarded-Proto: https` でそれを伝えます。すると traffic66 はセッション Cookie に Secure を付け、証明書が信頼されたものなら HSTS を送り、厳格 HTTPS（設定 → SSL 証明書）が有効でも要求を通します。このヘッダーを信用するのは、同じマシンのプロキシ（`127.0.0.1` のようなループバックアドレス）と `-trusted-proxies` で指定したものからだけで、ほかの相手からは信用しません。`X-Forwarded-Host` と `Forwarded` も同じプロキシからだけ信用し、複数の値を並べたヘッダーでは最後の値を使います。それが traffic66 の直前のプロキシが足した値だからです。したがって別のマシンのプロキシはそこで指定します。

**nginx**（既定の `proxy_set_header Host $proxy_host;` は内部アドレスを送るので、設定してください）：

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

**Caddy** はホスト名を自動で渡し、その証明書も取得します：

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** はホスト名を自動で渡します（`passHostHeader` は既定で有効）。file プロバイダー用の動的設定：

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

### 監視

`/metrics` は traffic66 自身の状態を Prometheus 形式で提供します：受信・拒否・破棄したレコード数、収集ポートごとのデータグラム数、書き込みエラー、ディスク使用量。Web UI の他の部分と同じくサインインが必要です。Prometheus 専用のユーザー（`traffic66 passwd -user prometheus`）を作り、そのパスワードを設定してください：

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

### コマンドラインのヘルプ

`traffic66 help` はコマンドを一覧表示し、`traffic66 help <command>` または `traffic66 <command> -h` はコマンドのオプションを例とともに表示します。

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
