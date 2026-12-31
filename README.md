# Tail Multi Connect

Klien desktop Windows untuk membuka beberapa sesi Tailscale dan Headscale secara bersamaan. Setiap akun membuat node `tsnet`, adapter Wintun, dan direktori state sendiri. Antarmuka menggunakan Gio.

## Menjalankan

1. Jalankan `.\build.ps1` di PowerShell dari root proyek. Go dengan `GOTOOLCHAIN=auto` akan memilih versi yang dibutuhkan `go.mod`. Skrip mengambil Wintun 0.14.1 dari situs resmi dan memeriksa SHA-256 sebelum mengekstrak DLL. Target: Windows amd64 atau arm64.
2. Simpan `TailMultiConnect.exe`, `wintun.dll`, dan `Wintun-LICENSE.txt` dari `bin` bersama-sama di direktori tepercaya. Untuk **Start with Windows**, gunakan `C:\Program Files\Tail Multi Connect` dengan izin tulis khusus administrator.
3. Klik kanan `TailMultiConnect.exe` → **Run as administrator**. Pembuatan adapter dan perubahan rute memerlukan elevasi.
4. Klik **Add account**, beri nama unik, pilih **Tailscale** atau **Custom server**. Gunakan URL HTTPS tepercaya untuk Headscale. Masukkan auth key/pre-auth key atau biarkan kosong, lalu pilih **Connect**. Untuk login browser, klik **Sign in** setelah URL tersedia. Selesaikan persetujuan node jika server mewajibkannya.
5. Ulangi untuk akun berikutnya. Setiap node menggunakan nama PC dengan akhiran unik. Izin akses mengikuti kebijakan tailnet.

## Penggunaan

Pilih akun di sidebar, klik ikon pensil **Rename account**, ubah nama, lalu klik **Save**. Nama tampilan lokal berubah tanpa memutus sesi atau mengubah hostname di tailnet.

- **All devices** mengelompokkan peer yang terlihat menurut akun. Pilih akun di sidebar untuk memfilter. Tombol `⋯` menyalin IPv4, FQDN MagicDNS, atau IPv6 yang tersedia. Indikator hijau mengikuti status online dari server, bukan hasil ping.
- **Disconnect** menutup sesi dan adapter. **Connect** menggunakan kembali state selama masih berlaku. Saat startup, akun dengan koneksi yang diaktifkan terakhir akan dicoba kembali.
- Ikon tempat sampah membuka konfirmasi **Remove account**. Tindakan ini menghapus konfigurasi dan state lokal. Cabut akses node secara terpisah di server bila perlu.
- Ikon kanan atas mengganti tema System → Dark → Light. System mengikuti pengaturan tema aplikasi Windows.
- Menutup jendela mempertahankan proses di tray. Klik ikon tray untuk membuka kembali. Klik kanan untuk **Start with Windows** atau **Quit**. Opsi startup menggunakan Task Scheduler per pengguna dengan hak elevated dan default nonaktif. Matikan sebelum menghapus instalasi.

## Jaringan dan data

- Hanya rute per peer `/32` dan `/128` dalam rentang standar Tailscale. Rute spesifik yang sudah dimiliki adapter lain dipertahankan. Bila keduanya sedang berebut alamat, adapter pertama yang berhasil memasang rute memilikinya. Periksa peringatan sebelum menggunakan alamat yang bentrok: alamat itu bisa menuju akun lain. Perubahan rute eksternal diperiksa kembali dalam sekitar 30 detik.
- Jika semua alamat lokal bertabrakan atau di luar rentang, koneksi gagal. Cek juga apakah klien Tailscale lain aktif di komputer ini. Tidak ada exit node atau subnet router.
- **Split DNS** otomatis untuk akun Tailscale dengan MagicDNS aktif. Windows mengarahkan domain masing-masing akun (misalnya `.contoh.ts.net`) melalui aturan NRPT ke resolver UDP loopback port 53. DNS default dan file `hosts` tetap. Gunakan nama lengkap dari `⋯`, misalnya `nas.contoh.ts.net`. Hanya alamat IPv4/IPv6 peer dengan rute aktif yang dijawab. Nama pendek, domain Headscale, dan DNS internal lain belum didukung.
- Uji dengan `Resolve-DnsName nas.contoh.ts.net -Type A` tanpa `-Server` untuk setiap akun. `nslookup` dan aplikasi dengan resolver sendiri bisa melewati NRPT. Cek `Get-DnsClientNrptPolicy -Effective` bila ada kebijakan organisasi atau VPN lain. Jika port atau aturan bentrok, akses IP tetap tersedia.
- **Disconnect** dan **Quit** menghapus aturan milik sesi. Setelah crash, sambungkan kembali akun lalu putuskan secara normal. Jika perlu, periksa `Get-DnsClientNrptRule | Where-Object Comment -like 'TailMultiConnect:*'` dan hapus hanya aturan akun yang sudah tidak aktif dengan `Remove-DnsClientNrptRule -Name '<Name>'` di PowerShell administrator.
- `%APPDATA%\TailMultiConnect\config.json` menyimpan tema, identitas akun, URL, dan pilihan koneksi. Auth key tidak ditulis ke JSON. `%APPDATA%\TailMultiConnect\accounts\<id>` berisi state sensitif. Jangan membagikan atau memasukkan direktori ini ke Git.
- Program tidak mengubah pengaturan Windows Firewall. Tinjau akses masuk sesuai kebijakan perangkat.

## Verifikasi

```powershell
go fmt ./...
go vet ./...
go test ./...
.\build.ps1
```

Tes menggunakan server kontrol, DERP dan STUN lokal serta TUN simulasi. Tes UI menggunakan event Gio tanpa akun nyata. `go test -race ./...` memerlukan CGO dan compiler C yang kompatibel.

Uji manual pada mesin Windows dengan hak administrator: hubungkan dua akun uji, periksa `Get-NetAdapter -Name 'TMC-*'` dan `Get-NetRoute -InterfaceAlias 'TMC-*'`, lalu gunakan `Test-NetConnection <IP-peer> -Port <port-layanan>` ke layanan yang memang diizinkan pada masing-masing akun. Putuskan satu akun, pastikan koneksi kedua tetap berfungsi, sambungkan ulang, lalu **Quit** dan periksa adapter telah hilang. Uji startup dengan login ulang setelah mengaktifkannya.
