# Tail Multi Connect

Target: desktop Windows, Go sesuai `go.mod`, Gio, tsnet dan Wintun. Gunakan bahasa Indonesia untuk penjelasan dan bahasa Inggris untuk teks UI.

- `cmd/tail-multi-connect`: event loop, tampilan, interaksi tray dan integrasi Windows. Mutasi UI di event loop. Gunakan `post` dari goroutine dan `Invalidate` untuk perubahan tampilan. Gunakan widget, warna dan ikon yang sudah ada.
- `internal/account`: konfigurasi, lifecycle sesi, pemetaan peer dan rute host. Pisahkan state dengan ID acak tervalidasi. Satu server dan satu adapter per koneksi aktif. Tunggu `Done` sebelum menghapus state. Disconnect tidak melakukan logout.
- Jangan tulis auth key, URL login, atau state ke log, konfigurasi maupun fixture. Gunakan server uji lokal. Jangan mengubah rute adapter lain, DNS sistem, firewall, atau startup pengguna saat pengujian otomatis.
- Pertahankan kode sederhana. Gunakan Go standard library atau dependency yang tersedia dan tambahkan tes untuk perubahan perilaku. Jangan mengedit cache modul.
- Verifikasi dari root dengan `go fmt ./...`, `go vet ./...`, `go test ./...`, kemudian `.\build.ps1` untuk paket Windows. Jangan commit `bin/`. Jelaskan setiap pengujian yang memerlukan mesin elevated atau akun sungguhan dan belum dilakukan.
- Setiap selesai mengimplementasikan dan memverifikasi satu fitur, buat commit Git lokal khusus fitur tersebut. Sertakan hanya perubahan terkait fitur dan jangan push tanpa instruksi pengguna.
