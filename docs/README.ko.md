[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | **한국어** | [繁體中文](README.zh-tw.md)

# traffic66 — NetFlow, sFlow, IPFIX 수집기 및 트래픽 분석기

**▶ [온라인 데모 (읽기 전용, 예시 데이터)](https://githubflyideas.github.io/traffic66/demo/)**

sFlow, NetFlow, IPFIX 플로 분석을 하나의 프로그램으로 처리합니다. 누가 대역폭을 쓰는지, 트래픽이 어디로 가는지, 그 수치가 장비 자체의 인터페이스 카운터와 맞는지를 웹 UI와 터미널 UI로 보여 줍니다.

트래픽 데이터는 자체 서버에만 남습니다. 텔레메트리가 없고 어디에도 업로드하지 않습니다.

프로그램 하나로 끝납니다. 데이터베이스 서버도 Docker도 설치할 필요가 없고, 작은 머신에서 돌아갑니다. x86-64 빌드는 오래된 가상 머신을 포함해 모든 64비트 x86 CPU에서 돌아갑니다. 모든 릴리스는 게시 전에 에뮬레이션된 베이스라인 CPU에서 확인합니다.

웹 UI와 터미널 UI는 16개 언어.

- **트래픽 알림(Enterprise, MSP)**: 가장 붐비는 단일 주소가 급증하거나 급감하면 메일과 웹훅(JSON, WeCom, DingTalk, Feishu, Slack)을 보냅니다.
- **예약 보고서(Enterprise, MSP)**: 전날·전주·전월 보고서를 고른 시각에 메일로 보냅니다.
- **S3 백업**: 실행을 멈추지 않고 Amazon S3나 S3 호환 저장소로 백업합니다. 암호 문구를 설정하면 백업이 이 컴퓨터를 떠나기 전에 암호화됩니다.

## 빠른 시작

1. 시스템에 맞는 압축 파일을 내려받으세요: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. 압축을 풀고 프로그램을 실행합니다:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: `traffic66-windows-amd64.zip` 을 풀고 `traffic66.exe` 실행(더블클릭 가능).

macOS: 먼저 그 폴더에서 `xattr -dr com.apple.quarantine .` 실행.

압축 파일과 같은 폴더에 `SHA256SUMS`를 내려받아 확인: `sha256sum -c SHA256SUMS --ignore-missing`. 업그레이드, 되돌리기, 리버스 프록시는 [설명서](MANUAL.ko.md#12-install-upgrade-reverse-proxy-monitoring)를 보세요.

그다음:

- 웹 UI: `https://<서버 IP>:8066`. 모든 네트워크 인터페이스에서 대기합니다.
- 로그인: 사용자 `admin`, 비밀번호 `traffic66`. 첫 로그인 때 새 비밀번호를 정해야 합니다.
- 장비가 서버 IP 로 보내게 하세요: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739(모든 인터페이스, 모든 포트가 모든 프로토콜을 받음).
- 시작 직후 데이터가 없는 것은 정상이니 잠시 기다리세요: 장비는 첫 패킷 후 몇 초 안에 **설정**에 나타나고, 차트는 약 1분 늦게 채워집니다. NetFlow v9/IPFIX는 먼저 장비의 템플릿이 필요하며, 샘플링 레이트를 아직 알리지 않은 장비의 레코드는 최대 5분(`-sampling-wait`) 보관된 뒤 1:1로 집계됩니다.
- 요구 사항: 따로 설치할 것 없음. 웹 UI를 인터넷에 직접 노출하지 마세요. 내부망에서 쓰거나 HTTPS 리버스 프록시 뒤에 두세요. HTTPS는 페이지에서도 켤 수 있습니다(설정 → SSL 인증서). 자체 서명과 업로드 인증서는 무료입니다. 자동 Let's Encrypt 인증서는 등록 기능이며 도메인이 이 서버를 가리키고 80번과 443번 포트가 닿아야 합니다. 새 설치는 자체 서명 인증서로 HTTPS가 기본 켜져 있습니다. 평문 HTTP로는 설정 → SSL 인증서에서 바꾸거나 `-http`로 시작해 그 실행만 평문으로 고정할 수 있습니다. 기존 설치는 업그레이드해도 현재 방식이 유지됩니다. 브라우저가 자체 서명 인증서 경고를 표시합니다. 그대로 계속 진행하세요.

## 장비를 여기로 보내기

192.168.1.10을 traffic66이 도는 머신의 주소로 바꾸세요. 기가비트 회선에서는 샘플링 1:1000이 좋은 시작입니다. 작은 회선이나 방화벽에서는 장비가 허용하면 샘플링 없이 보내세요. 각 벤더 문서의 설정 예시입니다. 펌웨어 버전과 대조하세요.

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

**pfSense**: softflowd 패키지를 설치하고 **Services > softflowd**에서 인터페이스, 호스트 192.168.1.10, 포트 2055, 버전 9를 고릅니다. pfSense Plus에는 **Firewall > Packet Flow Data (pflow)**도 있습니다.

**OPNsense**: **Reporting > NetFlow**에서 인터페이스, 버전 9, 목적지 192.168.1.10:2055를 고르고 Apply를 누릅니다.

## 자주 쓰는 명령

일반적인 사용에는 매개변수가 필요 없습니다. `./traffic66`만 실행하면 됩니다. 아래 옵션은 특별한 경우에만 사용합니다.

- `./traffic66`  
  위 기본값으로 시작.

- `./traffic66 -addr :9000`  
  웹 UI 를 8066 대신 9000 포트로.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  수집 포트 변경(여기서는 NetFlow 를 9995 로).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  모든 인터페이스 대신 IP 주소 하나에서만 대기.

- `./traffic66 -data /var/lib/traffic66`  
  데이터를 다른 디렉터리에 저장(기본: 프로그램 옆 `traffic66-data`).
- `./traffic66 -min-free auto`  
  데이터 디스크의 여유 공간 유지. 오래된 플로 상세부터 지우고 요약은 남깁니다(`0`이면 끔).

- `./traffic66 passwd`  
  admin 비밀번호 설정·재설정(`-data` 를 쓰면 `-data DIR` 추가).

- `traffic66.exe interfaces`  
  Windows: 네트워크 카드 목록(이름과 번호).

- `traffic66.exe -capture Wi-Fi`  
  Windows: 이 PC 의 해당 카드 트래픽 분석(이름 또는 번호). Npcap(npcap.com) 필요.

- `./traffic66 interfaces`  
  Linux, macOS: 네트워크 카드 목록.

- `sudo ./traffic66 -capture eth0`  
  Linux: 이 컴퓨터 eth0 의 트래픽 분석(macOS: `-capture en0`).

- `./traffic66 tui`  
  traffic66 컴퓨터에서 터미널 UI.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  원격 traffic66 에 터미널 UI 로 접속.

- `./traffic66 demo`  
  가상 장비로 체험. 첫 시작 때 하루치와 지난주 같은 날의 모의 기록을 먼저 만들고(몇 초, 느린 디스크에서는 더 오래), 끝나면 웹 UI를 엽니다.

- `./traffic66 backup`  
  데이터 디렉터리 백업(traffic66을 멈춘 뒤; 검사 포함 스냅숏).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  실행 중에 S3로 백업(자세한 내용은 설명서 참조; `TRAFFIC66_S3_PASSPHRASE`로 암호화).

- `./traffic66 restore 파일`  
  스냅숏에서 복원(`-check 파일`은 검사만). 데이터 디렉터리를 따로 지정한 경우에만 `-data 디렉터리`를 추가하세요.

## 스크린샷

<img src="images/overview.png" alt="개요" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="청구" width="100%">

<img src="images/geo.png" alt="지역 및 네트워크" width="49%"> <img src="images/interfaces.png" alt="인터페이스 대조" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="플로 경로" width="49%"> <img src="images/findings.png" alt="탐지" width="49%">

## 전체 설명서

웹 UI 메뉴의 **도움말**, GitHub: [MANUAL.ko.md](MANUAL.ko.md)

16개 언어 지원. 비상업적 사용은 무료이며, 기업은 32일 미만 평가가 무료이고 그 후에는 상용 라이선스가 필요합니다([라이선스](../LICENSING.md)).

- **무료**: 비상업적 사용(개인, 학교, 자선 단체, 연구 기관, 정부)과 기업의 32일 미만 평가는 무료. 그 밖의 사용에는 상용 라이선스가 필요합니다. 자세한 내용: [LICENSING.md](../LICENSING.md).

| | 무료 | Standard | Enterprise | MSP |
|---|---|---|---|---|
| 플로 수집, 개요, TOP, 트래픽 상세, 플로 레코드, 플로 경로, 지역과 네트워크, 위협 인텔리전스, 오프라인 pcap | ✓ | ✓ | ✓ | ✓ |
| 실행 중 S3로 백업(선택: 이 컴퓨터를 떠나기 전에 암호화) | ✓ | ✓ | ✓ | ✓ |
| 계정 수 | 3 | 10 | 무제한 | 무제한 |
| 보고서와 페이지 | 'traffic66 미등록판' 워터마크 | 워터마크 없음 | 워터마크 없음 | 워터마크 없음 |
| 기업의 운영 사용 | – (평가만, 32일 미만) | ✓ | ✓ | ✓ |
| 탐지, 청구(제품 라인, 과금 풀, IP 그룹, 단일 IP별; 금액 포함 95 백분위수·총량 과금; 내보내기, 월 명세서), 인터페이스 대조, 자산 목록 | – | – | ✓ | ✓ |
| 고객 청구(고객, 계약, 확정된 청구서)와 상위 회선 비용(공급업체, 회선, 비용 계약, 마진, 공급업체 명세서) | – | – | ✓ | ✓ |
| 읽기 전용 계정, 임베드 차트, 자체 로고 | – | – | ✓ | ✓ |
| LDAP / Active Directory 로그인, SIEM으로 syslog 전송 | – | – | ✓ | ✓ |
| 메일 및 웹훅 트래픽 알림, 예약 보고서 메일 | – | – | ✓ | ✓ |
| 화이트 라벨(자사 제품 이름) | – | – | – | ✓ |
| 가격 | 무료 | 문의 | 문의 | 문의 |

구독형과 영구 라이선스가 있습니다. 구매하려면 모든 페이지 하단에 표시되는 설치 번호를 route66traffic66@gmail.com으로 보내 주세요.
