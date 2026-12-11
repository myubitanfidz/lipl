# HavenAMP

![Platform](https://img.shields.io/badge/Platform-Windows%2011-0078D6?style=flat-square&logo=windows)
![Built With](https://img.shields.io/badge/Built%20With-Go%20%26%20Wails%20v2-00ADD8?style=flat-square&logo=go)
![Release](https://img.shields.io/github/v/release/myubitanfidz/HavenAMP?style=flat-square)

**HavenAMP** adalah lingkungan pengembangan web lokal (*local web server*) yang **100% portabel** untuk Windows 11. Dibangun menggunakan Go, Wails v2, dan React TypeScript, `HavenAMP` menyatukan Nginx, PHP, MySQL, dan Adminer dalam satu folder kerja mandiri tanpa mengubah Windows Registry maupun mengotori *Environment Variables* global sistem.

---

## Fitur Utama

### Manajemen Proyek & Laravel 1 Klik
- **Buat Proyek Baru Terpadu:** Buat direktori proyek, virtual host domain lokal `.test`, dan database MySQL (`utf8mb4_unicode_ci`) dalam satu formulir.
- **Scaffolding Laravel Otomatis:** Unduh dan kelola `composer.phar` secara portabel, jalankan `composer create-project laravel/laravel` dengan log progres real-time, atur *document root* Nginx ke `/public`, serta isi konfigurasi database di `.env` secara otomatis.
- **Domain `.test` & Auto-SSL:** Pembuatan virtual host Nginx, pembaruan file `hosts` Windows (`havenamp-hosts.exe`), dan sertifikat HTTPS lokal ECDSA x509 dengan instalasi Root CA satu klik.

### Alur Kerja Developer Tanpa Hambatan
- **Terminal & VS Code per Proyek:** Buka Windows Terminal / PowerShell atau VS Code langsung di folder proyek dengan direktori biner `php`, `mysql`, dan `composer` otomatis disuntikkan ke `PATH` sesi tersebut.
- **Adminer Dual-Theme (`http://db.test`):** Antarmuka pengelola database dengan pengatur tema **Cerah / Gelap / Sistem** tanpa kedipan layar (*anti-FOUC*), *sticky table header*, dan editor SQL yang lega.
- **Public Tunnel Multi-Provider:** Bagikan proyek lokal ke internet secara instan menggunakan **Cloudflare Quick Tunnel** (tanpa akun) atau **ngrok** (instalasi 1 klik & penyimpanan `authtoken` aman), lengkap dengan panduan domain pribadi Cloudflare Zero Trust.

### Kontrol Runtime & Pemeliharaan
- **Pengaturan Cepat `php.ini`:** Ubah `upload_max_filesize`, `memory_limit`, dan `display_errors` langsung dari antarmuka tanpa mengedit file teks manual.
- **Deteksi Konflik Port Otomatis:** Identifikasi aplikasi Windows yang mengunci port bentrok (`80`, `443`, `3306`) dan pindahkan seluruh layanan ke port aman dalam satu klik.
- **Pembaruan Terintegrasi:** Cek rilis terbaru dari GitHub Releases dan perbarui paket **Core**, **Full**, atau komponen runtime terpisah tanpa menghapus database maupun proyek pengguna.

---

## Struktur Direktori Portabel

Seluruh komponen `HavenAMP` tersimpan terisolasi di dalam satu folder utama (misalnya `C:\HavenAMP`):

```text
HavenAMP/
├── HavenAMP.exe        # Aplikasi desktop utama
├── havenamp-hosts.exe  # Utilitas sinkronisasi domain .test ke file hosts Windows
├── runtime/
│   ├── bin/            # Biner portabel (nginx, php, mysql, composer, cloudflared, ngrok)
│   ├── etc/            # Konfigurasi vhost Nginx, sertifikat SSL, dan ngrok.yml
│   └── data/           # Data database MySQL dan konfigurasi aplikasi
└── www/                # Direktori default penyimpanan proyek web
```

---

## Cara Instalasi

1. Unduh paket rilis terbaru dari halaman [GitHub Releases](https://github.com/myubitanfidz/HavenAMP/releases):
   - **`HavenAMP-vX.X.X-full-windows-amd64.zip`**: Paket lengkap berisi aplikasi utama beserta seluruh biner runtime (`Nginx`, `PHP`, `MySQL`, `Adminer`). Cocok untuk instalasi pertama kali.
   - **`HavenAMP-vX.X.X-core-windows-amd64.zip`**: Paket ringan berisi `HavenAMP.exe` dan `havenamp-hosts.exe` saja. Cocok untuk memperbarui aplikasi tanpa mengunduh ulang runtime.
2. Ekstrak arsip ZIP ke folder pilihan Anda (disarankan `C:\HavenAMP`).
3. Jalankan `HavenAMP.exe`, nyalakan layanan dari halaman utama, lalu akses proyek melalui domain `.test` atau kelola database di `http://db.test`.

---

## Build dari Kode Sumber

### Prasyarat
- Windows 11 (x64)
- Go 1.23+
- Node.js 20+ & npm
- [Wails CLI v2](https://wails.io/docs/gettingstarted/installation)

### Langkah Kompilasi
```powershell
# 1. Install dependensi frontend
Set-Location frontend
npm install
Set-Location ..

# 2. Build aplikasi desktop produksi
wails build -clean
```

Hasil kompilasi akan tersedia di `build/bin/HavenAMP.exe`.