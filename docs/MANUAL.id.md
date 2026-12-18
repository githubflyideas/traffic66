[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | **Bahasa Indonesia** | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — kolektor dan penganalisis trafik NetFlow, sFlow, dan IPFIX

Analitik flow untuk sFlow, NetFlow, dan IPFIX dalam satu program: siapa yang
memakai bandwidth, ke mana trafik mengalir, dan apakah angkanya cocok dengan
counter interface di perangkat itu sendiri, lewat antarmuka web maupun
antarmuka terminal.

Alternatif self-hosted untuk ntopng, ElastiFlow, pmacct dengan Grafana, atau
modul flow di PRTG dan SolarWinds NTA, untuk pemantauan jaringan
(network monitoring), pemantauan bandwidth (bandwidth monitoring), pemakai
trafik terbesar (top talkers), deteksi DDoS dan pemindaian, serta analisis
pcap, tanpa Elasticsearch, Kafka, atau database terpisah.

- Satu file executable untuk Windows, Linux, dan macOS; tanpa database yang perlu dipasang, bisa berjalan offline.
- Data trafik Anda tetap di server Anda sendiri: tanpa telemetri, tidak ada yang dikirim ke kami atau ke cloud mana pun. traffic66 hanya terhubung ke tempat yang Anda atur (resolver DNS Anda, SNMP ke perangkat Anda, server syslog atau LDAP Anda), atau saat Anda mengeklik pembaruan basis data geo.
- sFlow v5, NetFlow v5/v9, dan IPFIX di port UDP mana pun, atau capture lokal dari sebuah interface.
- Mencocokkan angkanya dengan counter interface (sFlow atau SNMP) dan menjelaskan penyebab selisihnya.
- Menemukan pemindaian, tebakan kata sandi, pergerakan lateral, unggahan tidak biasa, flood, dan trafik daftar ancaman, juga melalui sampling.
- `traffic66 capture.pcap` menganalisis tangkapan paket tanpa pengaturan apa pun.
- 16 bahasa. Gratis untuk penggunaan nonkomersial; perusahaan boleh mengevaluasi kurang dari 32 hari, setelah itu perlu lisensi komersial ([lisensi](#licence)).

![Ringkasan: temuan terbuka, bandwidth per aplikasi dibanding waktu yang sama kemarin, klien dan layanan teratas](images/overview.png)

<sub>Semua tangkapan layar berasal dari `traffic66 demo`, jaringan perusahaan simulasi.</sub>

<a id="contents"></a>

## Daftar isi

1. [Mulai cepat](#1-quick-start)
2. [Contoh](#2-examples)
3. [User dan kata sandi](#3-users-and-passwords)
4. [Kirim flow dari perangkat Anda](#4-send-flows-from-your-devices)
5. [Pastikan flow masuk](#5-check-that-flows-arrive)
6. [Interface dan counter](#6-interfaces-and-counters)
7. [Nama, negara, dan daftar ancaman](#7-names-countries-and-threat-lists)
8. [Memakai antarmuka web](#8-using-the-web-ui)
9. [Pcap offline, antarmuka terminal, capture lokal](#9-offline-pcap-terminal-ui-local-capture)
10. [Opsi dan data](#10-options-and-data)
11. [Keamanan dan pemecahan masalah](#11-security-troubleshooting)
12. [Instalasi, pembaruan, reverse proxy, pemantauan](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. Mulai cepat

1. Unduh arsip untuk sistem Anda: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Ekstrak lalu jalankan programnya:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: ekstrak `traffic66-windows-amd64.zip` lalu jalankan `traffic66.exe` (klik dua kali bisa).

macOS: jalankan dulu `xattr -dr com.apple.quarantine .` di folder itu.

Lalu:

- Antarmuka web: `http://<IP server>:8066`. Mendengarkan di semua antarmuka jaringan.
- Masuk: pengguna `admin`, kata sandi `traffic66`. Saat pertama masuk Anda wajib membuat kata sandi baru.
- Arahkan perangkat ke IP server: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (semua antarmuka; setiap port menerima semua protokol).

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. Contoh

<a id="command-cheat-sheet"></a>

### Ringkasan perintah

| Tugas | Perintah |
|---|---|
| Kumpulkan sFlow 6343, NetFlow v5/v9 2055, IPFIX 4739 (bawaan) | `./traffic66` |
| Hanya sFlow, UDP 6343 | `./traffic66 -listen sflow=:6343` |
| Hanya NetFlow v5/v9 di 2055 dan IPFIX di 4739 | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| Port UDP lain | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| Kolektor di satu alamat IP | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Antarmuka web di IP dan port tertentu | `./traffic66 -addr 10.0.0.5:8080` |
| Antarmuka web hanya di mesin ini | `./traffic66 -addr 127.0.0.1:8066` |
| Antarmuka web lewat HTTPS | `./traffic66 -tls` |
| Direktori data | `./traffic66 -data /var/lib/traffic66` |
| Simpan detail flow 7 hari | `./traffic66 -retention-days 7` |
| Memori: 20% RAM untuk basis data | `./traffic66 -memory 0.20` |
| Daftar kartu jaringan untuk tangkapan lokal | `./traffic66 interfaces` |
| Tangkap kartu jaringan mesin ini (Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| Tangkap kartu jaringan mesin ini (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| Tangkap kartu jaringan mesin ini (Windows, perlu Npcap) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| Atur atau reset kata sandi admin (tambah -data DIR bila dipakai) | `./traffic66 passwd` |
| Kata sandi admin acak, ditampilkan | `./traffic66 passwd -generate` |
| Tambah pengguna atau ubah kata sandinya | `./traffic66 passwd -user alice` |
| Daftar pengguna | `./traffic66 passwd -list` |
| Kata sandi untuk sekali jalan (skrip, kontainer) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| Antarmuka terminal di mesin traffic66 | `./traffic66 tui` |
| Antarmuka terminal ke server jarak jauh | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| Bahasa antarmuka terminal | `./traffic66 tui -lang ja` |
| Analisis file tangkapan | `./traffic66 capture.pcap` |
| Kirim flow uji ke kolektor | `./traffic66 simulate -to 192.0.2.50` |
| Demo dengan perangkat simulasi | `./traffic66 demo` |
| Semua opsi | `./traffic66 serve -h` |

Bahasa antarmuka web: di bawah menu (tanpa flag). Selebihnya: `traffic66 serve -h`.

<a id="device-configuration"></a>

### Konfigurasi perangkat

`192.0.2.50` adalah traffic66, `192.0.2.1` perangkatnya; timeout dan laju sampling: [bagian 4](#4-send-flows-from-your-devices).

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

### Buka firewall

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

Izinkan port kolektor hanya dari perangkat yang mengekspor ke server ini.

Kolektor menyimpan status dalam jumlah terbatas. Untuk semua eksportir NetFlow dan IPFIX sekaligus, kolektor menyimpan paling banyak 100.000 template, 1.048.576 field template, dan 32 MB data set yang menunggu template-nya, serta paling banyak 250.000 record yang menunggu laju sampling; satu sesi eksportir menyimpan paling banyak 512 template, dan satu alamat sumber boleh membuka paling banyak 256 observation domain. Tabel menampung 10.000 eksportir (agen sFlow: 10.000, paling banyak 1.024 dari satu alamat sumber). Jika penuh, eksportir yang belum mengirim satu record pun menyerahkan tempatnya kepada eksportir baru, begitu pula eksportir yang diam lebih dari 10 menit. Eksportir yang mengirim record tetap mempertahankan tempatnya.

### Antarmuka web hanya di mesin ini, lewat SSH

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### Sebagai layanan: Linux (systemd)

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

Disarankan: naikkan buffer terima UDP kernel (baris pertama) agar kernel tidak membuang datagram flow saat beban tinggi:

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### Sebagai layanan: Windows

```
$a = New-ScheduledTaskAction -Execute 'C:\traffic66\traffic66.exe' -Argument '-data C:\traffic66\traffic66-data'
$s = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName traffic66 -Action $a -Trigger (New-ScheduledTaskTrigger -AtStartup) -Settings $s -User 'NT AUTHORITY\SYSTEM' -RunLevel Highest
Start-ScheduledTask -TaskName traffic66
```

### Sebagai layanan: macOS

Ekstrak ke `/usr/local/traffic66`, hapus atribut karantina, jalankan `traffic66 passwd -data "/Library/Application Support/traffic66"`, lalu mulai dari LaunchDaemon dengan `ProgramArguments` berisi program, `-data` dan direktori itu, serta `RunAtLoad` dan `KeepAlive`.

<a id="3-users-and-passwords"></a>

## 3. User dan kata sandi

Instalasi baru masuk sebagai `admin` / `traffic66`, dan login pertama
meminta kata sandi baru sebelum menampilkan apa pun (demo tetap memakai
`traffic66`). Setelah itu, **Akun** di bagian bawah menu mengganti kata
sandi Anda; administrator (`admin`) juga menambah dan menghapus user serta
me-reset kata sandi mereka di sana. Login dengan LDAP / Active Directory
juga bisa ([di bawah](#masuk-dengan-ldap--active-directory)).

User disimpan sebagai salted hash di `password` di direktori data. Hal yang
sama bisa dilakukan di mesin traffic66 dengan satu perintah (tambahkan
`-data …` jika traffic66 berjalan dengannya):

| Untuk | Perintah |
|---|---|
| Mengganti kata sandi `admin` | `traffic66 passwd` |
| Menambah `alice` atau mengganti kata sandinya | `traffic66 passwd -user alice` |
| Menghapus `alice` | `traffic66 passwd -user alice -delete` |
| Menampilkan daftar user | `traffic66 passwd -list` |

Perubahan langsung berlaku. Selain pengelolaan user, semua user punya hak
yang sama. Untuk skrip dan container, `TRAFFIC66_PASSWORD=…` (atau `-password`) hanya menerima `-user`
dengan kata sandi itu untuk run tersebut. Lima kali salah kata sandi dalam
satu menit memblokir alamat itu selama satu menit.

Opsi `-password` melakukan hal yang sama untuk satu kali jalan, tetapi sudah tidak dianjurkan: kata sandi di baris perintah terlihat di daftar proses, jadi gunakan `TRAFFIC66_PASSWORD` atau berkas kata sandi. Hal yang sama berlaku untuk `traffic66 tui -password`.

<a id="4-send-flows-from-your-devices"></a>

### Masuk dengan LDAP / Active Directory

Instalasi dengan lisensi Enterprise atau MSP dapat membiarkan orang masuk dengan akun direktori. Atur sebagai `admin` di **Pengaturan → Autentikasi eksternal**, atau di baris perintah:

```
# Active Directory
TRAFFIC66_LDAP_PASSWORD='…' traffic66 serve \
  -ldap ldaps://dc1.corp.example \
  -ldap-bind-dn "CN=svc-traffic66,OU=Service,DC=corp,DC=example" \
  -ldap-base "DC=corp,DC=example" \
  -ldap-group "CN=NetOps,OU=Groups,DC=corp,DC=example" \
  -ldap-admin-group "CN=NetOps-Admins,OU=Groups,DC=corp,DC=example"

# OpenLDAP: -ldap-preset openldap
```

Pengaturan yang disimpan di halaman disimpan di `ldap.json` dalam direktori data (hanya bisa dibaca oleh pengguna traffic66 karena berisi kata sandi akun layanan) dan sejak itu didahulukan atas opsi. **Uji** menjalankan proses masuk langkah demi langkah dan menunjukkan di mana berhenti. Semua opsi ada di [manual berbahasa Inggris](MANUAL.md#signing-in-with-ldap--active-directory).

- Nama yang juga akun lokal selalu berarti akun lokal. `admin` tetap lokal dan tetap bisa masuk saat direktori mati.
- Orang yang dinonaktifkan atau dikeluarkan dari grup kehilangan sesinya dalam lima menit. Jika direktori tidak terjangkau, sesi tetap berjalan.
- Administrator direktori mengubah instalasi, tetapi tidak akun lokal maupun pengaturan direktori.
- Jika lisensi berakhir, masuk lewat direktori berhenti; akun lokal dan yang lain tetap berjalan. Token API dan Basic auth hanya untuk akun lokal.

## 4. Kirim flow dari perangkat Anda

`192.0.2.50` adalah traffic66, `192.0.2.1` perangkatnya. Atur active timeout
ke 60 detik, biarkan perangkat NetFlow/IPFIX mengekspor sampler options-nya,
dan lakukan sampling **di setiap interface pada arah masuk** (atau hanya di
interface tepi): dengan begitu setiap paket dihitung sekali. Sampling rate
sFlow: sekitar 1:1000 untuk 1 Gb/s, 1:4096 untuk 10 Gb/s, 1:8192 untuk
40/100 Gb/s.

Konfigurasi untuk Cisco, Huawei, H3C, Juniper, Arista, MikroTik dan softflowd: [Contoh → Konfigurasi perangkat](#device-configuration).

<a id="5-check-that-flows-arrive"></a>

## 5. Pastikan flow masuk

**Pengaturan** mencantumkan dalam hitungan detik setiap perangkat yang
mengirim sesuatu: protokol, sampling rate, loss, interface yang disampelnya,
dan apa yang perlu diperbaiki bila status tidak hijau. Loss sFlow dipisah
menjadi loss di perjalanan (naikkan `net.core.rmem_max` jika `netstat -su`
menunjukkan error buffer) dan sampel yang dibuang oleh perangkat itu sendiri.

Sesaat setelah mulai, menunggu sebentar itu wajar: grafik tertinggal sekitar satu menit, data NetFlow v9/IPFIX menunggu template perangkat, dan rekaman dari perangkat yang belum mengirim laju sampling-nya ditahan hingga 5 menit (`-sampling-wait`), lalu dihitung 1:1 dan ditandai di sini.

![Pengaturan: setiap perangkat beserta protokol, sampling, loss, dan apa yang perlu diperbaiki](images/sources.png)

Ada perangkat yang tidak muncul? Jalankan `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739`: jika tidak ada apa-apa, masalahnya di routing, firewall,
atau konfigurasi perangkat; jika paket ada tetapi **Pengaturan** kosong,
masalahnya di firewall lokal atau `-listen`. `traffic66 simulate -to 192.0.2.50`
dari mesin lain menguji jalurnya dengan perangkat simulasi.

<a id="6-interfaces-and-counters"></a>

## 6. Interface dan counter

Angka flow adalah estimasi (sampel × sampling rate). **Pencocokan antarmuka**
membandingkannya dengan counter interface perangkat (counter sFlow, atau
SNMP lewat baris `snmp` di Nama) dan menjelaskan penyebab selisihnya:
interface tidak disampel, trafik yang sama disampel dua kali, loss di
perjalanan, atau sampling rate yang tidak diketahui. Setiap interface punya
grafik bit/s dan grafik paket/s, ingress hijau dan egress biru, counter
berupa garis putus-putus.

Di setiap baris, **✎** mengatur nama dan label pendek (misalnya *uplink*),
dan **☆** menjadikannya interface bawaan (★), tempat halaman dibuka.

Perangkat yang hanya menyampel sebagian interface juga menampilkan ujung lain
dari flow tersebut. **Antarmuka lawan** ini dicantumkan paling akhir dengan
huruf abu-abu kecil: isinya hanya trafik yang melewati interface yang
disampel. Interface yang disampel diketahui dari sumber data sFlow atau field
flowDirection (IPFIX 61); tanpa itu, interface yang ada pada 90% trafik
sebuah perangkat.

![Pencocokan antarmuka: trafik setiap interface, dan estimasi flow di samping counter perangkat](images/interfaces.png)

traffic66 sudah memakai rate yang diterapkan perangkat, menunggu rate yang
belum diketahui, mengompensasi loss ekspor, menyebar flow panjang ke
menit-menitnya, dan menambahkan overhead Ethernet 18 byte per paket ke
NetFlow/IPFIX (`-l2-overhead`).

<a id="7-names-countries-and-threat-lists"></a>

## 7. Nama, negara, dan daftar ancaman

Klik alamat mana pun lalu pilih **Beri nama…**, atau gunakan
**Inventaris**. Nama disimpan di `inventory.txt` di direktori data:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # ditagih bersama (Enterprise, MSP)
```

Rentang privat selalu dianggap milik Anda. Perubahan berlaku saat
**Simpan**, tanpa restart.

Negara dan jaringan (AS) langsung berfungsi dengan basis data Lite gratis
dari DB-IP ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), "IP
Geolocation by DB-IP", [db-ip.com](https://db-ip.com)); **Pengaturan**
memperbaruinya, atau menerima file MaxMind GeoLite2, IPinfo Lite, atau
IPtoASN sebagai gantinya. Garis batas peta: [Natural Earth](https://www.naturalearthdata.com).

![Geografi & jaringan: trafik luar per negara di peta dunia](images/geo.png)

Daftar ancaman diunggah di **Pengaturan → Sumber intelijen**: berkas atau teks yang ditempel dengan satu alamat, jaringan, atau nomor AS (`AS64500`) per baris, atau ekspor CSV, yang diambil alamat pertama di setiap barisnya. Daftar langsung berlaku untuk flow yang datang sesudahnya dan dapat memiliki catatan serta tanggal kedaluwarsa, setelah itu tidak lagi cocok. traffic66 tidak pernah mengunduh daftar. **Alamat tepercaya** di halaman yang sama tidak cocok dengan daftar mana pun, seperti pemindai atau server DNS milik Anda. Berkas di `<data>/threats/<name>.txt` juga dibaca saat mulai. Kecocokan muncul di **Intel ancaman**, beserta negara/wilayah dan jaringan (AS) pihak jarak jauh. **Pencarian retroaktif** menjalankan daftar pada catatan flow 30 hari terakhir, sehingga kontak sebelum unggahan juga ditemukan (Enterprise, MSP).

![Intel ancaman: host internal yang mengirim data ke alamat di daftar ancaman](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. Memakai antarmuka web

Setiap nilai di setiap halaman bisa diklik: **Tampilkan hanya ini** /
**Kecualikan ini** (filter berlaku di semua halaman), **Lihat catatan
flow-nya**, **Lihat detail** (halaman tentang satu host atau layanan),
**Beri nama…**, **Cari secara online**, **Salin**.

| Halaman | Yang ditampilkan |
|---|---|
| Ringkasan | Bandwidth saat ini, trafik dalam rentang, host internal dan remote yang aktif, serta kecocokan flow dengan counter perangkat; bandwidth per aplikasi (total, masuk, atau keluar) dibandingkan kemarin atau minggu lalu; arah trafik dan protokol; client dan layanan teratas; temuan; status pengumpulan |
| TOP | 66 percakapan teratas, bisa diurutkan menurut kolom mana pun, atau dikelompokkan per aplikasi, jaringan, segmen, perangkat, enkapsulasi, VLAN; 33 pihak teratas |
| Detail trafik | Diagram cincin: server dan kliennya (atau sebaliknya), serta layanan |
| Jalur trafik | Host → aplikasi → negara, atau klien → layanan → server, atau per jaringan |
| Pencocokan antarmuka | Setiap interface dari waktu ke waktu dibanding counter-nya; nama, label, bawaan |
| Catatan flow | Flow individual, live setiap 5 detik atau untuk rentang waktu mana pun |
| Temuan, Intel ancaman | Apa yang perlu diperhatikan ([di bawah](#findings)); trafik dengan alamat yang terdaftar |
| Geografi & jaringan | Peta dunia per negara, jaringan (AS) dari waktu ke waktu |
| Integrasi | Mengirim temuan ke kolektor syslog ([di bawah](#sending-findings-to-a-collector)) dan tautan untuk platform lain; dengan lisensi Enterprise dan MSP |
| Pengaturan | Tab: **Pengaturan** (perangkat, sampling, loss, SNMP, basis data), **Inventaris** (nama), **Akun**, **Pendaftaran & pembelian** (nomor instalasi, lisensi, logo) |
| Analisis pcap offline, Pembersihan data | File tangkapan ([di bawah](#9-offline-pcap-terminal-ui-local-capture)); menghapus data lama |

Di atas halaman: **Antarmuka** (semua, atau satu interface yang disampel;
halaman trafik lalu hanya menampilkan trafik yang melewatinya), rentang waktu
(15 atau 30 menit, 1, 6, 12 atau 24 jam, 7 atau 30 hari, atau kustom;
tombolnya bertuliskan 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D: M menit, H jam, D
hari, W minggu), refresh otomatis (setiap 20 detik sampai 5 menit, sesuai
rentang), dan **Salin tautan** untuk tampilan yang persis sama. Bahasa dan
tema warna (Terang, Hitam, Hijau toska, Jingga, Tengah Malam; tombolnya
berganti ke tema berikutnya) ada di bagian atas menu, di bawah logo, bersama
versi dan status pendaftaran. Grafik berakhir di titik data sudah lengkap:
dengan NetFlow/IPFIX, selambat perangkat mengekspor (paling lama 2 menit).
Rentang lebih dari 6 jam dimulai pada jam penuh; satu interface selama 7 atau
30 hari membaca detail flow, sehingga lebih lambat dan hanya menjangkau sejauh
detail disimpan.

![TOP: 66 percakapan teratas, bisa diurutkan menurut kolom mana pun](images/topn.png)

![Detail trafik: server dengan kliennya, dan layanan dengan servernya, sebagai diagram cincin](images/traffic.png)

![Detail satu host: temuan tentangnya, trafiknya, dengan siapa ia berbicara, layanan, negara, dan flow terbaru](images/detail.png)

![Jalur trafik: host mana memakai aplikasi apa menuju negara mana](images/paths.png)

![Ringkasan dalam bahasa Tionghoa](images/overview-zh.png)

<a id="findings"></a>

### Temuan

Diperiksa setiap 5 menit atas 10 menit terakhir; sesuatu yang berlangsung
satu jam adalah satu temuan yang terus bertambah.

| Temuan | Artinya |
|---|---|
| Pemindaian, pemindaian port | Probe kecil ke banyak host pada satu port, atau ke banyak port pada satu host |
| Tebak kata sandi | Banyak koneksi singkat ke layanan login |
| Pergerakan lateral | Berbagi file atau administrasi jarak jauh ke host internal yang sebelumnya tidak pernah menyediakannya |
| Unggahan tidak biasa | 100 MB dalam 10 menit ke alamat baru, tiga kali yang kembali |
| Flood | 20,000+ paket kecil/detik ke satu alamat, sepuluh kali laju biasanya |
| Daftar ancaman | Trafik dengan alamat yang terdaftar |
| Kebijakan negara/wilayah | Trafik dengan negara/wilayah yang ditetapkan di **Pengaturan → Sumber intelijen**; koneksi dari sana dihitung setelah host internal menjawabnya (Enterprise, MSP) |

Dari dalam jaringan Anda tingkatnya tinggi, dari internet rendah. **Sudah
ditangani** menutup temuan, **Bukan masalah** membungkamnya untuk selamanya.
Pergerakan lateral dan unggahan butuh riwayat satu hari. Melalui sampling
1:4096, serangan dalam demo ditemukan seluruhnya; pemindaian yang sangat
kecil bisa tersembunyi di balik sampling.

**Batas lalu lintas (Enterprise, MSP).** Tambahkan baris `watch` ke inventaris agar diberi tahu saat lini produk atau satu alamat keluar dari batasnya: `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`. Namanya adalah lini produk atau alamat; `max` dan `min` dalam bit per detik (dengan k, M, atau G); `surge` dan `drop` adalah persentase di atas atau di bawah waktu yang sama seminggu lalu; `dir` adalah `in`, `out`, atau `total` (bawaan); `for` adalah berapa menit batas harus bertahan, 5 sampai 60 (bawaan 10). Setiap batas yang dilanggar menjadi satu temuan (tinggi untuk batas bawah dan penurunan, sedang untuk batas atas dan lonjakan), dikirim ke kolektor seperti yang lain, dan temuan «kembali dalam batas» menyusul saat pulih. Tidak ada yang dilaporkan selama tidak ada flow yang masuk sama sekali. Lonjakan atau penurunan dinilai terhadap median jam yang sama dalam empat minggu terakhir (diperlukan minimal satu minggu sebelumnya dan acuan minimal 100 kbit/s). Temuan menyebut dengan siapa trafik itu (alamat dan port yang paling berubah), tetap satu temuan selama batas terlampaui, dan baru ditutup setelah trafik kembali dengan margin 10%; temuan «kembali dalam batas» menyebut lamanya dan puncaknya. Tab «Batas trafik» di halaman Integrasi menampilkan status tiap aturan, menyarankan batas dari 30 hari terakhir, dan mencoba batas pada 7 hari terakhir (Uji) sebelum ditambahkan.

![Temuan: setiap langkah serangan, ditemukan melalui sampling sFlow 1:4096](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### Statistik lalu lintas dan akun hanya-baca

**Penagihan** menampilkan semua objek penagihan berdampingan: kartu ringkasan (total, masuk, keluar, lalu lintas internal, jumlah objek, periode sebelumnya), tren, dan tabel yang dikelompokkan menurut lini produk, IP, subnet, atau semua objek, dengan pangsa, periode sebelumnya, perubahan, dan persentil 95 per baris. Jendelanya hari ini, 7 atau 30 hari, bulan ini, bulan lalu, atau rentang bebas; granularitasnya harian atau bulanan. Baris dapat dicari, diurutkan, dan membuka rincian harian, pembagian anggota, serta laporan bekunya. Lini produk adalah VIP yang ditagih bersama: di inventaris `product <nama> vip=203.0.113.10,203.0.113.11` (satu alamat hanya milik satu lini). Baris dikelompokkan menurut lini produk, grup IP (baris `net` di inventaris), IP tunggal, subnet, atau semua objek, lima puluh per halaman. Kotak pencarian membuka tagihan langsung: ketik satu IP, beberapa IP yang ditagih bersama, atau rentang CIDR; masukan yang hampir benar ditolak dengan ejaan terdekat yang bisa dipakai. Memilih anggota grup masuk ke IP tunggal itu, dengan remah roti untuk kembali.

**Ekspor** menulis angka yang sama ke berkas: CSV atau JSON, seluruh pengelompokan atau satu berkas per grup dalam zip, dengan nama berkas pilihan — `{object}`, `{group}`, `{month}`, `{date}`, `{from}`, dan `{to}` diisi, dan nama yang tidak dapat dipakai ditolak dengan usulan. Berkas membawa dasar penghitungannya (masuk + keluar, lalu lintas internal dihitung sekali, rekaman flow yang disampel, jendela dan kelengkapannya), agar tetap jelas arti angkanya di luar halaman. Bulan yang selesai juga dibekukan per lini produk sebagai **laporan bulanan** (angka per jam, SHA-256, tidak pernah ditulis ulang), terdaftar di bawah tabel untuk diunduh, dicetak, dan diperiksa. Penagihan tersedia dengan lisensi Enterprise dan MSP; satu subnet utuh juga dapat ditagih.

**Harga.** Lini produk dapat membawa harganya pada baris inventarisnya, dan halaman Penagihan kemudian menunjukkan jumlah di samping volume: terakumulasi periode ini, prakiraan akhir periode, dan tagihan periode sebelumnya. `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` menagih persentil 95 sampel lima menit — 5% tertinggi bulan itu disisihkan, setiap sampel membaca yang lebih besar antara masuk dan keluar (`dir=max`, bawaan; juga `dir=in`, `dir=out`, `dir=sum`) — dengan komitmen sebagai lantai yang selalu ditagih. `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` menagih volume total (`dir` bawaan masuk+keluar), volume termasuk gratis dan sisanya per GB. `tiers=10TB:10,50TB:8,*:6` (volume) atau `tiers=100Mbps:3000,*:2000` (95) memberi harga kelebihan dalam pita, bukan satu harga. `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` menagih beberapa lini produk dan alamat tunggal sebagai satu: sampel digabung dulu, lalu nilainya diambil, dan komitmen atau volume termasuk dibagi; nama anggota menulis spasi sebagai `_`, dan baris anggota tidak menunjukkan jumlah sendiri, tidak ada yang ditagih dua kali. `currency ¥` (atau `currency $ 2`) menentukan cara jumlah ditulis; yen tanpa desimal adalah bawaannya. Sampel lima menit hanya disimpan untuk objek berharga, 13 bulan; baris tanpa kolom penagihan menunjukkan volume dan nilai 95-nya, dan tidak ada jumlah yang ditebak.

**Penagihan pelanggan.** Halaman Penagihan pelanggan (di navigasi, dengan lisensi Enterprise dan MSP) menagih pelanggan berdasarkan kontrak. Pelanggan memiliki mata uang, tarif pajak, dan zona waktu; kontrak menyebut produk yang ditagihnya, awal dan akhirnya, hari dimulainya sebuah siklus, serta barisnya: ukuran (persentil 95, puncak, rata-rata, atau volume total), arah, satuan, minimum, tingkat harga, biaya tetap, dan diskon. Sebuah siklus dapat dipratinjau selagi berjalan. Setelah berakhir, siklus itu dibekukan: tagihan, beserta pengukuran yang mendasarinya, ditulis sekali dengan SHA-256 dan tidak pernah diubah; koreksi adalah versi baru, penarikan adalah pembatalan, keduanya disertai alasan. Tagihan yang bertumpu pada pengukuran yang tidak lengkap hanya dibekukan atas permintaan, dengan alasan yang menyertainya. Log audit merangkai setiap perubahan, dan halaman memeriksa rantai itu serta setiap berkas. Tagihan diekspor sebagai CSV atau JSON dan dicetak sebagai satu halaman A4. Semuanya disimpan di folder `billing` pada direktori data dan masuk ke cadangan.

**Biaya upstream.** Administrator melihat deretan tab kedua di halaman yang sama untuk biaya bandwidth: **Pemasok**, **Link**, **Kontrak biaya**, **Rekap tagihan**, **Margin**, dan log **Audit** tersendiri. Link adalah satu antarmuka dari satu perangkat — port upstream, port exchange. Kontrak pemasok menyebut link di tempat kontrak pelanggan menyebut produk, dan ditarifkan dengan aturan yang sama (ukuran, arah, minimum, tingkatan, biaya, diskon) dari laju terukur link; siklusnya dapat dipratinjau, dibekukan, dikoreksi, dan dibatalkan seperti faktur, dan siklus yang dibekukan menampilkan grafik laju terukur dengan tanda persentil. Untuk itu penghitung antarmuka disimpan sebagai laju 5 menit selama 13 bulan; selang 5 menit yang tercakup penghitung kurang dari separuhnya (poller berhenti, penghitung direset) tidak dipakai sebagai ukuran. **Tagihan pemasok:** tagihan yang dikirim pemasok untuk satu siklus dapat dicatat di samping tagihan yang dihitung di sini, dan selisihnya ditampilkan dalam uang dan persen (hijau di bawah 1%, kuning di bawah 5%). **Margin** mengambil satu hari dan, untuk setiap siklus kontrak yang memuatnya, menghadapkan pendapatan dari pelanggan dengan biaya pemasok; biaya dibagi ke pelanggan menurut lalu lintas yang dibawa masing-masing, dan biaya yang tidak dibawa lalu lintas pelanggan mana pun ditampilkan sebagai tidak dialokasikan. Jumlah dijumlahkan dalam mata uang pemasok pertama; jumlah dalam mata uang lain dicantumkan terpisah, tidak dikonversi. Semuanya disimpan di folder `cost` pada direktori data dan ikut dalam cadangan; seperti penagihan pelanggan, fitur ini memerlukan lisensi Enterprise atau MSP.

Di **Integrasi**, administrator dapat memberi unit bisnis akun hanya-baca yang terikat pada satu VIP atau lini produk. Akun ini masuk seperti akun lain, tetapi hanya melihat statistik lalu lintas objek tersebut: jendela paling lama 14 hari, paling banyak 60 kueri per menit, tanpa halaman lain dan tanpa perubahan. Akun ini tidak dapat mengganti kata sandinya sendiri; administrator yang mengaturnya ulang. Ia dapat mengekspor angkanya sendiri dan mengunduh laporan beku linnya; server mempersempit setiap jawaban ke objek yang terikat, pengelompokan apa pun yang diminta.

## 9. Pcap offline, antarmuka terminal, capture lokal

**Analisis pcap offline** menampilkan tangkapan paket (pcap, pcapng) dengan
halaman yang sama, terpisah dari data langsung: `traffic66 a.pcap b.pcapng`
berjalan di 127.0.0.1 dan membuka browser (maksimal 3 file, 3 GB; Ctrl+C
menghapus data yang diimpor), atau unggah maksimal 3 file berukuran 50 MB di
halaman itu. Satu file dianalisis pada satu waktu, masing-masing dalam
database tersendiri: **Analisis** pada baris sebuah file menampilkannya di
semua halaman, dan bilah di bagian atas beralih ke file lain. Analisis
bekerja pada flow, bukan isi paket.

![Analisis offline: file tangkapan beserta paket, flow, dan waktunya](images/sandbox.png)

**Antarmuka terminal**: `traffic66 tui` di mesin traffic66, atau
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`.
Tiga halaman: **1 Teratas** (klien, server, aplikasi, port, jaringan (AS), dan negara/wilayah menurut laju; ← → berganti, Enter membuka aksi), **2 Antarmuka** (laju, utilisasi, dan rekonsiliasi per perangkat dan antarmuka, beserta sampling dan kehilangan tiap perangkat; Enter membentangkan tren dan host/aplikasi teratas), dan **3 Cari** (catatan flow untuk filter seperti `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1`). Tombol: `/` filter, Backspace/`c` hapus/bersihkan, `t` periode (5 menit hingga 24 jam), `u` bit/dtk, byte, atau paket/dtk, `p` jeda, `+`/`-` interval penyegaran, `w` buka tampilan yang sama di peramban, `?` bantuan, `q` keluar; `-lang` memilih bahasa dan `NO_COLOR` mematikan warna.

![Antarmuka terminal: Teratas](images/tui-top.png)

![Antarmuka terminal: antarmuka](images/tui-interfaces.png)

**Capture lokal** membuat flow dari interface lokal, paling baik port yang
terhubung ke port mirror sebuah switch: `traffic66 interfaces` menampilkan
daftarnya, `-capture eth1` melakukan capture. Di Windows:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux butuh root atau `setcap cap_net_raw,cap_net_admin+ep`, macOS butuh
root, Windows butuh [Npcap](https://npcap.com). Flow hasil capture berasal
dari perangkat `127.0.0.1`. Capture lokal tidak punya interface atau counter
perangkat, jadi **Pencocokan antarmuka** tidak punya apa pun untuk
dibandingkan.

<a id="sending-findings-to-a-collector"></a>

### Mengirim temuan ke kolektor

Instalasi dengan lisensi Enterprise atau MSP dapat mengirim setiap temuan ke kolektor syslog begitu temuan itu pertama kali terlihat:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` adalah `udp`, `tcp` atau `tls`; `-syslog-min-sev` adalah tingkat keparahan terendah yang layak dikirim; `-syslog-url https://traffic66.example.com` menaruh tautan ke temuan di setiap pesan. `-syslog-ascii` meng-escape semua di luar ASCII, untuk kolektor yang merusak UTF-8.

Formatnya bisa dipilih, karena apa yang terurai dengan sendirinya bergantung pada apa yang sudah Anda jalankan:

| `-syslog-format` | dibaca tanpa menulis parser oleh |
|---|---|
| `cef` (bawaan) | ArcSight, QRadar, Splunk, Graylog, Elastic, Wazuh |
| `leef` | QRadar, secara bawaan |
| `json` | Elastic dan Splunk — namanya mengikuti Elastic Common Schema |
| `text` | manusia |

Amplopnya selalu RFC 5424, dan membawa id temuan, jenisnya, dan laju sampling bahkan saat isinya teks biasa.

Tiga hal membuat umpan ini layak dihitung, bukan sekadar dibaca. Jenis peristiwa (`scan`, `brute`, `exfil` …) adalah kata tetap yang tidak pernah berubah karena susunan kalimat atau terjemahan, sehingga dasbor yang dikelompokkan menurutnya tidak rusak saat sebuah kalimat diperbaiki. Satu temuan adalah **satu** peristiwa dengan satu id, dikirim saat pertama terlihat, bukan setiap putaran deteksi, sehingga semalam tebakan kata sandi adalah satu insiden, bukan empat puluh. Dan laju sampling ikut di setiap pesan: traffic66 mendeteksi pada data tersampel, jadi jumlah byte dan paket adalah perkiraan, dan kolektor yang menjumlahkannya tanpa tahu hal itu menghasilkan angka yang tak bisa dipertanggungjawabkan siapa pun.

<a id="10-options-and-data"></a>

## 10. Opsi dan data

`traffic66 -h` menampilkan semuanya. Yang paling sering dipakai:

| Opsi | Default | |
|---|---|---|
| `-data` | `traffic66-data` di sebelah program | direktori data |
| `-addr` | `:8066` | antarmuka web; `127.0.0.1:8066` hanya untuk mesin ini |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | collector UDP; kosong berarti nonaktif |
| `-retention-days` | `7` | berapa hari detail flow disimpan; ringkasan disimpan 180 hari |
| `-min-free` | `auto` | ruang kosong yang dijaga di disk data; di bawahnya berkas flow tertua dihapus lebih awal (ringkasan tetap); `0` mematikan |
| `-memory` | `0.10` | porsi RAM untuk cache database |
| `-sampling-wait` | `5m` | berapa lama record menunggu sampling rate |
| `-capture` | | interface lokal (bisa diulang) |
| `-no-dns` | | tanpa reverse lookup |

Direktori data berisi `raw/` (detail, satu file per jam),
`traffic66.duckdb` (ringkasan dan counter), `password`, `inventory.txt`,
`license.json`, logo Anda, dan basis data. Backup dengan `traffic66 backup`, pulihkan dengan `traffic66 restore`
(lihat §12); upgrade dengan mengganti file program.
**Pembersihan data** menghapus data yang lebih lama dari 7–120 hari, atau
semuanya.
Pembersihan hanya menghapus data flow: angka penagihan dan sampel biaya
upstream tetap disimpan.

<a id="device-locations"></a>

### Lokasi perangkat

Sebuah tab di halaman inventaris. Gambaran dari mana flow datang: untuk setiap perangkat yang mengirim flow, ruang dan rak tempatnya berada, dan untuk setiap port-nya operator dan ID sirkuit tujuan keluarnya. Perangkat dan port muncul sendiri dari flow; klik Edit untuk mengisi ruang dan rak perangkat serta operator dan sirkuit setiap port dalam satu formulir. Diisi sekali dan disimpan di `inventory.txt` di samping nama-nama (`device 192.0.2.1 Core router room=Room_1 rack=A03`, `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`; spasi ditulis `_`). Tidak ada yang dicari di dalamnya. Semua yang masuk dapat melihatnya; administrator mengeditnya.

<a id="licence"></a>

### Lisensi

Kode sumber tersedia di bawah dua lisensi standar ([LICENSING.md](../LICENSING.md)): [PolyForm Noncommercial License 1.0.0](../LICENSE.md) untuk penggunaan nonkomersial (pribadi, sekolah, lembaga amal, riset, pemerintah) dan [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md) untuk evaluasi oleh perusahaan kurang dari 32 hari. Penggunaan lain, termasuk penggunaan produksi oleh perusahaan, memerlukan lisensi komersial. Tidak ada yang pernah dimatikan. Bagian bawah setiap halaman menampilkan nomor instalasi; kirim nomor itu kepada pembuatnya, lalu letakkan `license.json` yang Anda terima di direktori data. Kontak: <route66traffic66@gmail.com>.

Administrator juga dapat memasangnya dari halaman: **Pengaturan → Pendaftaran
& pembelian**, tempel isi `license.json` atau pilih filenya, lalu **Pasang**.
Lisensi diperiksa sebelum apa pun ditulis; lisensi yang ditolak menyebutkan
alasannya.

<a id="11-security-troubleshooting"></a>

**Edisi.** Standard menghapus tanda evaluasi dan membuat penggunaan produksi sah; juga mengizinkan 10 akun. Enterprise menambahkan halaman Temuan, Statistik lalu lintas, Pemeriksaan antarmuka, dan Inventaris, serta akun hanya-baca, grafik tersemat, logo sendiri, keluaran syslog, dan masuk dengan LDAP / AD. MSP menambahkan white label. Akun web lokal: 3 tanpa registrasi, 10 dengan Standard, tanpa batas dengan Enterprise dan MSP; akun hanya-baca dan masuk lewat LDAP / AD tidak dihitung.

**White label.** Dengan lisensi yang mencakupnya (MSP, atau ditambahkan ke lisensi lain), administrator dapat mengatur nama produk dan alamat bantuan pelanggan di **Pendaftaran & pembelian → White label**. Semua orang kecuali administrator lalu melihat nama itu, bukan traffic66 — di halaman, judul browser, grafik tersemat, dan nama file ekspor — dan tidak lagi melihat versi, lisensi, atau manual ini. Program, opsi, file, log, dan nama metrik tetap.

## 11. Keamanan dan pemecahan masalah

Di belakang reverse proxy, lihat [Reverse proxy](#reverse-proxy).

Antarmuka web memakai HTTP biasa: di jaringan yang tidak tepercaya, gunakan
`-addr 127.0.0.1:8066` di belakang proxy TLS (`caddy reverse-proxy --from traffic66.example.com --to
127.0.0.1:8066`) atau tunnel SSH. Izinkan port UDP hanya dari perangkat
Anda. Community SNMP disimpan sebagai teks biasa; gunakan community
read-only.

HTTPS juga bisa dinyalakan di halaman: **Pengaturan → Sertifikat SSL**. Sertifikat swatanda tangan (dibuat di sini, berlaku setahun, memperbarui sendiri) dan sertifikat yang diunggah gratis di semua instalasi; sertifikat otomatis Let's Encrypt adalah fitur terdaftar. Port yang sama lalu menjawab HTTP dan HTTPS, dan HTTP dapat dialihkan ke HTTPS. Sertifikat otomatis memerlukan server ini dapat dijangkau dari internet publik: domain harus menunjuk ke server ini dan port 80 serta 443 harus sampai ke sini (teruskan port bila di belakang NAT) — tanpa itu otoritas tidak dapat memeriksa domain, jadi gunakan sertifikat swatanda tangan atau yang diunggah. Mematikan HTTPS di halaman menghapus sertifikat dan kunci yang tersimpan. Bila flag `-tls` diberikan, flag itu yang berlaku dan halaman hanya menampilkan sertifikat yang dipakai. Instalasi baru mulai dengan HTTPS dan sertifikat swatanda tangan; beralih ke HTTP polos di Pengaturan → Sertifikat SSL, atau mulai dengan `-http` untuk memaksa HTTP polos pada jalan ini. Instalasi yang sudah ada mempertahankan cara saat ini saat ditingkatkan.

| Gejala | Solusi |
|---|---|
| "waiting for the sampling rate" | Ekspor sampler options, atau `unsampled` di baris perangkat |
| Lebih rendah dari counter | Interface tidak disampel, loss, atau active timeout lebih dari 60 detik |
| Lebih tinggi dari counter | Trafik yang sama disampel di dua interface atau dua perangkat |
| Lupa kata sandi | `traffic66 passwd` di mesin traffic66 |
| `Conflicting lock is held` | traffic66 lain memakai direktori data ini |
| `address already in use` | Pilih port lain dengan `-addr` atau `-listen` |
| Windows: "Windows protected your PC" (Windows melindungi PC Anda) | **More info** (info selengkapnya) → **Run anyway** (tetap jalankan) |

Build dari source: Go 1.26 dan compiler C, lalu `CGO_ENABLED=1 go build ./cmd/traffic66`.

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. Instalasi, pembaruan, reverse proxy, pemantauan

Cara memeriksa unduhan, memperbarui tanpa kehilangan data, menaruh traffic66 di belakang nginx, Caddy atau Traefik, dan memantaunya dengan Prometheus.

<a id="verify-a-download"></a>

### Memeriksa unduhan

Setiap rilis menyertakan berkas `SHA256SUMS`, daftar perangkat lunak di dalamnya (`traffic66-sbom.cdx.json`, CycloneDX), dan atestasi asal build dari GitHub Actions, yang membuktikan arsip dibangun dari kode sumber repositori ini. Di folder unduhan:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell): `Get-FileHash traffic66-windows-amd64.zip` menampilkan hash; nilainya harus sama dengan baris berkas itu di `SHA256SUMS`. `gh attestation verify` memerlukan GitHub CLI dan bersifat opsional.

<a id="upgrade-and-roll-back"></a>

### Memperbarui dan kembali

Hentikan traffic66, buat cadangan direktori data, ganti berkas program, lalu jalankan lagi. Sebagai layanan Linux:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**Cadangan.** Saat traffic66 berhenti, `traffic66 backup` menulis direktori data menjadi satu `.tar.gz` dengan SHA-256 untuk tiap berkas, lalu membacanya kembali sebelum disimpan. `-no-raw` tidak menyertakan rincian flow, bagian terbesar ukurannya; ringkasan, dan dengan itu total masa lalu dan angka tagihan, tetap di basis data. `traffic66 restore -check BERKAS` memeriksa snapshot kapan saja. `traffic66 restore BERKAS` (Tambahkan `-data DIREKTORI` hanya bila memakai direktori data khusus) memulihkannya ke direktori kosong; dengan `-force`, direktori yang berisi disisihkan, tidak pernah dihapus. Simpan snapshot di disk atau mesin lain.

Untuk kembali, hentikan traffic66 lalu kembalikan program lama dan pulihkan cadangannya. Sebuah versi tidak pernah menebak data yang ditulis dalam format lebih baru: ia berhenti dengan pesan yang menyebut versi penulisnya. Jalankan dengan direktori `-data` lain, atau kembali ke versi yang lebih baru. Setiap kali mulai, log mencatat bila data terakhir ditulis oleh versi lain.

Setelah listrik padam atau `kill -9`, saat mulai berikutnya ringkasan beberapa jam terakhir dibangun ulang dari detail flow, sehingga tampilan 24 jam dan lebih lama tidak kehilangan apa pun, dan hal itu dicatat di log.

<a id="reverse-proxy"></a>

### Docker

traffic66 tidak memerlukan kontainer, tetapi kontainer bisa dibuat: `tools/docker/Dockerfile` dalam kode sumber membangun image dari arsip rilis resmi, yang dicocokkan dengan `SHA256SUMS` rilis itu sebelum dipakai. Image hanya berisi berkas program dan menjalankannya sebagai pengguna tanpa hak istimewa; direktori data adalah volume di `/data`.

```
docker build --build-arg VERSION=2.29.0 -t traffic66:2.29.0 tools/docker
docker run -d --name traffic66 --restart unless-stopped --network host \
  -v traffic66-data:/data traffic66:2.29.0
docker logs traffic66        # masuk pertama dan sidik jari sertifikat
```

Di Linux gunakan `--network host`. traffic66 membedakan eksportir dari alamat asal paketnya, dan port yang dipublikasikan dapat menyembunyikannya di balik alamat milik Docker (Docker Desktop di macOS dan Windows selalu begitu). Bila jaringan host tidak bisa dipakai, publikasikan port-portnya (`-p 8066:8066 -p 2055:2055/udp -p 6343:6343/udp -p 4739:4739/udp`) dan periksa bahwa setiap eksportir muncul dengan alamatnya sendiri. Opsi ditulis setelah nama image, seperti setelah `traffic66 serve` (`… traffic66:2.29.0 -addr 127.0.0.1:8066`); `TRAFFIC66_PASSWORD` dan variabel `AWS_` diberikan dengan `-e`. Perintah lain dijalankan di kontainer kedua pada volume yang sama:

```
docker run --rm -it -v traffic66-data:/data --entrypoint /usr/local/bin/traffic66 traffic66:2.29.0 passwd -data /data
```

`backup` dan `restore` meminta traffic66 dihentikan (`docker stop traffic66` dulu). Untuk memperbarui, bangun image versi baru lalu jalankan kontainer baru darinya pada volume yang sama. Jika unduhan rilis punya cermin, `--build-arg RELEASES=https://mirror.example.com/traffic66` mengambilnya dari sana (berkas yang sama di bawah `v2.29.0/`); checksum tetap diperiksa. `GET /healthz` menjawab 200 selama basis data menjawab, untuk probe orkestrator.

### Reverse proxy

traffic66 menolak masuk dan perubahan dari halaman yang alamatnya tidak cocok dengan alamat yang dilihat traffic66, agar situs lain tidak bisa bertindak atas nama Anda. Di belakang reverse proxy, biarkan proxy meneruskan nama host dari peramban (header `Host`, `X-Forwarded-Host` atau `Forwarded`), atau beri tahu traffic66 alamat publiknya:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

Port bawaan (`:443` untuk https, `:80` untuk http) boleh ditulis atau dihilangkan. traffic66 harus berada di akar nama host-nya, bukan di bawah jalur seperti `/traffic66/`. Bila permintaan ditolak karena alasan ini, halaman masuk dan halaman lain menyebutkannya, bukan "kata sandi salah". Biarkan UI web hanya di mesin ini (`-addr 127.0.0.1:8066`) agar hanya bisa dicapai lewat proxy.

Skema diteruskan dengan cara yang sama. Proxy yang mengakhiri HTTPS dan meneruskan dengan HTTP biasa menyatakannya dengan `X-Forwarded-Proto: https`; traffic66 lalu menandai cookie sesi sebagai Secure, mengirim HSTS bila sertifikatnya tepercaya, dan meloloskan permintaan itu ketika “HTTPS ketat” (Pengaturan → Sertifikat SSL) aktif. Header ini hanya dipercaya dari proxy di mesin yang sama (alamat loopback seperti `127.0.0.1`) dan dari yang disebut di `-trusted-proxies`, tidak dari pihak lain. Karena itu, proxy di mesin lain disebutkan di sana.

**nginx** (bawaan `proxy_set_header Host $proxy_host;` mengirim alamat internal, jadi aturlah):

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
    }
}
```

**Caddy** meneruskan nama host dengan sendirinya dan mengambil sertifikat untuknya:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** meneruskan nama host dengan sendirinya (`passHostHeader` aktif secara bawaan); konfigurasi dinamis untuk file provider:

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

### Pemantauan

`/metrics` menyajikan kondisi traffic66 sendiri dalam format Prometheus: catatan yang diterima, ditolak dan dibuang, datagram per port kolektor, galat penulisan, dan pemakaian disk. Seperti bagian lain UI web, ini perlu masuk; beri Prometheus pengguna sendiri (`traffic66 passwd -user prometheus`) beserta kata sandinya:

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

### Bantuan baris perintah

`traffic66 help` menampilkan daftar perintah; `traffic66 help <perintah>` atau `traffic66 <perintah> -h` menampilkan opsi suatu perintah beserta contoh.

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
