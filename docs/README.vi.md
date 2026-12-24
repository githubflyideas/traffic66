[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | **Tiếng Việt** | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — Bộ thu thập và phân tích lưu lượng NetFlow, sFlow và IPFIX

**▶ [Bản demo trực tuyến (chỉ đọc, dữ liệu mẫu)](https://githubflyideas.github.io/traffic66/demo/)**

Phân tích luồng sFlow, NetFlow và IPFIX trong một chương trình duy nhất: ai
đang dùng băng thông, lưu lượng đi đâu, và số liệu có khớp với bộ đếm giao
diện của chính thiết bị hay không, trên giao diện web và giao diện dòng lệnh
(terminal).

Dữ liệu lưu lượng nằm trên chính máy chủ của bạn: không có telemetry, không tải lên bất cứ đâu.

Một chương trình duy nhất, không phải cài thêm gì: không máy chủ cơ sở dữ liệu, không Docker. Chạy trên máy nhỏ. Bản x86-64 chạy trên mọi CPU x86 64-bit, kể cả máy ảo cũ; mỗi bản phát hành đều được kiểm tra trên CPU cơ bản mô phỏng trước khi công bố.

Giao diện web và terminal bằng 16 ngôn ngữ.

- **Cảnh báo lưu lượng (Enterprise, MSP):** email và webhook (JSON, WeCom, DingTalk, Feishu hoặc Slack) khi một trong các địa chỉ bận nhất tăng vọt hoặc giảm mạnh.
- **Báo cáo định kỳ (Enterprise, MSP):** báo cáo của ngày, tuần hoặc tháng trước qua email, vào một giờ đã chọn.
- **Sao lưu lên S3:** traffic66 tự sao lưu lên Amazon S3 hoặc kho tương thích S3 mà không dừng; khi đặt cụm mật khẩu, mỗi bản sao lưu được mã hóa trước khi rời khỏi máy này.

## Bắt đầu nhanh

1. Tải gói cho hệ điều hành của bạn: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Giải nén rồi chạy chương trình:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: giải nén `traffic66-windows-amd64.zip` rồi chạy `traffic66.exe` (nhấp đúp cũng được).

macOS: trước tiên chạy `xattr -dr com.apple.quarantine .` trong thư mục đó.

Tải `SHA256SUMS` vào cùng thư mục với gói rồi kiểm tra: `sha256sum -c SHA256SUMS --ignore-missing`; nâng cấp, quay lại và reverse proxy xem [hướng dẫn](MANUAL.vi.md#12-install-upgrade-reverse-proxy-monitoring).

Sau đó:

- Giao diện web: `https://<IP máy chủ>:8066`. Lắng nghe trên mọi card mạng.
- Đăng nhập: người dùng `admin`, mật khẩu `traffic66`. Lần đăng nhập đầu bắt buộc đặt mật khẩu mới.
- Cho thiết bị gửi về IP máy chủ: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (mọi card mạng; mỗi cổng nhận mọi giao thức).
- Ngay sau khi khởi động, chưa có dữ liệu một lúc là bình thường: thiết bị xuất hiện trong **Cài đặt** vài giây sau gói đầu tiên, biểu đồ chậm khoảng một phút. NetFlow v9/IPFIX cần template của thiết bị trước; bản ghi từ thiết bị chưa gửi tỷ lệ lấy mẫu được giữ tối đa 5 phút (`-sampling-wait`), sau đó tính 1:1.
- Yêu cầu: không cần cài thêm gì. Đừng để giao diện web lộ trực tiếp ra Internet: dùng trong mạng nội bộ hoặc sau reverse proxy có HTTPS. HTTPS cũng có thể bật ngay trong trang (Cài đặt → Chứng chỉ SSL): chứng chỉ tự ký và tải lên đều miễn phí; chứng chỉ tự động Let's Encrypt là tính năng đăng ký và cần tên miền trỏ về máy chủ này cùng cổng 80 và 443 tới được nó. Cài đặt mới bắt đầu với HTTPS và chứng chỉ tự ký; chuyển sang HTTP thuần trong Cài đặt → Chứng chỉ SSL, hoặc khởi động với `-http` để ép HTTP thuần cho lần chạy này. Cài đặt hiện có giữ nguyên cách hiện tại khi nâng cấp. Trình duyệt sẽ cảnh báo về chứng chỉ tự ký; cứ tiếp tục.

## Trỏ thiết bị của bạn về đây

Thay 192.168.1.10 bằng địa chỉ máy chạy traffic66. Lấy mẫu 1:1000 là khởi đầu tốt trên đường gigabit; trên đường nhỏ hoặc tường lửa, gửi không lấy mẫu nếu thiết bị cho phép. Đây là cấu hình ví dụ từ tài liệu của từng hãng; đối chiếu với phiên bản firmware của bạn.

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

**pfSense**: cài gói softflowd, trong **Services > softflowd** chọn giao diện, host 192.168.1.10, cổng 2055, phiên bản 9. pfSense Plus còn có **Firewall > Packet Flow Data (pflow)**.

**OPNsense**: trong **Reporting > NetFlow** chọn giao diện, phiên bản 9, đích 192.168.1.10:2055, rồi Apply.

## Lệnh thường dùng

Dùng bình thường không cần tham số: chỉ cần chạy `./traffic66`. Các tùy chọn dưới đây chỉ dành cho trường hợp đặc biệt.

- `./traffic66`  
  Chạy với các mặc định ở trên.

- `./traffic66 -addr :9000`  
  Giao diện web ở cổng 9000 thay vì 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  Đổi cổng collector (ở đây NetFlow sang 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  Chỉ lắng nghe trên một địa chỉ IP thay vì mọi card mạng.

- `./traffic66 -data /var/lib/traffic66`  
  Lưu dữ liệu ở thư mục khác (mặc định: `traffic66-data` cạnh chương trình).
- `./traffic66 -min-free auto`  
  Giữ dung lượng trống trên ổ dữ liệu; chi tiết flow cũ nhất bị xóa trước, phần tổng hợp vẫn còn (`0` để tắt).

- `./traffic66 passwd`  
  Đặt hoặc đặt lại mật khẩu admin (thêm `-data DIR` nếu có dùng).

- `traffic66.exe interfaces`  
  Windows: liệt kê card mạng (tên và số).

- `traffic66.exe -capture Wi-Fi`  
  Windows: phân tích lưu lượng của chính PC này trên card đó (tên hoặc số). Cần Npcap (npcap.com).

- `./traffic66 interfaces`  
  Linux, macOS: liệt kê card mạng.

- `sudo ./traffic66 -capture eth0`  
  Linux: phân tích lưu lượng của máy này trên eth0 (macOS: `-capture en0`).

- `./traffic66 tui`  
  Giao diện terminal trên máy traffic66.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  Giao diện terminal kết nối tới traffic66 từ xa.

- `./traffic66 demo`  
  Dùng thử với thiết bị mô phỏng. Lần chạy đầu tiên sẽ tạo trước một ngày lịch sử mô phỏng và cùng ngày của tuần trước (vài giây, lâu hơn trên ổ đĩa chậm), xong mới mở giao diện web.

- `./traffic66 backup`  
  Sao lưu thư mục dữ liệu (dừng traffic66 trước; bản sao có kiểm tra).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  Sao lưu lên S3 khi đang chạy (xem hướng dẫn; `TRAFFIC66_S3_PASSPHRASE` mã hóa).

- `./traffic66 restore TỆP`  
  Khôi phục bản sao (`-check TỆP` chỉ kiểm tra). Chỉ thêm `-data THƯ_MỤC` khi dùng thư mục dữ liệu tùy chỉnh.

## Ảnh chụp màn hình

<img src="images/overview.png" alt="Tổng quan" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="Hóa đơn" width="100%">

<img src="images/geo.png" alt="Địa lý & mạng" width="49%"> <img src="images/interfaces.png" alt="Kiểm tra giao diện" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Đường flow" width="49%"> <img src="images/findings.png" alt="Phát hiện" width="49%">

## Hướng dẫn đầy đủ

Trong giao diện web: **Trợ giúp** trên menu. Trên GitHub: [MANUAL.vi.md](MANUAL.vi.md)

16 ngôn ngữ. Miễn phí cho mục đích phi thương mại; doanh nghiệp được đánh giá dưới 32 ngày, sau đó cần giấy phép thương mại ([giấy phép](../LICENSING.md)).

- **Miễn phí**: mục đích phi thương mại (cá nhân, trường học, tổ chức từ thiện, nghiên cứu, cơ quan nhà nước) và doanh nghiệp đánh giá dưới 32 ngày. Mọi mục đích khác cần giấy phép thương mại. Chi tiết: [LICENSING.md](../LICENSING.md).

| | Miễn phí | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Thu thập flow, Tổng quan, TOP, chi tiết lưu lượng, bản ghi flow, đường đi flow, Địa lý & mạng, thông tin mối đe dọa, pcap ngoại tuyến | ✓ | ✓ | ✓ | ✓ |
| Sao lưu lên S3 khi đang chạy (mã hóa tùy chọn trước khi rời khỏi máy này) | ✓ | ✓ | ✓ | ✓ |
| Tài khoản | 3 | 10 | không giới hạn | không giới hạn |
| Báo cáo và trang | dấu "traffic66 CHƯA ĐĂNG KÝ" | không có dấu | không có dấu | không có dấu |
| Doanh nghiệp dùng thực tế | – (chỉ đánh giá, dưới 32 ngày) | ✓ | ✓ | ✓ |
| Phát hiện, Hóa đơn (theo dòng sản phẩm, nhóm tính phí, nhóm IP hoặc IP đơn; giá phân vị 95 và lưu lượng kèm số tiền; xuất, báo cáo tháng), Đối chiếu giao diện, Danh mục tài sản | – | – | ✓ | ✓ |
| Hóa đơn khách hàng (khách hàng, hợp đồng, hóa đơn đã chốt) và chi phí đường truyền (nhà cung cấp, liên kết, hợp đồng chi phí, biên lợi nhuận, bảng kê nhà cung cấp) | – | – | ✓ | ✓ |
| Tài khoản chỉ đọc, biểu đồ nhúng, logo riêng | – | – | ✓ | ✓ |
| Đăng nhập bằng LDAP / Active Directory, syslog gửi tới SIEM | – | – | ✓ | ✓ |
| Cảnh báo lưu lượng qua email và webhook, báo cáo định kỳ qua email | – | – | ✓ | ✓ |
| Nhãn trắng (tên sản phẩm của bạn) | – | – | – | ✓ |
| Giá | miễn phí | liên hệ | liên hệ | liên hệ |

Giấy phép thuê bao hoặc vĩnh viễn. Để mua, hãy gửi số cài đặt hiển thị ở cuối mỗi trang tới route66traffic66@gmail.com.
