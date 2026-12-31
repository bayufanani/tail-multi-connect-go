# Checklist implementasi lintas platform

[Rencana dan syarat perilaku](PLAN.md) · Centang setelah terverifikasi. Catat versi OS, arsitektur, desktop/resolver, commit, hasil dan hambatan pada tugas terkait. Buat commit lokal per fitur yang selesai diuji.

## 1. Validasi teknis

- [ ] **V1** Catat baseline Windows: tes, build, pemulihan login setelah restart, akses IP dan nama pendek dua akun.
- [ ] **V2** Uji Gio dan `energye/systray` di Linux dan macOS. Catat kebutuhan CGO, library native, format ikon, thread utama dan cara membuka GUI tanpa tray.
- [ ] **V3** Di mesin uji tiap OS, jalankan dua sesi tsnet dengan TUN/utun terpisah. Buktikan trafik aplikasi biasa masuk ke adapter yang tepat dan menutup satu sesi tidak memutus sesi lain.
- [ ] **V4** Uji nama pendek lewat resolver OS dari browser, termasuk nama ganda dan domain publik. Catat izin dan hasil cleanup. Putuskan kelayakan daemon macOS sebelum M1.

## 2. Kode bersama dan regresi Windows (setelah V1)

- [ ] **C1** Pisahkan `CreateEvent`, aktivasi jendela dan `tray.ico` dari `cmd/tail-multi-connect/main.go`. Pertahankan mutasi GUI di event loop melalui `post` dan invalidasi.
- [ ] **C2** Pisahkan lifecycle sesi dan pemetaan peer dari `connection_windows.go`, perencanaan rute dari `routes_windows.go`, serta rekaman dan jawaban DNS dari `dns_windows.go`. Pindahkan tes logika murni agar berjalan lintas OS.
- [ ] **C3** Keluarkan tipe pesan dan pembacaan/penulisan pesan dari `pipe_windows.go`. Uji pesan rusak, terpotong dan melebihi 16 MiB. Pertahankan verifikasi identitas Named Pipe.
- [ ] **C4** Pisahkan validasi SID saat `restore` di `manager.go` dan migrasi AppData lama dari alur bersama. Uji direktori tidak valid, batas 128 akun per pengguna, restore beberapa profil dan Quit per pengguna.
- [ ] **C5** Jalankan `go fmt ./...`, `go vet ./...`, `go test ./...` dan `.\build.ps1` di Windows. Bandingkan dengan V1, termasuk upgrade tanpa kehilangan login. Jalankan tes bersama di Linux dan macOS.

## 3. Linux (setelah C1–C5 dan validasi Linux)

- [ ] **L1** Buat socket lokal di direktori yang dikendalikan service. Verifikasi kedua ujung dengan `SO_PEERCRED`, batasi pengguna yang diizinkan, pisahkan data privat per UID dan tolak symlink. Uji klien tidak sah dan server palsu.
- [ ] **L2** Tambahkan unit systemd, lokasi data persisten, restore saat boot dan shutdown saat SIGTERM. Uji restart tanpa GUI dan pemulihan setelah service terhenti mendadak.
- [ ] **L3** Buat TUN per akun dan terapkan rute `/32` dan `/128` via netlink. Uji perubahan peer, konflik dengan Tailscale resmi, rollback saat gagal dan disconnect satu akun.
- [ ] **L4** Hubungkan resolver lokal ke systemd-resolved per interface. Ulangi V4, uji perubahan peer, restart resolver dan kondisi resolved tidak tersedia.
- [ ] **L5** Implementasikan satu instance GUI, browser, tema, tray, aktivasi ulang dan autostart XDG opsional. Uji X11 dan Wayland sebagai pengguna biasa, termasuk desktop tanpa tray.
- [ ] **L6** Bangun `.AppImage` berisi GUI, launcher, ikon, dependensi, service dan unit systemd. Verifikasi paket sebelum instalasi service ke lokasi tetap milik root. Uji peluncuran biasa, kebutuhan FUSE, setup awal, penolakan elevasi, serta restart service setelah AppImage dipindahkan atau dihapus. Jalankan R1–R4 pada Ubuntu LTS amd64.

## 4. macOS (setelah validasi macOS, C1–C5 dan kode Unix L1)

- [ ] **M1** Verifikasi kredensial peer dengan API Darwin dan ulangi tes L1. Daftarkan daemon melalui launchd sesuai hasil V3–V4. Uji boot, restart dan shutdown tanpa GUI.
- [ ] **M2** Kelola utun per akun memakai nama interface aktual dan rute host melalui routing socket. Ulangi L3 termasuk perubahan nomor utun setelah reconnect.
- [ ] **M3** Terapkan integrasi resolver yang lulus V4. Uji perubahan jaringan, sleep/wake, konflik nama dan penghapusan konfigurasi saat disconnect.
- [ ] **M4** Siapkan `.app`, menu bar, tema, browser, aktivasi ulang dan login item opsional. Uji close, reopen dan Quit tanpa hak admin untuk operasi harian.
- [ ] **M5** Buat `.pkg`, dokumentasikan uninstall, lakukan signing dan notarization dengan kredensial rilis yang disetujui. Verifikasi Gatekeeper pada instalasi bersih. Jalankan R1–R4 pada Apple Silicon.

## 5. Pemeriksaan rilis per target

- [ ] **R1 — CI:** build GUI dan service pada runner native, jalankan vet dan tes dengan server lokal serta simulasi jaringan. Sertakan versi untuk pemeriksaan update. Jangan ubah DNS sistem, rute adapter lain, firewall atau startup pengguna dalam tes otomatis.
- [ ] **R2 — Manual, mesin terisolasi:** jalankan GUI sebagai pengguna biasa dan gunakan elevasi hanya untuk instalasi komponen sistem. Sambungkan Tailscale dan Headscale bersamaan melalui browser dan auth key. Uji IPv4, IPv6 dan HTTP dengan nama pendek dari aplikasi lain. Periksa LAN, internet dan VPN lama tetap berfungsi.
- [ ] **R3 — Manual, dua pengguna:** uji rename, copy, filter, disconnect/reconnect tanpa login ulang selama state berlaku, hapus akun, crash GUI, Quit, restart service dan reboot. Pastikan sesi pengguna lain tidak terputus dan data akun tidak terlihat lintas pengguna.
- [ ] **R4 — Distribusi:** uji upgrade, rollback, uninstall dan instal ulang. Pastikan data dipertahankan dan tidak ada rute, DNS, startup atau service yatim. Dokumentasikan versi OS, dependensi, instalasi dan batasan di README.
- [ ] **R5 — Perluasan:** ulangi R1–R4 pada Linux arm64 dan macOS Intel bila toolchain mendukung. Verifikasi kembali Windows amd64 dan arm64 sebelum rilis bersama.
