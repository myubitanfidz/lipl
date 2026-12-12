# HavenAMP

Lingkungan pengembangan web lokal portabel untuk Windows 11 berbasis Go, Wails v2, dan React. HavenAMP membundel manajemen layanan Nginx, PHP (multi-versi), MySQL, Adminer (`http://db.test`), Auto-SSL lokal untuk domain `.test`, serta integrasi Cloudflare Quick Tunnel dalam satu aplikasi desktop ringan.

![Tampilan Dashboard HavenAMP](docs/screenshots/dashboard.png)

## Fitur Utama

* **Manajemen Layanan Terpadu:** Kontrol cepat Nginx, PHP-CGI, dan MySQL lengkap dengan deteksi serta pemulihan otomatis *orphan port*.
* **Virtual Host & Auto-SSL:** Pembuatan domain `.test` otomatis beserta pemasangan *HavenAMP Local Root CA* langsung dari baris Diagnostik.
* **Database Instan:** Akses cepat ke Adminer di `http://db.test` dengan dukungan pemasangan `adminer.php` langsung dari aplikasi.
* **System Tray Windows:** Berjalan rapi di latar belakang dengan ikon HavenAMP di area *Show hidden icons*.
* **Pembaruan Otomatis Aman:** Pemeriksaan rilis GitHub otomatis dengan verifikasi integritas SHA256 (*fail-closed*).

## Keperluan & Syarat Sebelum Mengunduh

Pastikan perangkat memenuhi syarat berikut sebelum mengunduh dan menjalankan HavenAMP:

* **Sistem Operasi:** Windows 11 64-bit (`amd64`).
* **Microsoft Edge WebView2 Runtime:** Sudah terpasang bawaan di sebagian besar Windows 11. Jika jendela aplikasi gagal tampil, pasang dari [halaman resmi Microsoft Edge WebView2](https://developer.microsoft.com/en-us/microsoft-edge/webview2/).
* **Microsoft Visual C++ Redistributable (x64):** Diperlukan agar biner runtime PHP dan MySQL berjalan tanpa error DLL (seperti `VCRUNTIME140.dll`). Unduh versi x64 terbaru dari [halaman resmi Microsoft Learn](https://learn.microsoft.com/en-us/cpp/windows/latest-supported-vc-redist).
* **Hak Akses Administrator (UAC):** Dibutuhkan saat mendaftarkan domain `.test` ke file `hosts` Windows dan saat memasang *HavenAMP Local Root CA* untuk Auto-SSL.
* **Port Lokal Tidak Bentrok:** Hentikan layanan web lokal lain (seperti XAMPP, Laragon, WAMP, atau IIS) agar port bawaan `80`, `443`, dan `3306` dapat digunakan dengan lancar.
* **Lokasi Instalasi & Ruang Disk:** Sediakan ruang kosong minimal ~500 MB untuk paket Full dan data proyek. Disarankan mengekstrak HavenAMP ke jalur pendek tanpa spasi, misalnya `C:\HavenAMP`.

## Perbedaan Paket Rilis: Core vs Full

| Aspek | Paket Core (`*-core-windows-amd64.zip`) | Paket Full (`*-full-windows-amd64.zip`) |
|---|---|---|
| **Isi Paket** | Biner `HavenAMP.exe` dan helper `havenamp-hosts.exe` | Biner aplikasi + runtime bawaan (Nginx, PHP, MySQL, Adminer) |
| **Ukuran Unduhan** | Ringan (~15 MB) | Besar (~150+ MB) |
| **Cocok Untuk** | Pengguna lama yang melakukan pembaruan aplikasi (termasuk target default *auto-update*) | Instalasi baru dari nol agar langsung siap pakai |

Unduh rilis terbaru di halaman [GitHub Releases](https://github.com/myubitanfidz/HavenAMP/releases).

## Alur Pembaruan Otomatis & Verifikasi `checksums.sha256`

Setiap rilis HavenAMP menyertakan berkas manifest `checksums.sha256`. Saat pembaruan dijalankan dari dalam aplikasi:

1. HavenAMP memeriksa rilis terbaru di GitHub Releases dan memprioritaskan aset **Core ZIP** agar konfigurasi serta data `runtime/` pengguna tetap aman.
2. Aplikasi mengunduh `checksums.sha256` (dibatasi maksimal 64 KiB) lalu mencocokkan nama arsip target.
3. Selama pengunduhan ZIP, hash SHA256 dihitung secara *streaming* dan dibandingkan memakai perbandingan *constant-time*.
4. Jika `checksums.sha256` tidak ada, nama file tidak terdaftar, atau hash tidak cocok, file sementara langsung dihapus dan pembaruan dibatalkan (*fail-closed*).

## Menambah atau Mengganti Versi PHP, MySQL, Nginx, dan Adminer

HavenAMP tidak mengunci Anda pada satu versi runtime saja:

1. Buka menu **Settings**, lalu lihat panel **Sumber Unduhan Resmi (Pilih Versi Manual)** untuk membuka halaman rilis resmi PHP (Windows), MySQL Community Server, Nginx, atau Adminer.
2. Klik tombol **Pasang ZIP di Modules** (atau buka langsung tab **Modules & PHP**).
3. Pilih atau seret file `.zip` runtime (atau file `adminer.php`) ke area installer. HavenAMP akan memeriksa isi paket, memangkas file non-runtime yang tidak perlu, lalu memasangnya secara atomik ke:
   * PHP: `runtime\bin\php\<versi>` (mempertahankan `php.ini` lama)
   * MySQL: `runtime\bin\mysql`
   * Nginx: `runtime\bin\nginx`
   * Adminer: `runtime\bin\adminer\adminer.php`
4. Klik **Buka runtime\bin** di Settings kapan saja jika ingin memeriksa folder biner secara langsung di Windows Explorer.

![Pengaturan dan Modul HavenAMP](docs/screenshots/settings-modules.png)

## Build Lokal

Bagian ini hanya diperlukan jika Anda ingin mem-build HavenAMP dari *source code*. Pengguna biasa cukup mengunduh arsip siap pakai di halaman [GitHub Releases](https://github.com/myubitanfidz/HavenAMP/releases).

### Prasyarat Build (Jika Belum Terpasang)

1. **Go (disarankan versi stabil terbaru):** Unduh installer Windows (`.msi`) dari [go.dev/dl](https://go.dev/dl/) dan ikuti panduan di [go.dev/doc/install](https://go.dev/doc/install). Pastikan `%USERPROFILE%\go\bin` sudah masuk ke `PATH`.
2. **Node.js (disarankan versi LTS):** Unduh installer Windows (`.msi`) dari [nodejs.org/en/download](https://nodejs.org/en/download) (sudah termasuk `npm`).
3. **Wails CLI v2:** Setelah Go terpasang, buka ulang terminal lalu pasang lewat perintah berikut (lihat detail di [dokumentasi resmi Wails v2](https://v2.wails.io/docs/gettingstarted/installation/)):

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
```

Verifikasi seluruh prasyarat (termasuk Go, npm, dan WebView2) sebelum build:

```powershell
go version
node -v
wails doctor
```

### Perintah Build

```powershell
# Build biner lokal
.\build.ps1 -Version "1.4.1"

# Kemas paket Core ZIP + checksums.sha256
.\build.ps1 -Version "1.4.1" -PackageRelease

# Kemas paket Full ZIP (memerlukan biner runtime di build\bin\runtime\bin)
.\build.ps1 -Version "1.4.1" -PackageRelease -IncludeBinaries
```