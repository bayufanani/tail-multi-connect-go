# Linux — AppImage eksperimental

Target uji: Ubuntu 24.04 amd64, systemd, systemd-resolved dan sesi desktop D-Bus. GUI menggunakan Gio (Wayland/X11), EGL dan pustaka grafis sistem. Ikon tray memerlukan StatusNotifierWatcher. Paket ini masih perlu diuji pada desktop Ubuntu dengan akun sungguhan sebelum dipakai di mesin produksi.

## Instalasi

1. Gunakan AppImage dari sumber yang dipercaya. Cocokkan SHA-256 dengan nilai dari pembuat paket melalui kanal tepercaya. File `.sha256` yang ikut diunduh hanya memeriksa konsistensi berkas.
2. Simpan AppImage di lokasi tetap. Jalankan dari terminal sebagai pengguna desktop:

   ```sh
   sha256sum -c TailMultiConnect-x86_64.AppImage.sha256
   chmod +x TailMultiConnect-x86_64.AppImage
   ./TailMultiConnect-x86_64.AppImage --install-service
   ```

3. Perintah setup meminta `sudo` untuk memasang service dan menambahkan pengguna saat ini ke grup `tail-multi-connect`. Keluar dari sesi desktop dan login kembali agar keanggotaan aktif. Jalankan `./TailMultiConnect-x86_64.AppImage` tanpa `sudo`. Bila FUSE tidak tersedia, awali setiap perintah AppImage dengan `APPIMAGE_EXTRACT_AND_RUN=1`.
4. Gunakan **Add account** seperti pada Windows. **Close** meminimalkan jendela. Buka lagi dari taskbar, tray atau jalankan AppImage lagi. **Ctrl+Q** atau **Quit** meminta service menghentikan sesi pengguna tersebut. **Start at login** di tray hanya mengatur GUI. Jika AppImage dipindahkan, nonaktifkan lalu aktifkan kembali opsi ini dari lokasi baru.

Service berjalan sebagai root dengan capability terbatas. Hanya tambahkan pengguna tepercaya ke grup: mereka dapat membuat koneksi dengan rute yang berlaku untuk seluruh mesin. Socket `/run/tail-multi-connect/service.sock` memeriksa kredensial peer. Data dipisahkan menurut UID di `/var/lib/tail-multi-connect`. Sebelum UID diberikan ke pengguna baru, hapus akun lama dari aplikasi dan amankan data profil tersebut.

## Operasi dan pembaruan

- Periksa `systemctl status tail-multi-connect.service`, `id -nG`, akses `/dev/net/tun` dan `resolvectl status`. Jika resolver tidak tersedia, gunakan IP. Nama pendek memerlukan resolver sistem yang memakai systemd-resolved. Domain pencarian `tmc.internal` hanya diterapkan ke interface TUN aplikasi.
- Untuk memperbarui, simpan paket lama, tutup GUI semua pengguna dan jalankan `--install-service` dari paket baru. Service akan dimulai ulang sehingga koneksi dapat terputus. Setup mencoba memulihkan file lama jika aktivasi gagal. Untuk rollback manual, jalankan setup paket lama dan buka GUI versi yang sama.
- Untuk menghapus, matikan **Start at login**, pilih **Quit**, jalankan `./TailMultiConnect-x86_64.AppImage --uninstall-service`, lalu hapus AppImage. Data dan grup dipertahankan. Menghapus AppImage saja membiarkan service aktif dari `/usr/local/lib/tail-multi-connect/service`.

## Build dan tes dari root repository

Gunakan versi Go dari `go.mod`, GCC, pkg-config, curl, squashfs-tools dan paket pengembangan Ubuntu di [workflow Linux](../../.github/workflows/build.yml). Build native menyertakan GUI, service, unit systemd, ikon dan pustaka XKB tambahan. Runtime AppImage diverifikasi terhadap SHA-256 yang dikunci di script. Jika runtime upstream berubah, gunakan `APPIMAGE_RUNTIME` untuk menunjuk salinan lokal yang cocok atau tinjau rilis baru sebelum memperbarui hash.

```sh
go vet ./...
go test ./...
bash packaging/linux/build.sh
```

Hasil di `bin/` berupa AppImage dan checksum. Untuk tes integrasi dengan hak administrator, gunakan mesin uji Linux terisolasi. Tes berikut hanya membuka TUN di network namespace baru dengan server kontrol lokal:

```sh
go test -c -tags integration,ts_omit_logtail -o bin/tun-test ./internal/account
sudo unshare --net sh -ec 'ip link set lo up; exec ./bin/tun-test -test.run "^TestIsolatedTailnets$" -test.timeout 65s'
```
