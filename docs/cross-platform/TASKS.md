# Checklist implementasi lintas platform

[Rencana dan syarat perilaku](PLAN.md) · Centang setelah terverifikasi. Catat versi OS, arsitektur, desktop/resolver, commit, hasil dan hambatan pada tugas terkait. Buat commit lokal per fitur yang selesai diuji.

## Bukti pengujian lokal — 31 Desember 2026

- **V1, C1–C5:** baseline Windows amd64 dan hasil refactor lulus vet, tes dan build. Paket arm64 juga berhasil dibangun. Commit `a6b198e`, `a2f8ab6`. Belum ada upgrade instalasi Windows aktif, login ulang atau akses VPN riil.
- **V2, L5–L6:** `824d8d2`, `da01dcf`. Ubuntu 24.04 amd64 di WSLg: GUI berjalan sebagai pengguna biasa, aktivasi kedua lewat D-Bus berhasil dengan FUSE dan mode ekstraksi. WSLg tidak menyediakan tray. Belum memverifikasi interaksi desktop penuh, autostart nyata atau prompt sudo.
- **V3, L3:** `2738552`, `bc08c86`. Dalam namespace terpisah, dua TUN dan dua server kontrol lokal melayani TCP IPv4/IPv6 ke peer yang tepat. Sesi kedua bertahan setelah sesi pertama ditutup. Tes konflik rute memakai tabel simulasi. Koeksistensi dengan klien resmi dan perubahan peer langsung belum diuji.
- **V4, L4:** `2738552`. `resolvectl` pada D-Bus dan systemd-resolved privat berhasil me-resolve nama pendek dan FQDN setelah restart resolver. Saat resolver tidak tersedia, alamat IP tetap terpasang dan listener dibersihkan. Nama ganda diuji di unit test. Browser, perubahan jaringan dan domain publik masih perlu diuji.
- **L1–L2:** `a2f8ab6`. UID terverifikasi, service palsu ditolak sebelum data dikirim, profil symlink ditolak. Di namespace terisolasi, klien biasa berhasil mengakses service dari paket, pengaturan bertahan setelah restart, SIGTERM menutup socket. Boot systemd nyata belum diuji.
- **R1–R5:** `da01dcf`. Build dan tes lokal Linux amd64 berhasil. Unit lulus `systemd-analyze verify`; instalasi, rollback dan uninstall diuji di filesystem terisolasi dengan simulasi systemctl dan pengelolaan grup. Service arm64 hanya dikompilasi silang. Workflow GitHub Actions belum dijalankan.
- **macOS, M1–M5 (eksperimental):** `6746198` dan `8efc4df`. Cross-build Darwin tanpa CGO untuk arm64 dan amd64 berhasil untuk service dan biner tes account, IPC, dan manager. Header Mach-O diperiksa untuk kedua arsitektur. Skrip installer lulus pemeriksaan sintaks dan plist konsisten. [Build native dan uji manual](MACOS.md) masih diperlukan: belum tersedia Mac, SDK, atau identitas rilis. CGO diperlukan untuk GUI dan aktivasi DNS. Checklist tetap terbuka sampai tes native selesai.

## 1. Validasi teknis

- [ ] **V1** Catat baseline Windows: tes, build, pemulihan login setelah restart, akses IP dan nama pendek dua akun.
- [ ] **V2** Uji Gio dan `energye/systray` di Linux dan macOS. Catat kebutuhan CGO, library native, format ikon, thread utama dan cara membuka GUI tanpa tray.
- [ ] **V3** Di mesin uji tiap OS, jalankan dua sesi tsnet dengan TUN/utun terpisah. Buktikan trafik aplikasi biasa masuk ke adapter yang tepat dan menutup satu sesi tidak memutus sesi lain.
- [ ] **V4** Uji nama pendek lewat resolver OS dari browser, termasuk nama ganda dan domain publik. Catat izin dan hasil cleanup. Putuskan kelayakan daemon macOS sebelum M1.

## 2. Kode bersama dan regresi Windows (setelah V1)

- [x] **C1** Pisahkan `CreateEvent`, aktivasi jendela dan `tray.ico` dari `cmd/tail-multi-connect/main.go`. Pertahankan mutasi GUI di event loop melalui `post` dan invalidasi.
- [x] **C2** Pisahkan lifecycle sesi dan pemetaan peer dari `connection_windows.go`, perencanaan rute dari `routes_windows.go`, serta rekaman dan jawaban DNS dari `dns_windows.go`. Pindahkan tes logika murni agar berjalan lintas OS.
- [x] **C3** Keluarkan tipe pesan dan pembacaan/penulisan pesan dari `pipe_windows.go`. Uji pesan rusak, terpotong dan melebihi 16 MiB. Pertahankan verifikasi identitas Named Pipe.
- [x] **C4** Pisahkan validasi SID saat `restore` di `manager.go` dan migrasi AppData lama dari alur bersama. Uji direktori tidak valid, batas 128 akun per pengguna, restore beberapa profil dan Quit per pengguna.
- [ ] **C5** Jalankan `go fmt ./...`, `go vet ./...`, `go test ./...` dan `.\build.ps1` di Windows. Bandingkan dengan V1, termasuk upgrade tanpa kehilangan login. Jalankan tes bersama di Linux dan macOS.

## 3. Linux (setelah C1–C5 dan validasi Linux)

- [x] **L1** Buat socket lokal di direktori yang dikendalikan service. Verifikasi kedua ujung dengan `SO_PEERCRED`, batasi pengguna yang diizinkan, pisahkan data privat per UID dan tolak symlink. Uji klien tidak sah dan server palsu.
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
