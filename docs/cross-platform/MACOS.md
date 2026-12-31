# macOS — dukungan eksperimental

Target: macOS 13 atau lebih baru, Apple Silicon dan Intel. Implementasi ini memakai daemon `launchd` dan satu `utun` per akun. Belum ada hasil pengujian native di Mac. Gunakan mesin uji lokal yang tidak bergantung pada koneksi VPN untuk akses jarak jauh.

## Build

Pada Mac dengan Xcode Command Line Tools dan versi Go dari `go.mod`, jalankan dari root repository:

```sh
go vet ./...
go test ./...
bash packaging/macos/build.sh
```

[Workflow macOS](../../.github/workflows/build.yml) menjalankan langkah ini pada pull request, push ke `main`, tag `v*`, atau lewat `workflow_dispatch`. Build memeriksa kedua arsitektur dengan `lipo`, memvalidasi plist, lalu mengemas `Tail Multi Connect.app`, service dan LaunchDaemon ke `bin/TailMultiConnect-universal.pkg`. Checksum berada di sebelah paket.

Secara default aplikasi dan service menggunakan tanda tangan ad hoc, dan installer pengembangan belum ditandatangani. Untuk distribusi, gunakan identitas **Developer ID Application** di `APP_IDENTITY`, **Developer ID Installer** di `INSTALLER_IDENTITY`, dan profil Keychain `notarytool` di `NOTARY_PROFILE`. Build dengan tiga variabel tersebut menjalankan signing, notarization, stapling dan pemeriksaan Gatekeeper. Kredensial harus tersedia di Keychain mesin rilis. Jangan menonaktifkan Gatekeeper untuk membuka paket yang ditolak.

## Instalasi dan akses

Verifikasi asal paket dan SHA-256 sebelum instalasi. Jalankan installer pada volume startup. Setup memerlukan administrator, memasang daemon sistem dan membuat grup lokal `_tailmulticonnect`. Setujui izin background item bila macOS memintanya. Instalasi tidak otomatis memberi pengguna akses ke daemon.

Jalankan dari Terminal milik pengguna yang akan diberi akses, dengan otorisasi administrator:

```sh
sudo /usr/sbin/dseditgroup -o edit -a "$(id -un)" -t user _tailmulticonnect
```

Logout dan login kembali. Buka `/Applications/Tail Multi Connect.app` sebagai pengguna biasa. Akses grup mengizinkan pembuatan rute untuk seluruh mesin. IPC memeriksa kredensial peer dan memisahkan profil berdasarkan UID. Hapus akun pengguna sebelum UID dialihkan ke pemilik baru.

- **Add account** mendukung login browser atau auth key. **Disconnect** mempertahankan login. **Quit** dan Cmd-Q meminta daemon menghentikan sesi pengguna tersebut.
- Menutup jendela meminimalkannya. Buka kembali dari Dock atau menu bar. **Start at login** mengatur LaunchAgent GUI untuk login berikutnya. Daemon sistem berjalan secara terpisah.
- Nama pendek menggunakan resolver lokal `127.0.0.1:53/udp` dan domain pencarian `tmc.internal`. Jika port sudah dipakai atau macOS menolak konfigurasi DNS, gunakan alamat IP. Jangan hentikan resolver lain.
- Periksa daemon dengan `sudo launchctl print system/org.tailmulticonnect.service`, interface dengan `ifconfig`, dan DNS dengan `scutil --dns`. Jangan membagikan state, auth key atau URL login.

## Pengujian yang masih diperlukan

1. Uji boot tanpa GUI, izin grup pada dua pengguna, restart daemon dan pemulihan sesi.
2. Sambungkan dua akun uji. Periksa IPv4/IPv6 melalui `route -n get` dan aplikasi biasa. Uji konflik dengan klien resmi, perubahan peer dan disconnect satu akun. Pastikan koneksi lain tetap aktif.
3. Periksa nama pendek unik, nama ganda dan domain publik melalui browser. Ulangi setelah sleep/wake dan berpindah jaringan. Pastikan entri DNS hilang setelah sesi terakhir berhenti.
4. Verifikasi menu bar, Dock, Cmd-Q, login item, upgrade, rollback, uninstall, serta Gatekeeper pada kedua arsitektur sebelum distribusi.

## Upgrade dan uninstall

Tutup GUI semua pengguna sebelum menjalankan installer baru. Upgrade menghentikan daemon sebelumnya dan dapat memutus koneksi. Simpan paket lama yang tepercaya untuk rollback manual. Jika pemasangan gagal setelah daemon lama dihentikan, instal ulang paket lama dan periksa status `launchctl`.

Untuk menghapus, nonaktifkan **Start at login** di setiap profil lalu pilih **Quit**. Hentikan daemon sebelum menghapus program:

```sh
sudo launchctl bootout system/org.tailmulticonnect.service
sudo rm -f /Library/LaunchDaemons/org.tailmulticonnect.service.plist
sudo rm -f /Library/PrivilegedHelperTools/org.tailmulticonnect.service
sudo rm -rf "/Applications/Tail Multi Connect.app"
sudo pkgutil --forget org.tailmulticonnect.pkg
```

Data di `/Library/Application Support/Tail Multi Connect/Data` dan grup akses dipertahankan. Sebelum instalasi ulang, tinjau kembali anggota grup. Jika GUI sudah dihapus, hapus `~/Library/LaunchAgents/org.tailmulticonnect.desktop.plist` dari masing-masing profil yang mengaktifkan autostart.
