[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | **繁體中文**

# traffic66 — NetFlow、sFlow 與 IPFIX 收集器與流量分析器

**▶ [線上展示（唯讀，範例資料）](https://githubflyideas.github.io/traffic66/demo/)**

一個程式搞定 sFlow、NetFlow 與 IPFIX 流量分析（IPv4 與 IPv6）：誰在占用頻寬、流量去了哪裡、統計結果與設備自身的介面計數器是否對得上，在 Web 介面與終端機介面中呈現。

流量資料只留在你自己的伺服器上：沒有遙測，不向任何地方上傳。

一個程式，不用裝別的東西：沒有資料庫伺服器，沒有 Docker，小機器就能跑。x86-64 版本能在任何 64 位元 x86 CPU 上執行，包括較舊的虛擬機；每個正式版發布前都會在模擬的基準 CPU 上驗證。

Web 介面和終端介面支援 16 種語言。

- **流量警報（Enterprise、MSP）**：流量最大的單一位址突增或突降時，發送郵件和 Webhook（JSON、企業微信、釘釘、飛書或 Slack）。
- **定期報表（Enterprise、MSP）**：在選定的整點，把前一天、前一週或前一個月的報表透過郵件發出。
- **S3 備份**：執行中不停機就備份到 Amazon S3 或相容 S3 的儲存；設定密碼後，備份在離開本機前先加密。

## 快速開始

1. 從這裡下載對應系統的壓縮檔： [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 解壓後執行程式：

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows：解壓 `traffic66-windows-amd64.zip`，執行 `traffic66.exe`（按兩下即可）。

macOS：先在該目錄執行 `xattr -dr com.apple.quarantine .`。

把 `SHA256SUMS` 下載到壓縮檔所在目錄，再核對：`sha256sum -c SHA256SUMS --ignore-missing`；升級、回退與反向代理見[手冊](MANUAL.zh-tw.md#12-install-upgrade-reverse-proxy-monitoring)。

然後：

- Web 介面：`https://<伺服器IP>:8066`，監聽所有網卡。
- 登入：使用者 `admin`，密碼 `traffic66`。首次登入必須設定新密碼。
- 把設備的流量匯出指向伺服器 IP：sFlow UDP 6343，NetFlow v5/v9 UDP 2055，IPFIX UDP 4739（監聽所有網卡；每個連接埠都接收所有協定）。
- 剛啟動時沒資料很正常，稍等一下：設備送來第一個封包後幾秒內就會出現在 **設定** 裡，圖表大約晚 1 分鐘。NetFlow v9/IPFIX 要先等到設備的範本；設備還沒回報取樣率時，記錄最多暫存 5 分鐘（`-sampling-wait`），之後按 1:1 計入。
- 執行需求：不用安裝任何相依套件。不要把 Web 介面直接暴露到網際網路：放在內網，或放在帶 HTTPS 的反向代理後面。 HTTPS 也可以在頁面裡開啟（設定 → SSL 憑證）：自簽和上傳憑證免費；自動 Let's Encrypt 憑證是註冊功能，需要網域解析到本機且 80、443 連接埠能到達本機。 新安裝預設以自簽憑證開啟 HTTPS；在設定 → SSL 憑證可切回明文 HTTP，或用 `-http` 啟動強制本次明文。既有安裝升級時保持原有協定不變。 瀏覽器會提示自簽憑證不受信任，確認繼續即可。

## 把裝置指向它

把 192.168.1.10 換成執行 traffic66 的機器位址。千兆鏈路採樣 1:1000 是個好起點；小鏈路或防火牆上，裝置允許的話就不要採樣。下面是各廠商文件裡的範例設定，請對照你的韌體版本檢查。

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

**pfSense**：安裝 softflowd 套件，在 **Services > softflowd** 裡選介面，主機填 192.168.1.10，連接埠 2055，版本 9。pfSense Plus 也可以用 **Firewall > Packet Flow Data (pflow)**。

**OPNsense**：**Reporting > NetFlow** 裡選介面，版本 9，目的地填 192.168.1.10:2055，點 Apply。

## 常用命令

正常使用不需要任何參數，直接執行 `./traffic66` 就能用。下面這些只在特殊情況下才需要。

- `./traffic66`  
  按上面的預設設定啟動。

- `./traffic66 -addr :9000`  
  Web 介面改用 9000 連接埠（預設 8066）。

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  修改收集連接埠（這裡把 NetFlow 改為 9995）。

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  只監聽一個 IP 位址，而不是所有網卡。

- `./traffic66 -data /var/lib/traffic66`  
  資料放到其他目錄（預設是程式旁邊的 `traffic66-data`）。
- `./traffic66 -min-free auto`  
  保留資料碟可用空間；先刪最舊的 flow 明細，彙總保留（`0` 關閉）。

- `./traffic66 passwd`  
  設定或重設 admin 密碼（用了 `-data` 就加上 `-data 目錄`）。

- `traffic66.exe interfaces`  
  Windows：列出網卡（名稱與編號）。

- `traffic66.exe -capture Wi-Fi`  
  Windows：擷取本機這塊網卡的流量（填名稱或編號）。需要安裝 Npcap（npcap.com）。

- `./traffic66 interfaces`  
  Linux、macOS：列出網卡。

- `sudo ./traffic66 -capture eth0`  
  Linux：擷取本機 eth0 的流量（macOS 用 `-capture en0`）。

- `./traffic66 tui`  
  在 traffic66 機器上開啟終端機介面。

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  終端機介面連接遠端的 traffic66（密碼用環境變數給，不要寫在命令列上）。

- `./traffic66 demo`  
  用模擬設備試用。首次啟動會先產生一天與上週同一天的模擬歷史（幾秒鐘，慢速磁碟上更久），完成後才開啟 Web 介面。

- `./traffic66 backup`  
  備份資料目錄（先停止 traffic66；快照帶校驗）。

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  執行中備份到 S3（詳見手冊；設定 `TRAFFIC66_S3_PASSPHRASE` 可加密）。

- `./traffic66 restore 檔案`  
  從快照還原（`-check 檔案` 只檢查不還原）。 只有改了資料目錄時才加 `-data 目錄`。

## 截圖

<img src="images/overview.png" alt="總覽" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="帳單" width="100%">

<img src="images/geo.png" alt="地理與業者" width="49%"> <img src="images/interfaces.png" alt="介面核對" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="流路徑" width="49%"> <img src="images/findings.png" alt="發現" width="49%">

## 完整手冊

Web 介面選單中的 **說明**；GitHub 上： [MANUAL.zh-tw.md](MANUAL.zh-tw.md)

支援 16 種語言。非商業使用免費；公司可免費評估不超過 32 天，之後需要商業授權（[授權](../LICENSING.md)）。

- **免費**：非商業使用（個人、學校、慈善、科研、政府）免費；公司評估不超過 32 天免費。其他用途需要商業授權。詳見 [LICENSING.md](../LICENSING.md)。

| | 免費版 | 標準版 | 企業版 | MSP 版 |
|---|---|---|---|---|
| 流量收集、總覽、TOP、流量詳情、流記錄、流路徑、地理與網路、威脅情報、離線 pcap | ✓ | ✓ | ✓ | ✓ |
| 執行中備份到 S3（可選：離開本機前加密） | ✓ | ✓ | ✓ | ✓ |
| 帳號數 | 3 | 10 | 不限 | 不限 |
| 報表與頁面 | 「traffic66 未註冊版」浮水印 | 無浮水印 | 無浮水印 | 無浮水印 |
| 企業正式（生產）使用 | – (僅限評估，少於 32 天) | ✓ | ✓ | ✓ |
| 發現、帳單（按產品線、計費池、IP 群組或單一 IP 統計，95 分位與總量計費帶金額，匯出、月度帳單）、介面核對、資產清單 | – | – | ✓ | ✓ |
| 客戶帳單（客戶、合約、凍結的發票）與上游成本（供應商、鏈路、成本合約、毛利、供應商對帳單） | – | – | ✓ | ✓ |
| 唯讀帳號、嵌入圖表、上傳自己的 logo | – | – | ✓ | ✓ |
| LDAP / Active Directory 登入、syslog 傳送到 SIEM | – | – | ✓ | ✓ |
| 流量警報（郵件和 Webhook）、定期報表郵件 | – | – | ✓ | ✓ |
| 白標（使用你自己的產品名稱） | – | – | – | ✓ |
| 價格 | 免費 | 聯絡購買 | 聯絡購買 | 聯絡購買 |

提供訂閱與買斷兩種授權。購買請把每個頁面底部顯示的安裝編號寄到 route66traffic66@gmail.com。
