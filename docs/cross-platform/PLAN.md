# Rencana lintas platform

Status: **[AppImage Linux eksperimental](LINUX.md)**. Windows menjadi acuan perilaku. [Port macOS](MACOS.md) sudah diimplementasikan secara eksperimental dan menunggu validasi pada perangkat Apple. Lihat [checklist implementasi](TASKS.md).

## Urutan dan hasil yang dituju

| Tahap | Kriteria selesai |
|---|---|
| Validasi | Buktikan dua adapter, resolusi nama pendek dan integrasi Gio dengan tray di tiap OS. Catat izin dan versi OS yang diuji. |
| Kode bersama | Tes logika inti berjalan lintas OS. Paket Windows tetap bisa memakai akun lama. |
| Linux | Di Ubuntu LTS amd64 dengan systemd dan systemd-resolved, GUI dari `.AppImage` bisa mengelola dua tailnet sekaligus dan aplikasi biasa bisa mengakses keduanya. |
| macOS | Di Apple Silicon, verifikasi fungsi yang sama dengan `.app`, daemon dan installer `.pkg` untuk distribusi langsung. |
| Perluasan | Uji Linux arm64 dan macOS Intel secara terpisah. Pertahankan paket Windows amd64 dan arm64. |

Paket `.deb` dan `.rpm` ditunda sampai AppImage terverifikasi. Distro lain, Mac App Store dan migrasi state antar-OS di luar tahap awal. Kendala macOS tidak menghalangi rilis Linux.

## Distribusi Linux: AppImage terlebih dahulu

Distribusikan satu `.AppImage` per arsitektur. GUI berjalan sebagai pengguna biasa. Saat setup pertama, minta otorisasi administrator untuk memasang service dan unit systemd dari paket terverifikasi ke lokasi tetap yang hanya dapat ditulis root. Jangan jalankan seluruh AppImage sebagai root atau arahkan `ExecStart` ke mount sementara AppImage maupun berkas yang dapat diubah pengguna.

Service harus bisa berjalan saat boot meski AppImage dipindahkan atau dihapus. Dokumentasikan cara memperbarui service bersama GUI, memperbaiki autostart setelah AppImage dipindahkan, serta menghapus service secara terpisah sambil mempertahankan data akun.

## Arsitektur

Pertahankan Go, Gio, tsnet dan dua executable. GUI berjalan sebagai pengguna biasa. Service mengelola jaringan dan penyimpanan dengan hak minimum yang diperlukan. Gunakan berkas `_windows.go`, `_linux.go`, `_darwin.go` dan build constraint `linux || darwin` untuk kode Unix bersama.

| Lokasi | Logika bersama | Khusus OS |
|---|---|---|
| `cmd/tail-multi-connect` | Tampilan, event loop Gio, status dan aksi akun | Satu instance per pengguna, aktivasi jendela, tray, tema, browser, startup dan deteksi service |
| `internal/account` | Validasi, lifecycle tsnet, peer, rencana rute host dan jawaban DNS | Adapter, pembacaan dan penerapan rute, integrasi resolver |
| `internal/ipc` | Format pesan, batas ukuran, validasi dan error | Named Pipe Windows atau Unix domain socket lokal dengan verifikasi kredensial peer |
| `cmd/tail-multi-connect-service` | Operasi akun, restore, pemeriksaan versi dan shutdown | Identitas pengguna, lokasi data, migrasi Windows, SCM/systemd/launchd |

## Syarat untuk semua platform

- Satu server tsnet, satu adapter dan satu state per akun. Validasi ID sebelum membentuk path. Pisahkan data berdasarkan identitas OS yang diverifikasi service. Isolasi IPC per pengguna tidak membatasi akses jaringan: rute berlaku untuk seluruh mesin.
- Pulihkan koneksi aktif saat service mulai tanpa menunggu GUI. Menutup jendela atau crash GUI mempertahankan sesi. **Quit** menghentikan sesi pengguna itu saja dan menyimpan pilihan koneksi. Startup GUI bersifat opsional.
- **Disconnect** mempertahankan login. **Remove account** menunggu `Done` sebelum menghapus state. Jangan tulis auth key, URL login atau state ke log, konfigurasi atau fixture.
- Tambahkan hanya rute host yang aman. Saat alamat bertabrakan, pertahankan rute lama dan tampilkan konflik. Bersihkan hanya perubahan milik aplikasi, termasuk setelah kegagalan parsial.
- Nama pendek unik harus berfungsi dari aplikasi biasa. Tolak nama ambigu. Pertahankan resolver default dan file `hosts`. Jika integrasi DNS tidak tersedia, laporkan keterbatasan dan pertahankan akses IP. Dukungan DNS tetap berstatus belum lengkap.

## Keputusan yang menunggu pengujian

Validasi TUN Linux dan utun macOS dengan versi wireguard-go dan tsnet di `go.mod`. Di macOS, periksa izin daemon, routing, resolver dan distribusi bertanda tangan. Jika diperlukan Network Extension atau entitlement tambahan, dokumentasikan dampaknya dan sepakati perubahan arsitektur sebelum melanjutkan. Di desktop tanpa tray, pastikan GUI dapat dibuka kembali melalui launcher.
