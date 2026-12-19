[English](MANUAL.md) | **中文** | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — NetFlow、sFlow 和 IPFIX 采集器与流量分析器

一个程序搞定 sFlow、NetFlow 和 IPFIX 流量分析：谁在占用带宽、流量去了哪里、统计结果与设备自身的接口计数器是否对得上，在 Web 界面和终端界面中展示。

可自托管的 ntopng、ElastiFlow、pmacct 加 Grafana，或 PRTG 和 SolarWinds NTA 流量分析模块的替代方案，用于网络监控（network monitoring）、带宽监控（bandwidth monitoring）、流量大户排行（top talkers）、DDoS 与扫描检测以及 pcap 分析，无需 Elasticsearch、Kafka 或单独的数据库。

- Windows、Linux、macOS 都只有一个可执行文件；无需安装数据库，可离线使用。
- 流量数据只留在你自己的服务器上：没有遥测，不向我们或任何云服务发送数据。traffic66 只连接你自己配置的地方（DNS 解析服务器、用 SNMP 读取的设备、syslog 或 LDAP 服务器），或在你点击更新时下载地理数据库。
- 任意 UDP 端口均可接收 sFlow v5、NetFlow v5/v9 和 IPFIX，也可在本机网卡上直接抓包。
- 用接口计数器（sFlow 或 SNMP）校验自己的统计结果，并说明对不上的原因。
- 找出扫描、暴力破解、横向移动、异常上传、泛洪和威胁情报流量，采样数据同样适用。
- `traffic66 capture.pcap` 直接分析抓包文件，无需任何配置。
- 支持 16 种语言。非商业使用免费；公司可免费评估不超过 32 天，之后需要商业许可（[许可](#licence)）。

![概览：未处理的发现、按应用划分的带宽与昨天同一时间对比、主要客户端和服务](images/overview.png)

<sub>所有截图均来自 `traffic66 demo`，一个模拟的公司网络。</sub>

<a id="contents"></a>

## 目录

1. [快速开始](#1-quick-start)
2. [示例](#2-examples)
3. [用户与密码](#3-users-and-passwords)
4. [在设备上配置流导出](#4-send-flows-from-your-devices)
5. [确认流数据已到达](#5-check-that-flows-arrive)
6. [接口与计数器](#6-interfaces-and-counters)
7. [名称、国家/地区与威胁情报列表](#7-names-countries-and-threat-lists)
8. [使用 Web 界面](#8-using-the-web-ui)
9. [离线 pcap、终端界面、本地抓包](#9-offline-pcap-terminal-ui-local-capture)
10. [选项与数据](#10-options-and-data)
11. [安全与故障排查](#11-security-troubleshooting)
12. [安装、升级、反向代理、监控](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. 快速开始

1. 从这里下载对应系统的压缩包： [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 解压后运行程序：

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows：解压 `traffic66-windows-amd64.zip`，运行 `traffic66.exe`。双击运行时它在通知区域显示一个图标：浏览器自动打开 Web 界面，日志写到数据目录的 `traffic66.log`，图标菜单里的 **Exit** 会正常停止它。从终端启动时它在终端里运行，按 Ctrl+C 停止。

macOS：先在该目录运行 `xattr -dr com.apple.quarantine .`。

然后：

- Web 界面：`http://<服务器IP>:8066`，监听所有网卡。
- 登录：用户 `admin`，密码 `traffic66`。首次登录必须设置新密码。
- 把设备的流量导出指向服务器 IP：sFlow UDP 6343，NetFlow v5/v9 UDP 2055，IPFIX UDP 4739（监听所有网卡；每个端口都接收所有协议）。
- **Linux 可选：** 不改系统设置也能直接用。以后如果 `netstat -su` 显示接收缓冲错误在涨，再考虑调大 `net.core.rmem_max`；命令见下面 Linux 服务示例。

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. 示例

<a id="command-cheat-sheet"></a>

### 命令速查

| 用途 | 命令 |
|---|---|
| 采集 sFlow 6343、NetFlow v5/v9 2055、IPFIX 4739（默认） | `./traffic66` |
| 只收 sFlow，UDP 6343 | `./traffic66 -listen sflow=:6343` |
| 只收 NetFlow v5/v9（2055）和 IPFIX（4739） | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| 换 UDP 端口 | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| 采集器只绑定一个 IP | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Web 界面绑定指定 IP 和端口 | `./traffic66 -addr 10.0.0.5:8080` |
| Web 界面只允许本机访问 | `./traffic66 -addr 127.0.0.1:8066` |
| Web 界面用 HTTPS | 新安装默认开启；`./traffic66 -tls` 强制开启 |
| Web 界面用明文 HTTP | `./traffic66 -http` |
| 数据目录 | `./traffic66 -data /var/lib/traffic66` |
| 流明细保留 7 天 | `./traffic66 -retention-days 7` |
| 内存：数据库用 20% 内存 | `./traffic66 -memory 0.20` |
| 列出可抓包的网卡 | `./traffic66 interfaces` |
| 抓本机网卡（Linux） | `sudo ./traffic66 -capture eth0 -listen ""` |
| 抓本机网卡（macOS） | `sudo ./traffic66 -capture en0 -listen ""` |
| 抓本机网卡（Windows，需要 Npcap） | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| 设置或重置 admin 密码（用了 -data 就加上） | `./traffic66 passwd` |
| 设置随机 admin 密码并打印 | `./traffic66 passwd -generate` |
| 添加用户或修改其密码 | `./traffic66 passwd -user alice` |
| 列出用户 | `./traffic66 passwd -list` |
| 只对本次运行生效的密码（脚本、容器） | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| 在 traffic66 机器上打开终端界面 | `./traffic66 tui` |
| 终端界面连接远程服务器 | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| 终端界面语言 | `./traffic66 tui -lang ja` |
| 分析抓包文件 | `./traffic66 capture.pcap` |
| 向采集器发送测试流量 | `./traffic66 simulate -to 192.0.2.50` |
| 用模拟设备运行演示 | `./traffic66 demo` |
| 全部选项 | `./traffic66 serve -h` |

Web 界面语言：菜单底部切换（没有命令行参数）。更多：`traffic66 serve -h`。

<a id="device-configuration"></a>

### 设备配置

`192.0.2.50` 为 traffic66，`192.0.2.1` 为设备；超时和采样率见[第 4 节](#4-send-flows-from-your-devices)。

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

### 开放防火墙

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

采集器端口只对向本服务器导出数据的设备开放。

采集器保留的状态量是有上限的。所有 NetFlow 和 IPFIX 导出器合计最多保留 100,000 个模板、1,048,576 个模板字段，以及 32 MB 等待模板的数据集，另外最多保留 250,000 条等待采样率的记录；单个导出器会话最多保留 512 个模板，单个源地址最多可打开 256 个观测域。该表可容纳 10,000 个导出器（sFlow 代理：10,000 个，单个源地址最多 1,024 个）。表满时，尚未送来任何记录的导出器会把位置让给新的导出器，静默超过 10 分钟的导出器也是如此。持续送来记录的导出器保留其位置。

### Web 界面只在本机，通过 SSH 访问

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### 作为服务运行：Linux（systemd）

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

接收缓冲的建议（见[快速开始](#1-quick-start)）在这里同样适用——不调的话，负载高时内核可能丢弃流数据报：

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # 应输出 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### 作为服务运行：Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66 以 Windows 服务运行：`Stop-Service traffic66` 和 Windows 关机都会让它平稳停止，日志写到数据目录的 `traffic66.log`。以前按计划任务设置的安装照样能用，但停止任务会立即结束程序；要换成服务，先 `Unregister-ScheduledTask -TaskName traffic66`，再运行上面几行。

### 作为服务运行：macOS

解压到 `/usr/local/traffic66`，去掉隔离标记，运行 `traffic66 passwd -data "/Library/Application Support/traffic66"`，再用 LaunchDaemon 启动：`ProgramArguments` 为程序、`-data` 和该目录，并设置 `RunAtLoad` 和 `KeepAlive`。

<a id="3-users-and-passwords"></a>

## 3. 用户与密码

新安装的 traffic66 用 `admin` / `traffic66` 登录，首次登录会先要求设置新密码，之后才显示其他内容（演示模式保持 `traffic66`）。此后在菜单底部的 **账户** 中修改自己的密码；管理员（`admin`）还可以在那里添加和删除用户，并重置他们的密码。也可以用 LDAP / Active Directory 账号登录（[见下文](#用-ldap--active-directory-登录)）。

用户以加盐哈希的形式保存在数据目录下的 `password` 文件中。同样的操作也可以在 traffic66 主机上用一条命令完成（如果 traffic66 运行时使用了 `-data …`，命令中也要加上）：

| 操作 | 命令 |
|---|---|
| 修改 `admin` 的密码 | `traffic66 passwd` |
| 添加 `alice`，或修改她的密码 | `traffic66 passwd -user alice` |
| 删除 `alice` | `traffic66 passwd -user alice -delete` |
| 列出用户 | `traffic66 passwd -list` |

更改立即生效。除管理用户外，所有用户权限相同。用于脚本和容器时，`TRAFFIC66_PASSWORD=…`（或 `-password`）使本次运行只接受 `-user` 及该密码；密码文件里的账号保留但不使用，网页和 `/api/users` 也不能管理用户和密码（返回 `409 accounts_fixed`）。同一地址在一分钟内输错五次密码，会被封禁一分钟。

`-password` 选项也能做到同样的事，但已弃用：命令行上的密码在进程列表中看得到，请改用 `TRAFFIC66_PASSWORD` 或密码文件。`traffic66 tui -password` 同样如此。

<a id="4-send-flows-from-your-devices"></a>

### 用 LDAP / Active Directory 登录

持有企业版或 MSP 版许可证时，可以让员工用公司目录账号登录。以 `admin` 身份在 **设定 → 第三方认证** 中设置，或在命令行指定：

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

| 参数 | |
|---|---|
| `-ldap` | `ldaps://主机`（端口 636），或 `ldap://主机`（389，会用 StartTLS 加密） |
| `-ldap-bind-dn` | 能读取用户和组的服务账号；密码来自 `-ldap-bind-password-file`、`-ldap-bind-password-cmd` 或 `TRAFFIC66_LDAP_PASSWORD` |
| `-ldap-base` | 查找用户的位置 |
| `-ldap-group` | 组内成员可以登录；留空则用户过滤器找到的人都可以 |
| `-ldap-admin-group` | 组内成员以管理员身份登录 |
| `-ldap-preset` | `ad`（默认）或 `openldap`：决定下面的过滤器 |
| `-ldap-user-filter`、`-ldap-group-filter`、`-ldap-name-attr` | 修改预设的过滤器 |
| `-ldap-ca` | 目录服务器证书的 CA（PEM），系统自带的 CA 不包含它时使用 |
| `-ldap-insecure` | 允许不用 StartTLS 的 `ldap://`；此时密码以明文经过网络 |

在页面上保存的设置存放在数据目录的 `ldap.json` 中（含服务账号密码，只有运行 traffic66 的用户能读），此后优先于命令行参数。页面上的 **测试** 会一步步执行登录（连接、服务账号、查找用户、密码、组），并显示停在哪一步，不需要先保存。

登录过程：服务账号先找到与输入名称唯一匹配的条目（AD 上是 `sAMAccountName` 或 `userPrincipalName`，OpenLDAP 上是 `uid`；AD 中已禁用的账号查不到），traffic66 用该条目绑定来验证密码，再检查此人所在的组。AD 的嵌套组会被计入。名称匹配到两个条目、密码为空，或不在任一组中的人，都会被拒绝。

- 与本地账号同名时，总是指本地账号，不会去查目录。`admin` 始终是本地账号，目录不可用时用它登录。
- 目录用户以目录中的名称登录，所以 `Alice` 和 `alice@corp.example` 是同一个人。
- 在目录中被禁用或移出组的人，五分钟内会话失效。目录暂时连不上时，已登录的会话继续有效，新登录会提示目录不可用。
- 目录管理员可以修改系统设置，但不能管理本地账号和目录设置，这些只由本地 `admin` 管理。
- 许可证到期后目录登录停止；本地账号和其他功能照常工作。
- 程序使用的登录方式（API token、Basic 认证）只适用于本地账号。

## 4. 在设备上配置流导出

`192.0.2.50` 为 traffic66，`192.0.2.1` 为设备。活动流超时设为 60 秒，让 NetFlow/IPFIX 设备导出采样器选项，并在**每个接口上做入向采样**（或只在边界接口上）：这样每个报文只计算一次。sFlow 采样率：1 Gb/s 约 1:1000，10 Gb/s 用 1:4096，40/100 Gb/s 用 1:8192。

Cisco、华为、H3C、Juniper、Arista、MikroTik 和 softflowd 的配置：[示例 → 设备配置](#device-configuration)。

<a id="5-check-that-flows-arrive"></a>

## 5. 确认流数据已到达

只要设备发来任何数据，几秒内就会出现在 **设定** 中：协议、采样率、丢包、它所采样的接口，以及状态不是绿色时需要修正什么。sFlow 的丢包分为途中丢失（如果 `netstat -su` 显示缓冲区错误，请调大 `net.core.rmem_max`）和设备自身丢弃的样本。

刚启动时稍等一下是正常的：图表大约晚 1 分钟；NetFlow v9/IPFIX 的数据要等设备的模板到了才能解析；设备还没报告采样率时，记录最多暂存 5 分钟（`-sampling-wait`），之后按 1:1 计入，并在这里标出。

![设定：每台设备的协议、采样、丢包以及需要修正的地方](images/sources.png)

某台设备没有出现？运行 `sudo tcpdump -ni any udp port 6343 or udp port 2055 or udp port 4739`：什么都抓不到，说明是路由、防火墙或设备配置的问题；能抓到报文但 **设定** 中没有，说明是本机防火墙或 `-listen` 的问题。在另一台机器上运行 `traffic66 simulate -to 192.0.2.50`，可以用模拟设备测试链路。

<a id="6-interfaces-and-counters"></a>

## 6. 接口与计数器

流统计是估算值（样本数 × 采样率）。**接口对账** 将其与设备的接口计数器（sFlow 计数器，或通过名称中的 `snmp` 行使用 SNMP）比对，并说明差异的原因：有接口未采样、同一流量被采样两次、途中丢包，或采样率未知。每个接口有一张 bits/s 图和一张 packets/s 图，入向为绿色、出向为蓝色，计数器以虚线显示。

每一行上，**✎** 设置名称和简短标识（如 *uplink*），**☆** 把它设为默认接口（★），各页面打开时就看它。

只在部分接口上采样的设备，也会显示这些流另一端的接口。这些 **对端接口** 列在最后，字号更小、呈灰色：它们只包含经过采样接口的流量。采样接口通过 sFlow 数据源或 flowDirection 字段（IPFIX 61）得知；没有该字段时，取承载设备 90% 流量的接口。

![接口对账：每个接口的流量，以及流量估算值与设备计数器并列对比](images/interfaces.png)

traffic66 已经做了这些处理：使用设备实际生效的采样率，等待未知的采样率，补偿导出丢失，把长流分摊到其持续的各分钟，并为 NetFlow/IPFIX 按每包加上 18 字节以太网开销（`-l2-overhead`）。

<a id="7-names-countries-and-threat-lists"></a>

## 7. 名称、国家/地区与威胁情报列表

点击任意地址并选择 **起个名字…**，或使用 **台账**。名称保存在数据目录下的 `inventory.txt` 中：

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # 合并计费的产品线（企业版、MSP 版）
```

私网地址段始终视为自有网段。点击 **保存** 后即生效，无需重启。

国家/地区和网络（AS）开箱即用，使用 DB-IP 的免费 Lite 数据库（[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)，"IP Geolocation by DB-IP"，[db-ip.com](https://db-ip.com)）；**设定** 可以更新它们，或换用 MaxMind GeoLite2、IPinfo Lite 或 IPtoASN 文件。地图轮廓：[Natural Earth](https://www.naturalearthdata.com)。

![地理与运营商：世界地图上按国家/地区显示的外部流量](images/geo.png)

威胁名单在 **设定 → 情报源** 中上传：文件或粘贴的文本，每行一个地址、网段或 AS 号（`AS64500`），也可以是 CSV 导出文件，每行取第一个地址。名单上传后立即对之后到达的流量生效，可以附带备注和到期日期，到期后不再命中。traffic66 不会自动下载任何名单。同一页的 **可信地址** 不会被任何名单命中，例如自有的扫描器或 DNS 服务器。放在 `<data>/threats/<name>.txt` 的文件也会在启动时读取。命中结果显示在 **威胁情报** 中，并附带对端的国家/地区和运营商（AS）。**回溯检索** 会用一份名单检索最近 30 天的流记录，上传之前发生的通信也能找到（企业版、MSP 版）。

![威胁情报：一台内部主机正在向威胁情报列表中的地址发送数据](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. 使用 Web 界面

每个页面上的每个值都可以点击：**只看它** / **排除它**（过滤条件对所有页面生效）、**看它的流记录**、**查看详情**（关于一台主机或一个服务的页面）、**起个名字…**、**在外部网站查询**、**复制**。

| 页面 | 显示什么 |
|---|---|
| 概览 | 当前带宽、所选时间范围内的流量、活跃的内部和外部主机，以及流与设备计数器的吻合度；按应用划分的带宽（合计、入站或出站），与昨天或上周对比；流量方向和协议；主要客户端和服务；发现；采集状态 |
| TOP | 前 66 名会话，可按任意列排序，或按应用、网络、网段、设备、封装、VLAN 分组；前 33 名通信方 |
| 流量明细 | 环形图：服务器及其客户端（或反过来），以及服务 |
| 流向 | 主机 → 应用 → 国家/地区，或客户端 → 服务 → 服务器，或按网段 |
| 接口对账 | 每个接口随时间的流量与其计数器对比；名称、标识、默认接口 |
| 流记录 | 单条流记录，每 5 秒实时更新，或任意时间范围 |
| 发现、威胁情报 | 需要处理的问题（[见下文](#findings)）；与列表中地址的流量 |
| 地理与运营商 | 按国家/地区显示的世界地图，网络（AS）随时间的变化 |
| 集成 | 把发现发送到 syslog 收集器（[见下文](#sending-findings-to-a-collector)），以及供其他平台使用的链接；企业版和 MSP 版可用 |
| 设定 | 分页：**设定**（设备、采样、丢包、SNMP、数据库）、**台账**（名称）、**账户**、**注册与购买**（安装编号、许可证、Logo） |
| 离线 pcap 分析、数据清理 | 抓包文件（[见下文](#9-offline-pcap-terminal-ui-local-capture)）；删除旧数据 |

页面上方有：**接口**（全部，或某一个采样接口；此时流量类页面只显示经过它的流量）、时间范围（15 分钟、30 分钟、1 小时、6 小时、12 小时、24 小时、7 天、30 天，或自定义；按钮显示为 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D：M 分钟、H 小时、D 天、W 周）、自动刷新（按时间范围每 20 到 60 秒一次），以及精确指向当前视图的 **复制链接**。语言和颜色主题（浅色、黑、青、桔、午夜蓝；点按钮切换到下一个）在菜单顶部的 Logo 下面，同一处还显示版本和注册状态。图表在数据完整处结束：NetFlow/IPFIX 取决于设备导出的延迟（最多 2 分钟）。超过 6 小时的时间范围从整点开始；单个接口选 7 天或 30 天时读取流明细，因此更慢，且最远只能回溯到明细的保留期限。

![TOP：前 66 名会话，可按任意列排序](images/topn.png)

![流量明细：以环形图显示服务器及其客户端、服务及其服务器](images/traffic.png)

![单台主机的详情：与它相关的发现、它的流量、在和谁通信、服务、国家/地区和最新流记录](images/detail.png)

![流向：哪台主机在访问哪个国家/地区的哪个应用](images/paths.png)

![中文界面的概览](images/overview-zh.png)

<a id="findings"></a>

### 发现

每 5 分钟检查一次最近 10 分钟的数据；持续一小时的行为是一条不断增长的发现。

| 发现 | 含义 |
|---|---|
| 扫描、端口扫描 | 向许多主机的同一端口，或一台主机的许多端口发送小探测包 |
| 暴力破解 | 对登录服务的大量短连接 |
| 横向移动 | 向此前从未提供过文件共享或远程管理的内部主机发起此类会话 |
| 异常上传 | 10 分钟内向新地址发送 100 MB，且为返回量的三倍 |
| 泛洪 | 每秒 20,000 个以上小包发往同一地址，达到其平时速率的十倍 |
| 威胁情报 | 与列表中地址的流量 |
| 国家/地区策略 | 与 **设定 → 情报源** 中设定的国家/地区的通信；来自该国家/地区的连接，在内网主机回应后才计入（企业版、MSP 版） |

来自内网的为高，来自互联网的为低。**已处理** 关闭一条发现，**不是问题** 则永久关闭它。横向移动和异常上传需要一天的历史数据。在 1:4096 采样下，演示中的攻击仍被完整发现；非常小规模的扫描可能被采样掩盖。

**流量限值（Enterprise、MSP）。** 在清单里加 `watch` 行，产品线或单个地址越出限值时就会通知：`watch Shop min=20M drop=50% for=10m`、`watch 203.0.113.10 dir=in max=2G`。名称是产品线或地址；`max`、`min` 是每秒比特数（可带 k、M、G）；`surge`、`drop` 是比一周前同一时刻高出或低了多少百分比；`dir` 为 `in`、`out` 或 `total`（默认）；`for` 是限值要持续多少分钟，5 到 60（默认 10）。每条被打破的限值是一条发现（下限和突降为高，上限和突增为中），像其他发现一样送往收集器；恢复后再跟一条“已回到限值内”。完全没有流量到达时不会报告。突增、突降与最近四周同一时刻的中位数比较（至少需要一个更早的周，且基线不低于 100 kbit/s）。发现会写明流量是和谁之间的（增减最多的地址和端口）；限值被打破期间始终是同一条发现，流量离开限值并留出 10% 余量后才关闭；“已回到限值内”会写明持续了多久和峰值。“集成”页的“流量上下限”标签显示每条规则的状态，可依据最近 30 天给出建议值，并可在加入前用最近 7 天试跑（Test）。

**邮件和 Webhook 报警（Enterprise、MSP）。** “集成”页的“流量报警”标签会自动盯住流量最大的单个地址，只在其中某个地址流量突增或突降时发邮件和 Webhook，别的都不发。被盯的地址是产品 VIP（`product` 行里 `vip=` 的地址）中最近 7 天最忙的一小时达到阈值附近的那些（默认 3 Gbit/s）；每天重新挑一次，按流量从大到小，最多 200 个。每个地址按突增、突降规则判断：与最近四周同一时刻的中位数比较，所以白天忙、夜里闲的地址只在平时高于阈值的时段被判断。默认突增 100%、突降 50%、持续 10 分钟，四个值都可以改。每小时最多发 30 封（可改）；超出的报警会被计数，等这一小时有余量时合成一封汇总发出。恢复时不发消息。某台设备平时在这个时段有数据（一周前同一时段占流量至少 1%）却完全没有送来记录时，不报突降，免得把采集中断当成流量下跌。自己写了 `watch` 行的地址交给那一行处理。邮件经你的 SMTP 服务器发出（TLS、STARTTLS 或不加密，可带登录）；Webhook 发 JSON，或企业微信、钉钉、飞书、Slack 的文本消息（不支持钉钉的加签，请用它的关键词或 IP 安全设置）。**测试**会两种方式各发一条。设置保存在数据目录的 `notify.json`，因为里面有 SMTP 密码，只有服务用户能读。聊天工具的 Webhook 地址里带着它的密钥，所以用 API 令牌读取设置时，Webhook 只显示主机名，发送出错时也只提主机名。云主机的元数据地址（169.254.169.254 及 169.254.0.0/16 的其余地址、fd00:ec2::254、100.100.100.200）不能用作邮件服务器或 Webhook，经域名解析到这些地址的也一样；Webhook 若以重定向作答，这个应答就是结果，不会跟随跳转。消息是英文。

**定期报表邮件（Enterprise、MSP）。** “集成”页的“定期报表”标签在服务器时钟的指定整点，把前一天、前一周（周一到周日）或前一个月的报告页通过“流量报警”标签里设置的邮件服务器发出，发给它自己的收件人；没填收件人时发给报警的收件人。邮件是纯文本：流量的总量、平均、峰值和 95 百分位，流和内部主机数，最忙的 20 个接口的 95 百分位，排名靠前的主机、应用和国家/地区，以及按严重程度统计的发现数。开启后的第一份报告是下一个完整周期的。没发出去的报告半小时后重试；traffic66 停着期间到期的报告在它再次启动时补发，只补最近一个周期。**立即发送最近一期**会马上发出最近一个完整周期。设置保存在数据目录的 `report-mail.json`。

![发现：攻击的每一步，均通过 1:4096 的 sFlow 采样发现](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### 流量统计和只读账户

**账单**页把全部计费对象并排展示：汇总卡（总量、入向、出向、线内流量、对象数、上期）、趋势图，以及按产品线、IP、子网或全部对象分组的表格，每行有占比、上期、变化和 95 计费值。时间范围可选今天、7 天、30 天、本月、上月或自定义；粒度按日或按月；可搜索、排序，点一行看它的按日明细、成员拆分和冻结账单。产品线是合并计费的一组 VIP：在**台账**里选类型“VIP 组”，填组名（如“A产品外网”）和 VIP（多个用逗号分隔）；写在台账文本里就是 `product <名称> vip=203.0.113.10,203.0.113.11`（一个地址只能属于一个组）。 分组可按产品线、IP 组（台账 `net` 行）、单 IP、子网或全部对象，每页 50 行。查询框可直接打开一份账单：输单个 IP、多个合并计费的 IP 或 CIDR 网段；写得接近但不对会被拒绝并给出推荐写法。点组里的成员可下钻到该单 IP，面包屑可返回。

**导出**把同样的数字写成文件：CSV 或 JSON，整组一份或按组拆分多个文件打包 zip，文件名可自定——占位符 `{object}`、`{group}`、`{month}`、`{date}`、`{from}`、`{to}` 会自动填充，不能用的文件名会被拒绝并给出建议名。文件带口径说明（入向加出向、线内只算一次、采样的流记录、窗口与完整性），离开页面也说得清数字的含义。每个结束的月份还会按产品线冻结为**月度账单**（按小时数字、SHA-256、永不改写），在表格下方列出，可下载、打印和校验。账单需要企业版或 MSP 版许可证，还可以按整个子网计费。

**计费。** 产品线可以在清单行上带价格，账单页随即在量旁边显示金额：本期应计、月底预测、上期账单。`product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` 按五分钟样本的 95 分位计费——整月最高 5% 的样本弃置，每样本取入向与出向较高者（`dir=max`，默认；另有 `dir=in`、`dir=out`、`dir=sum`）——`commit` 是保底，始终计费。`product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` 按总量计费（`dir` 默认入加出），含包量免费，超出按 GB 计。`tiers=10TB:10,50TB:8,*:6`（总量）或 `tiers=100Mbps:3000,*:2000`（95 分位）把超量分档定价，代替单一单价。`pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` 把多条产品线和单地址合并计费：样本先合并再算，保底或含包量共享；成员名空格写 `_`，成员行不显示自身金额，不会重复计。`currency ¥`（或 `currency $ 2`）规定金额写法，默认日元无小数。五分钟样本只为已定价对象保存，保留 13 个月；没有计费字段的行只显示量和 95 值，不猜金额。

**客户账单。** 客户账单页（在导航中，随 Enterprise 与 MSP 许可提供）按合同向客户计费。客户有币种、税率和时区；合同写明所计费的产品、起止时间、每个周期开始的日期，以及各条明细：度量（95 分位、峰值、平均值或总量）、方向、单位、最低值、阶梯价格、固定费用和折扣。周期进行中可以预览。结束后即被冻结：账单连同其依据的测量数据只写入一次，附带 SHA-256，永不更改；更正是新版本，撤回是作废，二者都须写明原因。依据不完整测量数据的账单只在请求时冻结，并附带随之保留的原因。审计日志把每次更改链接起来，页面会校验该链和每个文件。账单可导出为 CSV 或 JSON，并打印为 A4 页。全部保存在数据目录的 `billing` 文件夹中，并会进入备份。

**上游成本。** 管理员在同一页上还能看到第二组标签，管带宽的成本：**供应商**、**链路**、**成本合同**、**对账单**、**毛利**，以及它们自己的**审计**日志。链路是某台设备的一个接口——上游的端口、交换中心的端口。供应商合同在客户合同写产品的地方写链路，按同样的规则（计量方式、方向、最低消费、阶梯、费用、折扣）用链路测得的速率计价；它的周期与发票一样可以预览、冻结、更正和作废，冻结后的账单附有测得速率的图和百分位标线。为此，接口计数器按 5 分钟速率保留 13 个月；计数器覆盖不到一半的 5 分钟区间（采集中断、计数器归零）不算作测量值。**供应商账单：**可以把供应商为某个周期实际开出的账单记在我方算出的账单旁边，差额按金额和百分比显示（低于 1% 为绿色，低于 5% 为黄色）。**毛利**取一个日期，对包含该日期的每份合同的周期，把客户收入与供应商成本相对照；成本按各客户承载的流量分摊，没有任何客户流量承载的成本显示为未分摊。金额按第一个供应商的币种相加；其他币种的金额单独列出，不做换算。这些数据都保存在数据目录的 `cost` 文件夹中，并包含在备份里；与客户账单一样，需要 Enterprise 或 MSP 许可证。

管理员可以在**集成**页给业务方开只读账户，绑定一个 VIP 或一条产品线。它和普通账户一样登录，但只能看所绑定对象的流量统计：时间窗口最长 14 天，每分钟最多查询 60 次，不能访问其他页面，也不能做任何修改。只读账户不能自己改密码，由管理员重置。它可以导出自己的数字、下载自己产品线的冻结账单；无论请求什么分组，服务端都把每个回答收窄到绑定对象。

## 9. 离线 pcap、终端界面、本地抓包

**离线 pcap 分析** 用相同的页面查看抓包文件（pcap、pcapng），与实时数据分开：`traffic66 a.pcap b.pcapng` 在 127.0.0.1 上启动并打开浏览器（最多 3 个文件，3 GB；按 Ctrl+C 删除导入的数据），也可以在该页面上传最多 3 个 50 MB 的文件。一次分析一个文件，每个文件有自己独立的数据库：在文件所在行点 **分析**，所有页面都显示该文件，顶部的栏可切换到另一个文件。它分析的是流，而不是包内容。IP 分片不重组：首片之后的分片没有端口，会单独记成一条流。时间范围取自包内时间戳，直接调用 API 时需传入覆盖该范围的 `from` 和 `to`。

![离线分析：抓包文件及其包数、流数和时间](images/sandbox.png)

**终端界面**：在 traffic66 主机上运行 `traffic66 tui`，或 `TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`。
三个页面：**1 Top**（按速率排列的客户端、服务端、应用、端口、运营商（AS）和国家/地区，← → 切换，Enter 打开操作），**2 接口**（每台设备、每个接口的速率、利用率和对账，以及设备的采样率和丢失；Enter 展开趋势和 Top 主机/应用），**3 搜索**（按 `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1` 这类条件查流记录）。按键：`/` 筛选，Backspace/`c` 删除/清除，`t` 时间范围（5 分钟到 24 小时），`u` 比特/秒、字节或包/秒，`p` 暂停，`+`/`-` 刷新间隔，`w` 在浏览器中打开同一视图，`?` 帮助，`q` 退出；`-lang` 选择语言，`NO_COLOR` 关闭颜色。

![终端界面：Top](images/tui-top.png)

![终端界面：接口](images/tui-interfaces.png)

**本地抓包** 从本机网卡生成流，最好是接到交换机镜像端口的网口：`traffic66 interfaces` 列出网卡，`-capture eth1` 开始抓包。在 Windows 上：

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux 需要 root 或 `setcap cap_net_raw,cap_net_admin+ep`，macOS 需要 root，Windows 需要 [Npcap](https://npcap.com)。抓到的流显示为来自设备 `127.0.0.1`。本地抓包没有设备接口和计数器，因此 **接口对账** 对它没有可对比的内容。

<a id="sending-findings-to-a-collector"></a>

### 把发现发送到日志采集器

持有企业版或 MSP 版许可证的安装可以在每个发现第一次出现时，把它发送到 syslog 采集器：

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` 可以是 `udp`、`tcp` 或 `tls`；`-syslog-min-sev` 是值得发送的最低严重程度；`-syslog-url https://traffic66.example.com` 会在每条消息里附上该发现的链接。`-syslog-ascii` 会转义所有非 ASCII 字符，适用于会弄乱 UTF-8 的采集器。

格式可以选择，因为哪种格式能直接被解析，取决于你已经在用什么：

| `-syslog-format` | 无需编写解析器即可读取的系统 |
|---|---|
| `cef` （默认） | ArcSight、QRadar、Splunk、Graylog、Elastic、Wazuh |
| `leef` | QRadar，原生支持 |
| `json` | Elastic 和 Splunk——字段名采用 Elastic Common Schema |
| `text` | 人 |

无论哪种格式，外层都是 RFC 5424，即使正文是纯文本，也带有发现的 ID、类型和采样率。

有三点让这些消息值得统计而不只是阅读。事件类型（`scan`、`brute`、`exfil` …）是固定的词，不随措辞或翻译变化，所以按它分组的仪表盘不会因为某句话改写而失效。一个发现就是**一个**事件、一个 ID，在第一次出现时发送，而不是每轮检测发送一次，所以一夜的密码猜测是一起事件，而不是四十起。采样率随每条消息一起发送：traffic66 基于采样数据检测，字节数和包数是估算值，采集器如果不知道这一点就直接相加，得出的数字没人能说清楚。

<a id="10-options-and-data"></a>

## 10. 选项与数据

`traffic66 -h` 会列出全部选项。最常用的：

| 选项 | 默认值 | |
|---|---|---|
| `-data` | 程序旁边的 `traffic66-data` | 数据目录 |
| `-addr` | `:8066` | Web 界面；`127.0.0.1:8066` 表示仅本机可访问 |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | UDP 采集器；留空则禁用 |
| `-retention-days` | `7` | 流明细保留天数；汇总数据保留 180 天 |
| `-min-free` | `auto` | 数据盘上保留的可用空间；低于它时提前删除最旧的流明细文件（汇总保留）；`0` 关闭 |
| `-memory` | `0.10` | 数据库缓存可使用的内存比例 |
| `-sampling-wait` | `5m` | 记录等待采样率的时间 |
| `-capture` | | 本机网卡（可重复指定） |
| `-no-dns` | | 不做反向解析 |

数据目录包含 `raw/`（明细，每小时一个文件）、`traffic66.duckdb`（汇总和计数器）、`password`、`inventory.txt`、`license.json`、你的 Logo 和数据库。备份用 `traffic66 backup`，恢复用 `traffic66 restore`（见 §12）；升级：替换程序文件。**数据清理** 删除早于 7–120 天的数据，或全部数据。这里也列出有已存流量的设备：删除某台设备会删掉它的流记录，并按剩余数据重建那些小时的汇总，适用于不该计入的设备（发送了伪造或错误数据、测试设备）。早于流记录保留期（`-retention-days`）的汇总无法重建，仍含它的份额。如果它还在发送，请先阻断。清理只删除流数据：计费数字和上游成本样本会保留。

<a id="device-locations"></a>

### 设备位置

设备清单页的一个标签页。它说明流来自哪里：每台发送流的设备所在的机房和机柜，以及它每个端口连到的运营商和线路编号。设备和端口会根据流自动出现；点击“编辑”，在一个表单里填写设备的机房、机柜以及每个端口的运营商和线路。只需填写一次，与名称一起保存在 `inventory.txt` 中（`device 192.0.2.1 Core router room=Room_1 rack=A03`、`iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`；空格写成 `_`）。程序不会用它查询任何东西。所有登录的用户都能看到，由管理员编辑。

<a id="licence"></a>

### 许可

以两份标准许可公开源码（[LICENSING.md](../LICENSING.md)）：非商业使用（个人、学校、慈善、科研、政府）适用 [PolyForm Noncommercial License 1.0.0](../LICENSE.md)；公司评估不超过 32 天适用 [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md)。其他用途，包括公司的生产使用，都需要商业许可。任何功能都不会被关闭。每个页面底部显示安装编号；把它发给作者，并把收到的 `license.json` 放进数据目录。联系方式：<route66traffic66@gmail.com>。

管理员也可以在页面上安装：**设定 → 注册与购买**，粘贴 `license.json` 的内容或选择该文件，然后点 **安装**。写入之前会先校验；被拒绝时会说明原因。

<a id="11-security-troubleshooting"></a>

**版本。** 标准版去掉评估水印，并使生产使用合法，账户上限提高到 10 个。企业版另外开放发现、流量统计、接口核对和资产清单页面，以及只读账户、嵌入图表、上传自己的 logo、syslog 输出和 LDAP / AD 登录。MSP 版再加上白标。本地网页账户：未注册 3 个，标准版 10 个，企业版和 MSP 版不限；只读账户和 LDAP / AD 登录不计入。

**白标。** 许可证包含白标时（MSP 档，或在其他许可证上加购），管理员可以在 **注册与购买 → 白标** 中设置客户自己的产品名称和帮助网址。之后除管理员外，所有人看到的都是这个名称而不是 traffic66：页面、浏览器标题、嵌入图表和导出文件名都会换掉；没有上传 logo 时，名称就是 logo。版本号、许可证和本手册也不再对他们显示。程序名、参数、文件、日志和监控指标名保持不变，脚本和监控不受影响。许可证到期后恢复显示 traffic66，设置的名称会保留，续期后自动恢复。

## 11. 安全与故障排查

放在反向代理后面时，见[反向代理](#reverse-proxy)。

新安装会用自己生成的自签证书通过 HTTPS 提供 Web 界面。已有的安装升级时保持原来的协议。无论哪种情况，任何安装（注册与否）都可以自己提供 HTTPS：

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls` 会为本机应答的每个名称生成证书，保存在数据目录里，重启后不变，到期前一个月自动更换，并在启动时打印它的 SHA-256 指纹。这样的证书没有任何机构信任，所以浏览器会警告一次：核对指纹，或下载 `https://<host>:8066/tls.crt` 并加入受信任的证书。私钥在有意义的系统上写成只有属主可读；在 Windows 上它与数据目录同样私密，旁边的密码文件也靠这一点保护。如果更想把证书放在代理上，前面加一层代理也可以：让 Web 界面只在本机（`-addr 127.0.0.1:8066`），放在 `caddy reverse-proxy --from traffic66.example.com --to 127.0.0.1:8066` 后面，或通过 SSH 隧道访问。应该避免的是在所有网卡上使用明文 HTTP，那样密码和会话 cookie 会以明文经过网络。UDP 端口只对你的设备放行。SNMP community 以明文保存；请使用只读 community。

HTTPS 也可以在页面里开启：**设置 → SSL 证书**。自签证书（本机生成、有效期一年、自动续期）和上传证书在所有安装上都免费；自动 Let's Encrypt 证书是注册功能。同一个端口随后同时应答 HTTP 和 HTTPS，HTTP 可以重定向到 HTTPS。自动证书需要本机能从公网到达：域名须解析到本机，80 和 443 端口须能到达本机（在 NAT 后面时做端口转发）——做不到时证书机构无法验证域名，请改用自签或上传证书。在页面里关闭 HTTPS 会删除保存的证书和私钥。给了 `-tls` 参数时以参数为准，页面只显示正在使用的证书。 新安装默认以自签证书开启 HTTPS；在设置 → SSL 证书可切回明文 HTTP，或用 `-http` 启动强制本次明文。已有安装升级时保持原有协议不变。

| 现象 | 解决方法 |
|---|---|
| "waiting for the sampling rate" | 导出采样器选项，或在设备行上使用 `unsampled` |
| 低于接口计数器 | 有接口未采样、丢包，或活动超时超过 60 秒 |
| 高于接口计数器 | 同一流量在两个接口或两台设备上被采样 |
| 忘记密码 | 在 traffic66 主机上执行 `traffic66 passwd` |
| `Conflicting lock is held` | 另一个 traffic66 正在使用该数据目录 |
| `address already in use` | 用 `-addr` 或 `-listen` 换用其他端口 |
| Windows："Windows 已保护你的电脑" | **更多信息** → **仍要运行** |

从源码构建：需要 Go 1.26 和 C 编译器，然后运行 `CGO_ENABLED=1 go build ./cmd/traffic66`。

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. 安装、升级、反向代理、监控

如何核对下载的文件、升级而不丢数据、把 traffic66 放在 nginx、Caddy 或 Traefik 后面，以及用 Prometheus 监控它。

<a id="verify-a-download"></a>

### 核对下载的文件

每个版本都附带 `SHA256SUMS` 文件、软件物料清单（`traffic66-sbom.cdx.json`，CycloneDX 格式），以及 GitHub Actions 生成的构建来源证明，证明压缩包是用本仓库的源码构建的。在下载文件所在的文件夹里运行：

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows（PowerShell）：`Get-FileHash traffic66-windows-amd64.zip` 会输出哈希值，它必须与 `SHA256SUMS` 中该文件那一行相同。`gh attestation verify` 需要 GitHub CLI，可选。

<a id="upgrade-and-roll-back"></a>

### 升级与回退

停止 traffic66，备份数据目录，替换程序文件，然后重新启动。作为 Linux 服务时：

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**备份。** 停止 traffic66 后，`traffic66 backup` 把数据目录打成一个 `.tar.gz`，并为每个文件记下 SHA-256，写完后读回校验才保留。`-no-raw` 不含流明细（占体积的大头），汇总数据仍在数据库里，所以过去的总量和计费数字不受影响。`traffic66 restore -check 文件` 随时可以检查快照；`traffic66 restore 文件` (只有改了数据目录时才加 `-data 目录`) 把快照恢复到一个空目录，加 `-force` 则把已有内容移到旁边，不会删除。请把快照放在另一块磁盘或另一台机器上。

**运行中备份到 S3。** 加上 `-s3-bucket`，traffic66 不用停就会把自己备份到 Amazon S3；用 `-s3-endpoint` 可以备份到兼容 S3 的存储（大多数自建存储还要加 `-s3-path-style`）。数据库按某一时刻的样子复制，复制期间照常收集流量，复制出的数据库和小文件（用户、授权、计费、证书）一起打成一个 `.tar.gz` 上传。每个流明细文件只传一次，之后的备份只记下已有的文件而不再重传，所以第一次之后每次只传数据库和新封存的小时。备份进行时，数据盘上要有约一个数据库大小的空余空间放复制品，而且是在磁盘保护保留的空间（`-min-free`）之外；空间不够就不开始备份。备份间隔从桶里最新一份备份算起，所以重启不会推迟备份；启动本身不触发备份，过期的会从启动起再等一个完整的 `-s3-every`，失败的半小时后重试。每个安装要用自己的目录（`-s3-prefix`）：目录里最新一份备份属于别的安装时，备份会被拒绝。账号密钥从 `AWS_ACCESS_KEY_ID` 和 `AWS_SECRET_ACCESS_KEY` 读取（临时凭证再加 `AWS_SESSION_TOKEN`）。默认每天备份一次，保留最新 30 份：`-s3-every` 改间隔（`0` 不备份），`-s3-keep N` 保留最新 N 份（`0` 全部保留）；更早的会删除，连同不再被任何保留备份用到的对象。归档目录里的流明细文件默认不上传，加 `-s3-archive` 才上传；恢复时它们放进数据目录的 `archive` 文件夹，traffic66 会在那里找到它们。备份里有数据目录里的一切，且不加密，其中包括密码哈希、授权、报警用的 SMTP 密码和 Webhook，以及 HTTPS 证书的私钥；请用只有这个安装能读的存储桶，开启静态加密，并使用 `https://` 地址（地址是另一台机器上的明文 `http://` 时，启动和 `traffic66 restore` 都会警告备份将以明文经过网络）。`-s3-sse AES256` 让存储用它自己管理的密钥加密每份备份，`-s3-sse aws:kms` 用 KMS 密钥加密（`-s3-sse-kms-key` 指定，不指定则用账户的默认密钥）；不设时按存储桶的默认设置，Amazon S3 上默认就是 AES256。自建存储没有配置加密时会拒绝这两个选项。设置 `TRAFFIC66_S3_PASSPHRASE` 后，traffic66 在本机先把每份备份加密再发送（AES-256-GCM，密钥由口令生成），存储里没有任何可读内容，只有备份的文件清单仍可读。一个文件夹里有了加密备份后，不带口令或口令不同的备份会被拒绝，`traffic66 restore` 也需要同一个变量。请把口令保存在本机以外的地方：没有它就无法恢复备份。开启加密后，每个流量文件会加密后再发送一次。`traffic66 restore -s3-bucket 桶名 -s3-list` 列出备份；`traffic66 restore -s3-bucket 桶名` 把最新一份（`-s3-backup 名字` 指定别的）恢复到空的数据目录，每个文件都先按 SHA-256 校验，全部通过才放到位。

回退时，停止 traffic66，放回旧程序并恢复备份。旧版本不会去猜测新数据格式写入的数据：它会停止并提示是哪个版本写入的。可以用另一个 `-data` 目录启动它，或换回新版本。每次启动时，如果数据上次是由其他版本写入的，日志会记录下来。

断电或 `kill -9` 之后，下次启动会根据流明细重建最近几小时的汇总，24 小时及更长的视图不会少数据，日志里也会写明。

<a id="reverse-proxy"></a>

### 反向代理

如果页面的地址与 traffic66 看到的地址不一致，traffic66 会拒绝登录和修改，这样其他网站就无法冒用你的身份。放在反向代理后面时，请让代理传递浏览器使用的主机名（`Host`、`X-Forwarded-Host` 或 `Forwarded` 头），或者告诉 traffic66 它的公开地址：

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

默认端口（https 的 `:443`、http 的 `:80`）写不写都可以。traffic66 必须位于主机名的根路径，不能放在 `/traffic66/` 这样的子路径下。因此被拒绝的请求，登录页和其他页面会明确说明原因，而不是显示“密码不对”。把 Web 界面限制在本机（`-addr 127.0.0.1:8066`），这样只能通过代理访问。

登录失败按「账户 + 客户端地址」计数：一分钟内失败五次，只锁定该地址上的那一个账户一分钟，不影响其他账户。直连时，客户端地址就是连接的来源地址。放在代理后面时，所有连接都来自代理本身，需要用 `-trusted-proxies` 指明代理，并让代理传递 `X-Forwarded-For`。traffic66 从这个头的末尾往前读，每个代理都在末尾加上连到它的地址：最后一个不属于所列代理的地址就是客户端，所以客户端自己写进这个头的地址不会被采信：

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

可以写单个地址，也可以写 CIDR 网段，逗号分隔（`-trusted-proxies 127.0.0.1,10.0.0.0/8`）。不配的话，traffic66 分不清代理后面的各个用户：针对某个账户的失败登录会全部记在代理地址名下累加，只读账户的限速也会被代理后面的所有人共享。只填写你自己控制的代理——受信任对端发来的这个头会被直接采信、不做核对，不是你的代理的对端一旦被信任，就能任意填报客户端地址。其他任何对端发来的这个头都会被忽略，这也是它默认关闭的原因。

协议也按同样的方式传递。代理终止 HTTPS、再以明文 HTTP 转发时，用 `X-Forwarded-Proto: https` 说明这一点；traffic66 随后给会话 Cookie 加上 Secure，证书受信任时发送 HSTS，并在开启「严格 HTTPS」（设置 → SSL 证书）时放行该请求。这个头只采信同一台机器上的代理（`127.0.0.1` 这类回环地址）和 `-trusted-proxies` 里列出的代理，其他对端发来的一概不信。`X-Forwarded-Host` 和 `Forwarded` 也只采信这些代理发来的；一个头里列了多个值时，以最后一个为准，那是 traffic66 前面的代理加上的。所以另一台机器上的代理要在那里列出。

**nginx**（默认的 `proxy_set_header Host $proxy_host;` 会发送内部地址，所以要设置）：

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

**Caddy** 会自动传递主机名，并为它申请证书：

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** 会自动传递主机名（`passHostHeader` 默认开启）；文件提供者的动态配置：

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

### 监控

`/metrics` 以 Prometheus 格式提供 traffic66 自身的运行状况：收到、拒绝和丢弃的记录数，每个采集端口的数据报数，写入错误和磁盘占用。和 Web 界面其他部分一样需要登录；给 Prometheus 建一个专用用户（`traffic66 passwd -user prometheus`）并填入它的密码：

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

### 命令行帮助

`traffic66 help` 列出所有命令；`traffic66 help <命令>` 或 `traffic66 <命令> -h` 显示该命令的选项和示例。

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
