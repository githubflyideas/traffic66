[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | **한국어** | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — NetFlow, sFlow, IPFIX 수집기 및 트래픽 분석기

sFlow, NetFlow, IPFIX 플로 분석을 하나의 프로그램으로 처리합니다. 누가 대역폭을 쓰는지, 트래픽이 어디로 가는지, 그 수치가 장비 자체의 인터페이스 카운터와 맞는지를 웹 UI와 터미널 UI로 보여 줍니다.

ntopng, ElastiFlow, pmacct와 Grafana 조합, 또는 PRTG와 SolarWinds NTA의 플로 모듈을 대신하는 셀프 호스팅 대안입니다. 네트워크 모니터링(network monitoring), 대역폭 모니터링(bandwidth monitoring), 상위 트래픽 사용자(top talkers), DDoS 및 스캔 탐지, pcap 분석에 쓸 수 있으며, Elasticsearch, Kafka나 별도의 데이터베이스가 필요 없습니다.

- Windows, Linux, macOS 모두 실행 파일 하나입니다. 설치할 데이터베이스가 없고, 오프라인에서도 동작합니다.
- 트래픽 데이터는 자체 서버에만 남습니다. 텔레메트리가 없고 개발자나 어떤 클라우드에도 보내지 않습니다. traffic66은 직접 설정한 곳(DNS 리졸버, SNMP로 읽는 장비, syslog 또는 LDAP 서버)과 지리 데이터베이스 업데이트를 누를 때만 외부에 연결합니다.
- 어떤 UDP 포트로든 sFlow v5, NetFlow v5/v9, IPFIX를 받으며, 인터페이스에서 로컬 캡처도 할 수 있습니다.
- 자체 수치를 인터페이스 카운터(sFlow 또는 SNMP)와 대조하고, 차이가 나는 이유를 알려 줍니다.
- 스캔, 비밀번호 대입, 내부 확산, 비정상 업로드, 플러드, 위협 목록 트래픽을 샘플링을 거쳐서도 찾아냅니다.
- `traffic66 capture.pcap`은 설정할 것 없이 패킷 캡처를 분석합니다.
- 16개 언어 지원. 비상업적 사용은 무료이며, 기업은 32일 미만 평가가 무료이고 그 후에는 상용 라이선스가 필요합니다([라이선스](#licence)).

![개요: 미처리 탐지, 어제 같은 시각과 비교한 애플리케이션별 대역폭, 상위 클라이언트와 서비스](images/overview.png)

<sub>모든 스크린샷은 가상의 회사 네트워크인 `traffic66 demo`에서 찍은 것입니다.</sub>

<a id="contents"></a>

## 목차

1. [빠른 시작](#1-quick-start)
2. [예제](#2-examples)
3. [사용자와 비밀번호](#3-users-and-passwords)
4. [장비에서 플로 보내기](#4-send-flows-from-your-devices)
5. [플로 수신 확인](#5-check-that-flows-arrive)
6. [인터페이스와 카운터](#6-interfaces-and-counters)
7. [이름, 국가, 위협 목록](#7-names-countries-and-threat-lists)
8. [웹 UI 사용법](#8-using-the-web-ui)
9. [오프라인 pcap, 터미널 UI, 로컬 캡처](#9-offline-pcap-terminal-ui-local-capture)
10. [옵션과 데이터](#10-options-and-data)
11. [보안과 문제 해결](#11-security-troubleshooting)
12. [설치, 업그레이드, 리버스 프록시, 모니터링](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. 빠른 시작

1. 시스템에 맞는 압축 파일을 내려받으세요: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 압축을 풀고 프로그램을 실행합니다:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip`의 압축을 풀고 `traffic66.exe`를 실행합니다. 더블 클릭으로 실행하면 알림 영역의 아이콘 뒤에서 동작합니다. 브라우저가 웹 UI를 열고, 로그는 데이터 디렉터리의 `traffic66.log`에 기록되며, 아이콘 메뉴의 **종료**로 깔끔하게 멈춥니다. 터미널에서 실행하면 그 터미널에서 동작하고 Ctrl+C로 멈춥니다.

macOS: 먼저 그 폴더에서 `xattr -dr com.apple.quarantine .` 실행.

그다음:

- 웹 UI: `http://<서버 IP>:8066`. 모든 네트워크 인터페이스에서 대기합니다.
- 로그인: 사용자 `admin`, 비밀번호 `traffic66`. 첫 로그인 때 새 비밀번호를 정해야 합니다.
- 장비가 서버 IP 로 보내게 하세요: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739(모든 인터페이스, 모든 포트가 모든 프로토콜을 받음).
- **Linux, 선택 사항:** 시작하는 데 시스템 변경은 필요 없습니다. 나중에 부하가 걸릴 때 `netstat -su`에서 수신 버퍼 오류가 계속 늘어나면 `net.core.rmem_max`를 올리면 도움이 될 수 있습니다. 명령은 아래 Linux 서비스 예시에 있습니다.

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. 예제

<a id="command-cheat-sheet"></a>

### 명령 요약

| 용도 | 명령 |
|---|---|
| sFlow 6343, NetFlow v5/v9 2055, IPFIX 4739 수집(기본) | `./traffic66` |
| sFlow 만, UDP 6343 | `./traffic66 -listen sflow=:6343` |
| NetFlow v5/v9(2055)와 IPFIX(4739)만 | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| 다른 UDP 포트 | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| 수집기를 한 IP 에만 바인딩 | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| 웹 UI 를 지정한 IP·포트로 | `./traffic66 -addr 10.0.0.5:8080` |
| 웹 UI 를 이 컴퓨터에서만 | `./traffic66 -addr 127.0.0.1:8066` |
| 웹 UI를 HTTPS로 | 새 설치에서는 기본으로 켜짐; `./traffic66 -tls`로 강제 |
| 웹 UI를 평문 HTTP로 | `./traffic66 -http` |
| 데이터 디렉터리 | `./traffic66 -data /var/lib/traffic66` |
| 플로우 상세 7일 보관 | `./traffic66 -retention-days 7` |
| 메모리: RAM 의 20% 를 데이터베이스에 | `./traffic66 -memory 0.20` |
| 로컬 캡처용 NIC 목록 | `./traffic66 interfaces` |
| 이 컴퓨터 NIC 캡처(Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| 이 컴퓨터 NIC 캡처(macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| 이 컴퓨터 NIC 캡처(Windows, Npcap 필요) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| admin 비밀번호 설정·재설정(-data 사용 시 추가) | `./traffic66 passwd` |
| admin 에 무작위 비밀번호 설정 후 출력 | `./traffic66 passwd -generate` |
| 사용자 추가 또는 비밀번호 변경 | `./traffic66 passwd -user alice` |
| 사용자 목록 | `./traffic66 passwd -list` |
| 이번 실행에만 쓰는 비밀번호(스크립트, 컨테이너) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| traffic66 컴퓨터에서 터미널 UI | `./traffic66 tui` |
| 원격 서버에 터미널 UI 접속 | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| 터미널 UI 언어 | `./traffic66 tui -lang ja` |
| 캡처 파일 분석 | `./traffic66 capture.pcap` |
| 수집기로 테스트 플로우 전송 | `./traffic66 simulate -to 192.0.2.50` |
| 가상 장비로 데모 | `./traffic66 demo` |
| 모든 옵션 | `./traffic66 serve -h` |

웹 UI 언어: 메뉴 아래에서 선택(플래그 없음). 그 밖: `traffic66 serve -h`.

<a id="device-configuration"></a>

### 장비 설정

`192.0.2.50` 은 traffic66, `192.0.2.1` 은 장비입니다. 타임아웃과 샘플링 비율: [4장](#4-send-flows-from-your-devices).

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

### 방화벽 열기

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

컬렉터 포트는 이 서버로 내보내는 장비에서만 허용하세요.

컬렉터는 제한된 양의 상태만 유지합니다. 모든 NetFlow 및 IPFIX 익스포터를 합쳐 템플릿은 최대 100,000개, 템플릿 필드는 최대 1,048,576개, 템플릿을 기다리는 데이터 셋은 최대 32 MB, 샘플링 레이트를 기다리는 레코드는 최대 250,000개까지 보관합니다. 익스포터 세션 하나가 보관하는 템플릿은 최대 512개이며, 소스 주소 하나가 열 수 있는 관찰 도메인은 최대 256개입니다. 테이블에는 익스포터 10,000대를 담을 수 있습니다(sFlow 에이전트: 10,000대, 소스 주소 하나당 최대 1,024대). 테이블이 가득 차면 레코드를 한 건도 전달하지 않은 익스포터가 새 익스포터에게 자리를 내주며, 10분 넘게 조용한 익스포터도 마찬가지입니다. 레코드를 전달하는 익스포터는 자리를 유지합니다.

### 웹 UI 는 이 컴퓨터에서만, SSH 로 접속

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### 서비스로 실행: Linux(systemd)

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

[빠른 시작](#1-quick-start)의 수신 버퍼 제안은 여기에도 해당합니다. 이것이 없으면 부하가 걸릴 때 커널이 플로 데이터그램을 버릴 수 있습니다:

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # should print 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### 서비스로 실행: Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66은 Windows 서비스로 실행됩니다. `Stop-Service traffic66`이나 Windows 종료 때 깔끔하게 멈추며, 로그는 데이터 디렉터리의 `traffic66.log`에 기록됩니다. 예전에 예약 작업으로 설정한 설치도 그대로 동작하지만, 작업을 멈추면 프로그램이 즉시 끝납니다. 바꾸려면 `Unregister-ScheduledTask -TaskName traffic66`을 실행한 뒤 위의 줄을 실행하십시오.

### 서비스로 실행: macOS

`/usr/local/traffic66` 에 풀고 격리 속성을 지운 뒤 `traffic66 passwd -data "/Library/Application Support/traffic66"` 를 실행하고, `ProgramArguments` 가 프로그램, `-data`, 그 디렉터리이며 `RunAtLoad` 와 `KeepAlive` 가 켜진 LaunchDaemon 으로 시작합니다.

<a id="3-users-and-passwords"></a>

## 3. 사용자와 비밀번호

새로 설치하면 `admin` / `traffic66`으로 로그인하며, 첫 로그인에서는 다른 화면을 보여 주기 전에 새 비밀번호를 요구합니다(데모는 `traffic66`을 유지합니다). 이후 메뉴 맨 아래의 **계정**에서 자신의 비밀번호를 바꿀 수 있고, 관리자(`admin`)는 그곳에서 사용자를 추가·삭제하고 비밀번호를 재설정할 수도 있습니다. LDAP / Active Directory 계정으로도 로그인할 수 있습니다([아래](#ldap--active-directory-로그인)).

사용자는 솔트를 적용한 해시로 데이터 디렉터리의 `password`에 저장됩니다. 같은 작업을 traffic66 서버에서 명령 하나로도 할 수 있습니다(traffic66을 `-data …`와 함께 실행한다면 같은 옵션을 추가):

| 작업 | 명령 |
|---|---|
| `admin`의 비밀번호 변경 | `traffic66 passwd` |
| `alice` 추가 또는 비밀번호 변경 | `traffic66 passwd -user alice` |
| `alice` 삭제 | `traffic66 passwd -user alice -delete` |
| 사용자 목록 보기 | `traffic66 passwd -list` |

변경 사항은 즉시 적용됩니다. 사용자 관리를 제외하면 모든 사용자의 권한은 같습니다. 스크립트와 컨테이너에서는 `TRAFFIC66_PASSWORD=…`(또는 `-password`)를 지정하면 그 실행에서는 `-user`와 그 비밀번호만 받습니다. 비밀번호 파일의 계정은 그대로 남지만 사용되지 않으며, 사용자와 비밀번호는 웹 UI에서도 `/api/users`로도 바꿀 수 없습니다(`409 accounts_fixed`로 응답). 1분 안에 비밀번호를 5번 틀리면 그 주소는 1분 동안 차단됩니다.

`-password` 옵션도 한 번 실행할 때는 같은 일을 하지만, 더 이상 권장되지 않습니다. 명령줄에 쓴 비밀번호는 프로세스 목록에서 보이므로 `TRAFFIC66_PASSWORD`나 비밀번호 파일을 사용하세요. `traffic66 tui -password`도 마찬가지입니다。

<a id="4-send-flows-from-your-devices"></a>

### LDAP / Active Directory 로그인

Enterprise 또는 MSP 라이선스가 있으면 디렉터리 계정으로 로그인할 수 있습니다. `admin`으로 **설정 → 외부 인증**에서 설정하거나 명령줄에서 지정합니다.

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

| 옵션 | |
|---|---|
| `-ldap` | `ldaps://host`(포트 636), 또는 StartTLS로 암호화되는 `ldap://host`(389) |
| `-ldap-bind-dn` | 사람과 그룹을 읽을 수 있는 서비스 계정. 비밀번호는 `-ldap-bind-password-file`, `-ldap-bind-password-cmd` 또는 `TRAFFIC66_LDAP_PASSWORD`에서 |
| `-ldap-base` | 사람을 찾는 위치 |
| `-ldap-group` | 구성원이 로그인할 수 있음. 비워 두면 사용자 필터가 찾는 모든 사람을 허용 |
| `-ldap-admin-group` | 구성원이 관리자로 로그인 |
| `-ldap-preset` | `ad`(기본) 또는 `openldap`: 아래 필터 |
| `-ldap-user-filter`, `-ldap-group-filter`, `-ldap-name-attr` | 프리셋의 필터를 바꿀 때 |
| `-ldap-ca` | 시스템 인증서로 디렉터리의 인증서를 확인할 수 없을 때 쓰는 PEM 인증 기관 |
| `-ldap-insecure` | StartTLS 없는 `ldap://` 허용. 이때 비밀번호는 암호화되지 않은 채 네트워크를 지나감 |

페이지에서 저장한 설정은 데이터 디렉터리의 `ldap.json`에 저장되며(서비스 계정 비밀번호가 들어 있으므로 traffic66 실행 사용자만 읽을 수 있음), 그 뒤로는 옵션보다 우선합니다. 페이지의 **테스트**는 아무것도 저장하기 전에 로그인을 한 단계씩(연결, 서비스 계정, 사용자 찾기, 비밀번호, 그룹) 실행하고 어디서 멈추는지 보여 줍니다.

로그인 과정: 서비스 계정이 입력한 이름에 맞는 항목을 하나만 찾고(AD에서는 `sAMAccountName` 또는 `userPrincipalName`, OpenLDAP에서는 `uid`. 비활성화된 AD 계정은 찾지 않음), traffic66이 그 항목으로 바인드해 비밀번호를 확인한 뒤 그룹에서 그 사람을 찾습니다. AD 그룹은 얼마나 깊이 중첩되어 있어도 셉니다. 두 번 찾아진 이름, 빈 비밀번호, 어느 그룹에도 속하지 않은 사람은 거부됩니다.

- 로컬 계정과 같은 이름은 항상 로컬 계정을 뜻하며 디렉터리에 묻지 않습니다. `admin`은 로컬로 남아 디렉터리가 멈췄을 때 들어가는 길이 됩니다.
- 디렉터리 사용자는 디렉터리에 있는 이름으로 로그인하므로 `Alice`와 `alice@corp.example`은 같은 사람입니다.
- 비활성화되거나 그룹에서 빠진 사람은 5분 안에 세션을 잃습니다. 디렉터리에 연결할 수 없으면 세션은 계속되고, 새 로그인에는 그 사실이 안내됩니다.
- 디렉터리 관리자는 설치를 변경할 수 있지만 로컬 계정이나 디렉터리 설정은 바꿀 수 없습니다. 이것들은 로컬 `admin`의 몫입니다.
- 라이선스가 끝나면 디렉터리 로그인은 멈추고, 로컬 계정과 나머지 기능은 계속 동작합니다.
- 프로그램이 쓰는 로그인 방식(API 토큰, Basic 인증)은 로컬 계정 전용입니다.

## 4. 장비에서 플로 보내기

`192.0.2.50`은 traffic66, `192.0.2.1`은 장비입니다. 액티브 타임아웃을 60초로 설정하고, NetFlow/IPFIX 장비가 샘플러 옵션을 익스포트하게 하고, **모든 인터페이스의 수신 방향**(또는 에지 인터페이스만)을 샘플링하십시오. 그러면 각 패킷이 한 번만 집계됩니다. sFlow 샘플링 비율: 1 Gb/s는 약 1:1000, 10 Gb/s는 1:4096, 40/100 Gb/s는 1:8192.

Cisco, Huawei, H3C, Juniper, Arista, MikroTik, softflowd 설정: [예제 → 장비 설정](#device-configuration).

<a id="5-check-that-flows-arrive"></a>

## 5. 플로 수신 확인

**설정**에는 무엇이든 보내온 장비가 몇 초 안에 모두 나타납니다: 프로토콜, 샘플링 비율, 유실, 샘플링하는 인터페이스, 그리고 상태가 초록이 아닐 때 무엇을 고쳐야 하는지. sFlow 유실은 경로상의 유실(`netstat -su`에 버퍼 오류가 보이면 `net.core.rmem_max`를 올리십시오)과 장비 자체가 버린 샘플로 나뉘어 표시됩니다.

시작 직후 잠시 기다리는 것은 정상입니다. 차트는 약 1분 늦고, NetFlow v9/IPFIX 데이터는 장비의 템플릿을 기다리며, 샘플링 레이트를 아직 알리지 않은 장비의 레코드는 최대 5분(`-sampling-wait`) 보관된 뒤 1:1로 집계되고 여기에 표시됩니다.

![설정: 장비별 프로토콜, 샘플링, 유실, 고쳐야 할 점](images/sources.png)

장비가 보이지 않습니까? `sudo tcpdump -ni any udp port 6343 or udp port 2055 or udp port 4739`를 실행하십시오. 아무것도 보이지 않으면 라우팅, 방화벽 또는 장비 설정 문제이고, 패킷은 보이는데 **설정**에 아무것도 없으면 로컬 방화벽이나 `-listen` 문제입니다. 다른 머신에서 `traffic66 simulate -to 192.0.2.50`을 실행하면 가상 장비로 경로를 테스트할 수 있습니다.

<a id="6-interfaces-and-counters"></a>

## 6. 인터페이스와 카운터

플로 수치는 추정값입니다(샘플 수 × 샘플링 비율). **인터페이스 대조**는 이를 장비의 인터페이스 카운터(sFlow 카운터, 또는 **이름**의 `snmp` 줄을 통한 SNMP)와 비교하고 차이 나는 이유를 알려 줍니다: 샘플링되지 않은 인터페이스, 같은 트래픽의 중복 샘플링, 경로상 유실, 또는 알 수 없는 샘플링 비율. 각 인터페이스에는 bits/s 차트와 packets/s 차트가 있으며, 수신은 초록, 송신은 파랑, 카운터는 점선입니다.

각 행에서 **✎**는 이름과 짧은 태그(*uplink* 등)를 설정하고, **☆**는 그 인터페이스를 기본 인터페이스(★)로 만듭니다. 페이지는 이 인터페이스로 열립니다.

일부 인터페이스만 샘플링하는 장비는 그 플로의 반대쪽 인터페이스도 보여 줍니다. 이 **상대 인터페이스**는 맨 끝에 작은 회색 글씨로 나열되며, 샘플링된 인터페이스를 지나간 트래픽만 담고 있습니다. 샘플링된 인터페이스는 sFlow 데이터 소스나 flowDirection 필드(IPFIX 61)로 알 수 있고, 그것이 없으면 장비 트래픽의 90%가 지나는 인터페이스로 판단합니다.

![인터페이스 대조: 모든 인터페이스의 트래픽, 그리고 플로 추정값과 장비 카운터를 나란히 표시](images/interfaces.png)

traffic66은 이미 장비가 적용한 비율을 사용하고, 알 수 없는 비율은 기다리고, 익스포트 유실을 보정하고, 긴 플로를 해당 분들에 나눠 담고, NetFlow/IPFIX에는 패킷당 18바이트의 이더넷 오버헤드를 더합니다(`-l2-overhead`).

<a id="7-names-countries-and-threat-lists"></a>

## 7. 이름, 국가, 위협 목록

아무 주소나 클릭해 **이름 붙이기…**를 선택하거나, **대장**을 사용하십시오. 이름은 데이터 디렉터리의 `inventory.txt`에 저장됩니다:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # 함께 과금하는 제품 라인(Enterprise, MSP)
```

사설 주소 대역은 항상 자체 네트워크로 취급합니다. 변경은 **저장**하면 적용되며 재시작이 필요 없습니다.

국가와 네트워크(AS)는 DB-IP의 무료 Lite 데이터베이스([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), "IP Geolocation by DB-IP", [db-ip.com](https://db-ip.com))로 바로 동작합니다. **설정**에서 이를 업데이트하거나, 대신 MaxMind GeoLite2, IPinfo Lite, IPtoASN 파일을 쓸 수 있습니다. 지도 윤곽: [Natural Earth](https://www.naturalearthdata.com).

![지역 및 네트워크: 세계 지도에 표시한 국가별 외부 트래픽](images/geo.png)

위협 목록은 **설정 → 인텔리전스 소스**에서 업로드합니다. 한 줄에 주소, 네트워크 또는 AS 번호(`AS64500`) 하나를 적은 파일이나 붙여 넣은 텍스트, 또는 CSV 내보내기 파일(각 줄의 첫 주소를 사용)입니다. 목록은 업로드한 뒤 들어오는 플로우에 바로 적용되며, 메모와 만료일을 붙일 수 있고 만료일이 지나면 더 이상 일치하지 않습니다. traffic66은 목록을 다운로드하지 않습니다. 같은 페이지의 **신뢰 주소**는 어떤 목록에도 일치하지 않습니다(자체 스캐너, DNS 서버 등). `<data>/threats/<name>.txt`에 둔 파일도 시작할 때 읽습니다. 일치 항목은 **위협 정보**에 상대편의 국가/지역 및 네트워크(AS)와 함께 나타납니다. **소급 검색**은(는) 목록으로 최근 30일의 플로우 레코드를 검색하므로 업로드 전의 통신도 찾을 수 있습니다(Enterprise, MSP).

![위협 정보: 위협 목록에 있는 주소로 데이터를 보내는 내부 호스트](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. 웹 UI 사용법

모든 페이지의 모든 값을 클릭할 수 있습니다: **이것만 보기** / **이것 제외**(필터는 모든 페이지에 적용), **플로 레코드 보기**, **상세 보기**(호스트나 서비스 하나에 대한 페이지), **이름 붙이기…**, **온라인에서 조회**, **복사**.

| 페이지 | 보여 주는 것 |
|---|---|
| 개요 | 현재 대역폭, 기간 내 트래픽, 활성 내부·외부 호스트, 플로와 장비 카운터의 일치도, 애플리케이션별 대역폭(합계, 인바운드, 아웃바운드)과 어제 또는 지난주와의 비교, 트래픽 방향과 프로토콜, 상위 클라이언트와 서비스, 탐지, 수집 상태 |
| TOP | 상위 66개 대화(어느 열로든 정렬), 또는 애플리케이션, 네트워크, 세그먼트, 장비, 캡슐화, VLAN별 그룹, 상위 33개 통신 상대 |
| 트래픽 상세 | 링 차트: 서버와 그 클라이언트(또는 그 반대), 서비스 |
| 트래픽 경로 | 호스트 → 애플리케이션 → 국가, 또는 클라이언트 → 서비스 → 서버, 또는 네트워크별 |
| 인터페이스 대조 | 모든 인터페이스의 시간에 따른 트래픽과 카운터 비교, 이름, 태그, 기본 인터페이스 |
| 플로 레코드 | 개별 플로. 5초마다 실시간으로, 또는 임의의 시간 범위 |
| 탐지, 위협 정보 | 살펴봐야 할 것([아래](#findings)), 목록에 있는 주소와의 트래픽 |
| 지역 및 네트워크 | 국가별 세계 지도, 시간에 따른 네트워크(AS) |
| 연동 | 탐지를 syslog 수집기로 보내기([아래](#sending-findings-to-a-collector)), 외부 플랫폼용 링크. Enterprise 및 MSP 라이선스에서 사용 가능 |
| 설정 | 탭: **설정**(장비, 샘플링, 유실, SNMP, 데이터베이스), **대장**(이름), **계정**, **등록 및 구매**(설치 번호, 라이선스, 로고) |
| 오프라인 pcap 분석, 데이터 정리 | 캡처 파일([아래](#9-offline-pcap-terminal-ui-local-capture)), 오래된 데이터 삭제 |

페이지 위쪽에는 **인터페이스**(전체, 또는 샘플링된 인터페이스 하나. 이때 트래픽 페이지는 그 인터페이스를 지나는 트래픽만 보여 줍니다), 시간 범위(15분, 30분, 1시간, 6시간, 12시간, 24시간, 7일, 30일, 또는 사용자 지정; 버튼 표시는 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D: M 분, H 시간, D 일, W 주), 자동 새로 고침(범위에 따라 20초~5분마다), 그리고 정확히 현재 화면을 가리키는 **링크 복사**가 있습니다. 언어와 색상 테마(라이트, 블랙, 청록, 주황, 미드나이트. 버튼을 누르면 다음 테마로 바뀝니다)는 메뉴 위쪽 로고 아래에 있으며, 버전과 등록 상태도 함께 표시됩니다. 차트는 데이터가 완전한 지점에서 끝납니다. NetFlow/IPFIX에서는 장비가 익스포트하는 만큼 늦어집니다(최대 2분). 6시간이 넘는 범위는 정시에 시작합니다. 인터페이스 하나를 7일 또는 30일로 보면 플로 상세를 읽으므로 더 느리고, 상세 보관 기간까지만 거슬러 올라갑니다.

![TOP: 상위 66개 대화, 어느 열로든 정렬](images/topn.png)

![트래픽 상세: 서버와 그 클라이언트, 서비스와 그 서버를 보여 주는 링 차트](images/traffic.png)

![호스트 하나의 상세: 그 호스트에 관한 탐지, 트래픽, 통신 상대, 서비스, 국가, 최근 플로](images/detail.png)

![트래픽 경로: 어느 호스트가 어느 국가로 어느 애플리케이션을 쓰는지](images/paths.png)

![중국어로 본 개요](images/overview-zh.png)

<a id="findings"></a>

### 탐지

5분마다 최근 10분을 검사합니다. 한 시간 동안 이어지는 일은 하나의 탐지 항목으로 계속 커집니다.

| 탐지 | 의미 |
|---|---|
| 스캔, 포트 스캔 | 여러 호스트의 같은 포트, 또는 한 호스트의 여러 포트로 보내는 작은 탐색 패킷 |
| 비밀번호 대입 | 로그인 서비스로의 짧은 연결이 많음 |
| 내부 확산 | 파일 공유나 원격 관리를 제공한 적이 없는 내부 호스트로의 그런 세션 |
| 비정상 업로드 | 새 주소로 10분 동안 100 MB, 돌아온 양의 세 배 |
| 플러드 | 한 주소로 초당 20,000개 이상의 작은 패킷, 평소 속도의 열 배 |
| 위협 목록 | 목록에 있는 주소와의 트래픽 |
| 국가/지역 정책 | **설정 → 인텔리전스 소스**에서 설정한 국가/지역과의 트래픽. 그곳에서 온 연결은 내부 호스트가 응답한 경우에만 셉니다(Enterprise, MSP) |

내부 네트워크에서 오면 높음, 인터넷에서 오면 낮음입니다. **처리 완료**는 탐지 항목을 닫고, **문제 없음**은 영구히 끕니다. 내부 확산과 비정상 업로드에는 하루치 이력이 필요합니다. 1:4096 샘플링을 거쳐도 데모의 공격은 모두 탐지되지만, 아주 작은 스캔은 샘플링 뒤에 숨을 수 있습니다.

**트래픽 한도(Enterprise, MSP).** 인벤토리에 `watch` 줄을 추가하면 제품 라인이나 단일 주소가 한도를 벗어날 때 알려 줍니다: `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`. 이름은 제품 라인 또는 주소입니다. `max`, `min`은 초당 비트(k, M, G 가능), `surge`, `drop`은 일주일 전 같은 시각보다 몇 % 많거나 적은지, `dir`은 `in`, `out`, `total`(기본), `for`는 한도가 유지되어야 하는 분 수로 5~60(기본 10)입니다. 깨진 한도마다 탐지 1건(하한·급감은 높음, 상한·급증은 중간)이 다른 탐지처럼 수집기로 전송되고, 복구되면 “한도 안으로 복귀”가 이어집니다. 플로가 전혀 들어오지 않는 동안은 아무 말도 하지 않으며. 급증·급감은 최근 4주 같은 시각의 중앙값과 비교해 판단합니다(이전 주가 최소 1주 있어야 하고 기준값은 100 kbit/s 이상이어야 합니다). 탐지에는 트래픽 상대(가장 많이 늘거나 줄어든 주소와 포트)가 적히고, 한도를 벗어난 동안은 하나의 탐지로 유지되며, 10% 여유를 두고 돌아온 뒤에야 닫힙니다. “한도 안으로 복귀”에는 지속 시간과 최고치가 표시됩니다. 연동 페이지의 “트래픽 상·하한” 탭은 각 규칙의 상태를 보여 주고, 최근 30일로 한도를 제안하며, 추가하기 전에 최근 7일로 시험해 볼 수 있습니다(테스트).

**메일 및 웹훅 알림(Enterprise, MSP).** 연동 페이지의 "트래픽 알림" 탭은 가장 붐비는 단일 주소를 스스로 지켜보다가 그중 하나가 급증하거나 급감하면 메일과 웹훅을 보내며, 그 밖에는 아무것도 보내지 않습니다. 지켜보는 주소는 제품 VIP(`product` 줄의 `vip=` 주소) 중 최근 7일 동안 가장 붐빈 한 시간이 대략 임계값(기본 3 Gbit/s)에 이른 것입니다. 하루에 한 번, 가장 붐비는 순으로 최대 200개를 다시 고릅니다. 각 주소는 급증 또는 급감 규칙으로, 최근 4주 같은 시각의 중앙값과 비교해 판단하므로 낮에는 붐비고 밤에는 한산한 주소는 보통 임계값을 넘는 시간대에만 판단됩니다. 기본값은 급증 100 %, 급감 50 %, 10분 지속이며 네 값 모두 바꿀 수 있습니다. 한 시간에 보내는 메시지는 최대 30건(변경 가능)이고, 이를 넘는 알림은 세어 두었다가 그 시간이 허락할 때 한 통으로 묶어 보냅니다. 회복 시에는 메시지를 보내지 않습니다. 평소 그 시각에 내보내던 장비(일주일 전 같은 시간대 트래픽의 1 % 이상)가 레코드를 전혀 보내지 않는 동안에는 급감을 알리지 않으므로, 멈춘 익스포터가 트래픽 감소처럼 보이지 않습니다. 자체 `watch` 줄이 있는 주소는 그 줄에 맡깁니다. 메일은 사용자의 SMTP 서버(TLS, STARTTLS 또는 암호화 없음, 로그인 유무 무관)를 거쳐 보내고, 웹훅은 JSON 또는 WeCom, DingTalk, Feishu, Slack의 텍스트 메시지를 보냅니다(서명을 쓰는 DingTalk은 지원하지 않으니 키워드나 IP 보안 설정을 쓰십시오). **테스트**는 두 경로로 메시지를 한 통씩 보냅니다. 설정은 데이터 디렉터리의 `notify.json`에 저장되며, SMTP 비밀번호가 들어 있으므로 서비스 사용자만 읽을 수 있습니다. API 토큰으로 읽으면 설정에는 웹훅의 호스트만 보이고 전송 오류도 호스트만 알려 줍니다. 채팅 웹훅의 주소에는 그 키가 들어 있기 때문입니다. 클라우드 머신의 메타데이터 주소(169.254.169.254와 169.254.0.0/16의 나머지, fd00:ec2::254, 100.100.100.200)는 이름이 그곳을 가리키는 경우를 포함해 메일 서버나 웹훅으로 거부되며, 리디렉션으로 응답하는 웹훅은 그 응답을 결과로 보고 리디렉션을 따라가지 않습니다. 메시지는 영어입니다.

**예약 보고서 메일(Enterprise, MSP).** 연동 페이지의 "예약 보고서" 탭은 전날, 전주(월요일~일요일) 또는 전월의 보고서 페이지를 서버 시계로 고른 시각에 "트래픽 알림" 탭에서 설정한 메일 서버를 통해 자체 수신자에게, 지정하지 않았다면 알림 수신자에게 메일로 보냅니다. 메일은 일반 텍스트로, 트래픽의 합계·평균·최고치·95번째 백분위수, 플로와 내부 호스트, 가장 붐비는 인터페이스 20개의 95번째 백분위수, 상위 호스트·애플리케이션·국가/지역, 심각도별 탐지 수를 담습니다. 켠 뒤 첫 보고서는 다음 온전한 기간의 것입니다. 보내지 못한 보고서는 30분 뒤 다시 시도하고, traffic66이 멈춰 있는 동안 기한이 된 보고서는 다시 시작할 때 최근 기간의 것만 보냅니다. **최근 보고서 지금 보내기**는 직전의 온전한 기간을 바로 보냅니다. 설정은 데이터 디렉터리의 `report-mail.json`에 저장됩니다.

![탐지: 1:4096 sFlow 샘플링을 거쳐 찾아낸 공격의 모든 단계](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### 트래픽 통계와 읽기 전용 계정

**청구** 페이지는 모든 청구 개체를 나란히 보여줍니다: 요약 카드(합계, 수신, 송신, 내부 트래픽, 개체 수, 이전 기간), 추세 차트, 그리고 제품 라인, IP, 서브넷, 모든 개체로 그룹화한 표(비중, 이전 기간, 변화, 95 백분위수 포함). 기간은 오늘, 7일, 30일, 이번 달, 지난달, 사용자 지정 중에서 고르고, 세분화는 일별 또는 월별입니다. 검색과 정렬이 되며, 행을 선택하면 일별 상세, 멤버 내역, 동결된 명세서가 열립니다. 제품 라인은 함께 과금하는 VIP 묶음으로, 대장에 `product <이름> vip=203.0.113.10,203.0.113.11`로 씁니다(주소 하나는 라인 하나에만 속합니다). 행은 제품 라인, IP 그룹(대장의 `net` 행), 단일 IP, 서브넷, 전체 개체로 그룹화되며 페이지당 50행입니다. 조회 상자에 단일 IP, 함께 청구할 여러 IP, CIDR 범위를 입력하면 청구서를 바로 열 수 있습니다. 아깝게 틀린 입력은 사용할 수 있는 가장 가까운 표기를 제안하며 거부됩니다. 그룹 구성원을 선택하면 해당 단일 IP로 들어가고 이동 경로로 돌아올 수 있습니다.

**내보내기**는 같은 수치를 파일로 씁니다: CSV 또는 JSON, 그룹 전체 한 파일 또는 그룹별 파일로 나눠 zip. 파일 이름은 직접 정할 수 있고 `{object}`, `{group}`, `{month}`, `{date}`, `{from}`, `{to}`가 채워집니다. 쓸 수 없는 이름은 제안과 함께 거부됩니다. 파일에는 집계 기준(수신+송신, 내부는 한 번만, 샘플링된 플로 레코드, 기간과 완전성)이 붙어 페이지를 떠나도 수치의 뜻을 알 수 있습니다. 끝난 달은 제품 라인마다 **월 명세서**로 동결되어(시간별 수치, SHA-256, 다시 쓰지 않음) 표 아래에 다운로드, 인쇄, 대조용으로 나열됩니다. 청구는 Enterprise 및 MSP 라이선스 기능이며 서브넷 전체로도 과금할 수 있습니다.

**과금.** 제품 라인은 인벤토리 줄에 가격을 실을 수 있으며, 청구 페이지에는 양 옆에 금액——이번 기간 발생액, 기간 말 예측, 이전 기간 청구——이 표시됩니다. `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps`는 5분 샘플의 95 백분위수로 과금합니다. 한 달 중 상위 5%를 제외하고 각 샘플은 수신과 발신 중 큰 쪽을 읽습니다(`dir=max`가 기본, 그 밖에 `dir=in`, `dir=out`, `dir=sum`). `commit`은 항상 과금되는 하한입니다. `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB`는 총량으로 과금하며(`dir` 기본값은 수신+발신) 포함량은 무료, 초과분은 GB 단위입니다. `tiers=10TB:10,50TB:8,*:6`(총량)이나 `tiers=100Mbps:3000,*:2000`(95값)은 초과분을 구간 가격으로 매깁니다. `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps`는 여러 제품 라인과 단일 주소를 하나로 과금합니다. 샘플을 먼저 합친 뒤 값을 구하고 커밋이나 포함량을 공유합니다. 구성원 이름의 공백은 `_`로 쓰며, 구성원 줄에는 자체 금액을 표시하지 않아 이중 과금이 없습니다. `currency ¥`(또는 `currency $ 2`)가 금액 표기를 정하며 기본값은 소수점 없는 엔입니다. 5분 샘플은 가격이 정해진 객체에만 13개월 보관되고, 과금 필드가 없는 줄은 양과 95값만 표시하며 금액을 추측하지 않습니다.

**고객 청구.** 고객 청구 페이지(탐색 메뉴에 있으며 Enterprise와 MSP 라이선스에서 제공)는 계약에 따라 고객에게 청구합니다. 고객에게는 통화, 세율, 시간대가 있습니다. 계약에는 청구할 제품, 시작과 종료, 주기가 시작되는 날, 그리고 줄이 명시됩니다. 줄은 측정 방식(95 백분위수, 최대값, 평균 또는 총량), 방향, 단위, 최솟값, 가격 구간, 고정 요금, 할인으로 이루어집니다. 주기는 진행 중에도 미리 볼 수 있습니다. 주기가 끝나면 동결됩니다. 청구서는 그 근거가 되는 측정값과 함께 SHA-256과 더불어 한 번만 기록되며 절대 바뀌지 않습니다. 정정은 새 버전, 철회는 무효 처리이며 둘 다 사유가 붙습니다. 불완전한 측정값에 근거한 청구서는 요청이 있을 때만 사유와 함께 동결되며, 그 사유는 청구서와 함께 남습니다. 감사 로그는 모든 변경을 연쇄로 묶고, 페이지는 그 연쇄와 모든 파일을 검증합니다. 청구서는 CSV 또는 JSON으로 내보내고 A4 한 페이지로 인쇄할 수 있습니다. 모든 것은 데이터 디렉터리의 `billing` 폴더에 보관되며 백업에 포함됩니다.

**상위 회선 비용.** 관리자는 같은 페이지에서 대역폭 비용을 다루는 두 번째 탭 묶음을 봅니다: **공급업체**, **링크**, **비용 계약**, **명세서**, **마진**, 그리고 별도의 **감사** 로그입니다. 링크는 장비 하나의 인터페이스 하나입니다(상위 사업자 포트, IX 포트 등). 공급업체 계약은 고객 계약이 상품을 지정하는 자리에 링크를 지정하고, 같은 규칙(측정 방식, 방향, 최소 요금, 구간 요금, 수수료, 할인)으로 링크의 측정 속도에서 가격을 계산합니다. 그 주기는 청구서처럼 미리 보기, 확정, 정정, 무효 처리가 가능하며, 확정된 것에는 측정 속도 차트와 백분위 표시가 붙습니다. 이를 위해 인터페이스 카운터는 5분 단위 속도로 13개월 보관됩니다. 카운터가 절반 미만만 덮은 5분 구간(폴러 중단, 카운터 리셋)은 측정값으로 쓰지 않습니다. **공급업체 청구서:** 공급업체가 한 주기에 실제로 보낸 청구 금액을 여기서 계산한 청구 옆에 기록할 수 있고, 차이가 금액과 백분율로 표시됩니다(1% 미만은 녹색, 5% 미만은 노란색). **마진**은 날짜 하나를 받아 그 날짜를 포함하는 각 계약의 주기에 대해 고객 매출과 공급업체 비용을 맞대어 보여 줍니다. 비용은 각 고객이 실어 나른 트래픽에 따라 나뉘고, 어떤 고객의 트래픽에도 배분되지 않은 비용은 미배분으로 표시됩니다. 금액은 첫 번째 공급업체의 통화로 합산되며, 다른 통화의 금액은 환산하지 않고 따로 표시됩니다. 이 모든 것은 데이터 디렉터리의 `cost` 폴더에 저장되고 백업에 포함됩니다. 고객 청구와 마찬가지로 Enterprise 또는 MSP 라이선스가 필요합니다.

관리자는 **연동**에서 VIP 하나 또는 제품 라인 하나에 묶인 읽기 전용 계정을 업무 부서에 줄 수 있습니다. 다른 계정처럼 로그인하지만, 그 대상의 트래픽 통계만 볼 수 있습니다(기간 최대 14일, 분당 최대 60회 조회, 다른 페이지와 변경 불가). 자기 비밀번호는 바꿀 수 없고 관리자가 재설정합니다.자기 수치를 내보내고 자기 라인의 동결된 명세서를 다운로드할 수 있습니다. 어떤 그룹화를 요청해도 서버가 모든 답변을 바인딩된 개체로 좁힙니다.

## 9. 오프라인 pcap, 터미널 UI, 로컬 캡처

**오프라인 pcap 분석**은 패킷 캡처(pcap, pcapng)를 실시간 데이터와 따로, 같은 페이지로 보여 줍니다. `traffic66 a.pcap b.pcapng`는 127.0.0.1에서 시작해 브라우저를 엽니다(최대 3개 파일, 3 GB. Ctrl+C로 가져온 데이터를 삭제). 또는 그 페이지에서 50 MB까지의 파일을 최대 3개 업로드할 수 있습니다. 한 번에 한 파일씩, 파일마다 별도의 데이터베이스에서 분석합니다. 파일 행의 **분석**을 누르면 모든 페이지에 그 파일이 표시되고, 상단 바에서 다른 파일로 전환합니다. 다루는 것은 플로이며, 패킷 내용이 아닙니다. IP 조각은 재조립하지 않습니다. 첫 조각 이후의 조각에는 포트가 없어 별도의 플로로 표시됩니다. 시간 범위는 패킷 자체의 타임스탬프에서 정해지며, API 호출은 그 범위를 덮는 `from`과 `to`를 넘깁니다.

![오프라인 분석: 캡처 파일과 패킷, 플로, 시간](images/sandbox.png)

**터미널 UI**: traffic66 서버에서 `traffic66 tui`, 또는 `TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`.
세 페이지: **1 상위**(클라이언트, 서버, 애플리케이션, 포트, 네트워크(AS), 국가/지역을 속도순으로, ← → 전환, Enter 작업), **2 인터페이스**(장비·인터페이스별 속도, 사용률, 대조 및 장비의 샘플링과 손실; Enter로 추이와 상위 호스트/앱 펼치기), **3 검색**(`ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1` 같은 조건으로 플로 레코드 조회). 키: `/` 필터, Backspace/`c` 제거/모두 지우기, `t` 기간(5분~24시간), `u` bit/s·바이트·패킷/초, `p` 일시정지, `+`/`-` 새로고침 간격, `w` 같은 보기를 브라우저에서 열기, `?` 도움말, `q` 종료. `-lang`으로 언어를, `NO_COLOR`로 색 없음을 고릅니다.

![터미널 UI: 상위](images/tui-top.png)

![터미널 UI: 인터페이스](images/tui-interfaces.png)

**로컬 캡처**는 로컬 인터페이스에서 플로를 만듭니다. 스위치의 미러 포트에 연결한 포트가 가장 좋습니다. `traffic66 interfaces`로 목록을 보고, `-capture eth1`로 캡처합니다. Windows에서는:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux는 root 또는 `setcap cap_net_raw,cap_net_admin+ep`, macOS는 root, Windows는 [Npcap](https://npcap.com)이 필요합니다. 캡처한 플로는 장비 `127.0.0.1`에서 온 것으로 표시됩니다. 로컬 캡처에는 장비 인터페이스나 카운터가 없으므로 **인터페이스 대조**에서 비교할 것이 없습니다.

<a id="sending-findings-to-a-collector"></a>

### 발견 사항을 수집기로 보내기

Enterprise 또는 MSP 라이선스가 있는 설치는 각 발견 사항이 처음 보일 때 syslog 수집기로 보낼 수 있습니다:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport`는 `udp`, `tcp`, `tls` 중 하나이고, `-syslog-min-sev`는 보낼 최소 심각도입니다. `-syslog-url https://traffic66.example.com`을 주면 각 메시지에 발견 사항 링크가 들어갑니다. `-syslog-ascii`는 ASCII 밖의 모든 문자를 이스케이프하여 UTF-8을 망가뜨리는 수집기에 맞춥니다.

형식은 고를 수 있습니다. 그대로 파싱되는지는 이미 쓰고 있는 것에 따라 다르기 때문입니다:

| `-syslog-format` | 파서를 작성하지 않고 읽는 곳 |
|---|---|
| `cef` (기본값) | ArcSight, QRadar, Splunk, Graylog, Elastic, Wazuh |
| `leef` | QRadar, 기본 지원 |
| `json` | Elastic과 Splunk — 이름은 Elastic Common Schema |
| `text` | 사람 |

어느 형식이든 바깥은 RFC 5424이며, 본문이 일반 텍스트여도 발견 사항의 ID, 유형, 샘플링 비율이 들어 있습니다.

이 피드를 읽기만 하지 않고 집계할 만한 이유는 세 가지입니다. 이벤트 유형(`scan`, `brute`, `exfil` …)은 문구나 번역에 따라 바뀌지 않는 고정된 단어라서, 이것으로 묶은 대시보드는 문장이 고쳐져도 깨지지 않습니다. 발견 사항 하나는 ID가 하나인 **하나의** 이벤트이며 탐지할 때마다가 아니라 처음 보일 때 보내므로, 하룻밤의 비밀번호 추측은 사건 40건이 아니라 1건입니다. 그리고 샘플링 비율이 모든 메시지에 함께 갑니다. traffic66은 샘플링된 데이터로 탐지하므로 바이트와 패킷 수는 추정치이며, 이를 모르고 합산하는 수집기는 아무도 설명할 수 없는 숫자를 만듭니다.

<a id="10-options-and-data"></a>

## 10. 옵션과 데이터

`traffic66 -h`가 전체를 보여 줍니다. 자주 쓰는 옵션:

| 옵션 | 기본값 | |
|---|---|---|
| `-data` | 프로그램 옆의 `traffic66-data` | 데이터 디렉터리 |
| `-addr` | `:8066` | 웹 UI. `127.0.0.1:8066`이면 이 머신에서만 |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | UDP 수집기. 비우면 비활성화 |
| `-retention-days` | `7` | 플로 상세 보관 일수. 요약은 180일 보관 |
| `-min-free` | `auto` | 데이터 디스크에 남겨 둘 여유 공간. 이보다 낮아지면 가장 오래된 플로우 상세 파일을 먼저 삭제합니다(요약은 유지). `0`이면 끔 |
| `-memory` | `0.10` | 데이터베이스 캐시에 쓰는 메모리 비율 |
| `-sampling-wait` | `5m` | 레코드가 샘플링 비율을 기다리는 시간 |
| `-capture` | | 로컬 인터페이스(반복 지정 가능) |
| `-no-dns` | | 역방향 조회 안 함 |

데이터 디렉터리에는 `raw/`(상세, 시간당 파일 하나), `traffic66.duckdb`(요약과 카운터), `password`, `inventory.txt`, `license.json`, 로고와 데이터베이스가 있습니다. 백업은 `traffic66 backup`, 복원은 `traffic66 restore`를 사용합니다(§12 참조). 업그레이드는 프로그램 파일을 교체합니다. **데이터 정리**는 7~120일보다 오래된 데이터 또는 모든 데이터를 삭제합니다. 정리는 플로 데이터만 삭제하며, 청구 수치와 상위 회선 비용 샘플은 그대로 남습니다.

<a id="device-locations"></a>

### 장비 위치

장비 목록 페이지의 탭입니다. 플로가 어디서 오는지 보여 줍니다: 플로를 보내는 각 장비가 있는 방과 랙, 각 포트가 연결된 통신사와 회선 ID. 장비와 포트는 플로에서 자동으로 나타납니다. 편집을 누르면 장비의 방과 랙, 각 포트의 통신사와 회선을 한 양식에서 입력합니다. 한 번 입력하면 이름과 함께 `inventory.txt`에 저장됩니다(`device 192.0.2.1 Core router room=Room_1 rack=A03`, `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`; 공백은 `_`로 씁니다). 이것으로 무엇을 조회하지는 않습니다. 로그인한 모두가 볼 수 있고 관리자가 편집합니다.

<a id="licence"></a>

### 라이선스

두 가지 표준 라이선스에 따른 소스 공개([LICENSING.md](../LICENSING.md)): 비상업적 사용(개인, 학교, 자선 단체, 연구 기관, 정부)에는 [PolyForm Noncommercial License 1.0.0](../LICENSE.md), 기업의 32일 미만 평가에는 [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md)가 적용됩니다. 기업의 운영 사용을 포함한 그 밖의 사용에는 상용 라이선스가 필요합니다. 꺼지는 기능은 전혀 없습니다. 모든 페이지 하단에 설치 번호가 표시되니 작성자에게 보내고, 돌려받은 `license.json`을 데이터 디렉터리에 넣으십시오. 연락처: <route66traffic66@gmail.com>.

관리자는 화면에서 설치할 수도 있습니다. **설정 → 등록 및 구매**에서 `license.json` 내용을 붙여 넣거나 파일을 고른 뒤 **설치**를 누릅니다. 쓰기 전에 먼저 확인하며, 거부되면 이유를 알려 줍니다.

<a id="11-security-troubleshooting"></a>

**에디션.** Standard는 평가판 워터마크를 없애고 운영 사용을 정식으로 허가합니다. 계정은 10개까지 쓸 수 있습니다. Enterprise는 탐지, 트래픽 통계, 인터페이스 대조, 자산 목록 페이지와 읽기 전용 계정, 임베드 차트, 자체 로고, syslog 전송, LDAP / AD 로그인을 더합니다. MSP는 여기에 화이트 라벨을 더합니다. 로컬 웹 계정은 미등록 3개, Standard 10개, Enterprise와 MSP는 제한이 없습니다. 읽기 전용 계정과 LDAP / AD 로그인은 세지 않습니다.

**화이트 라벨.** 라이선스에 포함된 경우(MSP 또는 다른 라이선스에 추가), 관리자는 **등록 및 구매 → 화이트 라벨**에서 고객의 제품 이름과 도움말 주소를 설정할 수 있습니다. 관리자 외의 모든 사람에게는 traffic66 대신 그 이름이 표시되고(페이지, 브라우저 제목, 임베드 차트, 내보낸 파일 이름), 버전·라이선스·이 매뉴얼은 표시되지 않습니다. 프로그램 이름, 옵션, 파일, 로그, 메트릭 이름은 그대로입니다.

## 11. 보안과 문제 해결

리버스 프록시 뒤에 둘 때는 [리버스 프록시](#reverse-proxy)를 보세요.

새 설치는 스스로 만든 자체 서명 인증서로 HTTPS를 통해 웹 UI를 제공합니다. 이미 있는 설치는 업그레이드해도 지금의 방식을 유지합니다. 어느 경우든 등록 여부와 관계없이 모든 설치가 직접 HTTPS를 제공할 수 있습니다:

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls`는 이 머신이 응답하는 모든 이름에 대한 인증서를 만들고, 재시작해도 바뀌지 않도록 데이터 디렉터리에 보관하며, 만료 한 달 전에 교체하고, 시작할 때 SHA-256 지문을 출력합니다. 이런 인증서는 아무도 신뢰하지 않으므로 브라우저가 한 번 경고합니다. 지문을 확인하거나 `https://<host>:8066/tls.crt`를 내려받아 신뢰하는 인증서에 추가하십시오. 키는 의미가 있는 환경에서는 소유자만 읽을 수 있게 기록됩니다. Windows에서는 데이터 디렉터리만큼 비공개이며, 옆의 비밀번호 파일을 보호하는 것도 바로 이것입니다. 인증서를 프록시에 두고 싶다면 앞에 프록시를 두어도 됩니다. 웹 UI를 이 머신에만 두고(`-addr 127.0.0.1:8066`) `caddy reverse-proxy --from traffic66.example.com --to 127.0.0.1:8066` 뒤에 두거나 SSH 터널로 접속하십시오. 피해야 할 것은 모든 인터페이스에서의 평문 HTTP로, 비밀번호와 세션 쿠키가 평문으로 네트워크를 지나갑니다. UDP 포트는 자신의 장비에서만 허용하십시오. SNMP 커뮤니티는 평문으로 저장되므로 읽기 전용을 쓰십시오.

HTTPS는 페이지에서도 켤 수 있습니다: **설정 → SSL 인증서**. 자체 서명 인증서(이 컴퓨터에서 만들고 1년 유효, 자동 갱신)와 업로드 인증서는 모든 설치에서 무료입니다. 자동 Let's Encrypt 인증서는 등록 기능입니다. 같은 포트가 HTTP와 HTTPS 모두에 응답하고, HTTP를 HTTPS로 리디렉션할 수 있습니다. 자동 인증서는 이 서버에 공인 인터넷에서 닿을 수 있어야 합니다. 도메인이 이 서버를 가리키고 80번과 443번 포트가 닿아야 합니다(NAT 뒤라면 포트 포워딩). 안 되면 인증 기관이 도메인을 확인할 수 없으니 자체 서명 또는 업로드 인증서를 쓰세요. 페이지에서 HTTPS를 끄면 저장된 인증서와 키가 삭제됩니다. `-tls` 플래그를 주면 그쪽이 우선하고 페이지는 사용 중인 인증서만 보여 줍니다. 새 설치는 자체 서명 인증서로 HTTPS가 기본 켜져 있습니다. 평문 HTTP로는 설정 → SSL 인증서에서 바꾸거나 `-http`로 시작해 그 실행만 평문으로 고정할 수 있습니다. 기존 설치는 업그레이드해도 현재 방식이 유지됩니다.

| 증상 | 해결 |
|---|---|
| "waiting for the sampling rate" | 샘플러 옵션을 익스포트하거나, device 줄에 `unsampled` 지정 |
| 카운터보다 낮음 | 샘플링되지 않은 인터페이스, 유실, 또는 60초를 넘는 액티브 타임아웃 |
| 카운터보다 높음 | 같은 트래픽을 두 인터페이스 또는 두 장비에서 샘플링함 |
| 비밀번호를 잊어버림 | traffic66 서버에서 `traffic66 passwd` |
| `Conflicting lock is held` | 다른 traffic66이 이 데이터 디렉터리를 사용 중 |
| `address already in use` | `-addr` 또는 `-listen`으로 다른 포트 지정 |
| Windows: "Windows의 PC 보호" | **추가 정보** → **실행** |

소스에서 빌드: Go 1.26와 C 컴파일러를 준비한 뒤 `CGO_ENABLED=1 go build ./cmd/traffic66`.

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. 설치, 업그레이드, 리버스 프록시, 모니터링

다운로드 확인, 데이터를 잃지 않는 업그레이드, nginx·Caddy·Traefik 뒤에 두기, Prometheus로 감시하는 방법입니다.

<a id="verify-a-download"></a>

### 다운로드 확인

모든 릴리스에는 `SHA256SUMS` 파일, 포함된 소프트웨어 목록(`traffic66-sbom.cdx.json`, CycloneDX 형식), GitHub Actions가 만든 빌드 출처 증명이 있습니다. 이 증명은 압축 파일이 이 저장소의 소스로 빌드되었음을 보여 줍니다. 다운로드한 폴더에서 실행하세요:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows(PowerShell): `Get-FileHash traffic66-windows-amd64.zip`가 해시를 출력합니다. `SHA256SUMS`에 있는 그 파일의 줄과 같아야 합니다. `gh attestation verify`는 GitHub CLI가 필요하며 선택 사항입니다.

<a id="upgrade-and-roll-back"></a>

### 업그레이드와 되돌리기

traffic66을 멈추고, 데이터 디렉터리를 백업한 뒤, 프로그램 파일을 바꾸고 다시 시작합니다. Linux 서비스라면:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**백업.** traffic66을 멈춘 상태에서 `traffic66 backup`은 데이터 디렉터리를 파일마다 SHA-256이 붙은 하나의 `.tar.gz`로 쓰고, 보관하기 전에 다시 읽어 확인합니다. `-no-raw`는 크기의 대부분을 차지하는 플로 상세를 뺍니다. 요약, 즉 지난 합계와 과금 수치는 데이터베이스에 남습니다. `traffic66 restore -check FILE`은 언제든 스냅숏을 검사합니다. `traffic66 restore FILE`은 기본 데이터 디렉터리가 비어 있을 때 그곳으로 복원합니다(사용자 지정 디렉터리일 때만 `-data DIR` 추가). `-force`를 쓰면 내용이 있는 디렉터리는 옆으로 옮겨지며 삭제되지는 않습니다. 스냅숏은 다른 디스크나 다른 머신에 두십시오.

**실행 중 S3로 백업.** `-s3-bucket`을 주면 traffic66은 멈추지 않고 Amazon S3, 또는 `-s3-endpoint`로 S3 호환 저장소(자체 호스팅은 대부분 `-s3-path-style`도 필요)에 스스로를 백업합니다. 수집을 계속하면서 데이터베이스를 한 순간의 상태 그대로 복사하고, 그 복사본을 작은 파일들(사용자, 라이선스, 과금, 인증서)과 함께 하나의 `.tar.gz`로 보냅니다. 플로 파일은 한 번만 보내며, 이후 백업은 저장소에 이미 있는 파일을 다시 보내지 않고 이름으로 가리키므로 첫 백업 이후에는 데이터베이스와 그 뒤 마감된 시간만 보냅니다. 데이터베이스 복사본에는 백업하는 동안 디스크 보호가 비워 두는 공간(`-min-free`) 외에 데이터베이스 크기만큼의 여유 공간이 데이터 디스크에 필요하며, 그만한 공간이 없으면 백업을 시작하지 않습니다. 백업 주기는 버킷의 최신 백업부터 세므로 재시작해도 미뤄지지 않습니다. 시작만으로는 백업하지 않으므로 기한이 지난 백업은 시작부터 `-s3-every`만큼 기다렸다가 하고, 실패한 백업은 30분 뒤 다시 시도합니다. 설치마다 전용 폴더(`-s3-prefix`)가 필요하며, 최신 백업이 다른 설치의 것인 폴더로의 백업은 거부됩니다. 자격 증명은 `AWS_ACCESS_KEY_ID`와 `AWS_SECRET_ACCESS_KEY`(임시 자격 증명이면 `AWS_SESSION_TOKEN`도)에서 가져옵니다. 기본으로 하루에 한 번 백업하고 최신 30개를 남깁니다. `-s3-every`로 간격을 바꾸고(`0`이면 하지 않음), `-s3-keep N`으로 최신 N개를 남깁니다(`0`이면 모두 남김). 그보다 오래된 것은 지우고, 남긴 백업 어느 것도 필요로 하지 않는 객체도 함께 지웁니다. 보관 디렉터리의 플로 파일은 `-s3-archive`를 줄 때만 보냅니다. 복원하면 데이터 디렉터리의 `archive` 폴더에 놓이고, traffic66은 거기서 읽습니다. 백업에는 데이터 디렉터리의 내용이 암호화되지 않은 채 들어갑니다. 비밀번호 해시, 라이선스, 알림의 SMTP 비밀번호와 웹훅, HTTPS 인증서의 개인 키도 포함됩니다. 이 설치만 읽을 수 있고 저장 시 암호화되는 버킷을 `https://` 엔드포인트로 쓰십시오(다른 머신의 평문 `http://` 엔드포인트라면 시작할 때와 `traffic66 restore`에서 백업이 암호화되지 않은 채 네트워크를 지나간다고 경고합니다). `-s3-sse AES256`은 저장소가 관리하는 키로, `-s3-sse aws:kms`는 KMS 키(`-s3-sse-kms-key` 또는 계정 기본값)로 저장소가 각 백업을 암호화하게 합니다. 지정하지 않으면 버킷 기본값이 적용되며 Amazon S3에서는 AES256입니다. 자체 호스팅 저장소는 암호화가 설정되어 있지 않으면 이를 거부합니다. `TRAFFIC66_S3_PASSPHRASE`를 설정하면 traffic66은 각 백업을 이 머신에서 암호화한 뒤 보냅니다(AES-256-GCM, 키는 패스프레이즈로 만듭니다). 그래서 저장소에는 읽을 수 있는 내용이 남지 않고, 백업의 파일 목록만 읽을 수 있습니다. 폴더에 암호화된 백업이 있으면 패스프레이즈 없이 또는 다른 패스프레이즈로 하는 백업은 거부되며, `traffic66 restore`에도 같은 변수가 필요합니다. 패스프레이즈는 이 머신이 아닌 곳에 보관하세요. 없으면 백업을 복원할 수 없습니다. 암호화를 켜면 모든 흐름 파일이 암호화되어 한 번 더 전송됩니다. `traffic66 restore -s3-bucket BUCKET -s3-list`는 백업 목록을 보여 주고, `traffic66 restore -s3-bucket BUCKET`은 최신 백업(다른 것은 `-s3-backup NAME`)을 빈 데이터 디렉터리로 복원하며, 무엇이든 제자리에 두기 전에 모든 파일을 SHA-256으로 확인합니다.

되돌리려면 traffic66을 멈추고, 예전 프로그램을 되돌려 놓고 백업을 복원합니다. 어떤 버전도 더 새로운 형식으로 쓴 데이터를 짐작으로 읽지 않으며, 그 데이터를 쓴 버전을 알리는 메시지와 함께 멈춥니다. 다른 `-data` 디렉터리로 시작하거나 새 버전으로 돌아가십시오. 시작할 때마다 데이터가 마지막으로 다른 버전에 의해 쓰인 시각을 로그에 남깁니다.

정전이나 `kill -9` 뒤에는 다음 시작 때 최근 몇 시간의 요약을 플로 상세에서 다시 만들므로 24시간 이상 보기는 아무것도 잃지 않으며, 그렇게 했다는 사실을 로그에 남깁니다.

<a id="reverse-proxy"></a>

### 리버스 프록시

traffic66은 traffic66이 보는 주소와 맞지 않는 주소의 페이지에서 오는 로그인과 변경을 거부합니다. 다른 웹사이트가 사용자 이름으로 행동하지 못하게 하기 위해서입니다. 리버스 프록시 뒤에서는 프록시가 브라우저의 호스트 이름을 넘기게 하거나(`Host`, `X-Forwarded-Host` 또는 `Forwarded` 헤더), traffic66에 공개 주소를 알려 주십시오:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

기본 포트(https는 `:443`, http는 `:80`)는 써도 되고 생략해도 됩니다. traffic66은 호스트 이름의 루트에 있어야 하며 `/traffic66/` 같은 경로 아래에 둘 수 없습니다. 이 이유로 요청이 거부되면 로그인 페이지와 다른 페이지가 "비밀번호가 틀렸습니다" 대신 그 사실을 알려 줍니다. 웹 UI는 이 머신에만 두어(`-addr 127.0.0.1:8066`) 프록시를 통해서만 닿게 하십시오.

실패한 로그인은 계정별, 클라이언트 주소별로 셉니다. 1분 안에 5번 실패하면 그 주소에서의 그 계정만 1분 동안 잠기며 다른 계정은 영향을 받지 않습니다. 직접 연결이라면 클라이언트 주소는 연결이 온 주소입니다. 프록시 뒤에서는 모든 연결이 프록시 자체에서 오므로 `-trusted-proxies`로 프록시를 지정하고 프록시가 `X-Forwarded-For`를 넘기게 하십시오. traffic66은 이 헤더를 끝에서부터 읽습니다. 각 프록시는 자신에게 연결해 온 주소를 끝에 덧붙이므로, 지정한 프록시가 아닌 마지막 주소가 클라이언트입니다. 클라이언트가 직접 헤더에 쓴 주소는 믿지 않습니다:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

단일 주소와 CIDR 범위 모두 쉼표로 구분해 쓸 수 있습니다(`-trusted-proxies 127.0.0.1,10.0.0.0/8`). 지정하지 않으면 traffic66은 프록시 뒤의 사용자를 구분하지 못합니다. 프록시 뒤 어디서든 한 계정에 대한 실패가 프록시 주소 몫으로 합산되고, 읽기 전용 계정의 속도 제한은 뒤에 있는 모두가 나눠 씁니다. 직접 관리하는 프록시만 지정하십시오. 신뢰한 상대의 헤더는 확인 없이 믿으므로, 실제로 사용자의 프록시가 아닌 상대는 원하는 클라이언트 주소를 댈 수 있습니다. 그 밖의 상대가 보낸 헤더는 무시하며, 기본으로 꺼져 있는 이유도 이것입니다.

스킴도 같은 방식으로 넘어갑니다. HTTPS를 종료하고 평문 HTTP로 전달하는 프록시는 `X-Forwarded-Proto: https`로 그 사실을 알립니다. 그러면 traffic66은 세션 쿠키에 Secure를 붙이고, 인증서가 신뢰된 것이면 HSTS를 보내며, 엄격한 HTTPS(설정 → SSL 인증서)가 켜져 있어도 요청을 통과시킵니다. 이 헤더는 같은 머신의 프록시(`127.0.0.1` 같은 루프백 주소)와 `-trusted-proxies`에 지정한 프록시에서만 믿고, 다른 상대에게서는 믿지 않습니다. `X-Forwarded-Host`와 `Forwarded`도 같은 프록시에서만 믿으며, 값을 여러 개 나열한 헤더에서는 마지막 값을 씁니다. 그것이 traffic66 바로 앞 프록시가 덧붙인 값이기 때문입니다. 따라서 다른 머신의 프록시는 그곳에 지정합니다.

**nginx** (기본값 `proxy_set_header Host $proxy_host;`는 내부 주소를 보내므로 설정하십시오):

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

**Caddy**는 호스트 이름을 알아서 넘기고 그 인증서도 받아 옵니다:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik**은 호스트 이름을 알아서 넘깁니다(`passHostHeader`는 기본으로 켜짐). file 프로바이더용 동적 설정:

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

### 모니터링

`/metrics`는 traffic66 자신의 상태를 Prometheus 형식으로 제공합니다: 받은·거부한·버린 레코드 수, 수집 포트별 데이터그램 수, 쓰기 오류, 디스크 사용량. 웹 UI의 다른 부분처럼 로그인이 필요하므로 Prometheus 전용 사용자(`traffic66 passwd -user prometheus`)를 만들고 그 비밀번호를 넣으세요:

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

### 명령줄 도움말

`traffic66 help`는 명령 목록을 보여 주고, `traffic66 help <command>` 또는 `traffic66 <command> -h`는 명령의 옵션을 예와 함께 보여 줍니다.

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
