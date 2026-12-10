[English](../README.md) | **中文** | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — NetFlow、sFlow 和 IPFIX 采集器与流量分析器

**▶ [在线演示（只读，示例数据）](https://githubflyideas.github.io/traffic66/demo/)**

一个程序搞定 sFlow、NetFlow 和 IPFIX 流量分析（IPv4 与 IPv6）：谁在占用带宽、流量去了哪里、统计结果与设备自身的接口计数器是否对得上，在 Web 界面和终端界面中展示。

流量数据只留在你自己的服务器上：没有遥测，不向任何地方上传。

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

- Web 界面：`http://<服务器IP>:8066`，监听所有网卡。
- 登录：用户 `admin`，密码 `traffic66`。首次登录必须设置新密码。
- 把设备的流量导出指向服务器 IP：sFlow UDP 6343，NetFlow v5/v9 UDP 2055，IPFIX UDP 4739（监听所有网卡；每个端口都接收所有协议）。
- 刚启动时没数据很正常，稍等一下：设备发来第一个包后几秒内就会出现在 **设定** 里，图表大约晚 1 分钟。NetFlow v9/IPFIX 要先等到设备的模板；设备还没报告采样率时，记录最多暂存 5 分钟（`-sampling-wait`），之后按 1:1 计入。
- 运行要求：不用装任何依赖。不要把 Web 界面直接暴露到公网：放在内网，或放在带 HTTPS 的反向代理后面。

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

- `./traffic66 restore 文件`  
  从快照恢复（`-check 文件` 只检查不恢复）。 只有改了数据目录时才加 `-data 目录`。

## 截图

账单按产品线、计费池、IP 组或单 IP 统计：95 分位与总量计费带应计金额、期末预测、导出和月度账单。

<img src="images/billing.png" alt="账单" width="100%">

<img src="images/overview.png" alt="概览" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/geo.png" alt="地理与运营商" width="49%"> <img src="images/interfaces.png" alt="接口对账" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

## 完整手册

Web 界面菜单中的 **帮助**；GitHub 上： [MANUAL.zh.md](MANUAL.zh.md)

支持 16 种语言。非商业使用免费；公司可免费评估不超过 32 天，之后需要商业许可（[许可](../LICENSING.md)）。

- **免费**：非商业使用（个人、学校、慈善、科研、政府）免费；公司评估不超过 32 天免费。其他用途需要商业许可。详见 [LICENSING.md](../LICENSING.md)。

| | 免费版 | 标准版 | 企业版 | MSP 版 |
|---|---|---|---|---|
| 流量采集、概览、TOP、流量详情、流记录、流路径、地理与网络、威胁情报、离线 pcap | ✓ | ✓ | ✓ | ✓ |
| 账号数 | 3 | 10 | 不限 | 不限 |
| 报表和页面 | 「traffic66 未注册版」水印 | 无水印 | 无水印 | 无水印 |
| 企业正式（生产）使用 | – (仅限评估，少于 32 天) | ✓ | ✓ | ✓ |
| 发现、账单（按产品线、计费池、IP 组或单 IP 统计，95 分位与总量计费带金额，导出、月度账单）、接口核对、资产清单 | – | – | ✓ | ✓ |
| 客户账单（客户、合同、冻结的发票）和上游成本（供应商、链路、成本合同、毛利、供应商对账单） | – | – | ✓ | ✓ |
| 只读账号、嵌入图表、上传自己的 logo | – | – | ✓ | ✓ |
| LDAP / Active Directory 登录、syslog 发送到 SIEM | – | – | ✓ | ✓ |
| 白标（使用你自己的产品名称） | – | – | – | ✓ |
| 价格 | 免费 | 联系购买 | 联系购买 | 联系购买 |

提供订阅和买断两种许可。购买请把每个页面底部显示的安装编号发送到 route66traffic66@gmail.com。
