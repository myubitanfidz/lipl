# Laporan audit performa dan efisiensi `HavenAMP` v1.0.0

Audit ini dilakukan secara read-only terhadap kode sumber dan konfigurasi runtime di mesin Windows lokal pada `2026-12-04`. Tidak ada kode produksi, `go.mod`, `package.json`, maupun file di `build/bin/runtime/` yang diubah.

## Ringkasan eksekutif dan arsitektur runtime

### Alur kerja runtime (`/how`)

Aplikasi berjalan sebagai binary Wails v2 (`HavenAMP.exe`) yang memuat antarmuka React TypeScript di dalam WebView2 (`msedgewebview2.exe`). Setiap aksi pengguna dan timer polling di frontend memanggil metode Go pada struct `App` lewat IPC Wails (`window.go.main.App`). Di backend, hampir seluruh metode publik mengambil lock tunggal `App.mu` sebelum meneruskan kerja ke `ProcessManager`, driver layanan (`NginxDriver`, `PHPDriver`, `MySQLDriver`), manajer vhost/SSL/tunnel/database, atau helper elevasi UAC (`havenamp-hosts.exe`). Driver kemudian menyalakan, memeriksa, dan menghentikan subprocess native Windows (`php-cgi.exe` x4, `nginx.exe`, `mysqld.exe`, `cloudflared.exe`) serta memanggil utilitas OS (`netstat`, `tasklist`, `taskkill`, `certutil`, `powershell`).

### Verdict arsitektur (`/how` critique mode)

- **Act on:**
  - Hapus bottleneck subprocess OS sekuensial (`netstat` + `tasklist` per port, `certutil` pada setiap status check, `powershell.exe` untuk UAC) dan kontensi lock tunggal `App.mu` saat operasi lambat berjalan.
  - Perbaiki kontradiksi konfigurasi MySQL (`skip-name-resolve` di `my.ini` vs `root@localhost` bawaan `--initialize-insecure`) yang memblokir koneksi TCP `127.0.0.1` dengan `ERROR 1130` serta memicu penalti 5,18 detik saat `Stop MySQL`.
  - Matikan fitur MySQL 8.4 yang tidak dibutuhkan untuk pengembangan lokal (`performance_schema`, `mysqlx`, `skip-log-bin`) agar jejak RAM idle turun dari ~473 MB ke kisaran ~150-200 MB.
- **Consider:**
  - Hentikan polling UI saat jendela tersembunyi di System Tray (`WindowHide`) dan tambahkan cache `ModTime`/`Size` pada `ReadLogTail` serta cache path pada `share.Manager.FindBinary`.
  - Mulai 4 worker `php-cgi.exe` dan 3 layanan `StartAllServices` secara paralel untuk memangkas cold start.
- **Noted:**
  - Re-render React tiap 4 detik dan penggabungan string `lines.join("\n")` di `LogsPortsView` terukur ringan pada data kecil, tetapi mudah dirapikan dengan diff/memoization saat refactor UI.
  - File aset template yang tidak dipakai di `frontend/src/assets/` (`logo-universal.png` 136,42 KB, `nunito-v16-latin-regular.woff2` 18,53 KB) tidak ikut terbawa ke `frontend/dist/`.
- **Dismissed:**
  - Memecah bundle `frontend/dist/` (266,22 KB raw / 82,87 KB gzip) dengan code splitting: terlalu kecil untuk memberi dampak berarti pada WebView2 lokal.
  - Mengubah `worker_processes 1` pada `nginx.conf` Windows atau menulis ulang loop Win32 `GetMessageW` pada `internal/sys/tray.go`: keduanya sudah tepat dan hemat resource.

---

## (a) Tabel metrik baseline aktual

### Lingkungan uji

| Parameter | Nilai terukur |
|---|---|
| CPU | 13th Gen Intel Core i5-13450HX (10 cores / 16 threads) |
| RAM | 23,71 GB total |
| OS | Microsoft Windows 11 Home Single Language (10.0.26300) |
| Go test suite | 10/11 package `PASS`; `internal/sys` `TestTrayLifecycleStartUpdateAndClose` gagal `Shell_NotifyIconW(NIM_ADD): Unspecified error` pada sesi terminal non-interaktif |
| `PATH` sistem | 37 entri direktori; `cloudflared.exe` ada di `PATH` sistem, tidak di `runtime\bin` |

### Ukuran disk `build\bin\` dan `build\bin\runtime\`

Perhitungan melewati junction `runtime\bin\php\current` agar file PHP tidak terhitung ganda.

| Lokasi | Jumlah file | Ukuran disk | Catatan |
|---|---:|---:|---|
| `build\bin\HavenAMP.exe` | 1 | 12,40 MB | 13.005.312 byte |
| `build\bin\havenamp-hosts.exe` | 1 | 3,18 MB | 3.338.240 byte |
| `runtime\bin\mysql` | 194 | 304,16 MB | MySQL 8.4.13 |
| `runtime\bin\php` | 73 | 94,63 MB | PHP 8.5.13 NTS |
| `runtime\bin\nginx` | 12 | 6,34 MB | Nginx 1.30.8 |
| `runtime\bin\adminer` | 1 | 0,41 MB | `adminer.php` (434.964 byte) |
| `runtime\bin\` (subtotal) | 280 | 405,54 MB | |
| `runtime\data\mysql\` | 183 | 199,35 MB | `#innodb_redo` ~100 MB (32x 3,12 MB), `mysql.ibd` 25 MB, `undo_001/002` 32 MB, `#ib_16384_1.dblwr` 12 MB, `ibtmp1` 12 MB, `ibdata1` 12 MB, `binlog.*` aktif |
| `runtime\etc\` + `runtime\logs\` | 11 | 0,01 MB | |
| **Total `build\bin\runtime\`** | **475** | **604,90 MB** | |

### Ukuran bundle frontend (`frontend\dist\`)

| File | Raw (KB) | Gzip (KB) | Keterangan |
|---|---:|---:|---|
| `index.html` | 0,36 | 0,26 | 372 B raw / 267 B gzip |
| `index-9Gr-noFJ.css` | 5,36 | 1,62 | 5.492 B raw / 1.659 B gzip |
| `index-DRI3pFYO.js` | 260,49 | 80,99 | 266.743 B raw / 82.936 B gzip |
| **Total bundle `dist\`** | **266,22** | **82,87** | **272.607 B raw / 84.862 B gzip** |

Aset tidak terpakai di `frontend\src\assets\` (`logo-universal.png` 136,42 KB, `nunito-v16-latin-regular.woff2` 18,53 KB, `OFL.txt` 4,27 KB) tidak ikut dibundel ke `dist\`.

### Latensi subprocess OS Windows (5 run per perintah, `CreateNoWindow = true`)

| Perintah | Min (ms) | Median (ms) | Rata-rata (ms) | Max (ms) | Output (byte) |
|---|---:|---:|---:|---:|---:|
| `netstat -ano -p tcp` | 44,8 | 57,7 | 60,9 | 73,0 | 6.485 |
| `tasklist /FI "PID eq <pid>" /FO CSV /NH` | 300,0 | 376,5 | 357,3 | 402,0 | 51 |
| `certutil -verifystore Root "HavenAMP Local Root CA"` | 53,5 | 67,2 | 70,2 | 94,9 | 159 |
| `nginx.exe -v` | 31,8 | 43,5 | 49,0 | 69,6 | 29 |
| `nginx.exe -t` | 40,5 | 46,9 | 49,1 | 58,3 | 254 |
| `php-cgi.exe -v` | 74,7 | 100,8 | 94,8 | 106,4 | 249 |
| `mysqld.exe --version` | 51,0 | 75,6 | 79,9 | 104,4 | 150 |
| `powershell.exe -NoProfile ... "exit 0"` (3 run) | 236,0 | 289,8 | 262,3 | 289,8 | 0 |

### Cold start, graceful stop, dan simulasi operasi backend

| Operasi | Durasi terukur | Catatan |
|---|---:|---|
| Cold start PHP FastCGI Pool (4 worker) | 412,8 ms | Run pertama 400,1 ms; run kedua 412,8 ms |
| Cold start Nginx (`-t` + start + port 80) | 358,3 ms | Run pertama 347,7 ms; run kedua 358,3 ms |
| Cold start MySQL (`mysqld.exe --console` + port 3306) | 1.350,5 ms | Run pertama 1.813,6 ms; run kedua 1.350,5 ms |
| **Total cold start stack (`Start All` sekuensial)** | **2.121,6 ms** | Rentang 2 run: 2.121,6 - 2.569,3 ms |
| Graceful stop Nginx (`nginx -s quit`) | 368,8 ms | Port 80 tertutup bersih |
| Graceful stop MySQL (`mysqladmin -h 127.0.0.1 shutdown`) | **5.184,4 ms** | **Gagal exit code 1 (`ERROR 1130`), menunggu timeout 5s lalu kill paksa** |
| Stop PHP Pool (4 worker) | 80,2 ms | Kill langsung 4 proses |
| `InspectCorePorts` (6 port aktif: 80, 3306, 9001-9004) | **2.847,9 ms** | Rentang 2 run: 2.715,9 - 2.924,7 ms |
| `RunHealthCheck` simulasi penuh | **3.732,1 ms** | Termasuk `nginx -v/-t`, `php-cgi -v`, `mysqld --version`, `certutil`, 6 port, 2x walk |

### Jejak RAM (Working Set & Private Bytes) dan CPU (Idle vs Aktif)

| Proses | Jumlah proses | Idle WS (MB) | Idle PM (MB) | Idle CPU (jendela ukur) | Pasca-beban WS (MB) | Pasca-beban PM (MB) |
|---|---:|---:|---:|---:|---:|---:|
| `HavenAMP.exe` | 1 | 31,66 | 53,06 | 0,00% (10s) | n/a | n/a |
| `msedgewebview2.exe` (anak `HavenAMP.exe`) | 6 | 329,85 | 195,62 | 0,00% (10s) | n/a | n/a |
| **Subtotal UI (`HavenAMP.exe` + WebView2)** | **7** | **361,51** | **248,68** | **0,00%** | n/a | n/a |
| `mysqld.exe` (parent 28,77 + child 444,26 WS) | 2 | 473,03 | 685,04 | 0,00% (4s) | 473,09 | 685,17 |
| `php-cgi.exe` (4 worker port 9001-9004) | 4 | 84,02 | 39,50 | 0,00% (4s) | 96,61 | 40,31 |
| `nginx.exe` (master + 1 worker) | 2 | 20,16 | 4,36 | 0,00% (4s) | 20,23 | 4,36 |
| **Subtotal Runtime Stack** | **8** | **577,20** | **728,90** | **0,00%** | **589,93** | **729,85** |
| **Total gabungan (UI + Runtime Stack)** | **15** | **938,71** | **977,58** | **0,00%** | — | — |

### Latensi HTTP lokal (TTFB) dan FastCGI PHP-CGI (`adminer.php` 435 KB)

| Pengukuran | Cold / Request 1 | Min | Median (p50) | Rata-rata | p95 | Max |
|---|---:|---:|---:|---:|---:|---:|
| Nginx statis `http://127.0.0.1:80/` (30 req sekuensial, non-keepalive) | 62,16 ms | 2,24 ms | 2,89 ms | 4,94 ms | 4,90 ms | 62,16 ms |
| PHP-CGI worker `:9001` (`adminer.php`, 1 cold + 20 warm) | **1.329,76 ms** | 2,91 ms | 6,56 ms | 6,47 ms | 11,15 ms | 11,15 ms |
| PHP-CGI worker `:9002` / `:9003` / `:9004` (cold -> warm) | 21,70 / 13,50 / 10,46 ms | — | — | — | — | 2,33 / 4,68 / 8,12 ms |

### Hasil Go micro-benchmark (`bench_audit.go`)

| Benchmark | Operasi | Waktu/op | Alokasi/op | Object alloc/op |
|---|---|---:|---:|---:|
| `ReadLogTail` file 0 KB | 20.492 | 53,2 us | 456 B | 4 |
| `ReadLogTail` file 50 KB | 5.268 | 216,4 us | 254.713 B | 23 |
| `ReadLogTail` file 256 KB | 1.147 | 1.510,4 us | 1.204.472 B | 28 |
| `ReadLogTail` file 2 MB | 444 | 2.963,7 us | 1.204.558 B | 28 |
| `exec.LookPath("cloudflared.exe")` (ditemukan di PATH 37 entri) | 37 | 31,84 ms | 54.344 B | 669 |
| `exec.LookPath` tidak ditemukan (memindai seluruh 37 PATH) | 13 | 79,43 ms | 158.024 B | 1.590 |
| `WalkDir` `runtime\bin` (280 file) | 66 | 16,76 ms | 142.245 B | 1.438 |
| `WalkDir` `runtime\` (475 file) | 44 | 42,63 ms | 250.336 B | 2.433 |
| `canBindLocalTCP` 7 port bebas | 354 | 4,06 ms | 7.794 B | 168 |
| Simulasi kontensi `App.mu` saat hold 350 ms | 1 | 345 ms block | — | — |

---

## (b) Daftar bottleneck terverifikasi

### P1. `InspectPorts` dan `LookupProcessName` menjalankan `netstat` + `tasklist` berulang secara sekuensial

- **Lokasi:** [port.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/core/port.go#L29-L83), [port.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/core/port.go#L117-L158), [process.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/core/process.go#L288-L322)
- **Penyebab akar:** `InspectPorts` mengiterasi port satu per satu. Untuk setiap port yang gagal bind, `findListeningPID` menjalankan `netstat -ano -p tcp` lalu `LookupProcessName` menjalankan `tasklist /FI "PID eq <pid>" /FO CSV /NH` secara terpisah.
- **Dampak terukur:** 1 port aktif memakan ~57,7 ms (`netstat`) + ~376,5 ms (`tasklist`) = ~434 ms. Memeriksa 6 port aktif saat layanan berjalan memakan **2.847,9 ms** (rentang 2,72 - 2,92 detik). Saat seluruh port bebas, `canBindLocalTCP` untuk 7 port hanya butuh **4,06 ms**.
- **Status:** `VERIFIED` (pengukuran langsung 6 port aktif = 2.847,9 ms; threshold > 2.000 ms terlewati).

### P2. `MySQLDriver.Stop` dan `MySQLManager` gagal akses TCP `127.0.0.1` akibat `skip-name-resolve` + `root@localhost`

- **Lokasi:** [mysql.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/drivers/mysql.go#L140-L148), [mysql.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/drivers/mysql.go#L202-L221), [mysql.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/drivers/mysql.go#L263), [my.ini](file:///c:/Users/User/Documents/1.Programming/HavenAMP/build/bin/runtime/etc/mysql/my.ini#L15), [mysql_manager.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/db/mysql_manager.go#L276-L287)
- **Penyebab akar:** `InitIfNeeded()` menginisialisasi MySQL dengan `--initialize-insecure`, yang hanya membuat user `'root'@'localhost'`. Sementara itu `my.ini` mengaktifkan `skip-name-resolve` sehingga koneksi TCP ke `127.0.0.1` tidak di-resolve ke `localhost`.
- **Dampak terukur:** `mysql.exe --protocol=tcp -h 127.0.0.1 -P 3306 -u root` maupun `mysqladmin shutdown` langsung gagal dengan `ERROR 1130 (HY000): Host '127.0.0.1' is not allowed to connect to this MySQL server` (exit code 1). Akibatnya `MySQLDriver.Stop()` selalu gagal `mysqladmin shutdown`, menunggu penuh `mysqlGracefulWait` (**5.184,4 ms** terukur), lalu membunuh `mysqld.exe` secara paksa lewat `taskkill /F`. Ini juga memblokir seluruh operasi database di `MySQLManager` dan koneksi PHP ke `127.0.0.1`.
- **Status:** `VERIFIED` (terbukti langsung oleh exit code 1 `ERROR 1130` dan `elapsed_ms=5184.4` pada pengujian `mysqladmin shutdown`).

### P3. Jejak RAM idle `mysqld.exe` mencapai 473 MB Working Set (685 MB Private Bytes) karena default MySQL 8.4

- **Lokasi:** [mysql.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/drivers/mysql.go#L248-L273), [my.ini](file:///c:/Users/User/Documents/1.Programming/HavenAMP/build/bin/runtime/etc/mysql/my.ini#L1-L15), [mysql-stdout.log](file:///c:/Users/User/Documents/1.Programming/HavenAMP/build/bin/runtime/logs/mysql-stdout.log)
- **Penyebab akar:** `my.ini` hanya mengatur `innodb_buffer_pool_size=128M`, `max_connections=100`, `max_allowed_packet=64M`, dan `skip-name-resolve`. Konfigurasi tidak mematikan `performance_schema`, `mysqlx` (terlihat aktif di port 33060 pada `mysql-error.log`), maupun binary logging (`binlog.000001..000004` terbentuk di `runtime\data\mysql\`).
- **Dampak terukur:** `mysqld.exe` (2 proses: monitor 28,77 MB + server 444,26 MB) mengonsumsi **473,03 MB Working Set** (**685,04 MB Private Bytes**) dalam kondisi idle kosong, atau **81,9%** dari seluruh RAM runtime stack (577,20 MB WS) dan lebih dari **199 MB** ruang disk awal di `runtime\data\mysql\` (~100 MB di `#innodb_redo`).
- **Status:** `VERIFIED` untuk angka konsumsi RAM/disk dan keberadaan `binlog.*` serta X Plugin; `INCONCLUSIVE` untuk rincian internal per komponen memori (`performance_schema` vs `temptable`) karena `SHOW VARIABLES` / `SHOW ENGINE` terblokir `ERROR 1130`.

### P4. Lock contention pada satu mutex kasar `App.mu` selama operasi I/O dan UAC lambat

- **Lokasi:** [app.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app.go#L51), [app.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app.go#L340-L485), [app_actions.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app_actions.go#L198-L206), [app_actions.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app_actions.go#L366-L461), [app_actions.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app_actions.go#L1037-L1065), [app_settings.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app_settings.go#L47-L195)
- **Penyebab akar:** Hampir seluruh metode `App` menahan `a.mu.Lock()` penuh selama subprocess dan I/O disk berjalan: `StartAllServices` (~2,12-2,57 detik), `StopAllServices` (>5,5 detik saat ini), `UpdateSettings`, `InstallBinaryZip`, `SwitchPHPVersion`, `GetSSLStatus` (memanggil `certutil` 67,2 ms di bawah lock), serta `AddProject`/`RelocateProject`/`RemoveProject`/`SyncAllVHostsAndHosts` yang menahan lock selama eksekusi `RunHostsHelperElevated` (PowerShell + dialog UAC dengan timeout 25 detik).
- **Dampak terukur:** Simulasi menunjukkan caller yang masuk saat `App.mu` ditahan 350 ms terblokir 345 ms; dalam skenario nyata `StopAllServices` (5,5+ detik) atau dialog UAC (hingga 25 detik), `GetDashboardState`, `ShowWindow`, `QuitApp`, dan `beforeClose` (klik tombol tutup jendela) ikut membeku menunggu mutex dilepas.
- **Status:** `VERIFIED` secara inspeksi jalur lock dan simulasi kontensi Go; belum diuji langsung lewat race/click UI pada window Wails interaktif.

### P5. `RunHealthCheck` menjalankan seluruh pemeriksaan secara sekuensial dan memindai `runtime\bin` dua kali

- **Lokasi:** [health.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/setup/health.go#L56-L137), [health.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/setup/health.go#L410-L431)
- **Penyebab akar:** Semua check (`nginx -v`, `php-cgi -v`, `mysqld --version`, `nginx -t`, `certutil -verifystore`, `InspectPorts`) dieksekusi berurutan, lalu `calculateDirSizeMB` dipanggil dua kali pada `paths.BinDir` (baris 116) dan `paths.Root` (baris 117) yang menelusuri ulang seluruh isi `paths.BinDir`.
- **Dampak terukur:** Total durasi simulasi end-to-end mencapai **3.732,1 ms** (3,73 detik), di mana 2x `WalkDir` menyumbang **59,39 ms** (`BinDir` 16,76 ms terbuang untuk scan ganda) dan `InspectPorts` menyumbang ~2.848 ms.
- **Status:** `VERIFIED` (`SIMULATED_HEALTHCHECK_MS: 3732.1`, benchmark `WalkDir` terpisah terukur).

### P6. `share.Manager.FindBinary` memindai seluruh 37 direktori `PATH` setiap 5 detik

- **Lokasi:** [tunnel.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/share/tunnel.go#L134-L173), [ProjectsView.tsx](file:///c:/Users/User/Documents/1.Programming/HavenAMP/frontend/src/views/ProjectsView.tsx#L40-L49)
- **Penyebab akar:** `ProjectsView` memanggil `GetShareStatus()` tiap 5 detik. `Status()` selalu memanggil `FindBinary()`, yang saat `cloudflared.exe` belum ada di `runtime\bin` memanggil `exec.LookPath("cloudflared.exe")` berulang tanpa cache.
- **Dampak terukur:** Di mesin uji (37 entri `PATH`), `exec.LookPath` memakan **31,84 ms** (54 KB, 669 allocs) saat ditemukan di `PATH` dan **79,43 ms** (158 KB, 1.590 allocs) setiap kali tidak ditemukan.
- **Status:** `VERIFIED` (Go benchmark langsung pada `PATH` mesin uji).

### P7. `ReadLogTail` membaca dan menyalin ulang hingga 256 KB setiap 2,5 detik tanpa cek `ModTime`/`Size`

- **Lokasi:** [logs.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/core/logs.go#L18-L79), [app_actions.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app_actions.go#L959-L975), [LogsPortsView.tsx](file:///c:/Users/User/Documents/1.Programming/HavenAMP/frontend/src/views/LogsPortsView.tsx#L51-L60)
- **Penyebab akar:** `ReadLog` dipanggil tiap 2,5 detik saat tab Log terbuka. Setiap pemanggilan selalu mencari source di slice baru `GetLogSources()`, membuka file, membaca ekor 256 KB penuh, mengganti `\r\n`, memisahkan string menjadi slice, dan mengambil 200 elemen terakhir (backing array string 256 KB ikut tertahan selama slice `lines` hidup).
- **Dampak terukur:** Untuk log >= 256 KB, setiap tick 2,5 detik memakan **1,51 - 2,96 ms** dan mengalokasikan **1,20 MB/op** (28,8 MB/menit garbage saat file idle tidak berubah).
- **Status:** `VERIFIED` (Go benchmark pada file 0 KB, 50 KB, 256 KB, 2 MB).

### P8. `RunHostsHelperElevated` memanggil `powershell.exe` hanya untuk membungkus `Start-Process -Verb RunAs`

- **Lokasi:** [uac_runner.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/vhost/uac_runner.go#L83-L137)
- **Penyebab akar:** Alih-alih memanggil Win32 `ShellExecuteExW` (`shell32.dll`, verb `"runas"`) dari Go, `runHelperElevated` meluncurkan `powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden` untuk menjalankan `Start-Process -Verb RunAs`.
- **Dampak terukur:** Cold start `powershell.exe` saja sudah menambah overhead **289,8 ms** (median, rata-rata 262,3 ms) di luar waktu dialog UAC dan eksekusi `havenamp-hosts.exe`.
- **Status:** `VERIFIED` (pengukuran subprocess `powershell.exe` langsung).

### P9. Polling UI tetap berjalan saat jendela tersembunyi di System Tray dan tanpa in-flight guard

- **Lokasi:** [App.tsx](file:///c:/Users/User/Documents/1.Programming/HavenAMP/frontend/src/App.tsx#L40-L55), [ProjectsView.tsx](file:///c:/Users/User/Documents/1.Programming/HavenAMP/frontend/src/views/ProjectsView.tsx#L40-L49), [LogsPortsView.tsx](file:///c:/Users/User/Documents/1.Programming/HavenAMP/frontend/src/views/LogsPortsView.tsx#L51-L60), [app.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/app.go#L109-L111)
- **Penyebab akar:** `setInterval` 4s (`GetDashboardState`), 5s (`GetShareStatus`), dan 2,5s (`ReadLog`) tidak memeriksa `document.hidden` atau event visibility dari backend saat `WindowHide` dipanggil, serta tidak mencegah request bertumpuk jika backend sedang lambat. Di `App.tsx:43`, `setDashboard(state)` selalu mengganti referensi state tiap 4 detik tanpa perbandingan nilai sehingga `App`, `Sidebar` ([Sidebar.tsx](file:///c:/Users/User/Documents/1.Programming/HavenAMP/frontend/src/components/Sidebar.tsx#L20)), dan view aktif selalu re-render. Di `LogsPortsView.tsx:130`, `lines.join("\n")` dihitung ulang pada setiap render.
- **Dampak terukur:** Saat UI idle di latar depan, CPU delta terukur masih **0,00%** di jendela 10 detik karena `GetDashboardState` hanya membaca status memori Go (`pm.Status`). Namun ketika pengguna berada di `ProjectsView` (`LookPath` 31,8-79,4 ms tiap 5s) atau `LogsPortsView` (`ReadLogTail` 1,2 MB alloc tiap 2,5s) lalu menutup jendela ke System Tray, pekerjaan background tetap berlanjut sia-sia. Efek persis `WindowHide` terhadap `document.hidden` WebView2 belum diukur interaktif.
- **Status:** `VERIFIED` untuk ketiadaan guard di kode React dan beban backend per tick; `INCONCLUSIVE` untuk besarnya penghematan CPU saat `WindowHide` di WebView2 karena audit non-interaktif.

### P10. Ketidakcocokan konfigurasi PHP & Nginx untuk aplikasi modern (Adminer / Laravel) dan cold start worker pertama

- **Lokasi:** [php.ini](file:///c:/Users/User/Documents/1.Programming/HavenAMP/build/bin/runtime/bin/php/php-8.5/php.ini#L691), [php.ini](file:///c:/Users/User/Documents/1.Programming/HavenAMP/build/bin/runtime/bin/php/php-8.5/php.ini#L758), [php.ini](file:///c:/Users/User/Documents/1.Programming/HavenAMP/build/bin/runtime/bin/php/php-8.5/php.ini#L849), [php.ini](file:///c:/Users/User/Documents/1.Programming/HavenAMP/build/bin/runtime/bin/php/php-8.5/php.ini#L1885-L1886), [nginx.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/drivers/nginx.go#L350-L353), [php.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/drivers/php.go#L148-L157), [php.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/drivers/php.go#L257-L260), [phpini.go](file:///c:/Users/User/Documents/1.Programming/HavenAMP/internal/sys/phpini.go#L229-L248)
- **Penyebab akar dan dampak terukur:**
  1. `php.ini` bawaan di `build/bin/runtime/bin/php/php-8.5/php.ini` masih memiliki `upload_max_filesize = 2M` dan `post_max_size = 8M`, padahal Nginx mengizinkan `client_max_body_size 128M` (dan Adminer `512M`), sehingga impor SQL > 2 MB lewat Adminer langsung gagal tanpa di-tuning. Selain itu pada folder runtime saat ini, `extension_dir = "ext"` (baris 758) masih dikomentari karena First-Run Setup belum dijalankan.
  2. `opcache.revalidate_freq=2` aktif; untuk hot-reload pengembangan lokal PHP, perubahan file bisa tertahan hingga 2 detik sebelum terbaca.
  3. 4 proses `php-cgi.exe` independen di Windows tidak berbagi segmen OPcache (`opcache.memory_consumption=128`), sehingga tiap worker mengompilasi sendiri (terukur worker `:9001` naik +5,97 MB WS saat eksekusi Adminer, worker `:9002..:9004` +2,2 MB WS masing-masing). Request pertama setelah cold start pada worker `:9001` memakan **1.329,76 ms**, turun ke median **6,56 ms** (200x lebih cepat) saat OPcache hangat.
  4. `PHPDriver.Start` menyalakan 4 worker berurutan sehingga menulis dan me-rename `pids.json` 4 kali, serta membuka 4 file handle ke `php-cgi.log`. Jika ada worker mati dan port-nya ditempati proses lain, `healDeadWorkers` memanggil `InspectPort` tiap 1 detik (~434 ms/detik).
  5. `nginx.conf` (`nginx.go:350`) menulis `access_log` sinkron per request tanpa `buffer` dan belum mengaktifkan `gzip on` untuk aset statis teks/JS/CSS.
- **Status:** `VERIFIED` pada `php.ini`, `nginx.conf`, dan hasil benchmark FastCGI `:9001..:9004`.

---

## (c) Matriks prioritas efisiensi

Diurutkan dari dampak terbesar dengan usaha perubahan terkecil sesuai prinsip solusi minimal.

| Peringkat | Item optimasi | Kategori | Dampak | Usaha | Solusi minimal yang disarankan |
|---:|---|---|---|---|---|
| 1 | Perbaiki `root@127.0.0.1` atau gunakan `--protocol=pipe`/grant saat init MySQL | Quick Win | Memperbaiki bug `ERROR 1130` + memotong `Stop MySQL` dari **5.184 ms -> < 600 ms** | Sangat kecil | Tambahkan `CREATE USER IF NOT EXISTS 'root'@'127.0.0.1' ...` (atau hapus `skip-name-resolve` / izinkan loopback grant saat `InitIfNeeded`) di `internal/drivers/mysql.go` |
| 2 | Tuning `my.ini` untuk dev lokal (`performance_schema=OFF`, `skip-log-bin`, `mysqlx=0`) | Quick Win | Menghemat **~200-300 MB RAM** idle MySQL & ~100 MB pertumbuhan binlog/redo | Sangat kecil | Tambahkan 3 baris di `renderConfig()` `internal/drivers/mysql.go` (opsi `innodb_redo_log_capacity=32M` untuk MySQL 8.4 agar data dir lebih hemat) |
| 3 | Ganti `netstat` + `tasklist` per port dengan 1x snapshot tabel TCP & daftar proses | Quick Win / Structural ringan | Memangkas `InspectCorePorts` dari **2.848 ms -> < 100 ms** (turun >95%) | Kecil | Di `InspectPorts`, jalankan 1x `netstat -ano -p tcp` (57,7 ms) atau Win32 `GetExtendedTcpTable` + 1x `CreateToolhelp32Snapshot` untuk map seluruh PID sekaligus |
| 4 | Cache `FindBinary()` di `share.Manager` & cek `ModTime`/`Size` di `ReadLogTail` | Quick Win | Menghilangkan scan `PATH` **31,8-79,4 ms** tiap 5s dan alokasi **1,20 MB** tiap 2,5s saat log diam | Sangat kecil | Simpan hasil `FindBinary` (validasi ulang hanya jika `os.Stat` gagal); di `ReadLog` terima `lastSize`/`since` atau cek `Stat()` sebelum `ReadAll` |
| 5 | Jeda polling frontend saat `document.hidden` + in-flight guard + diff state | Quick Win | 0 IPC polling saat aplikasi di System Tray; mencegah tumpukan request saat backend sibuk | Kecil | Tambahkan guard `if (document.hidden || inFlight) return;` di `App.tsx`, `ProjectsView.tsx`, `LogsPortsView.tsx`, dan emit event tray hide/show jika diperlukan |
| 6 | Tuning `php.ini` (`opcache.revalidate_freq=0`, `upload_max_filesize=64M`, `post_max_size=64M`) & `nginx.conf` (`gzip on`, `access_log ... buffer=32k flush=2s`) | Quick Win | Menghilangkan stale cache 2s saat ngoding PHP, menyelaraskan batas upload Adminer/Nginx, mengurangi disk I/O log statis | Sangat kecil | Terapkan via helper `sys` di `PHPDriver.InitIfNeeded` dan `NginxDriver.renderConfig` |
| 7 | Paralelkan `RunHealthCheck` + 1x `WalkDir` untuk `BinDir` dan `Root` | Quick Win | Memangkas `RunHealthCheck` dari **3.732 ms -> ~150-300 ms** (bersama optimasi #3) | Kecil | Jalankan check independen dengan `errgroup`/goroutine; hitung `binBytes` di dalam satu pass `filepath.WalkDir(paths.Root)` |
| 8 | Pisah `App.mu` atau perpendek cakupan lock (lepas lock sebelum UAC/subprocess/network) | Structural Refactor | Menghilangkan freeze `ShowWindow`/`QuitApp`/`GetDashboardState` saat Start/Stop/UAC | Sedang | Salin config/path yang dibutuhkan di bawah `RLock`, jalankan I/O/subprocess/UAC di luar `App.mu`, lalu update state singkat di bawah lock |
| 9 | Ganti `powershell.exe Start-Process -Verb RunAs` dengan Win32 `ShellExecuteExW` | Structural Refactor | Menghapus overhead cold start PowerShell **289,8 ms** tiap aksi hosts/Root CA | Kecil-Sedang | Panggil `ShellExecuteExW` (`SEE_MASK_NOCLOSEPROCESS`, verb `"runas"`) + `WaitForSingleObject` dari `shell32.dll`/`kernel32.dll` |
| 10 | Paralelkan `StartAllServices` (PHP pool + Nginx + MySQL) & batch `EnableAvailableExtensions` | Structural Refactor | Memangkas `Start All` dari **2,12-2,57 detik -> ~1,4 detik** (dibatasi `mysqld`) | Kecil | Jalankan start driver secara paralel (`PHP` & `Nginx` dulu atau seluruhnya bersamaan, karena Nginx hanya butuh upstream saat request PHP masuk) |

---

## (d) Hal yang tidak perlu dioptimasi prematur

1. **Ukuran bundle `frontend/dist/` (266,22 KB raw / 82,87 KB gzip):** WebView2 memuat aset dari memori lewat `embed.FS` (`main.go:13-14`) tanpa jaringan. Menambah lazy-loading chunk atau mengganti React hanya menambah kompleksitas build tanpa manfaat waktu muat yang terasa.
2. **Loop System Tray (`internal/sys/tray.go:330-340`):** Menggunakan `GetMessageW` Win32 yang memblokir thread OS tanpa polling. Terukur menggunakan 0% CPU saat idle.
3. **`worker_processes 1` pada `nginx.conf` (`internal/drivers/nginx.go:338`):** Dokumentasi resmi Nginx untuk Windows secara eksplisit menyatakan hanya satu worker yang aktif melayani koneksi akibat keterbatasan arsitektur `select()` pada port Windows. Menaikkan nilai ini tidak menambah throughput.
4. **Supervisor `PHPDriver` 1 detik saat worker sehat (`internal/drivers/php.go:246-249`):** Saat ke-4 worker berjalan normal, `healDeadWorkers` hanya melakukan 4x `RLock` map di memori Go (biaya sub-mikrodetik, 0 syscall). Hanya jalur gagal (`InspectPort` saat port bentrok) yang perlu dibatasi backoff.
5. **Streaming `ImportSQL` dan `ExportSQL` (`internal/db/mysql_manager.go:153-266`):** Sudah mengalirkan I/O langsung lewat file descriptor (`cmd.Stdin = sqlFile` dan `cmd.Stdout = outFile`) sehingga hemat RAM meski memproses file `.sql` ratusan MB.
6. **Wrapper `wailsBridge.ts` (`frontend/src/lib/wailsBridge.ts`):** Overhead fungsi pembungkus JS satu baris berada di orde nanodetik, jauh di bawah biaya serialisasi JSON Wails IPC dan eksekusi Go.
7. **Menghapus aset template tak terpakai (`frontend/src/assets/logo-universal.png`, `nunito-v16-latin-regular.woff2`) atas nama performa:** Vite tidak mengimpor file tersebut sehingga tidak masuk ke `frontend/dist/` maupun `HavenAMP.exe`. Penghapusan hanya bersifat bersih-bersih repo, bukan optimasi performa.

---

## Hasil Verifikasi Gelombang 1 (Before vs After)

Verifikasi dijalankan setelah penerapan seluruh optimasi Gelombang 1 dan regenerasi bersih konfigurasi `build\bin\runtime\etc\mysql\my.ini`, `build\bin\runtime\etc\nginx\nginx.conf`, serta `build\bin\runtime\bin\php\current\php.ini` tanpa menghapus `build\bin\runtime\data\mysql\`.

### Ringkasan metrik Before vs After

| Metrik | Baseline (Before) | Hasil Gelombang 1 (After) | Delta | Target / Threshold | Verdict |
|---|---|---|---|---|---|
| Koneksi TCP `mysql.exe -h 127.0.0.1 -P 3306 -u root -e "SELECT 1;"` | Exit code 1 (`ERROR 1130`) | Exit code 0 (`1`), tanpa `ERROR 1130` | Memulihkan koneksi TCP lokal | Sukses tanpa `ERROR 1130` | `VERIFIED` |
| Graceful `MySQLDriver.Stop()` | `5.184,4 ms` (timeout 5s + kill paksa) | Median `1.118,2 ms` (3 run pasca-resize: `1.118,2`, `1.227,3`, `1.073,7 ms`; `Normal shutdown` bersih tanpa `taskkill`) | `-4.066,2 ms` (`-78,4%`) | `< 1.000 ms` | `NOT VERIFIED` |
| RAM idle `mysqld.exe` (2 proses, Working Set) | `473,03 MB` | `239,76 MB` | `-233,27 MB` (`-49,3%`) | Turun signifikan | `VERIFIED` |
| RAM idle `mysqld.exe` (Private Bytes) | `685,04 MB` | `445,90 MB` | `-239,14 MB` (`-34,9%`) | — | `VERIFIED` |
| Ukuran disk `build\bin\runtime\` (`#innodb_redo`) | `604,90 MB` (`~100 MB` redo) | `536,91 MB` (`32 MB` redo, 32 file) | `-67,99 MB` (`-11,2%`) | — | `VERIFIED` |
| `InspectCorePorts` (6 port aktif + port 443 bebas) | `2.847,9 ms` | Median `43,5 ms` (3 run: `43,5`, `46,4`, `32,7 ms`) | `-2.804,4 ms` (`-98,5%`) | `< 150 ms` | `VERIFIED` |
| `RunHealthCheck` penuh (`SkipBinaryExec: false, SkipRegistry: false`) | `3.732,1 ms` | Median `138,7 ms` (3 run: `155,7`, `138,3`, `138,7 ms`) | `-3.593,4 ms` (`-96,3%`) | `< 600 ms` | `VERIFIED` |
| `share.Manager.FindBinary` (cache hit) | `31,84 - 79,43 ms` (`54.344 - 158.024 B`, `669 - 1.590 allocs`) | `92,52 us` (`336 B/op`, `2 allocs/op`) | `-99,7%` waktu & alokasi | Orde mikrodetik | `VERIFIED` |
| `ReadLogTail` file diam `256 KB` / `2 MB` | `1.510,4 us` / `2.963,7 us` (`1,20 MB/op`, `28 allocs/op`) | `207,65 us` / `218,53 us` (`3.760 B` / `3.744 B`, `3 allocs/op`) | `-86,3%` / `-92,6%` waktu; `-99,7%` alokasi | Orde mikrodetik & alokasi minimal | `VERIFIED` |
| Tuning `php.ini` (`php.exe -r ini_get`) | `upload_max_filesize=2M`, `post_max_size=8M`, `opcache.revalidate_freq=2`, `;extension_dir="ext"` | `ext\|64M\|64M\|0`; blok `; >>> HAVENAMP_OPCACHE_TUNING` utuh | Selaras dengan batas Nginx/Adminer & hot-reload | Nilai dev aktif tanpa rusak blok OPcache | `VERIFIED` |
| Tuning `nginx.conf` (`nginx -t` + HTTP `127.0.0.1:80/`) | Tanpa `gzip` & tanpa buffer `access_log` | `nginx -t` OK (`gzip on`, `combined buffer=32k flush=2s`), HTTP `200` (`"HavenAMP Nginx aktif"`) | Kompresi & buffer log aktif | Validasi & HTTP 200 | `VERIFIED` |
| Kontrol polling UI saat di System Tray (`havenamp:window-visibility` + `document.hidden` + guard + `useMemo`) | Polling berjalan terus di tray tanpa in-flight guard | Implementasi lengkap di `app.go`, `App.tsx`, `ProjectsView.tsx`, `LogsPortsView.tsx`; lulus `tsc && vite build` | — | 0 polling saat tersembunyi | `INCONCLUSIVE` (belum diuji interaktif di WebView2 GUI) |

### Catatan verifikasi

- **Analisis `MySQLDriver.Stop()` (`NOT VERIFIED` terhadap `< 1.000 ms`):** Penghapusan `skip-name-resolve` dan penambahan `--ssl-mode=DISABLED` menghilangkan sepenuhnya `ERROR 1130` maupun fallback timeout 5 detik (`taskkill`), memangkas durasi berhenti dari `5.184,4 ms` menjadi median `1.118,2 ms`. Namun `build\bin\runtime\logs\mysql-stdout.log` menunjukkan proses internal `mysqld.exe` (MySQL 8.4.13) membutuhkan `914 - 1.070 ms` sejak `Received SHUTDOWN` hingga `Shutdown complete` sebelum proses keluar, ditambah `~160 ms` startup `mysqladmin.exe`, sehingga batas `< 1.000 ms` tidak tercapai oleh engine MySQL 8.4 pada mesin uji tanpa force-kill.
- **Hasil `go test ./...`:** 10 dari 11 paket uji Go lulus penuh (`havenamp`, `internal/config`, `internal/core`, `internal/db`, `internal/drivers`, `internal/installer`, `internal/setup`, `internal/share`, `internal/ssl`, `internal/vhost`), ditambah 4 test baru di `internal/sys` (`TestEnsurePHPDevDefaultsTunesDefaultsAndPreservesCustomAndOpcacheBlock`, dll.). `TestTrayLifecycleStartUpdateAndClose` di `internal/sys` tetap gagal dengan `Shell_NotifyIconW(NIM_ADD) gagal: Unspecified error` semata karena sesi terminal non-interaktif tidak memiliki desktop shell tray.
- **Build produksi & kebersihan lingkungan:** `.\build.ps1 -SkipTests` selesai dengan exit code 0 menghasilkan `build\bin\HavenAMP.exe` dan `build\bin\havenamp-hosts.exe` terbaru dengan `build\bin\runtime\` tetap utuh; seluruh file uji sementara telah dihapus dan tidak ada proses `mysqld`, `nginx`, `php-cgi`, maupun `HavenAMP` yang tertinggal berjalan.

---

## Hasil Verifikasi Gelombang 2 (Before vs After)

Verifikasi dijalankan setelah penerapan seluruh refactor struktural Gelombang 2: pemisahan lock `App` (`stateMu sync.RWMutex` + `opMu sync.Mutex`), penggantian wrapper PowerShell UAC menjadi Win32 native `ShellExecuteExW`, paralelisasi `StartAllServices` / `StopAllServices` / `PHPDriver.Start` (`StartBatch` 1x tulis `pids.json`) / `PHPDriver.Stop`, batch `EnableAvailableExtensions` 1x baca/tulis atomik, serta cache TTL 30 detik pada `ssl.Manager`.

### Ringkasan metrik Before vs After

| Metrik | Baseline (Before) | Hasil Gelombang 2 (After) | Delta | Target / Threshold | Verdict |
|---|---|---|---|---|---|
| Kontensi lock `App`: `GetDashboardState()` saat `opMu` ditahan 350 ms | `345 ms` block | Median `1,073 ms` (3 run: `1,073`, `0,000`, `2,862 ms`) | `-343,9 ms` (`-99,7%`) | `< 15 ms` | `VERIFIED` |
| UAC native Win32 (`internal/vhost/uac_runner.go`) | Wrapper `powershell.exe` (`289,8 ms` median cold start) | `0` pemanggilan `powershell.exe`; memanggil `ShellExecuteExW` (`SEE_MASK_NOCLOSEPROCESS \| SEE_MASK_NOASYNC`, verb `"runas"`) + unit test quoting `CommandLineToArgv`, error `1223 -> ErrUACCancelled`, handle wait & cancel lulus | `-289,8 ms` overhead PowerShell | 0 `powershell.exe` + unit test lulus (implementasi) / prompt interaktif | `VERIFIED` (implementasi & unit test) / `INCONCLUSIVE` (dialog UAC interaktif pada sesi non-interaktif) |
| Cold start `StartAllServices` paralel (`build\bin\runtime\`, 3 siklus penuh) | `2.121,6 - 2.569,3 ms` (sekuensial) | Median `1.052,3 ms` (3 run: `1.052,3`, `892,1`, `1.122,7 ms`; HTTP `:80` `200`, TCP `:3306` OK, 4 worker PHP aktif) | `-1.069,3 ms` s.d. `-1.517,0 ms` (`-50,4%` s.d. `-59,0%`) | `< 1.750 ms` | `VERIFIED` |
| `StopAllServices` paralel (`build\bin\runtime\`, 3 siklus penuh, HTTP non-keepalive) | Sekuensial (`MySQL` `1.118,2 ms` + `Nginx` `368,8 ms` + `PHP` `80,2 ms`; total `~1,57s` pasca-G1 / `5,5s+` awal) | Median `1.177,3 ms` (3 run: `1.177,3`, `1.045,1`, `1.187,9 ms`; breakdown paralel: `nginx=504,7 ms`, `php=760,6 ms`, `mysql=964,9 ms`) | Mendekati waktu shutdown MySQL tunggal | `~1,1 - 1,3 detik` (waktu shutdown MySQL) | `VERIFIED` |
| Batch `EnableAvailableExtensions` (`internal/sys/phpini.go`) | 1x baca/tulis per ekstensi di dalam loop | 1x baca + 1x `writeTextAtomic`; 0 tulis saat idempoten (`ModTime` tidak berubah) + blok `; >>> HAVENAMP_OPCACHE_TUNING` utuh | 1x I/O per batch | 1x baca/tulis & blok kustom utuh | `VERIFIED` |
| Pool `PHPDriver.Start` (`StartBatch`) & cache trust `ssl.Manager` | 4x `pm.Start` + 4x tulis `pids.json`; `certutil` setiap `Status()` | `StartBatch` paralel + 1x `PIDStore.SetBatch`; cache `trustCacheTTL` 30s (`InvalidateTrustCache` saat `EnsureRootCA` / `TrustLocalRootCA`) | 1x tulis `pids.json`; 1x cek trust per 30s | Bebas race & cache invalidasi akurat | `VERIFIED` |

### Catatan verifikasi

- **Hasil `go test ./...`:** 10 dari 11 paket uji Go lulus penuh (`havenamp`, `internal/config`, `internal/core`, `internal/db`, `internal/drivers`, `internal/installer`, `internal/setup`, `internal/share`, `internal/ssl`, `internal/vhost`), termasuk seluruh unit test baru Gelombang 2 (`TestAppUIReadsNonBlockingWhileOpMuHeld`, `TestFormatWin32CommandLineQuoting`, `TestMapWin32UACErrorMapsErrorCancelled`, `TestWaitProcessHandleExitCodeAndCancel`, `TestRunHelperElevatedRespectsCancelledContext`, `TestEnableAvailableExtensionsBatchWritePreservesCustomBlocks`, `TestProcessManagerStartBatchAndPIDStore`, `TestManagerStatusTrustCacheAndInvalidation`). `TestTrayLifecycleStartUpdateAndClose` di `internal/sys` tetap gagal `Shell_NotifyIconW(NIM_ADD) gagal: Unspecified error` semata karena sesi terminal non-interaktif tidak memiliki desktop shell tray.
- **Hasil `go test -race`:** Menggunakan `gcc` (`CGO_ENABLED=1`), seluruh 10 paket non-tray dan `internal/sys` dengan `-skip TestTrayLifecycleStartUpdateAndClose` lulus penuh (`RACE_EXITS=0,0`) tanpa temuan data race.
- **Catatan koneksi HTTP keep-alive saat stop Nginx:** Pada pengujian awal dengan `http.Client` default (keep-alive aktif ke `127.0.0.1:80`), `StopAllServices` menunggu `nginxGracefulDelay` (`2s`) karena koneksi HTTP masih terbuka (median `2.497,3 ms`); saat diuji dengan koneksi non-keepalive (`DisableKeepAlives: true`), median `StopAllServices` terukur `1.177,3 ms`.
- **Build produksi & kebersihan lingkungan:** `.\build.ps1 -SkipTests` selesai dengan exit code 0 menghasilkan `build\bin\HavenAMP.exe` (`12,45 MB`) dan `build\bin\havenamp-hosts.exe` (`3,24 MB`), `build\bin\runtime\` tetap utuh, `go.mod` serta `frontend/package.json` tidak berubah, skrip uji sementara telah dihapus, dan tidak ada proses `HavenAMP`, `havenamp-hosts`, `mysqld`, `nginx`, atau `php-cgi` yang masih berjalan.
