[English](../README.md) | **中文** | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — NetFlow、sFlow 和 IPFIX 采集器与流量分析器

**▶ [在线演示（只读，示例数据）](https://githubflyideas.github.io/traffic66/demo/)**

一个程序搞定 sFlow、NetFlow 和 IPFIX 流量分析（IPv4 与 IPv6）：谁在占用带宽、流量去了哪里、统计结果与设备自身的接口计数器是否对得上，在 Web 界面和终端界面中展示。

流量数据只留在你自己的服务器上：没有遥测，不向任何地方上传。

一个程序，不用装别的东西：没有数据库服务器，没有 Docker，小机器就能跑。x86-64 版本能在任何 64 位 x86 CPU 上运行，包括较旧的虚拟机；每个正式版发布前都会在模拟的基准 CPU 上验证。

Web 界面和终端界面支持 16 种语言。

- **流量报警（Enterprise、MSP）**：流量最大的单个地址突增或突降时，发邮件和 Webhook（JSON、企业微信、钉钉、飞书或 Slack）。
- **定期报表（Enterprise、MSP）**：在选定的整点，把前一天、前一周或前一个月的报表通过邮件发出。
- **S3 备份**：运行中不用停就备份到 Amazon S3 或兼容 S3 的存储；设置口令后，备份在离开本机前先加密。

## 快速开始

1. 从这里下载对应系统的压缩包： [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 解压后运行程序：

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows：解压 `traffic66-windows-amd64.zip`，运行 `traffic66.exe`（双击即可）。

macOS：先在该目录运行 `xattr -dr com.apple.quarantine .`。

把 `SHA256SUMS` 下载到压缩包所在目录，再核对：`sha256sum -c SHA256SUMS --ignore-missing`；升级、回退和反向代理见[手册](MANUAL.zh.md#12-install-upgrade-reverse-proxy-monitoring)。

然后：

- Web 界面：`https://<服务器IP>:8066`，监听所有网卡。
- 登录：用户 `admin`，密码 `traffic66`。首次登录必须设置新密码。
- 把设备的流量导出指向服务器 IP：sFlow UDP 6343，NetFlow v5/v9 UDP 2055，IPFIX UDP 4739（监听所有网卡；每个端口都接收所有协议）。
- 刚启动时没数据很正常，稍等一下：设备发来第一个包后几秒内就会出现在 **设定** 里，图表大约晚 1 分钟。NetFlow v9/IPFIX 要先等到设备的模板；设备还没报告采样率时，记录最多暂存 5 分钟（`-sampling-wait`），之后按 1:1 计入。
- 运行要求：不用装任何依赖。不要把 Web 界面直接暴露到公网：放在内网，或放在带 HTTPS 的反向代理后面。 HTTPS 也可以在页面里开启（设置 → SSL 证书）：自签和上传证书免费；自动 Let's Encrypt 证书是注册功能，需要域名解析到本机且 80、443 端口能到达本机。 新安装默认以自签证书开启 HTTPS；在设置 → SSL 证书可切回明文 HTTP，或用 `-http` 启动强制本次明文。已有安装升级时保持原有协议不变。 浏览器会提示自签证书不受信任，确认继续即可。

## 把设备指向它

把 192.168.1.10 换成运行 traffic66 的机器地址。千兆链路采样 1:1000 是个好起点；小链路或防火墙上，设备允许的话就不要采样。下面是各厂商文档里的示例配置，请对照你的固件版本检查。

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

**pfSense**：安装 softflowd 软件包，在 **Services > softflowd** 里选接口，主机填 192.168.1.10，端口 2055，版本 9。pfSense Plus 也可以用 **Firewall > Packet Flow Data (pflow)**。

**OPNsense**：**Reporting > NetFlow** 里选接口，版本 9，目的地填 192.168.1.10:2055，点 Apply。

## 常用命令

正常使用不需要任何参数，直接运行 `./traffic66` 就能用。下面这些只在特殊情况下才需要。

- `./traffic66`  
  按上面的默认设置启动。

- `./traffic66 -addr :9000`  
  Web 界面改用 9000 端口（默认 8066）。

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  修改采集端口（这里把 NetFlow 改为 9995）。

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  只监听一个 IP 地址，而不是所有网卡。

- `./traffic66 -data /var/lib/traffic66`  
  数据放到其他目录（默认是程序旁边的 `traffic66-data`）。
- `./traffic66 -min-free auto`  
  保留数据盘可用空间；先删最旧的 flow 明细，汇总保留（`0` 关闭）。

- `./traffic66 passwd`  
  设置或重置 admin 密码（用了 `-data` 就加上 `-data 目录`）。

- `traffic66.exe interfaces`  
  Windows：列出网卡（名称和编号）。

- `traffic66.exe -capture Wi-Fi`  
  Windows：抓取本机这块网卡的流量（填名称或编号）。需要安装 Npcap（npcap.com）。

- `./traffic66 interfaces`  
  Linux、macOS：列出网卡。

- `sudo ./traffic66 -capture eth0`  
  Linux：抓取本机 eth0 的流量（macOS 用 `-capture en0`）。

- `./traffic66 tui`  
  在 traffic66 机器上打开终端界面。

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  终端界面连接远程的 traffic66。

- `./traffic66 demo`  
  用模拟设备试用。首次启动会先生成一天和上周同一天的模拟历史（几秒钟，慢磁盘上更久），完成后才打开 Web 界面。

- `./traffic66 backup`  
  备份数据目录（先停止 traffic66；快照带校验）。

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  运行中备份到 S3（详见手册；设置 `TRAFFIC66_S3_PASSPHRASE` 可加密）。

- `./traffic66 restore 文件`  
  从快照恢复（`-check 文件` 只检查不恢复）。 只有改了数据目录时才加 `-data 目录`。

## 截图

<img src="images/overview.png" alt="概览" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="账单" width="100%">

<img src="images/geo.png" alt="地理与运营商" width="49%"> <img src="images/interfaces.png" alt="接口对账" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="流路径" width="49%"> <img src="images/findings.png" alt="发现" width="49%">

## 完整手册

Web 界面菜单中的 **帮助**；GitHub 上： [MANUAL.zh.md](MANUAL.zh.md)

支持 16 种语言。非商业使用免费；公司可免费评估不超过 32 天，之后需要商业许可（[许可](../LICENSING.md)）。

- **免费**：非商业使用（个人、学校、慈善、科研、政府）免费；公司评估不超过 32 天免费。其他用途需要商业许可。详见 [LICENSING.md](../LICENSING.md)。

| | 免费版 | 标准版 | 企业版 | MSP 版 |
|---|---|---|---|---|
| 流量采集、概览、TOP、流量详情、流记录、流路径、地理与网络、威胁情报、离线 pcap | ✓ | ✓ | ✓ | ✓ |
| 运行中备份到 S3（可选：离开本机前加密） | ✓ | ✓ | ✓ | ✓ |
| 账号数 | 3 | 10 | 不限 | 不限 |
| 报表和页面 | 「traffic66 未注册版」水印 | 无水印 | 无水印 | 无水印 |
| 企业正式（生产）使用 | – (仅限评估，少于 32 天) | ✓ | ✓ | ✓ |
| 发现、账单（按产品线、计费池、IP 组或单 IP 统计，95 分位与总量计费带金额，导出、月度账单）、接口核对、资产清单 | – | – | ✓ | ✓ |
| 客户账单（客户、合同、冻结的发票）和上游成本（供应商、链路、成本合同、毛利、供应商对账单） | – | – | ✓ | ✓ |
| 只读账号、嵌入图表、上传自己的 logo | – | – | ✓ | ✓ |
| LDAP / Active Directory 登录、syslog 发送到 SIEM | – | – | ✓ | ✓ |
| 流量报警（邮件和 Webhook）、定期报表邮件 | – | – | ✓ | ✓ |
| 白标（使用你自己的产品名称） | – | – | – | ✓ |
| 价格 | 免费 | 联系购买 | 联系购买 | 联系购买 |

提供订阅和买断两种许可。购买请把每个页面底部显示的安装编号发送到 route66traffic66@gmail.com。
