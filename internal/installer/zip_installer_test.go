package installer

import (
    "archive/zip"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

func createTestZip(t *testing.T, zipPath string, files map[string]string) {
    t.Helper()

    out, err := os.Create(zipPath)
    if err != nil {
        t.Fatalf("gagal membuat zip uji %s: %v", zipPath, err)
    }
    zw := zip.NewWriter(out)
    for name, body := range files {
        w, err := zw.Create(name)
        if err != nil {
            t.Fatalf("gagal menambah entri %s: %v", name, err)
        }
        if _, err := w.Write([]byte(body)); err != nil {
            t.Fatalf("gagal menulis isi entri %s: %v", name, err)
        }
    }
    if err := zw.Close(); err != nil {
        t.Fatalf("gagal menutup zip writer: %v", err)
    }
    if err := out.Close(); err != nil {
        t.Fatalf("gagal menutup file zip: %v", err)
    }
}

func TestInstallPHPZipTrimsBloatAndPreservesPHPIni(t *testing.T) {
    tmp := t.TempDir()
    binDir := filepath.Join(tmp, "bin")
    tmpDir := filepath.Join(tmp, "tmp")

    // Simulasi php.ini yang sudah ada sebelumnya agar diuji tidak tertimpa saat reinstall.
    existingTarget := filepath.Join(binDir, "php", "php-8.5.13")
    if err := os.MkdirAll(existingTarget, 0o755); err != nil {
        t.Fatalf("gagal menyiapkan target lama: %v", err)
    }
    if err := os.WriteFile(filepath.Join(existingTarget, "php.ini"), []byte("; CUSTOM_HAVENAMP_INI\n"), 0o644); err != nil {
        t.Fatalf("gagal menulis php.ini lama: %v", err)
    }

    zipPath := filepath.Join(tmp, "php-8.5.13-nts-Win32-vs17-x64.zip")
    createTestZip(t, zipPath, map[string]string{
        "php.exe":               "cli",
        "php-cgi.exe":           "cgi",
        "php.ini-development":   "[PHP]\n",
        "php.ini-production":    "skip",
        "phpdbg.exe":            "skip",
        "php8embed.lib":         "skip",
        "dev/php8.lib":          "skip",
        "ext/php_pdo_mysql.dll": "dll",
    })

    info, err := InspectZip(zipPath)
    if err != nil {
        t.Fatalf("InspectZip PHP gagal: %v", err)
    }
    if info.Kind != KindPHP || info.VersionName != "php-8.5.13" || info.KeptFiles != 4 || info.TrimmedFiles != 4 {
        t.Fatalf("hasil InspectZip PHP tidak sesuai: %+v", info)
    }

    res, err := InstallZip(InstallOptions{
        ZipPath: zipPath,
        BinDir:  binDir,
        TmpDir:  tmpDir,
    })
    if err != nil {
        t.Fatalf("InstallZip PHP gagal: %v", err)
    }

    if !fileExists(filepath.Join(res.TargetDir, "php-cgi.exe")) {
        t.Fatalf("php-cgi.exe seharusnya terpasang")
    }
    if !fileExists(filepath.Join(res.TargetDir, "ext", "php_pdo_mysql.dll")) {
        t.Fatalf("ext/php_pdo_mysql.dll seharusnya terpasang")
    }
    if fileExists(filepath.Join(res.TargetDir, "phpdbg.exe")) || fileExists(filepath.Join(res.TargetDir, "dev", "php8.lib")) {
        t.Fatalf("file sampah PHP seharusnya dipangkas")
    }

    iniRaw, err := os.ReadFile(filepath.Join(res.TargetDir, "php.ini"))
    if err != nil || string(iniRaw) != "; CUSTOM_HAVENAMP_INI\n" {
        t.Fatalf("php.ini lama seharusnya dipertahankan saat pembaruan versi sama: %q (%v)", string(iniRaw), err)
    }
}

func TestInstallNginxAndMySQLNestedZipsTrimCorrectly(t *testing.T) {
    tmp := t.TempDir()
    binDir := filepath.Join(tmp, "bin")
    tmpDir := filepath.Join(tmp, "tmp")

    nginxZip := filepath.Join(tmp, "nginx-1.30.8.zip")
    createTestZip(t, nginxZip, map[string]string{
        "nginx-1.30.8/nginx.exe":       "bin",
        "nginx-1.30.8/conf/mime.types": "types {}",
        "nginx-1.30.8/docs/README":     "skip",
        "nginx-1.30.8/contrib/vim":     "skip",
    })

    nginxRes, err := InstallZip(InstallOptions{ZipPath: nginxZip, BinDir: binDir, TmpDir: tmpDir})
    if err != nil {
        t.Fatalf("InstallZip Nginx gagal: %v", err)
    }
    if nginxRes.Kind != KindNginx || !fileExists(filepath.Join(binDir, "nginx", "nginx.exe")) {
        t.Fatalf("Nginx tidak terpasang di lokasi rata: %+v", nginxRes)
    }
    if fileExists(filepath.Join(binDir, "nginx", "docs", "README")) {
        t.Fatalf("folder docs Nginx seharusnya dipangkas")
    }

    mysqlZip := filepath.Join(tmp, "mysql-8.4.13.1-winx64.zip")
    createTestZip(t, mysqlZip, map[string]string{
        "mysql-8.4.13.1-winx64/bin/mysqld.exe":             "daemon",
        "mysql-8.4.13.1-winx64/bin/mysql.exe":              "cli",
        "mysql-8.4.13.1-winx64/bin/libcrypto-3-x64.dll":    "dll",
        "mysql-8.4.13.1-winx64/bin/mysqltest_embedded.exe": "skip",
        "mysql-8.4.13.1-winx64/bin/mysqld.pdb":             "skip",
        "mysql-8.4.13.1-winx64/lib/mysqlclient.lib":        "skip",
        "mysql-8.4.13.1-winx64/include/mysql.h":            "skip",
        "mysql-8.4.13.1-winx64/share/english/errmsg.sys":   "msg",
        "mysql-8.4.13.1-winx64/share/charsets/Index.xml":   "xml",
        "mysql-8.4.13.1-winx64/share/french/errmsg.sys":    "skip",
    })

    mysqlRes, err := InstallZip(InstallOptions{ZipPath: mysqlZip, BinDir: binDir, TmpDir: tmpDir})
    if err != nil {
        t.Fatalf("InstallZip MySQL gagal: %v", err)
    }
    if mysqlRes.Kind != KindMySQL || mysqlRes.KeptFiles != 5 || mysqlRes.TrimmedFiles != 5 {
        t.Fatalf("hasil pemangkasan MySQL tidak sesuai: %+v", mysqlRes)
    }
    if !fileExists(filepath.Join(binDir, "mysql", "bin", "mysqld.exe")) ||
        !fileExists(filepath.Join(binDir, "mysql", "bin", "libcrypto-3-x64.dll")) ||
        !fileExists(filepath.Join(binDir, "mysql", "share", "english", "errmsg.sys")) {
        t.Fatalf("file inti MySQL seharusnya tersimpan")
    }
    if fileExists(filepath.Join(binDir, "mysql", "bin", "mysqltest_embedded.exe")) ||
        fileExists(filepath.Join(binDir, "mysql", "share", "french", "errmsg.sys")) {
        t.Fatalf("file sampah MySQL seharusnya terbuang")
    }
}

func TestInspectZipRejectsZipSlipAndSourceArchives(t *testing.T) {
    tmp := t.TempDir()

    evilZip := filepath.Join(tmp, "evil-nginx.zip")
    createTestZip(t, evilZip, map[string]string{
        "nginx.exe":        "bin",
        "../../escape.txt": "bad",
    })
    if _, err := InspectZip(evilZip); err == nil {
        t.Fatalf("InspectZip seharusnya menolak arsip dengan path traversal (zip-slip)")
    }

    srcZip := filepath.Join(tmp, "php-src-php-8.5.13.zip")
    createTestZip(t, srcZip, map[string]string{
        "php-src-php-8.5.13/configure.ac":       "src",
        "php-src-php-8.5.13/main/php_version.h": "src",
    })
    if _, err := InspectZip(srcZip); err == nil {
        t.Fatalf("InspectZip seharusnya menolak arsip kode sumber php-src")
    }
}

func TestInstallZipEnforcesExtractionSizeLimits(t *testing.T) {
    origFileMax, origTotalMax := maxExtractFileBytes, maxExtractTotalBytes
    t.Cleanup(func() {
        maxExtractFileBytes = origFileMax
        maxExtractTotalBytes = origTotalMax
    })

    tmp := t.TempDir()
    binDir := filepath.Join(tmp, "bin")
    stageTmp := filepath.Join(tmp, "tmp")

    // Uji batas per-file.
    maxExtractFileBytes = 64
    maxExtractTotalBytes = 1024
    bigFileZip := filepath.Join(tmp, "nginx-1.26.0.zip")
    createTestZip(t, bigFileZip, map[string]string{
        "nginx-1.26.0/nginx.exe": strings.Repeat("A", 128),
    })
    if _, err := InstallZip(InstallOptions{
        ZipPath: bigFileZip,
        BinDir:  binDir,
        TmpDir:  stageTmp,
    }); err == nil {
        t.Fatalf("InstallZip seharusnya menolak file yang melebihi batas per-file")
    }

    // Uji batas total arsip.
    maxExtractFileBytes = 128
    maxExtractTotalBytes = 150
    bigTotalZip := filepath.Join(tmp, "nginx-1.26.1.zip")
    createTestZip(t, bigTotalZip, map[string]string{
        "nginx-1.26.1/nginx.exe":       strings.Repeat("A", 100),
        "nginx-1.26.1/conf/nginx.conf": strings.Repeat("B", 100),
    })
    if _, err := InstallZip(InstallOptions{
        ZipPath: bigTotalZip,
        BinDir:  binDir,
        TmpDir:  stageTmp,
    }); err == nil {
        t.Fatalf("InstallZip seharusnya menolak arsip yang melebihi batas total ekstraksi")
    }
}