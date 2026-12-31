# Tail Multi Connect

[Linux AppImage (eksperimental)](docs/cross-platform/LINUX.md) · [macOS (eksperimental)](docs/cross-platform/MACOS.md) · [Rencana lintas platform](docs/cross-platform/PLAN.md) · [Checklist implementasi](docs/cross-platform/TASKS.md)

Klien Windows amd64 dan arm64 untuk memakai beberapa akun Tailscale dan Headscale bersamaan. `TailMultiConnect.exe` adalah GUI Gio untuk pengguna biasa. `TailMultiConnectService.exe` berjalan sebagai **LocalSystem** dengan nama service `TailMultiConnect` dan startup **Automatic**. Service memiliki sesi tsnet, Wintun, rute, DNS, serta state. Setiap koneksi aktif memakai satu server dan satu adapter.

## Installer Windows

Unduh installer dari [GitHub Releases](https://github.com/bayufanani/tail-multi-connect-go/releases/latest).

Service yang dibangun dengan `build.ps1` memeriksa rilis stabil terbaru di `api.github.com` saat mulai dan setiap 24 jam. Jika gagal, service mencoba lagi satu jam kemudian. Pemeriksaan hanya meminta metadata rilis publik tanpa mengirim data akun. Bila versi lebih baru tersedia, aplikasi menampilkan **Update available** di menu tray. Klik untuk membuka GitHub Releases, unduh installer sesuai arsitektur, lalu ikuti langkah update di bawah. Instalasi tetap manual.

Kirim **satu file** `TailMultiConnect-Setup-1.1.0-x64.exe` untuk Windows Intel/AMD 64-bit atau `TailMultiConnect-Setup-1.1.0-arm64.exe` untuk Windows ARM64. Cek **Settings → System → About → System type**. Installer berisi GUI, service, Wintun dan lisensinya. Paket belum ditandatangani; cocokkan SHA-256 dengan pengirim sebelum menjalankan.

1. Untuk update, pilih **Quit** dari tray di semua sesi Windows. Koneksi akan terputus sementara.
2. Klik dua kali installer, setujui UAC, lalu pilih **Install**. Pintasan desktop opsional.
3. Buka **Tail Multi Connect** dari Start Menu sebagai pengguna biasa. Pilih **Add account**.

Untuk memperbarui, jalankan installer baru. Untuk menghapus, pilih **Quit** lalu gunakan **Settings → Apps → Installed apps → Tail Multi Connect → Uninstall**. Data akun tetap tersimpan dan akun aktif bisa terhubung kembali saat instalasi ulang.

### Membuat installer

Ikon EXE berasal dari `cmd/tail-multi-connect/tray.ico`. Jika ikon diganti, buat ulang kedua resource sebelum build dan sertakan file `.syso` dalam commit:

```powershell
cd cmd\tail-multi-connect
foreach ($arch in 'amd64','arm64') {
    go run github.com/akavel/rsrc@v0.10.2 -arch $arch -ico tray.ico -o "icon_windows_$arch.syso"
}
cd ..\..
```

Gunakan Inno Setup 6.5 atau lebih baru (ISCC.exe di lokasi standar atau PATH). Jalankan di PowerShell terpisah untuk setiap arsitektur:

```powershell
# x64
$env:GOARCH='amd64'
.\build.ps1 -Installer

# ARM64
$env:GOARCH='arm64'
.\build.ps1 -Installer -OutputDirectory bin\arm64
```

Ambil `TailMultiConnect-Setup-*.exe` dari direktori keluaran yang dicetak. Jangan kirim seluruh folder `bin`.

### Versi dan GitHub Actions

Ubah `ReleaseVersion` di `installer.iss` secara manual saat menyiapkan rilis (misalnya `1.0.1` atau `1.1.0`). Build lokal menggunakan versi ini.

Setiap pull request ke `main` dan push ke `main` (termasuk hasil merge) menjalankan `go vet`, `go test`, lalu membuat installer x64 dan ARM64 untuk pengujian. Build ini memakai nomor run sebagai angka keempat, misalnya `1.0.0.42`, dan tersedia di **Actions → Windows installer → Artifacts**.

Untuk menerbitkan rilis, beri tag pada commit `main` yang sudah diuji dengan versi yang sama persis seperti `ReleaseVersion`, misalnya `git tag v1.0.0` lalu `git push origin v1.0.0`. Workflow menguji dan membangun ulang tanpa nomor run, lalu menerbitkan kedua installer dan `SHA256SUMS.txt` di GitHub Releases. Jika versi tag berbeda dari versi installer, publikasi gagal.

## Build dan instalasi manual

1. Dari root jalankan `.\build.ps1` di PowerShell. Go dengan `GOTOOLCHAIN=auto` memilih versi dari `go.mod`. Build mengunduh Wintun 0.14.1 dari situs resmi, memeriksa SHA-256 dan arsitektur PE, serta menonaktifkan logtail pada service. Untuk cross-build gunakan `$env:GOARCH='arm64'` dan `.\build.ps1 -OutputDirectory bin\arm64` di sesi PowerShell terpisah.
2. Gunakan paket tepercaya yang sesuai arsitektur Windows. Direktori keluaran default `bin\` berisi kedua EXE, `wintun.dll`, `Wintun-LICENSE.txt`, `install.ps1` dan `uninstall.ps1`. Jika file lama terkunci, build mencetak lokasi baru `bin\package-<waktu>`. Gunakan seluruh isi direktori itu.
3. Pilih **Quit** dari tray di semua sesi Windows, termasuk klien lama. Buka PowerShell 64-bit di direktori paket. Jalankan `.\install.ps1` dan setujui elevasi. Jika kebijakan mengizinkan dan skrip lokal diblokir, gunakan `powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install.ps1` setelah memeriksa sumber paket.
4. Jalankan `C:\Program Files\Tail Multi Connect\TailMultiConnect.exe` dari Explorer dengan akun Windows biasa. Instalasi memakai folder Program Files sistem; hanya administrator dan SYSTEM yang boleh menulis. Jangan aktifkan **Run this program as an administrator** pada shortcut atau pengaturan kompatibilitas.
5. Klik **Add account**, beri nama unik, pilih **Tailscale** atau **Custom server**. Gunakan HTTPS tepercaya untuk Headscale. Masukkan auth key/pre-auth key atau biarkan kosong lalu **Connect**. Untuk login browser, klik **Sign in** dan ikuti persetujuan node bila diperlukan. Ulangi untuk akun berikutnya.

### Pembaruan dan uninstall

- Untuk update atau perbaikan, pilih **Quit** lalu jalankan `.\install.ps1` dari paket baru. Setup menyiapkan file, menunggu service berhenti, mengganti program kemudian memulai service. Jika penggantian atau start gagal, setup mencoba mengembalikan program sebelumnya. Periksa lokasi backup yang dilaporkan bila pemulihan gagal. Kegagalan migrasi startup setelah service berjalan perlu diperbaiki terpisah.
- Untuk menghapus, pilih **Quit**, jalankan `.\uninstall.ps1` dari paket lengkap atau direktori instalasi, dan setujui elevasi. Setup menghentikan service, membersihkan startup, menghapus registrasi service dan file program. Direktori `Data` dan data AppData lama dipertahankan. Kedua skrip harus berada bersama. Profil Windows yang sedang tidak aktif dapat dimuat sementara untuk memperbarui nilai startup.
- Setup tidak membuka GUI dari proses elevated. Elevasi hanya diperlukan untuk instalasi, pembaruan/perbaikan service, dan uninstall.

## Penggunaan

Pilih akun di sidebar, klik ikon pensil **Rename account**, ubah nama, lalu klik **Save**. Nama tampilan lokal berubah tanpa memutus sesi atau mengubah hostname di tailnet.

- **All devices** mengelompokkan peer yang terlihat menurut akun. Pilih akun di sidebar untuk memfilter. Tombol `⋯` menyalin nama perangkat, IPv4, FQDN MagicDNS, atau IPv6 yang tersedia. Indikator hijau mengikuti status online dari server, bukan hasil ping.
- **Disconnect** menutup sesi dan adapter. **Connect** menggunakan kembali state selama masih berlaku. Saat startup, akun dengan koneksi yang diaktifkan terakhir akan dicoba kembali.
- Ikon tempat sampah membuka konfirmasi **Remove account**. Tindakan ini menghapus konfigurasi dan state lokal. Cabut akses node secara terpisah di server bila perlu.
- Ikon kanan atas mengganti tema System → Dark → Light. System mengikuti pengaturan tema aplikasi Windows.
- **X** menyembunyikan GUI ke tray. Klik ikon tray untuk membukanya kembali. Jika GUI crash, service mempertahankan koneksi. GUI membaca status setiap detik dan setelah operasi. Saat service restart, GUI mencoba kembali otomatis.
- **Quit** meminta service menghentikan semua sesi SID pengguna itu dan menunggu cleanup sebelum keluar. Service tetap standby dan pilihan auto-connect tersimpan. Saat boot atau restart service, service otomatis mencoba menghubungkan akun aktif dari semua profil Windows yang tersimpan di `Data`, tanpa menunggu login Windows atau GUI. Membuka GUI lagi memakai sesi yang masih aktif.
- **Start with Windows** di tray mengatur `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\TailMultiConnect` per pengguna, default nonaktif. Setup memindahkan task lama `Tail Multi Connect - <SID>` yang aktif ke Run dan menghapus task lama. Pengaturan ini hanya mengatur GUI.

## IPC, data dan migrasi

- Named Pipe lokal `\\.\pipe\TailMultiConnect.v1` menolak klien jarak jauh. ACL memberi SYSTEM kontrol penuh dan pengguna interaktif akses data tanpa izin membuat instance. GUI memeriksa pemilik SYSTEM sebelum mengirim data. Service memperoleh SID dari token klien untuk setiap permintaan. Tidak ada port TCP untuk IPC. Proses lain dengan SID yang sama memiliki akses setara GUI.
- Service menyimpan `config.json` dan `accounts\<id>\tailscaled.state` di `C:\Program Files\Tail Multi Connect\Data\<SID>\`, terbatas untuk SYSTEM dan administrator. Konfigurasi menyimpan tema, akun, URL server dan auto-connect. Auth key dan URL login tidak disimpan di konfigurasi. Jangan membagikan state, backup, atau isi IPC.
- Pada pembukaan pertama, GUI membaca `%APPDATA%\TailMultiConnect` sebagai pengguna yang login. Service memvalidasi data dan menulis ke direktori sementara sebelum mengganti nama direktori. Hanya identitas tsnet yang didukung diimpor; pengaturan jaringan atau pemetaan file lama tidak diimpor. ID lokal dan akhiran hostname dibuat ulang. Login ulang mungkin diperlukan jika state kedaluwarsa, tidak tersedia atau tidak kompatibel. Batas: 128 akun per SID dan 16 MiB per pesan IPC.
- Migrasi tidak menimpa data service yang sudah ada. Data lama tetap sensitif, termasuk setelah **Remove account** di GUI baru. Simpan sebagai backup terlindungi selama masa rollback. Jangan menjalankan versi lama bersamaan dengan versi baru.
- **Rollback**: pilih **Quit**, hentikan service sebagai administrator, amankan salinan `Data\<SID>` dan AppData dengan ACL terbatas. Untuk mengulang impor, pindahkan folder SID tersebut ke lokasi backup terlindungi, mulai service dan buka GUI. Untuk kembali ke program lama, uninstall versi service lalu gunakan versi lama tepercaya dengan AppData asli. Perubahan sesudah migrasi tidak tersalin kembali. Hindari memakai dua salinan identitas node sekaligus.

## Jaringan dan data

- Isolasi SID berlaku untuk kendali akun dan state. Adapter, rute, dan DNS berlaku untuk seluruh mesin Windows. Pasang hanya pada mesin dengan pengguna interaktif dan server kontrol tepercaya.
- Hanya rute per peer `/32` dan `/128` dalam rentang standar Tailscale. Rute spesifik yang sudah dimiliki adapter lain dipertahankan. Bila keduanya sedang berebut alamat, adapter pertama yang berhasil memasang rute memilikinya. Periksa peringatan sebelum menggunakan alamat yang bentrok: alamat itu bisa menuju akun lain. Perubahan rute eksternal diperiksa kembali dalam sekitar 30 detik.
- Jika semua alamat lokal bertabrakan atau di luar rentang, koneksi gagal. Cek juga apakah klien Tailscale lain aktif di komputer ini. Tidak ada exit node atau subnet router.
- **Nama perangkat**: gunakan nama perangkat atau bagian pertama nama MagicDNS di tailnet tersebut, misalnya `http://teraspulsa-1/monitor`. Aplikasi memasang suffix `tmc.internal` pada adapter TMC dan aturan NRPT Windows khusus `.tmc.internal` ke resolver lokal `127.0.0.54` (UDP 53). DNS default, daftar pencarian global, dan file `hosts` tidak diubah. Gunakan jaringan tepercaya karena nama perangkat bisa memengaruhi tujuan koneksi aplikasi Windows.
- Nama harus satu label DNS (huruf Latin ASCII, angka, dan tanda hubung di tengah). Jika nama sama di beberapa perangkat, resolver TMC tidak mengembalikan alamat dan aplikasi menampilkan peringatan. Gunakan IP yang tidak bentrok. Saat akun terputus, pemetaannya dihapus. Aturan NRPT dihapus setelah akun terakhir terputus, atau dibuat ulang pada koneksi berikutnya jika aplikasi crash.
- Uji `Resolve-DnsName teraspulsa-1` dan `Resolve-DnsName teraspulsa-1.tmc.internal` tanpa `-Server`. DNS jaringan lain dapat menjawab nama pendek lebih dahulu. Jika kebijakan Windows mengabaikan suffix adapter, gunakan `http://teraspulsa-1.tmc.internal/monitor`. Aplikasi dengan DNS sendiri dapat melewati NRPT. Periksa `Get-DnsClientNrptPolicy -Effective` jika nama lengkap lokal juga gagal.
- Program tidak mengubah pengaturan Windows Firewall. Tinjau akses masuk sesuai kebijakan perangkat.

## Troubleshooting

- **Service unavailable**: periksa `Get-Service TailMultiConnect`. Jika tidak ada atau tidak Running, jalankan kembali `install.ps1` dari paket yang sesuai. Pastikan kedua EXE dan Wintun satu versi/arsitektur. GUI tidak meminta elevasi. Saat Quit menunggu cleanup, pulihkan service bila komunikasi putus.
- **Migration failed**: gunakan `whoami /user` untuk memeriksa SID. Periksa akses dan ukuran konfigurasi/state lama, backup sebelum memperbaiki, lalu buka ulang. Bila state tidak kompatibel, pindahkan salinan lama `tailscaled.state` yang bermasalah ke backup terlindungi dan login ulang. Jangan menyalin seluruh direktori yang bisa ditulis pengguna ke dalam `Data`.
- **Setup gagal**: tutup klien di semua sesi, periksa apakah direktori lama memiliki ACL aman dan tidak berupa junction, serta apakah profil Windows tersedia untuk migrasi startup. Jalankan dari Windows PowerShell administrator untuk melihat pesan lengkap. Jangan memberikan akses tulis ke Users.
- **Koneksi gagal**: periksa login, persetujuan node, URL HTTPS, `wintun.dll`, konflik alamat dan kebijakan DNS. Jangan menonaktifkan firewall untuk pengujian.

## Verifikasi

```powershell
go fmt ./...
go vet ./...
go test ./...
.\build.ps1
```

Tes memakai Named Pipe sementara, sesi simulasi, server kontrol/DERP/STUN lokal, TUN simulasi, direktori sementara dan event Gio. Tes tidak memasang service atau mengubah adapter, rute, startup, DNS maupun firewall. `go test -race ./...` memerlukan CGO dan compiler C yang kompatibel.

### Uji manual pada mesin Windows terpisah

1. Uji amd64 dan arm64. Siapkan profil dengan konfigurasi lama dan task startup lama. Backup data, instal, cek `Get-CimInstance Win32_Service -Filter "Name='TailMultiConnect'"` (LocalSystem, Auto, Running), ACL folder program dan Data, serta tidak ada task ganda.
2. Login sebagai standard user. Periksa tidak ada UAC saat membuka GUI, Connect, Disconnect, Quit dan membuka kembali. Pastikan akun lama, tema dan identitas node tetap benar. Uji login browser, auth key, Rename, Remove, daftar peer, alamat, salin dan konflik DNS.
3. Hubungkan akun Tailscale dan Headscale uji. Periksa `Get-NetAdapter -Name 'TMC-*'`, `Get-NetRoute -InterfaceAlias 'TMC-*'`, NRPT dan `Test-NetConnection <IP-peer> -Port <port-layanan>`. Pastikan klien resmi, adapter lain dan rute lama tidak terganggu.
4. Coba **X**, hentikan paksa GUI saja, buka kembali dan periksa jumlah adapter tetap. Uji dua SID Windows, putuskan satu akun lalu **Quit**; pastikan hanya sesi pengguna tersebut dibersihkan. Setelah sesi terakhir, cek rute, adapter dan aturan NRPT TMC hilang, service tetap Running.
5. Restart service sebagai admin saat GUI terbuka dan periksa sinkronisasi. Uji restart Windows dan login ulang dengan startup GUI aktif serta nonaktif. Periksa cleanup saat shutdown, service otomatis hidup dan GUI hanya dimulai jika diaktifkan. Dengan startup GUI nonaktif, uji akses ke layanan peer sebelum membuka GUI. Pastikan akun yang di-Disconnect tetap terputus.
6. Uji update, kegagalan update, rollback migrasi, uninstall dan instal ulang. Verifikasi data dipertahankan, startup dibersihkan, dan pesan perbaikan muncul bila GUI dijalankan tanpa service.
