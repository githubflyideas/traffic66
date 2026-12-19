[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | **日本語** | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — NetFlow・sFlow・IPFIX コレクター兼トラフィックアナライザー

**▶ [オンラインデモ（読み取り専用、サンプルデータ）](https://githubflyideas.github.io/traffic66/demo/)**

sFlow・NetFlow・IPFIX のフロー分析を 1 つのプログラムで行います。誰が帯域を使っているか、トラフィックがどこへ流れているか、その数値が機器自身のインターフェースカウンターと一致しているかを、Web UI とターミナル UI で表示します。

トラフィックデータは自社のサーバーから出ません。テレメトリはなく、どこにもアップロードしません。

プログラムは1つだけ。他に何もインストールしません。データベースサーバーも Docker も不要で、小さなマシンで動きます。x86-64 版は古い仮想マシンを含め、どの 64 ビット x86 CPU でも動きます。リリース前に、エミュレートしたベースライン CPU で毎回確認しています。

Web UI とターミナル UI は16言語。

- **トラフィック通知（Enterprise、MSP）**：最も混雑している単一アドレスが急増・急減したときに、メールと Webhook（JSON、WeCom、DingTalk、Feishu、Slack）を送ります。
- **定期レポート（Enterprise、MSP）**：前日・前週・前月のレポートを、選んだ時刻にメールで送ります。
- **S3 バックアップ**：稼働を止めずに Amazon S3 や S3 互換ストレージへバックアップします。パスフレーズを設定すると、バックアップはこのマシンを離れる前に暗号化されます。

## クイックスタート

1. お使いのシステム用のアーカイブをダウンロード： [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 展開してプログラムを実行：

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows：`traffic66-windows-amd64.zip` を展開し `traffic66.exe` を実行（ダブルクリックで可）。

macOS：先にそのフォルダで `xattr -dr com.apple.quarantine .` を実行。

アーカイブと同じフォルダに `SHA256SUMS` をダウンロードして確認：`sha256sum -c SHA256SUMS --ignore-missing`。アップグレード、ロールバック、リバースプロキシは[マニュアル](MANUAL.ja.md#12-install-upgrade-reverse-proxy-monitoring)を参照。

その後：

- Web UI：`https://<サーバーIP>:8066`。すべてのネットワークインターフェースで待ち受けます。
- サインイン：ユーザー `admin`、パスワード `traffic66`。初回サインイン時に新しいパスワードを設定します。
- 機器の送信先をサーバー IP に：sFlow UDP 6343、NetFlow v5/v9 UDP 2055、IPFIX UDP 4739（全インターフェース。どのポートも全プロトコルを受信）。
- 起動直後にデータがないのは正常です。少し待ってください：機器は最初のパケットから数秒で **設定** に表示され、グラフは約 1 分遅れます。NetFlow v9/IPFIX はまず機器のテンプレートが必要です。サンプリングレートを未通知の機器のレコードは最長 5 分（`-sampling-wait`）保持され、その後 1:1 として数えます。
- 動作要件：追加インストール不要。Web UI をインターネットに直接公開しないでください。社内ネットワーク内か、HTTPS のリバースプロキシの背後で使ってください。 HTTPS はページからも有効にできます（設定 → SSL 証明書）。自己署名とアップロードの証明書は無料です。自動の Let's Encrypt 証明書は登録機能で、ドメインがこのサーバーを指し、80 番と 443 番ポートが届く必要があります。 新規インストールは自己署名証明書でHTTPSが最初から有効です。平文HTTPへは設定 → SSL 証明書で切り替えるか、`-http` で起動してその回だけ平文に固定できます。既存インストールはアップグレードしても現在の方式のままです。 ブラウザは自己署名証明書の警告を表示します。そのまま続行してください。

## デバイスをここに向ける

192.168.1.10 を traffic66 が動くマシンのアドレスに置き換えてください。ギガビット回線ではサンプリング 1:1000 がよい出発点です。小さな回線やファイアウォールでは、デバイスが許せばサンプリングなしで送ってください。各ベンダーのドキュメントにある設定例です。ファームウェアのバージョンと照合してください。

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

**pfSense**：softflowd パッケージを入れ、**Services > softflowd** でインターフェース、ホスト 192.168.1.10、ポート 2055、バージョン 9 を選びます。pfSense Plus には **Firewall > Packet Flow Data (pflow)** もあります。

**OPNsense**：**Reporting > NetFlow** でインターフェース、バージョン 9、宛先 192.168.1.10:2055 を選び、Apply を押します。

## よく使うコマンド

通常の利用にパラメータは不要です。`./traffic66` を実行するだけです。以下のオプションは特別な場合だけに使います。

- `./traffic66`  
  上記の既定値で起動。

- `./traffic66 -addr :9000`  
  Web UI を 8066 ではなく 9000 番ポートで。

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  コレクタのポートを変更（ここでは NetFlow を 9995 に）。

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  全インターフェースではなく 1 つの IP アドレスだけで待ち受け。

- `./traffic66 -data /var/lib/traffic66`  
  データを別のディレクトリに保存（既定はプログラム横の `traffic66-data`）。
- `./traffic66 -min-free auto`  
  データディスクの空き容量を確保。古いフロー詳細から先に削除され、集計は残ります（`0` で無効）。

- `./traffic66 passwd`  
  admin のパスワードを設定・リセット（`-data` を使う場合は `-data DIR` を付ける）。

- `traffic66.exe interfaces`  
  Windows：ネットワークカードの一覧（名前と番号）。

- `traffic66.exe -capture Wi-Fi`  
  Windows：この PC のそのカードの通信を解析（名前か番号）。Npcap（npcap.com）が必要。

- `./traffic66 interfaces`  
  Linux・macOS：ネットワークカードの一覧。

- `sudo ./traffic66 -capture eth0`  
  Linux：このマシンの eth0 の通信を解析（macOS は `-capture en0`）。

- `./traffic66 tui`  
  traffic66 のマシンでターミナル UI。

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  リモートの traffic66 にターミナル UI で接続。

- `./traffic66 demo`  
  模擬機器で試す。初回起動ではまず 1 日分と先週の同じ曜日の模擬履歴を作り（数秒、遅いディスクではもっと）、終わってから Web UI を開きます。

- `./traffic66 backup`  
  データディレクトリのバックアップ（traffic66 を停止してから。チェック付きスナップショット）。

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  稼働中に S3 へバックアップ（詳細はマニュアル。`TRAFFIC66_S3_PASSPHRASE` で暗号化）。

- `./traffic66 restore ファイル`  
  スナップショットから復元（`-check ファイル` は検査のみ）。 データディレクトリを変更している場合だけ `-data ディレクトリ` を付けてください。

## スクリーンショット

<img src="images/overview.png" alt="概要" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="請求" width="100%">

<img src="images/geo.png" alt="地域とネットワーク" width="49%"> <img src="images/interfaces.png" alt="インターフェース照合" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="フローパス" width="49%"> <img src="images/findings.png" alt="検出" width="49%">

## 完全なマニュアル

Web UI のメニューの **ヘルプ**、GitHub では： [MANUAL.ja.md](MANUAL.ja.md)

16 言語に対応。非商用の利用は無料。企業は 32 日未満の評価が無料で、その後は商用ライセンスが必要です（[ライセンス](../LICENSING.md)）。

- **無料**：非商用の利用（個人、学校、慈善団体、研究機関、政府機関）と、企業による 32 日未満の評価は無料。それ以外の利用には商用ライセンスが必要です。詳細は [LICENSING.md](../LICENSING.md)。

| | 無料版 | Standard | Enterprise | MSP |
|---|---|---|---|---|
| フロー収集、概要、TOP、トラフィック詳細、フローレコード、フロー経路、地域とネットワーク、脅威インテリジェンス、オフライン pcap | ✓ | ✓ | ✓ | ✓ |
| 稼働中の S3 へのバックアップ（任意：このマシンを離れる前に暗号化） | ✓ | ✓ | ✓ | ✓ |
| アカウント数 | 3 | 10 | 無制限 | 無制限 |
| レポートとページ | 「traffic66 未登録版」の透かし | 透かしなし | 透かしなし | 透かしなし |
| 企業の本番利用 | – (評価のみ（32 日未満）) | ✓ | ✓ | ✓ |
| 検知、請求（製品ライン、課金プール、IPグループ、単一IP別、金額付き95パーセンタイル・総量課金、エクスポート、月次明細）、インターフェース照合、資産台帳 | – | – | ✓ | ✓ |
| 顧客請求（顧客、契約、確定済み請求書）と上流コスト（仕入先、回線、コスト契約、粗利、仕入先明細） | – | – | ✓ | ✓ |
| 読み取り専用アカウント、埋め込みグラフ、独自ロゴ | – | – | ✓ | ✓ |
| LDAP / Active Directory サインイン、SIEM への syslog 送信 | – | – | ✓ | ✓ |
| メールと Webhook のトラフィック通知、定期レポートのメール送信 | – | – | ✓ | ✓ |
| ホワイトラベル（自社の製品名） | – | – | – | ✓ |
| 価格 | 無料 | お問い合わせ | お問い合わせ | お問い合わせ |

サブスクリプションと買い切りのライセンスがあります。購入は、各ページの下部に表示されるインストール番号を route66traffic66@gmail.com へお送りください。
