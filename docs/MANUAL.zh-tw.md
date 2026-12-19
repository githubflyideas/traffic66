[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | **繁體中文**

# traffic66 — NetFlow、sFlow 和 IPFIX 採集器與流量分析器

一個程式搞定 sFlow、NetFlow 和 IPFIX 流量分析：誰在佔用頻寬、流量去了哪裡、統計結果與裝置自身的介面計數器是否對得上，在 Web 介面和終端機介面中呈現。

可自架的 ntopng、ElastiFlow、pmacct 加 Grafana，或 PRTG 和 SolarWinds NTA 流量分析模組的替代方案，用於網路監控（network monitoring）、頻寬監控（bandwidth monitoring）、流量大戶排行（top talkers）、DDoS 與掃描偵測以及 pcap 分析，無需 Elasticsearch、Kafka 或單獨的資料庫。

- Windows、Linux、macOS 都只有一個執行檔；無需安裝資料庫，可離線使用。
- 流量資料只留在你自己的伺服器上：沒有遙測，不向我們或任何雲端服務傳送資料。traffic66 只連線你自己設定的地方（DNS 解析伺服器、用 SNMP 讀取的裝置、syslog 或 LDAP 伺服器），或在你點選更新時下載地理資料庫。
- 任意 UDP 連接埠均可接收 sFlow v5、NetFlow v5/v9 和 IPFIX，也可在本機網路卡上直接擷取封包。
- 用介面計數器（sFlow 或 SNMP）驗證自己的統計結果，並說明對不上的原因。
- 找出掃描、暴力破解、橫向移動、異常上傳、泛洪和威脅情資流量，取樣資料同樣適用。
- `traffic66 capture.pcap` 直接分析封包擷取檔案，無需任何設定。
- 支援 16 種語言。非商業使用免費；公司可免費評估不超過 32 天，之後需要商業授權（[授權](#licence)）。

![總覽：未處理的發現、依應用劃分的頻寬與昨天同一時間對比、主要用戶端和服務](images/overview.png)

<sub>所有截圖均來自 `traffic66 demo`，一個模擬的公司網路。</sub>

<a id="contents"></a>

## 目錄

1. [快速開始](#1-quick-start)
2. [範例](#2-examples)
3. [使用者與密碼](#3-users-and-passwords)
4. [在裝置上設定流匯出](#4-send-flows-from-your-devices)
5. [確認流資料已到達](#5-check-that-flows-arrive)
6. [介面與計數器](#6-interfaces-and-counters)
7. [名稱、國家/地區與威脅情資清單](#7-names-countries-and-threat-lists)
8. [使用 Web 介面](#8-using-the-web-ui)
9. [離線 pcap、終端機介面、本機擷取](#9-offline-pcap-terminal-ui-local-capture)
10. [選項與資料](#10-options-and-data)
11. [安全與故障排除](#11-security-troubleshooting)
12. [安裝、升級、反向代理、監控](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. 快速開始

1. 從這裡下載對應系統的壓縮檔： [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 解壓縮後執行程式：

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows：解壓縮 `traffic66-windows-amd64.zip`，執行 `traffic66.exe`。雙擊啟動時，它在通知區域的圖示後面執行：瀏覽器會開啟 Web 介面，日誌寫入資料目錄裡的 `traffic66.log`，圖示選單裡的**結束**會乾淨地停止它。從終端機啟動時，它在該終端機中執行，按 Ctrl+C 停止。

macOS：先在該目錄執行 `xattr -dr com.apple.quarantine .`。

然後：

- Web 介面：`http://<伺服器IP>:8066`，監聽所有網路卡。
- 登入：使用者 `admin`，密碼 `traffic66`。首次登入必須設定新密碼。
- 把裝置的流量匯出指向伺服器 IP：sFlow UDP 6343，NetFlow v5/v9 UDP 2055，IPFIX UDP 4739（監聽所有網路卡；每個連接埠都接收所有通訊協定）。
- **Linux 選用：** 不改系統設定也能直接用。以後如果 `netstat -su` 顯示接收緩衝錯誤在漲，再考慮調大 `net.core.rmem_max`；命令見下面 Linux 服務範例。

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. 範例

<a id="command-cheat-sheet"></a>

### 命令速查

| 用途 | 命令 |
|---|---|
| 採集 sFlow 6343、NetFlow v5/v9 2055、IPFIX 4739（預設） | `./traffic66` |
| 只收 sFlow，UDP 6343 | `./traffic66 -listen sflow=:6343` |
| 只收 NetFlow v5/v9（2055）和 IPFIX（4739） | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| 換 UDP 連接埠 | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| 採集器只綁定一個 IP | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Web 介面綁定指定 IP 和連接埠 | `./traffic66 -addr 10.0.0.5:8080` |
| Web 介面只允許本機存取 | `./traffic66 -addr 127.0.0.1:8066` |
| Web 介面用 HTTPS | 新安裝預設開啟；`./traffic66 -tls` 強制開啟 |
| Web 介面用明文 HTTP | `./traffic66 -http` |
| 資料目錄 | `./traffic66 -data /var/lib/traffic66` |
| 流明細保留 7 天 | `./traffic66 -retention-days 7` |
| 記憶體：資料庫用 20% 記憶體 | `./traffic66 -memory 0.20` |
| 列出可擷取封包的網路卡 | `./traffic66 interfaces` |
| 擷取本機網路卡（Linux） | `sudo ./traffic66 -capture eth0 -listen ""` |
| 擷取本機網路卡（macOS） | `sudo ./traffic66 -capture en0 -listen ""` |
| 擷取本機網路卡（Windows，需要 Npcap） | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| 設定或重設 admin 密碼（用了 -data 就加上） | `./traffic66 passwd` |
| 設定隨機 admin 密碼並印出 | `./traffic66 passwd -generate` |
| 新增使用者或修改其密碼 | `./traffic66 passwd -user alice` |
| 列出使用者 | `./traffic66 passwd -list` |
| 只對本次執行生效的密碼（指令稿、容器） | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| 在 traffic66 機器上開啟終端機介面 | `./traffic66 tui` |
| 終端機介面連線遠端伺服器 | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| 終端機介面語言 | `./traffic66 tui -lang ja` |
| 分析封包擷取檔案 | `./traffic66 capture.pcap` |
| 向採集器傳送測試流量 | `./traffic66 simulate -to 192.0.2.50` |
| 用模擬裝置執行展示 | `./traffic66 demo` |
| 全部選項 | `./traffic66 serve -h` |

Web 介面語言：在選單底部切換（沒有命令列參數）。更多：`traffic66 serve -h`。

<a id="device-configuration"></a>

### 裝置設定

`192.0.2.50` 為 traffic66，`192.0.2.1` 為裝置；逾時和取樣率見[第 4 節](#4-send-flows-from-your-devices)。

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

### 開放防火牆

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

採集器連接埠只對向本伺服器匯出資料的設備開放。

採集器保留的狀態量是有上限的。所有 NetFlow 與 IPFIX 匯出器合計最多保留 100,000 個範本、1,048,576 個範本欄位，以及 32 MB 等待範本的資料集，另外最多保留 250,000 筆等待取樣率的記錄；單一匯出器工作階段最多保留 512 個範本，單一來源位址最多可開啟 256 個觀測域。該表可容納 10,000 個匯出器（sFlow 代理程式：10,000 個，單一來源位址最多 1,024 個）。表滿時，尚未送來任何記錄的匯出器會把位置讓給新的匯出器，靜默超過 10 分鐘的匯出器也是如此。持續送來記錄的匯出器保留其位置。

### Web 介面只在本機，透過 SSH 存取

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### 以服務方式執行：Linux（systemd）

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

接收緩衝的建議（見[快速開始](#1-quick-start)）在這裡同樣適用——不調的話，負載高時核心可能丟棄流資料包：

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # 應輸出 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### 以服務方式執行：Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66 以 Windows 服務執行：`Stop-Service traffic66` 和 Windows 關機都會讓它平穩停止，記錄寫到資料目錄的 `traffic66.log`。以前依排程工作設定的安裝照樣能用，但停止工作會立即結束程式；要換成服務，先 `Unregister-ScheduledTask -TaskName traffic66`，再執行上面幾行。

### 以服務方式執行：macOS

解壓縮到 `/usr/local/traffic66`，去掉隔離標記，執行 `traffic66 passwd -data "/Library/Application Support/traffic66"`，再用 LaunchDaemon 啟動：`ProgramArguments` 為程式、`-data` 和該目錄，並設定 `RunAtLoad` 和 `KeepAlive`。

<a id="3-users-and-passwords"></a>

## 3. 使用者與密碼

新安裝的 traffic66 用 `admin` / `traffic66` 登入，首次登入會先要求設定新密碼，之後才顯示其他內容（展示模式保持 `traffic66`）。此後在選單底部的 **帳戶** 中修改自己的密碼；管理員（`admin`）還可以在那裡新增和刪除使用者，並重設他們的密碼。也可以用 LDAP / Active Directory 帳號登入（[見下文](#用-ldap--active-directory-登入)）。

使用者以加鹽雜湊的形式儲存在資料目錄下的 `password` 檔案中。同樣的操作也可以在 traffic66 主機上用一條命令完成（如果 traffic66 執行時使用了 `-data …`，命令中也要加上）：

| 操作 | 命令 |
|---|---|
| 修改 `admin` 的密碼 | `traffic66 passwd` |
| 新增 `alice`，或修改她的密碼 | `traffic66 passwd -user alice` |
| 刪除 `alice` | `traffic66 passwd -user alice -delete` |
| 列出使用者 | `traffic66 passwd -list` |

變更立即生效。除管理使用者外，所有使用者權限相同。用於指令稿和容器時，`TRAFFIC66_PASSWORD=…`（或 `-password`）使本次執行只接受 `-user` 及該密碼；密碼檔案裡的帳號保留但不使用，網頁和 `/api/users` 也不能管理使用者和密碼（回傳 `409 accounts_fixed`）。同一位址在一分鐘內輸錯五次密碼，會被封鎖一分鐘。

`-password` 選項也能做到同樣的事，但已棄用：命令列上的密碼在行程列表中看得到，請改用 `TRAFFIC66_PASSWORD` 或密碼檔案。`traffic66 tui -password` 亦然。

<a id="4-send-flows-from-your-devices"></a>

### 用 LDAP / Active Directory 登入

持有企業版或 MSP 版授權時，可以讓員工用公司目錄帳號登入。以 `admin` 身份在 **設定 → 第三方認證** 中設定，或在命令列指定：

```
# Active Directory
TRAFFIC66_LDAP_PASSWORD='…' traffic66 serve \
  -ldap ldaps://dc1.corp.example \
  -ldap-bind-dn "CN=svc-traffic66,OU=Service,DC=corp,DC=example" \
  -ldap-base "DC=corp,DC=example" \
  -ldap-group "CN=NetOps,OU=Groups,DC=corp,DC=example" \
  -ldap-admin-group "CN=NetOps-Admins,OU=Groups,DC=corp,DC=example"

# OpenLDAP：同上，加 -ldap-preset openldap
```

| 參數 | |
|---|---|
| `-ldap` | `ldaps://host`（連接埠 636），或 `ldap://host`（389，會用 StartTLS 加密） |
| `-ldap-bind-dn` | 能讀取使用者和群組的服務帳號；密碼來自 `-ldap-bind-password-file`、`-ldap-bind-password-cmd` 或 `TRAFFIC66_LDAP_PASSWORD` |
| `-ldap-base` | 查找使用者的位置 |
| `-ldap-group` | 群組成員可以登入；留空則使用者篩選器找到的人都可以 |
| `-ldap-admin-group` | 群組成員以管理員身份登入 |
| `-ldap-preset` | `ad`（預設）或 `openldap`：決定下面的篩選器 |
| `-ldap-user-filter`、`-ldap-group-filter`、`-ldap-name-attr` | 修改預設的篩選器 |
| `-ldap-ca` | 目錄伺服器憑證的 CA（PEM），系統內建的 CA 不包含它時使用 |
| `-ldap-insecure` | 允許不用 StartTLS 的 `ldap://`；此時密碼以明文經過網路 |

在頁面上儲存的設定存放在資料目錄的 `ldap.json` 中（含服務帳號密碼，只有執行 traffic66 的使用者能讀），此後優先於命令列參數。頁面上的 **測試** 會一步步執行登入（連線、服務帳號、查找使用者、密碼、群組），並顯示停在哪一步，不需要先儲存。

登入過程：服務帳號先找到與輸入名稱唯一相符的項目（AD 上是 `sAMAccountName` 或 `userPrincipalName`，OpenLDAP 上是 `uid`；AD 中已停用的帳號查不到），traffic66 用該項目綁定來驗證密碼，再檢查此人所在的群組。AD 的巢狀群組會被計入。名稱對到兩個項目、密碼為空，或不在任一群組中的人，都會被拒絕。

- 與本機帳號同名時，總是指本機帳號，不會去查目錄。`admin` 始終是本機帳號，目錄不可用時用它登入。
- 目錄使用者以目錄中的名稱登入，所以 `Alice` 和 `alice@corp.example` 是同一個人。
- 在目錄中被停用或移出群組的人，五分鐘內工作階段失效。目錄暫時連不上時，已登入的工作階段繼續有效，新登入會提示目錄不可用。
- 目錄管理員可以修改系統設定，但不能管理本機帳號和目錄設定，這些只由本機 `admin` 管理。
- 授權到期後目錄登入停止；本機帳號和其他功能照常運作。
- 程式使用的登入方式（API 權杖、Basic 認證）只適用於本機帳號。

## 4. 在裝置上設定流匯出

`192.0.2.50` 為 traffic66，`192.0.2.1` 為裝置。活動流逾時設為 60 秒，讓 NetFlow/IPFIX 裝置匯出取樣器選項，並在**每個介面上做入向取樣**（或只在邊界介面上）：這樣每個封包只計算一次。sFlow 取樣率：1 Gb/s 約 1:1000，10 Gb/s 用 1:4096，40/100 Gb/s 用 1:8192。

Cisco、華為、H3C、Juniper、Arista、MikroTik 和 softflowd 的設定：[範例 → 裝置設定](#device-configuration)。

<a id="5-check-that-flows-arrive"></a>

## 5. 確認流資料已到達

只要裝置傳來任何資料，幾秒內就會出現在 **設定** 中：通訊協定、取樣率、遺失、它所取樣的介面，以及狀態不是綠色時需要修正什麼。sFlow 的遺失分為途中遺失（如果 `netstat -su` 顯示緩衝區錯誤，請調大 `net.core.rmem_max`）和裝置自身丟棄的樣本。

剛啟動時稍等一下是正常的：圖表大約晚 1 分鐘；NetFlow v9/IPFIX 的資料要等裝置的範本到了才能解析；裝置還沒報告取樣率時，記錄最多暫存 5 分鐘（`-sampling-wait`），之後按 1:1 計入，並在這裡標出。

![設定：每台裝置的通訊協定、取樣、遺失以及需要修正的地方](images/sources.png)

某台裝置沒有出現？執行 `sudo tcpdump -ni any udp port 6343 or udp port 2055 or udp port 4739`：什麼都擷取不到，說明是路由、防火牆或裝置設定的問題；能擷取到封包但 **設定** 中沒有，說明是本機防火牆或 `-listen` 的問題。在另一台機器上執行 `traffic66 simulate -to 192.0.2.50`，可以用模擬裝置測試鏈路。

<a id="6-interfaces-and-counters"></a>

## 6. 介面與計數器

流統計是估算值（樣本數 × 取樣率）。**介面對帳** 將其與裝置的介面計數器（sFlow 計數器，或透過名稱中的 `snmp` 列使用 SNMP）比對，並說明差異的原因：有介面未取樣、同一流量被取樣兩次、途中遺失，或取樣率未知。每個介面有一張 bits/s 圖和一張 packets/s 圖，入向為綠色、出向為藍色，計數器以虛線顯示。

每一列上，**✎** 設定名稱和簡短標識（如 *uplink*），**☆** 把它設為預設介面（★），各頁面開啟時就看它。

只在部分介面上取樣的裝置，也會顯示這些流另一端的介面。這些 **對端介面** 列在最後，字級更小、呈灰色：它們只包含經過取樣介面的流量。取樣介面透過 sFlow 資料來源或 flowDirection 欄位（IPFIX 61）得知；沒有該欄位時，取承載裝置 90% 流量的介面。

![介面對帳：每個介面的流量，以及流量估算值與裝置計數器並列對比](images/interfaces.png)

traffic66 已經做了這些處理：使用裝置實際生效的取樣率，等待未知的取樣率，補償匯出遺失，把長流分攤到其持續的各分鐘，並為 NetFlow/IPFIX 按每封包加上 18 位元組乙太網路額外負荷（`-l2-overhead`）。

<a id="7-names-countries-and-threat-lists"></a>

## 7. 名稱、國家/地區與威脅情資清單

點選任意位址並選擇 **取個名字…**，或使用 **臺帳**。名稱儲存在資料目錄下的 `inventory.txt` 中：

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # 合併計費的產品線（企業版、MSP 版）
```

私網位址段始終視為自有網段。點選 **儲存** 後即生效，無需重新啟動。

國家/地區和網路（AS）開箱即用，使用 DB-IP 的免費 Lite 資料庫（[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)，"IP Geolocation by DB-IP"，[db-ip.com](https://db-ip.com)）；**設定** 可以更新它們，或換用 MaxMind GeoLite2、IPinfo Lite 或 IPtoASN 檔案。地圖輪廓：[Natural Earth](https://www.naturalearthdata.com)。

![地理與業者：世界地圖上按國家/地區顯示的外部流量](images/geo.png)

威脅名單在 **設定 → 情報來源** 中上傳：檔案或貼上的文字，每列一個位址、網段或 AS 號（`AS64500`），也可以是 CSV 匯出檔案，每列取第一個位址。名單上傳後立即對之後到達的流量生效，可以附帶備註和到期日期，到期後不再命中。traffic66 不會自動下載任何名單。同一頁的 **信任位址** 不會被任何名單命中，例如自有的掃描器或 DNS 伺服器。放在 `<data>/threats/<name>.txt` 的檔案也會在啟動時讀取。命中結果顯示在 **威脅情資** 中，並附帶對端的國家/地區和業者（AS）。**回溯檢索** 會用一份名單檢索最近 30 天的流記錄，上傳之前發生的通訊也能找到（企業版、MSP 版）。

![威脅情資：一台內部主機正在向威脅情資清單中的位址傳送資料](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. 使用 Web 介面

每個頁面上的每個值都可以點選：**只看它** / **排除它**（篩選條件對所有頁面生效）、**查看其流記錄**、**查看詳情**（關於一台主機或一個服務的頁面）、**取個名字…**、**於外部網站查詢**、**複製**。

| 頁面 | 顯示什麼 |
|---|---|
| 總覽 | 目前頻寬、所選時間範圍內的流量、活躍的內部和外部主機，以及流與裝置計數器的吻合度；依應用劃分的頻寬（合計、入站或出站），與昨天或上週對比；流量方向和通訊協定；主要用戶端和服務；發現；採集狀態 |
| TOP | 前 66 名工作階段，可按任意欄排序，或按應用、網路、網段、裝置、封裝、VLAN 分組；前 33 名通訊方 |
| 流量明細 | 環形圖：伺服器及其用戶端（或反過來），以及服務 |
| 流向 | 主機 → 應用 → 國家/地區，或用戶端 → 服務 → 伺服器，或按網段 |
| 介面對帳 | 每個介面隨時間的流量與其計數器對比；名稱、標識、預設介面 |
| 流記錄 | 單條流記錄，每 5 秒即時更新，或任意時間範圍 |
| 發現、威脅情資 | 需要處理的問題（[見下文](#findings)）；與清單中位址的流量 |
| 地理與業者 | 按國家/地區顯示的世界地圖，網路（AS）隨時間的變化 |
| 整合 | 把發現傳送到 syslog 採集器（[見下文](#sending-findings-to-a-collector)），以及供其他平台使用的連結；企業版和 MSP 版可用 |
| 設定 | 分頁：**設定**（裝置、取樣、遺失、SNMP、資料庫）、**臺帳**（名稱）、**帳戶**、**註冊與購買**（安裝編號、授權、Logo） |
| 離線 pcap 分析、資料清理 | 封包擷取檔案（[見下文](#9-offline-pcap-terminal-ui-local-capture)）；刪除舊資料 |

頁面上方有：**介面**（全部，或某一個取樣介面；此時流量類頁面只顯示經過它的流量）、時間範圍（15 分鐘、30 分鐘、1 小時、6 小時、12 小時、24 小時、7 天、30 天，或自訂；按鈕顯示為 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D：M 分鐘、H 小時、D 天、W 週）、自動重新整理（按時間範圍每 20 到 60 秒一次），以及精確指向目前檢視的 **複製連結**。語言和顏色主題（淺色、黑、青、橘、午夜藍；點按鈕切換到下一個）在選單頂部的 Logo 下面，同一處還顯示版本和註冊狀態。圖表在資料完整處結束：NetFlow/IPFIX 取決於裝置匯出的延遲（最多 2 分鐘）。超過 6 小時的時間範圍從整點開始；單個介面選 7 天或 30 天時讀取流明細，因此更慢，且最遠只能回溯到明細的保留期限。

![TOP：前 66 名工作階段，可按任意欄排序](images/topn.png)

![流量明細：以環形圖顯示伺服器及其用戶端、服務及其伺服器](images/traffic.png)

![單台主機的詳情：與它相關的發現、它的流量、在和誰通訊、服務、國家/地區和最新流記錄](images/detail.png)

![流向：哪台主機在存取哪個國家/地區的哪個應用](images/paths.png)

![中文介面的總覽](images/overview-zh.png)

<a id="findings"></a>

### 發現

每 5 分鐘檢查一次最近 10 分鐘的資料；持續一小時的行為是一條不斷增長的發現。

| 發現 | 意義 |
|---|---|
| 掃描、連接埠掃描 | 向許多主機的同一連接埠，或一台主機的許多連接埠傳送小探測封包 |
| 暴力破解 | 對登入服務的大量短連線 |
| 橫向移動 | 向此前從未提供過檔案共享或遠端管理的內部主機發起此類工作階段 |
| 異常上傳 | 10 分鐘內向新位址傳送 100 MB，且為回傳量的三倍 |
| 泛洪 | 每秒 20,000 個以上小封包傳往同一位址，達到其平時速率的十倍 |
| 威脅情資 | 與清單中位址的流量 |
| 國家/地區策略 | 與 **設定 → 情報來源** 中設定的國家/地區的通訊；來自該國家/地區的連線，在內網主機回應後才計入（企業版、MSP 版） |

來自內網的為高，來自網際網路的為低。**已處理** 關閉一條發現，**不是問題** 則永久關閉它。橫向移動和異常上傳需要一天的歷史資料。在 1:4096 取樣下，展示中的攻擊仍被完整發現；非常小規模的掃描可能被取樣掩蓋。

**流量限值（Enterprise、MSP）。** 在清單裡加 `watch` 列，產品線或單個位址越出限值時就會通知：`watch Shop min=20M drop=50% for=10m`、`watch 203.0.113.10 dir=in max=2G`。名稱是產品線或位址；`max`、`min` 是每秒位元數（可帶 k、M、G）；`surge`、`drop` 是比一週前同一時刻高出或低了多少百分比；`dir` 為 `in`、`out` 或 `total`（預設）；`for` 是限值要持續多少分鐘，5 到 60（預設 10）。每條被打破的限值是一條發現（下限和突降為高，上限和突增為中），像其他發現一樣送往採集器；恢復後再跟一條「已回到限值內」。完全沒有流量到達時不會報告。突增、突降與最近四週同一時刻的中位數比較（至少需要一個更早的週，且基線不低於 100 kbit/s）。發現會寫明流量是和誰之間的（增減最多的位址和連接埠）；限值被打破期間始終是同一條發現，流量離開限值並留出 10% 餘量後才關閉；「已回到限值內」會寫明持續了多久和峰值。「整合」頁的「流量上下限」標籤顯示每條規則的狀態，可依據最近 30 天給出建議值，並可在加入前用最近 7 天試跑（Test）。

**郵件和 Webhook 警報（Enterprise、MSP）。**「整合」頁的「流量警報」標籤會自動盯住流量最大的單一位址，只在其中某個位址流量突增或突降時發送郵件和 Webhook，別的都不發。被盯的位址是產品 VIP（`product` 列裡 `vip=` 的位址）中最近 7 天最忙的一小時達到門檻附近的那些（預設 3 Gbit/s）；每天重新挑選一次，按流量從大到小，最多 200 個。每個位址按突增、突降規則判斷：與最近四週同一時刻的中位數比較，所以白天忙、夜裡閒的位址只在平時高於門檻的時段被判斷。預設突增 100%、突降 50%、持續 10 分鐘，四個值都可以修改。每小時最多發送 30 封（可修改）；超出的警報會被計數，等這一小時有餘量時合成一封彙總發出。恢復時不發送訊息。某台裝置平時在這個時段有資料（一週前同一時段佔流量至少 1%）卻完全沒有送來記錄時，不報突降，免得把匯出中斷當成流量下跌。自己寫了 `watch` 列的位址交給那一列處理。郵件經你的 SMTP 伺服器發出（TLS、STARTTLS 或不加密，可帶登入）；Webhook 發送 JSON，或企業微信、釘釘、飛書、Slack 的文字訊息（不支援釘釘的加簽，請用它的關鍵字或 IP 安全設定）。**測試**會以兩種方式各發一則。設定保存在資料目錄的 `notify.json`，因為裡面有 SMTP 密碼，只有服務使用者能讀取。聊天工具的 Webhook 位址裡帶著它的金鑰，所以用 API 權杖讀取設定時，Webhook 只顯示主機名稱，發送出錯時也只提主機名稱。雲端主機的中繼資料位址（169.254.169.254 及 169.254.0.0/16 的其餘位址、fd00:ec2::254、100.100.100.200）不能用作郵件伺服器或 Webhook，經網域名稱解析到這些位址的也一樣；Webhook 若以重新導向回應，這個回應就是結果，不會跟隨跳轉。訊息是英文。

**定期報表郵件（Enterprise、MSP）。**「整合」頁的「定期報表」標籤會在你選的整點（依伺服器時間），把前一天、前一週（週一到週日）或前一個月的報表頁透過郵件發出。郵件伺服器用「流量警報」標籤裡設定的那個；收件人可以單獨填寫，不填就發給警報的收件人。郵件是純文字，內容有：流量的總量、平均值、峰值和 95 百分位，流數和內部主機數，最忙的 20 個介面的 95 百分位，排名靠前的主機、應用和國家/地區，以及按嚴重程度統計的發現數。開啟後發出的第一份是下一個完整週期的。發送失敗的半小時後重試；traffic66 停機期間到期的，在它重新啟動後補發，只補最近一期。**立即發送最近一期**會馬上發出最近一個完整週期的報表。設定保存在資料目錄的 `report-mail.json`。

![發現：攻擊的每一步，均透過 1:4096 的 sFlow 取樣發現](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### 流量統計和唯讀帳戶

**帳單**頁把全部計費物件並排展示：彙總卡（總量、入向、出向、線內流量、物件數、上期）、趨勢圖，以及按產品線、IP、子網或全部物件分組的表格，每行有佔比、上期、變化和 95 計費值。時間範圍可選今天、7 天、30 天、本月、上月或自訂；粒度按日或按月；可搜尋、排序，點一行看它的按日明細、成員拆分和凍結帳單。產品線是合併計費的一組 VIP：在**臺帳**裡選類型「VIP 群組」，填群組名（如「A產品外網」）和 VIP（多個用逗號分隔）；寫在臺帳文字裡就是 `product <名稱> vip=203.0.113.10,203.0.113.11`（一個位址只能屬於一個群組）。 分組可按產品線、IP 群組（台帳 `net` 行）、單一 IP、子網或全部物件，每頁 50 列。查詢框可直接開啟一份帳單：輸入單一 IP、多個合併計費的 IP 或 CIDR 網段；寫得接近但不對會被拒絕並給出建議寫法。點群組裡的成員可下鑽到該單一 IP，麵包屑可返回。

**匯出**把同樣的數字寫成檔案：CSV 或 JSON，整組一份或按組拆分多個檔案打包 zip，檔案名稱可自定——佔位符 `{object}`、`{group}`、`{month}`、`{date}`、`{from}`、`{to}` 會自動填充，不能用的檔案名稱會被拒絕並給出建議名。檔案帶口徑說明（入向加出向、線內只算一次、取樣的流記錄、窗口與完整性），離開頁面也說得清數字的含義。每個結束的月份還會按產品線凍結為**月度帳單**（按小時數字、SHA-256、永不改寫），在表格下方列出，可下載、列印和校驗。帳單需要企業版或 MSP 版授權，還可以按整個子網計費。

**計價。** 產品線可以在臺帳列上帶價格，帳單頁隨即在用量旁邊顯示金額：本期應計、期末預測、上期帳單。`product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` 按五分鐘樣本的 95 百分位計費——整月最高 5% 的樣本捨棄，每個樣本取入向與出向較高者（`dir=max`，預設；另有 `dir=in`、`dir=out`、`dir=sum`）——`commit` 是保底，始終計費。`product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` 按總量計費（`dir` 預設入向加出向），含量內免費，超出部分按 GB 計。`tiers=10TB:10,50TB:8,*:6`（總量）或 `tiers=100Mbps:3000,*:2000`（95 百分位）把超量分級定價，取代單一單價。`pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` 把多條產品線和單一位址合併計費：樣本先合併再計算，保底或含量共享；成員名稱中的空格寫成 `_`，成員列不顯示自身金額，不會重複計費。`currency ¥`（或 `currency $ 2`）規定金額寫法，預設日圓無小數。五分鐘樣本只為已定價的物件保存，保留 13 個月；沒有計費欄位的列只顯示用量和 95 值，不會猜測金額。

**客戶帳單。** 客戶帳單頁（在導覽列中，隨 Enterprise 與 MSP 授權提供）依合約向客戶計費。客戶有幣別、稅率和時區；合約寫明所計費的產品、起訖時間、每個週期開始的日期，以及各條明細：度量（95 百分位、峰值、平均值或總量）、方向、單位、最低值、級距價格、固定費用和折扣。週期進行中可以預覽。結束後即被凍結：帳單連同其依據的量測資料只寫入一次，附帶 SHA-256，永不更改；更正是新版本，撤回是作廢，兩者都須寫明原因。依據不完整量測資料的帳單只在要求時凍結，並附上隨之保留的原因。稽核日誌把每次變更串連起來，頁面會驗證這條鏈和每個檔案。帳單可匯出為 CSV 或 JSON，並列印為 A4 頁。全部保存在資料目錄的 `billing` 資料夾中，並會納入備份。

**上游成本。** 管理員在同一頁上還能看到第二組標籤，管理頻寬的成本：**供應商**、**鏈路**、**成本合約**、**對帳單**、**毛利**，以及它們自己的**稽核**日誌。鏈路是某台裝置的一個介面——上游的連接埠、交換中心的連接埠。供應商合約在客戶合約寫產品的地方寫鏈路，按同樣的規則（度量、方向、最低值、級距、費用、折扣）用鏈路量測到的速率計價；它的週期與發票一樣可以預覽、凍結、更正和作廢，凍結後的帳單附有量測速率的圖表和百分位標線。為此，介面計數器按 5 分鐘速率保留 13 個月；計數器涵蓋不到一半的 5 分鐘區間（輪詢中斷、計數器歸零）不算作量測值。**供應商對帳單：**可以把供應商為某個週期實際開出的帳單記在我方算出的帳單旁邊，差額以金額和百分比顯示（低於 1% 為綠色，低於 5% 為黃色）。**毛利**取一個日期，對包含該日期的每份合約的週期，把客戶收入與供應商成本相對照；成本按各客戶承載的流量分攤，沒有任何客戶流量承載的成本顯示為未分攤。金額按第一個供應商的幣別相加；其他幣別的金額單獨列出，不做換算。這些資料都保存在資料目錄的 `cost` 資料夾中，並納入備份；與客戶帳單一樣，需要 Enterprise 或 MSP 授權。

管理員可以在**整合**頁給業務方開唯讀帳戶，綁定一個 VIP 或一條產品線。它和普通帳戶一樣登入，但只能看所綁定對象的流量統計：時間窗口最長 14 天，每分鐘最多查詢 60 次，不能存取其他頁面，也不能做任何修改。唯讀帳戶不能自己改密碼，由管理員重設。它可以匯出自己的數字、下載自己產品線的凍結帳單；無論請求什麼分組，伺服器都把每個回答收窄到綁定物件。

## 9. 離線 pcap、終端機介面、本機擷取

**離線 pcap 分析** 用相同的頁面查看封包擷取檔案（pcap、pcapng），與即時資料分開：`traffic66 a.pcap b.pcapng` 在 127.0.0.1 上啟動並開啟瀏覽器（最多 3 個檔案，3 GB；按 Ctrl+C 刪除匯入的資料），也可以在該頁面上傳最多 3 個 50 MB 的檔案。一次分析一個檔案，每個檔案有自己獨立的資料庫：在檔案所在列點 **分析**，所有頁面都顯示該檔案，頂部的列可切換到另一個檔案。它分析的是流，而不是封包內容。IP 分片不重組：首片之後的分片沒有連接埠，會單獨記成一條流。時間範圍取自封包內時間戳，直接呼叫 API 時需傳入覆蓋該範圍的 `from` 和 `to`。

![離線分析：封包擷取檔案及其封包數、流數和時間](images/sandbox.png)

**終端機介面**：在 traffic66 主機上執行 `traffic66 tui`，或 `TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`。
三個頁面：**1 Top**（按速率排列的用戶端、伺服器、應用、連接埠、業者（AS）和國家/地區，← → 切換，Enter 開啟操作），**2 介面**（每台裝置、每個介面的速率、使用率和對帳，以及裝置的取樣率和遺失；Enter 展開趨勢和 Top 主機/應用），**3 搜尋**（按 `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1` 這類條件查流記錄）。按鍵：`/` 篩選，Backspace/`c` 刪除/清除，`t` 時間範圍（5 分鐘到 24 小時），`u` 位元/秒、位元組或封包/秒，`p` 暫停，`+`/`-` 重新整理間隔，`w` 在瀏覽器中開啟同一檢視，`?` 說明，`q` 退出；`-lang` 選擇語言，`NO_COLOR` 關閉顏色。

![終端機介面：Top](images/tui-top.png)

![終端機介面：介面](images/tui-interfaces.png)

**本機擷取** 從本機網路卡產生流，最好是接到交換器鏡像連接埠的網口：`traffic66 interfaces` 列出網路卡，`-capture eth1` 開始擷取。在 Windows 上：

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux 需要 root 或 `setcap cap_net_raw,cap_net_admin+ep`，macOS 需要 root，Windows 需要 [Npcap](https://npcap.com)。擷取到的流顯示為來自裝置 `127.0.0.1`。本機擷取沒有裝置介面和計數器，因此 **介面對帳** 對它沒有可對比的內容。

<a id="sending-findings-to-a-collector"></a>

### 把發現傳送到日誌採集器

持有企業版或 MSP 版授權的安裝可以在每個發現第一次出現時，把它傳送到 syslog 採集器：

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` 可以是 `udp`、`tcp` 或 `tls`；`-syslog-min-sev` 是值得傳送的最低嚴重程度；`-syslog-url https://traffic66.example.com` 會在每條訊息裡附上該發現的連結。`-syslog-ascii` 會跳脫所有非 ASCII 字元，適用於會弄亂 UTF-8 的採集器。

格式可以選擇，因為哪種格式能直接被解析，取決於你已經在用什麼：

| `-syslog-format` | 無需編寫解析器即可讀取的系統 |
|---|---|
| `cef` （預設） | ArcSight、QRadar、Splunk、Graylog、Elastic、Wazuh |
| `leef` | QRadar，原生支援 |
| `json` | Elastic 和 Splunk——欄位名稱採用 Elastic Common Schema |
| `text` | 人 |

無論哪種格式，外層都是 RFC 5424，即使正文是純文字，也帶有發現的 ID、類型和取樣率。

有三點讓這些訊息值得統計而不只是閱讀。事件類型（`scan`、`brute`、`exfil` …）是固定的詞，不隨措辭或翻譯變化，所以按它分組的儀表板不會因為某句話改寫而失效。一個發現就是**一個**事件、一個 ID，在第一次出現時傳送，而不是每輪偵測傳送一次，所以一夜的密碼猜測是一起事件，而不是四十起。取樣率隨每條訊息一起傳送：traffic66 基於取樣資料偵測，位元組數和封包數是估算值，採集器如果不知道這一點就直接相加，得出的數字沒人能說清楚。

<a id="10-options-and-data"></a>

## 10. 選項與資料

`traffic66 -h` 會列出全部選項。最常用的：

| 選項 | 預設值 | |
|---|---|---|
| `-data` | 程式旁邊的 `traffic66-data` | 資料目錄 |
| `-addr` | `:8066` | Web 介面；`127.0.0.1:8066` 表示僅本機可存取 |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | UDP 採集器；留空則停用 |
| `-retention-days` | `7` | 流明細保留天數；彙總資料保留 180 天 |
| `-min-free` | `auto` | 資料碟上保留的可用空間；低於它時提前刪除最舊的流明細檔案（彙總保留）；`0` 關閉 |
| `-memory` | `0.10` | 資料庫快取可使用的記憶體比例 |
| `-sampling-wait` | `5m` | 記錄等待取樣率的時間 |
| `-capture` | | 本機網路卡（可重複指定） |
| `-no-dns` | | 不做反向解析 |

資料目錄包含 `raw/`（明細，每小時一個檔案）、`traffic66.duckdb`（彙總和計數器）、`password`、`inventory.txt`、`license.json`、你的 Logo 和資料庫。備份用 `traffic66 backup`，還原用 `traffic66 restore`（見 §12）；升級：替換程式檔案。**資料清理** 刪除早於 7–120 天的資料，或全部資料。這裡也列出有已存流量的裝置：刪除某台裝置會刪掉它的流記錄，並按剩餘資料重建那些小時的彙總，適用於不該計入的裝置（傳送了偽造或錯誤資料、測試裝置）。早於流記錄保留期（`-retention-days`）的彙總無法重建，仍含它的份額。如果它還在傳送，請先阻斷。清理只刪除流資料：計費數字和上游成本樣本會保留。

<a id="device-locations"></a>

### 裝置位置

裝置清單頁的一個標籤頁。它說明流來自哪裡：每台傳送流的裝置所在的機房和機櫃，以及它每個連接埠連到的業者和線路編號。裝置和連接埠會根據流自動出現；點選「編輯」，在一個表單裡填寫裝置的機房、機櫃以及每個連接埠的業者和線路。只需填寫一次，與名稱一起儲存在 `inventory.txt` 中（`device 192.0.2.1 Core router room=Room_1 rack=A03`、`iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`；空格寫成 `_`）。程式不會用它查詢任何東西。所有登入的使用者都能看到，由管理員編輯。

<a id="licence"></a>

### 授權

以兩份標準授權公開原始碼（[LICENSING.md](../LICENSING.md)）：非商業使用（個人、學校、慈善、科研、政府）適用 [PolyForm Noncommercial License 1.0.0](../LICENSE.md)；公司評估不超過 32 天適用 [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md)。其他用途，包括公司的生產使用，都需要商業授權。任何功能都不會被關閉。每個頁面底部顯示安裝編號；把它傳給作者，並把收到的 `license.json` 放進資料目錄。聯絡方式：<route66traffic66@gmail.com>。

管理員也可以在頁面上安裝：**設定 → 註冊與購買**，貼上 `license.json` 的內容或選擇該檔案，然後點 **安裝**。寫入之前會先驗證；被拒絕時會說明原因。

<a id="11-security-troubleshooting"></a>

**版本。** 標準版去掉評估浮水印，並使生產使用合法，帳戶上限提高到 10 個。企業版另外開放發現、流量統計、介面核對和資產清單頁面，以及唯讀帳戶、嵌入圖表、上傳自己的 logo、syslog 輸出和 LDAP / AD 登入。MSP 版再加上白標。本機網頁帳戶：未註冊 3 個，標準版 10 個，企業版和 MSP 版不限；唯讀帳戶和 LDAP / AD 登入不計入。

**白標。** 授權包含白標時（MSP 檔，或在其他授權上加購），管理員可以在 **註冊與購買 → 白標** 中設定客戶自己的產品名稱和說明網址。之後除管理員外，所有人看到的都是這個名稱而不是 traffic66：頁面、瀏覽器標題、嵌入圖表和匯出檔案名稱都會換掉；沒有上傳 logo 時，名稱就是 logo。版本號、授權和本手冊也不再對他們顯示。程式名稱、參數、檔案、日誌和監控指標名稱保持不變，指令稿和監控不受影響。授權到期後恢復顯示 traffic66，設定的名稱會保留，續期後自動恢復。

## 11. 安全與故障排除

放在反向代理後面時，見[反向代理](#reverse-proxy)。

新安裝會用自己產生的自簽憑證透過 HTTPS 提供 Web 介面。既有安裝升級時保持原來的協定。無論哪種情況，任何安裝（註冊與否）都可以自己提供 HTTPS：

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls` 會為本機應答的每個名稱產生憑證，保存在資料目錄裡，重新啟動後不變，到期前一個月自動更換，並在啟動時印出它的 SHA-256 指紋。這樣的憑證沒有任何機構信任，所以瀏覽器會警告一次：核對指紋，或下載 `https://<host>:8066/tls.crt` 並加入受信任的憑證。私鑰在有意義的系統上寫成只有擁有者可讀；在 Windows 上它與資料目錄同樣私密，旁邊的密碼檔案也靠這一點保護。如果更想把憑證放在代理上，前面加一層代理也可以：讓 Web 介面只在本機（`-addr 127.0.0.1:8066`），放在 `caddy reverse-proxy --from traffic66.example.com --to 127.0.0.1:8066` 後面，或透過 SSH 通道存取。應該避免的是在所有網路卡上使用明文 HTTP，那樣密碼和工作階段 cookie 會以明文經過網路。UDP 連接埠只對你的裝置放行。SNMP community 以明文儲存；請使用唯讀 community。

HTTPS 也可以在頁面裡開啟：**設定 → SSL 憑證**。自簽憑證（本機產生、有效期一年、自動續期）和上傳憑證在所有安裝上都免費；自動 Let's Encrypt 憑證是註冊功能。同一個連接埠隨後同時應答 HTTP 和 HTTPS，HTTP 可以重新導向到 HTTPS。自動憑證需要本機可從公網到達：網域須解析到本機，80 與 443 連接埠須能到達本機（在 NAT 後面時做連接埠轉送）——做不到時憑證機構無法驗證網域，請改用自簽或上傳憑證。在頁面裡關閉 HTTPS 會刪除保存的憑證和私鑰。給了 `-tls` 參數時以參數為準，頁面只顯示正在使用的憑證。 新安裝預設以自簽憑證開啟 HTTPS；在設定 → SSL 憑證可切回明文 HTTP，或用 `-http` 啟動強制本次明文。既有安裝升級時保持原有協定不變。

| 現象 | 解決方法 |
|---|---|
| "waiting for the sampling rate" | 匯出取樣器選項，或在裝置列上使用 `unsampled` |
| 低於介面計數器 | 有介面未取樣、遺失，或活動逾時超過 60 秒 |
| 高於介面計數器 | 同一流量在兩個介面或兩台裝置上被取樣 |
| 忘記密碼 | 在 traffic66 主機上執行 `traffic66 passwd` |
| `Conflicting lock is held` | 另一個 traffic66 正在使用該資料目錄 |
| `address already in use` | 用 `-addr` 或 `-listen` 換用其他連接埠 |
| Windows："Windows 已保護你的電腦" | **更多資訊** → **仍要執行** |

從原始碼建置：需要 Go 1.26 和 C 編譯器，然後執行 `CGO_ENABLED=1 go build ./cmd/traffic66`。

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. 安裝、升級、反向代理、監控

如何核對下載的檔案、升級而不遺失資料、把 traffic66 放在 nginx、Caddy 或 Traefik 後面，以及用 Prometheus 監控它。

<a id="verify-a-download"></a>

### 核對下載的檔案

每個版本都附帶 `SHA256SUMS` 檔案、軟體物料清單（`traffic66-sbom.cdx.json`，CycloneDX 格式），以及 GitHub Actions 產生的建置來源證明，證明壓縮檔是用本儲存庫的原始碼建置的。在下載檔案所在的資料夾裡執行：

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows（PowerShell）：`Get-FileHash traffic66-windows-amd64.zip` 會輸出雜湊值，它必須與 `SHA256SUMS` 中該檔案那一列相同。`gh attestation verify` 需要 GitHub CLI，選用。

<a id="upgrade-and-roll-back"></a>

### 升級與回退

停止 traffic66，備份資料目錄，替換程式檔案，然後重新啟動。以 Linux 服務方式執行時：

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**備份。** 停止 traffic66 後，`traffic66 backup` 把資料目錄打成一個 `.tar.gz`，並為每個檔案記下 SHA-256，寫完後讀回驗證才保留。`-no-raw` 不含流明細（佔體積的大部分）；彙總資料，也就是過去的總量和計費數字，仍留在資料庫裡。`traffic66 restore -check FILE` 隨時可以檢查一份快照。`traffic66 restore FILE` 在預設資料目錄為空時把快照還原進去（只有自訂目錄才需要加 `-data DIR`）；加 `-force` 時，已有內容的目錄會被移到一旁，絕不刪除。請把快照放在另一顆磁碟或另一台機器上。

**執行中備份到 S3。** 指定 `-s3-bucket` 後，traffic66 會在不停機的情況下把自己備份到 Amazon S3，或用 `-s3-endpoint` 備份到相容 S3 的儲存（多數自架的還需要 `-s3-path-style`）：在採集照常進行的同時，把資料庫照某一時刻的狀態複製下來，連同小檔案（使用者、授權、計費、憑證）打成一個 `.tar.gz` 送出。每個流檔案只送一次；之後的備份會列出儲存中已有的檔案而不重送，所以第一次之後，每次備份只送資料庫和此後封存的那幾個小時。備份期間，資料庫的複本需要在資料磁碟上佔用大約與資料庫相當的可用空間，另外還要加上磁碟保護保留的空間（`-min-free`）；空間不夠時不會開始備份。備份間隔從儲存桶裡最新的一份算起，所以重新啟動不會讓備份延後；啟動本身不會觸發備份，逾期的會從啟動起再等一個完整的 `-s3-every`，失敗的半小時後重試。每個安裝需要自己的資料夾（`-s3-prefix`）：如果資料夾裡最新的備份屬於另一個安裝，備份會被拒絕。憑證來自 `AWS_ACCESS_KEY_ID` 和 `AWS_SECRET_ACCESS_KEY`（臨時憑證還需要 `AWS_SESSION_TOKEN`）。預設每天備份一次，保留最新 30 份：`-s3-every` 改間隔（`0` 不備份），`-s3-keep N` 保留最新 N 份（`0` 全部保留）；較舊的會刪除，連同所有保留的備份都不再需要的物件。歸檔目錄裡的流檔案預設不會送出，加上 `-s3-archive` 才會；還原時它們放進資料目錄的 `archive` 資料夾，traffic66 會在那裡找到它們。備份包含資料目錄的全部內容，未加密：其中有密碼雜湊、授權、警報的 SMTP 密碼和 Webhook，以及 HTTPS 憑證的私鑰；請使用只有本安裝能讀取、啟用靜態加密的儲存桶，以及 `https://` 端點（若是另一台機器上的明文 `http://` 端點，啟動時和 `traffic66 restore` 都會警告備份以未加密方式經過網路）。`-s3-sse AES256` 讓儲存用它自己管理的金鑰加密每份備份，`-s3-sse aws:kms` 則用 KMS 金鑰（`-s3-sse-kms-key`，或帳戶的預設金鑰）；不指定時套用儲存桶的預設值，在 Amazon S3 上是 AES256。自架儲存若未設定加密，會拒絕這些選項。設定 `TRAFFIC66_S3_PASSPHRASE` 後，traffic66 在本機先把每份備份加密再傳送（AES-256-GCM，金鑰由通關密語產生），儲存空間裡沒有任何可讀內容，只有備份的檔案清單仍可讀。一個資料夾裡有了加密備份後，沒有通關密語或密語不同的備份會被拒絕，`traffic66 restore` 也需要同一個變數。請把通關密語保存在本機以外的地方：沒有它就無法還原備份。開啟加密後，每個流量檔案會加密後再傳送一次。`traffic66 restore -s3-bucket BUCKET -s3-list` 列出備份；`traffic66 restore -s3-bucket BUCKET` 把最新的一份（用 `-s3-backup NAME` 指定其他份）還原到空的資料目錄，在放到定位之前逐一用 SHA-256 驗證每個檔案。

回退時，停止 traffic66，放回舊程式並還原備份。舊版本不會去猜測新資料格式寫入的資料：它會停止並提示是哪個版本寫入的。可以用另一個 `-data` 目錄啟動它，或換回新版本。每次啟動時，如果資料上次是由其他版本寫入的，日誌會記錄下來。

斷電或 `kill -9` 之後，下次啟動會根據流明細重建最近幾小時的彙總，24 小時及更長的檢視不會少資料，日誌裡也會寫明。

<a id="reverse-proxy"></a>

### 反向代理

如果頁面的位址與 traffic66 看到的位址不一致，traffic66 會拒絕登入和修改，這樣其他網站就無法冒用你的身份。放在反向代理後面時，請讓代理傳遞瀏覽器使用的主機名稱（`Host`、`X-Forwarded-Host` 或 `Forwarded` 標頭），或者告訴 traffic66 它的公開位址：

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

預設連接埠（https 的 `:443`、http 的 `:80`）寫不寫都可以。traffic66 必須位於主機名稱的根路徑，不能放在 `/traffic66/` 這樣的子路徑下。因此被拒絕的請求，登入頁和其他頁面會明確說明原因，而不是顯示「密碼不對」。把 Web 介面限制在本機（`-addr 127.0.0.1:8066`），這樣只能透過代理存取。

登入失敗按「帳戶 + 用戶端位址」計數：一分鐘內失敗五次，只鎖定該位址上的那一個帳戶一分鐘，不影響其他帳戶。直連時，用戶端位址就是連線的來源位址。放在代理後面時，所有連線都來自代理本身，需要用 `-trusted-proxies` 指明代理，並讓代理傳遞 `X-Forwarded-For`。traffic66 從這個標頭的末尾往前讀，每個代理都在末尾加上連到它的位址：最後一個不屬於所列代理的位址就是用戶端，所以用戶端自己寫進這個標頭的位址不會被採信：

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

**計費。** 產品線可以在清單行上帶價格，帳單頁隨即在量旁邊顯示金額：本期應計、月底預測、上期帳單。`product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` 按五分鐘樣本的 95 分位計費——整月最高 5% 的樣本棄置，每樣本取入向與出向較高者（`dir=max`，預設；另有 `dir=in`、`dir=out`、`dir=sum`）——`commit` 是保底，始終計費。`product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` 按總量計費（`dir` 預設入加出），含包量免費，超出按 GB 計。`tiers=10TB:10,50TB:8,*:6`（總量）或 `tiers=100Mbps:3000,*:2000`（95 分位）把超量分檔定價，代替單一單價。`pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` 把多條產品線和單地址合併計費：樣本先合併再算，保底或含包量共享；成員名空格寫 `_`，成員行不顯示自身金額，不會重複計。`currency ¥`（或 `currency $ 2`）規定金額寫法，預設日元無小數。五分鐘樣本只為已定價對象保存，保留 13 個月；沒有計費欄位的行只顯示量和 95 值，不猜金額。

**客戶帳單。** 客戶帳單頁（在導覽中，隨 Enterprise 與 MSP 授權提供）依合約向客戶計費。客戶有幣別、稅率和時區；合約寫明所計費的產品、起訖時間、每個週期開始的日期，以及各項明細：度量（95 分位、峰值、平均值或總量）、方向、單位、最低值、階梯價格、固定費用和折扣。週期進行中可以預覽。結束後即被凍結：帳單連同其依據的量測資料只寫入一次，附帶 SHA-256，永不更改；更正是新版本，撤回是作廢，兩者都須寫明原因。依據不完整量測資料的帳單只在請求時凍結，並附帶隨之保留的原因。稽核日誌把每次變更鏈結起來，頁面會驗證該鏈和每個檔案。帳單可匯出為 CSV 或 JSON，並列印為 A4 頁。全部保存在資料目錄的 `billing` 資料夾中，並會進入備份。

**上游成本。** 管理員在同一頁上還能看到第二組分頁，管頻寬的成本：**供應商**、**鏈路**、**成本合約**、**對帳單**、**毛利**，以及它們自己的**稽核**紀錄。鏈路是某台設備的一個介面——上游的埠、交換中心的埠。供應商合約在客戶合約寫產品的地方寫鏈路，依同樣的規則（計量方式、方向、最低消費、級距、費用、折扣）以鏈路量測到的速率計價；它的週期與帳單一樣可以預覽、凍結、更正和作廢，凍結後的帳單附有量測速率的圖與百分位標線。為此，介面計數器以 5 分鐘速率保留 13 個月；計數器涵蓋不到一半的 5 分鐘區間（收集中斷、計數器歸零）不算作量測值。**供應商帳單：**可以把供應商為某個週期實際開出的帳單記在我方算出的帳單旁邊，差額以金額和百分比顯示（低於 1% 為綠色，低於 5% 為黃色）。**毛利**取一個日期，對包含該日期的每份合約的週期，把客戶營收與供應商成本相對照；成本依各客戶承載的流量分攤，沒有任何客戶流量承載的成本顯示為未分攤。金額以第一個供應商的幣別相加；其他幣別的金額另外列出，不做換算。這些資料都存放在資料目錄的 `cost` 資料夾中，並包含在備份裡；與客戶帳單一樣，需要 Enterprise 或 MSP 授權。

可以寫單個位址，也可以寫 CIDR 網段，逗號分隔（`-trusted-proxies 127.0.0.1,10.0.0.0/8`）。不設定的話，traffic66 分不清代理後面的各個使用者：針對某個帳戶的失敗登入會全部記在代理位址名下累加，唯讀帳戶的限速也會被代理後面的所有人共享。只填寫你自己控制的代理——受信任對端傳來的這個標頭會被直接採信、不做核對，不是你的代理的對端一旦被信任，就能任意填報用戶端位址。其他任何對端傳來的這個標頭都會被忽略，這也是它預設關閉的原因。

協定也以同樣的方式傳遞。代理終止 HTTPS、再以明文 HTTP 轉送時，用 `X-Forwarded-Proto: https` 說明這一點；traffic66 隨後為工作階段 Cookie 加上 Secure，憑證受信任時送出 HSTS，並在開啟「嚴格 HTTPS」（設定 → SSL 憑證）時放行該請求。這個標頭只採信同一台機器上的代理（`127.0.0.1` 這類迴環位址）和 `-trusted-proxies` 裡列出的代理，其他對端送來的一概不信。所以另一台機器上的代理要在那裡列出。`X-Forwarded-Host` 和 `Forwarded` 也只採信這些代理送來的；一個標頭列了多個值時，以最後一個為準，那是 traffic66 前面的代理加上的。

**nginx**（預設的 `proxy_set_header Host $proxy_host;` 會傳送內部位址，所以要設定）：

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

**Caddy** 會自動傳遞主機名稱，並為它申請憑證：

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** 會自動傳遞主機名稱（`passHostHeader` 預設開啟）；檔案提供者的動態設定：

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

### 監控

`/metrics` 以 Prometheus 格式提供 traffic66 自身的執行狀況：收到、拒絕和丟棄的記錄數，每個採集連接埠的資料包數，寫入錯誤和磁碟佔用。和 Web 介面其他部分一樣需要登入；給 Prometheus 建一個專用使用者（`traffic66 passwd -user prometheus`）並填入它的密碼：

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

### 命令列說明

`traffic66 help` 列出所有命令；`traffic66 help <命令>` 或 `traffic66 <命令> -h` 顯示該命令的選項和範例。

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
