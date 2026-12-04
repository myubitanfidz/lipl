param(
    [switch]$SkipTests,
    [switch]$InitPortableLayout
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

if ($InitPortableLayout) {
    Write-Host "[4/4] Menyiapkan kerangka folder portabel build\bin\runtime..." -ForegroundColor Cyan
    $portableDirs = @(
        "build\bin\runtime\bin\nginx",
        "build\bin\runtime\bin\php",
        "build\bin\runtime\bin\mysql",
        "build\bin\runtime\bin\adminer",
        "build\bin\runtime\config",
        "build\bin\runtime\data\mysql",
        "build\bin\runtime\etc\nginx\sites-enabled",
        "build\bin\runtime\etc\ssl",
        "build\bin\runtime\logs",
        "build\bin\runtime\tmp"
    )
    foreach ($dir in $portableDirs) {
        New-Item -ItemType Directory -Path $dir -Force | Out-Null
    }
} else {
    Write-Host "[4/4] Memverifikasi hasil build..." -ForegroundColor Cyan
}

$mainSizeMB = [Math]::Round((Get-Item $mainExe).Length / 1MB, 2)
$hostsSizeMB = [Math]::Round((Get-Item $hostsExe).Length / 1MB, 2)

Write-Host "`nBuild produksi lipl selesai (folder build\bin\runtime tetap terjaga):" -ForegroundColor Green
Write-Host ("  - {0} ({1} MB)" -f $mainExe, $mainSizeMB)
Write-Host ("  - {0} ({1} MB)" -f $hostsExe, $hostsSizeMB)