[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | **Bahasa Indonesia** | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — kolektor dan penganalisis trafik NetFlow, sFlow, dan IPFIX

**▶ [Demo langsung (hanya baca, data contoh)](https://githubflyideas.github.io/traffic66/demo/)**

Analitik flow untuk sFlow, NetFlow, dan IPFIX dalam satu program: siapa yang
memakai bandwidth, ke mana trafik mengalir, dan apakah angkanya cocok dengan
counter interface di perangkat itu sendiri, lewat antarmuka web maupun
antarmuka terminal.

Data trafik Anda tetap di server Anda sendiri: tanpa telemetri, tidak ada yang diunggah ke mana pun.

Satu program, tidak ada lagi yang perlu dipasang: tanpa server database, tanpa Docker. Jalan di mesin kecil. Build x86-64 jalan di CPU x86 64-bit apa pun, termasuk mesin virtual lama; setiap rilis diperiksa di CPU baseline yang diemulasi sebelum diterbitkan.

Antarmuka web dan terminal dalam 16 bahasa.

- **Peringatan trafik (Enterprise, MSP):** email dan webhook (JSON, WeCom, DingTalk, Feishu, atau Slack) ketika salah satu alamat tersibuk melonjak atau turun tajam.
- **Laporan terjadwal (Enterprise, MSP):** laporan hari, minggu, atau bulan sebelumnya lewat email, pada jam yang dipilih.
- **Cadangan ke S3:** traffic66 mencadangkan dirinya ke Amazon S3 atau penyimpanan yang kompatibel dengan S3 tanpa berhenti; dengan frasa sandi, setiap cadangan dienkripsi sebelum meninggalkan mesin ini.

## Mulai cepat

1. Unduh arsip untuk sistem Anda: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Ekstrak lalu jalankan programnya:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: ekstrak `traffic66-windows-amd64.zip` lalu jalankan `traffic66.exe` (klik dua kali bisa).

macOS: jalankan dulu `xattr -dr com.apple.quarantine .` di folder itu.

Unduh `SHA256SUMS` ke folder yang sama dengan arsip, lalu periksa: `sha256sum -c SHA256SUMS --ignore-missing`; pembaruan, kembali ke versi lama dan reverse proxy ada di [manual](MANUAL.id.md#12-install-upgrade-reverse-proxy-monitoring).

Lalu:

- Antarmuka web: `https://<IP server>:8066`. Mendengarkan di semua antarmuka jaringan.
- Masuk: pengguna `admin`, kata sandi `traffic66`. Saat pertama masuk Anda wajib membuat kata sandi baru.
- Arahkan perangkat ke IP server: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (semua antarmuka; setiap port menerima semua protokol).
- Tidak ada data sesaat setelah mulai itu wajar: perangkat muncul di **Pengaturan** beberapa detik setelah paket pertamanya, dan grafik tertinggal sekitar satu menit. NetFlow v9/IPFIX perlu template perangkat terlebih dahulu; rekaman dari perangkat yang belum mengirim laju sampling-nya ditahan hingga 5 menit (`-sampling-wait`), lalu dihitung 1:1.
- Kebutuhan: tanpa instalasi tambahan. Jangan buka antarmuka web langsung ke internet: gunakan di jaringan internal atau di balik reverse proxy dengan HTTPS. HTTPS juga bisa dinyalakan di halaman itu sendiri (Pengaturan → Sertifikat SSL): sertifikat swatanda tangan dan yang diunggah gratis; sertifikat otomatis Let's Encrypt adalah fitur terdaftar dan memerlukan domain menunjuk ke server ini serta port 80 dan 443 sampai ke sini. Instalasi baru mulai dengan HTTPS dan sertifikat swatanda tangan; beralih ke HTTP polos di Pengaturan → Sertifikat SSL, atau mulai dengan `-http` untuk memaksa HTTP polos pada jalan ini. Instalasi yang sudah ada mempertahankan cara saat ini saat ditingkatkan. Peramban akan memperingatkan soal sertifikat swatanda tangan; lanjutkan saja.

## Arahkan perangkat Anda ke sini

Ganti 192.168.1.10 dengan alamat mesin yang menjalankan traffic66. Sampling 1:1000 awal yang baik di tautan gigabit; di tautan kecil atau firewall, kirim tanpa sampling jika perangkat mengizinkan. Ini contoh dari dokumentasi tiap vendor; cocokkan dengan versi firmware Anda.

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

**pfSense**: pasang paket softflowd, lalu di **Services > softflowd** pilih interface, host 192.168.1.10, port 2055, versi 9. Di pfSense Plus juga ada **Firewall > Packet Flow Data (pflow)**.

**OPNsense**: di **Reporting > NetFlow** pilih interface, versi 9, tujuan 192.168.1.10:2055, lalu Apply.

## Perintah umum

Penggunaan normal tidak memerlukan parameter: cukup jalankan `./traffic66`. Opsi di bawah hanya untuk kasus khusus.

- `./traffic66`  
  Mulai dengan pengaturan bawaan di atas.

- `./traffic66 -addr :9000`  
  Antarmuka web di port 9000, bukan 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  Ganti port kolektor (di sini NetFlow di 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  Hanya mendengarkan di satu alamat IP, bukan semua antarmuka.

- `./traffic66 -data /var/lib/traffic66`  
  Simpan data di direktori lain (bawaan: `traffic66-data` di samping program).
- `./traffic66 -min-free auto`  
  Jaga ruang kosong di disk data; detail flow tertua dihapus dulu, ringkasan tetap ada (`0` mematikan).

- `./traffic66 passwd`  
  Atur atau reset kata sandi admin (tambahkan `-data DIR` bila dipakai).

- `traffic66.exe interfaces`  
  Windows: daftar kartu jaringan (nama dan nomor).

- `traffic66.exe -capture Wi-Fi`  
  Windows: analisis lalu lintas PC ini pada kartu itu (nama atau nomor). Perlu Npcap (npcap.com).

- `./traffic66 interfaces`  
  Linux, macOS: daftar kartu jaringan.

- `sudo ./traffic66 -capture eth0`  
  Linux: analisis lalu lintas mesin ini di eth0 (macOS: `-capture en0`).

- `./traffic66 tui`  
  Antarmuka terminal di mesin traffic66.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  Antarmuka terminal ke traffic66 jarak jauh.

- `./traffic66 demo`  
  Coba dengan perangkat simulasi. Saat pertama kali dijalankan, program membuat riwayat simulasi satu hari dan hari yang sama pada minggu lalu dulu (beberapa detik, lebih lama di disk lambat), lalu membuka antarmuka web.

- `./traffic66 backup`  
  Cadangkan direktori data (hentikan traffic66 dulu; snapshot terperiksa).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  Cadangan ke S3 sambil berjalan (lihat manual; `TRAFFIC66_S3_PASSPHRASE` mengenkripsi).

- `./traffic66 restore BERKAS`  
  Pulihkan snapshot (`-check BERKAS` hanya memeriksa). Tambahkan `-data DIREKTORI` hanya bila memakai direktori data khusus.

## Tangkapan layar

<img src="images/overview.png" alt="Ringkasan" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="Penagihan" width="100%">

<img src="images/geo.png" alt="Geografi & jaringan" width="49%"> <img src="images/interfaces.png" alt="Pencocokan antarmuka" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Jalur flow" width="49%"> <img src="images/findings.png" alt="Temuan" width="49%">

## Manual lengkap

Di antarmuka web: **Bantuan** di menu. Di GitHub: [MANUAL.id.md](MANUAL.id.md)

16 bahasa. Gratis untuk penggunaan nonkomersial; perusahaan boleh mengevaluasi kurang dari 32 hari, setelah itu perlu lisensi komersial ([lisensi](../LICENSING.md)).

- **Gratis**: penggunaan nonkomersial (pribadi, sekolah, lembaga amal, riset, pemerintah) dan evaluasi oleh perusahaan kurang dari 32 hari. Penggunaan lain memerlukan lisensi komersial. Rincian: [LICENSING.md](../LICENSING.md).

| | Gratis | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Pengumpulan flow, Ringkasan, TOP, detail trafik, catatan flow, jalur flow, Geo & jaringan, intelijen ancaman, pcap offline | ✓ | ✓ | ✓ | ✓ |
| Cadangan ke S3 sambil berjalan (enkripsi opsional sebelum meninggalkan mesin ini) | ✓ | ✓ | ✓ | ✓ |
| Akun | 3 | 10 | tanpa batas | tanpa batas |
| Laporan dan halaman | tanda "traffic66 BELUM TERDAFTAR" | tanpa tanda | tanpa tanda | tanpa tanda |
| Penggunaan produksi oleh perusahaan | – (hanya evaluasi, kurang dari 32 hari) | ✓ | ✓ | ✓ |
| Temuan, Penagihan (menurut lini produk, pool penagihan, grup IP, atau IP tunggal; harga persentil 95 dan volume dengan jumlah; ekspor, laporan bulanan), Pemeriksaan antarmuka, Inventaris | – | – | ✓ | ✓ |
| Penagihan pelanggan (pelanggan, kontrak, faktur yang dibekukan) dan biaya upstream (pemasok, link, kontrak biaya, margin, tagihan pemasok) | – | – | ✓ | ✓ |
| Akun hanya-baca, grafik tersemat, logo sendiri | – | – | ✓ | ✓ |
| Masuk dengan LDAP / Active Directory, syslog ke SIEM | – | – | ✓ | ✓ |
| Peringatan trafik lewat email dan webhook, laporan terjadwal lewat email | – | – | ✓ | ✓ |
| White label (nama produk Anda sendiri) | – | – | – | ✓ |
| Harga | gratis | hubungi kami | hubungi kami | hubungi kami |

Lisensi langganan atau permanen. Untuk membeli, kirim nomor instalasi yang tampil di bagian bawah setiap halaman ke route66traffic66@gmail.com.
