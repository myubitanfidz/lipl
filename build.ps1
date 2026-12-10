param(
    [switch]$SkipTests,
    [switch]$InitPortableLayout,
    [switch]$PackageRelease,
    [switch]$IncludeBinaries,
    [string]$Version = "1.3.0"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path "go.mod") -or -not (Test-Path "wails.json")) {
    throw "Jalankan build.ps1 dari folder root proyek lipl (tempat go.mod dan wails.json berada)."
}

foreach ($tool in @("go", "wails", "npm")) {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
        throw "Perintah '$tool' tidak ditemukan di PATH. Pastikan Go, Wails CLI, dan Node.js terpasang."
    }
}

$running = Get-Process -Name "lipl" -ErrorAction SilentlyContinue
if ($running) {
    throw "lipl.exe masih aktif di latar belakang. Tutup dulu lewat Keluar Aplikasi atau System Tray agar file executable dapat diperbarui."
}

if (-not $SkipTests) {
    Write-Host "[1/4] Menjalankan seluruh pengujian Go (go test ./...)..." -ForegroundColor Cyan
    go test ./...
    if ($LASTEXITCODE -ne 0) {
        throw "Pengujian go test gagal. Proses build dibatalkan."
    }
} else {
    Write-Host "[1/4] Melewati pengujian (-SkipTests aktif)." -ForegroundColor Yellow
}

Write-Host "[2/4] Membangun aplikasi utama lipl.exe (tanpa menghapus build\bin\runtime)..." -ForegroundColor Cyan
wails build -ldflags "-s -w"
if ($LASTEXITCODE -ne 0) {
    throw "wails build gagal."
}

$outputDir = Join-Path (Get-Location).Path "build\bin"
if (-not (Test-Path $outputDir)) {
    New-Item -ItemType Directory -Path $outputDir -Force | Out-Null
}

Write-Host "[3/4] Membangun helper UAC lipl-hosts.exe (tanpa jendela konsol)..." -ForegroundColor Cyan
$hostsExe = Join-Path $outputDir "lipl-hosts.exe"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o $hostsExe ./cmd/lipl-hosts
if ($LASTEXITCODE -ne 0) {
    throw "Kompilasi cmd/lipl-hosts gagal."
}

$mainExe = Join-Path $outputDir "lipl.exe"
if (-not (Test-Path $mainExe)) {
    throw "Output utama build\bin\lipl.exe tidak ditemukan setelah wails build."
}

$portableSubDirs = @(
    "runtime\bin\nginx",
    "runtime\bin\php",
    "runtime\bin\mysql",
    "runtime\bin\adminer",
    "runtime\config",
    "runtime\data\mysql",
    "runtime\etc\nginx\sites-enabled",
    "runtime\etc\ssl",
    "runtime\logs",
    "runtime\tmp"
)

if ($InitPortableLayout) {
    Write-Host "[4/4] Menyiapkan kerangka folder portabel build\bin\runtime..." -ForegroundColor Cyan
    foreach ($sub in $portableSubDirs) {
        New-Item -ItemType Directory -Path (Join-Path $outputDir $sub) -Force | Out-Null
    }
} else {
    Write-Host "[4/4] Memverifikasi hasil build..." -ForegroundColor Cyan
}

$mainSizeMB = [Math]::Round((Get-Item $mainExe).Length / 1MB, 2)
$hostsSizeMB = [Math]::Round((Get-Item $hostsExe).Length / 1MB, 2)

Write-Host "`nBuild produksi lipl v$Version selesai (folder build\bin\runtime tetap terjaga):" -ForegroundColor Green
Write-Host ("  - {0} ({1} MB)" -f $mainExe, $mainSizeMB)
Write-Host ("  - {0} ({1} MB)" -f $hostsExe, $hostsSizeMB)

if ($PackageRelease) {
    $variant = if ($IncludeBinaries) { "full" } else { "lite" }
    $distDir = Join-Path (Get-Location).Path "dist"
    $stageDir = Join-Path (Get-Location).Path ("runtime\tmp\release-stage-" + [Guid]::NewGuid().ToString("N"))
    $zipPath = Join-Path $distDir ("lipl-v{0}-windows-amd64-{1}.zip" -f $Version, $variant)

    New-Item -ItemType Directory -Path $distDir, $stageDir -Force | Out-Null

    try {
        Write-Host "`nMengemas rilis portabel ($variant) ke $zipPath..." -ForegroundColor Cyan
        Copy-Item -Path $mainExe, $hostsExe -Destination $stageDir -Force

        foreach ($sub in $portableSubDirs) {
            New-Item -ItemType Directory -Path (Join-Path $stageDir $sub) -Force | Out-Null
        }

        if ($IncludeBinaries) {
            $srcRuntimeBin = Join-Path $outputDir "runtime\bin"
            if (-not (Test-Path $srcRuntimeBin)) {
                throw "Flag -IncludeBinaries membutuhkan folder $srcRuntimeBin yang sudah terisi."
            }
            # Salin binary server tanpa junction php\current agar tidak menggandakan isi ZIP.
            & robocopy $srcRuntimeBin (Join-Path $stageDir "runtime\bin") /E /R:1 /W:1 /XD "current" /NFL /NDL /NJH /NJS /NC /NS /NP | Out-Null
            if ($LASTEXITCODE -ge 8) {
                throw "robocopy gagal menyalin runtime\bin untuk paket rilis (kode $LASTEXITCODE)."
            }
        }

        $readmeContent = @"
lipl v$Version - Lingkungan Pengembangan Lokal Portabel (Windows x64)
=====================================================================

Cara Menjalankan:
1. Ekstrak seluruh isi arsip ini ke folder bebas (contoh: D:\lipl).
2. Klik ganda lipl.exe.
3. Jika menggunakan paket lite, tarik arsip ZIP resmi PHP NTS, Nginx, dan MySQL
   ke tab Modul & Versi (atau salin ke runtime\bin\).
4. Buka tab Beranda, klik "Jalankan Setup Awal Otomatis", lalu klik "Start All".
5. Buka tab Proyek, tarik folder Laravel/PHP dari drive mana saja untuk auto-vhost .test.
"@
        $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
        [System.IO.File]::WriteAllText((Join-Path $stageDir "README-PORTABLE.txt"), $readmeContent, $utf8NoBom)

        if (Test-Path $zipPath) {
            Remove-Item -Path $zipPath -Force
        }
        Compress-Archive -Path (Join-Path $stageDir "*") -DestinationPath $zipPath -CompressionLevel Optimal

        $zipSizeMB = [Math]::Round((Get-Item $zipPath).Length / 1MB, 2)
        Write-Host ("Paket rilis berhasil dibuat: {0} ({1} MB)" -f $zipPath, $zipSizeMB) -ForegroundColor Green
    } finally {
        if (Test-Path $stageDir) {
            Remove-Item -Path $stageDir -Recurse -Force
        }
    }
}