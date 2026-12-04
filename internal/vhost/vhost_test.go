package vhost

import (
    "os"
    "path/filepath"
    "strings"
    "testing"
)

func TestValidateDomainRejectsUnsafeInput(t *testing.T) {
    validCases := []string{
        "uks-digital.test",
        "api.proyek1.test",
        "db.test",
    }
    for _, domain := range validCases {
        if err := ValidateDomain(domain); err != nil {
            t.Fatalf("domain valid %q seharusnya lolos, dapat error: %v", domain, err)
        }
    }

    invalidCases := []string{
        "",
        "localhost",
        "UpperCase.test",
        "spasi nama.test",
        "injeksi.test\n127.0.0.1 evil.com",
        "-awal-dash.test",
        "tanda;titik-koma.test",
    }
    for _, domain := range invalidCases {
        if err := ValidateDomain(domain); err == nil {
            t.Fatalf("domain tidak valid %q seharusnya ditolak", domain)
        }
    }
}

func TestSyncHostsContentPreservesManualEntries(t *testing.T) {
    initial := "# Komentar bawaan Windows\r\n127.0.0.1 localhost\r\n192.168.1.50 nas.local\r\n"

    firstPass, err := SyncHostsContent(initial, []string{"proyek-b.test", "proyek-a.test", "proyek-a.test"})
    if err != nil {
        t.Fatalf("SyncHostsContent pertama gagal: %v", err)
    }

    for _, mustExist := range []string{
        "127.0.0.1 localhost",
        "192.168.1.50 nas.local",
        HostsBlockStart,
        "127.0.0.1   proyek-a.test",
        "127.0.0.1   proyek-b.test",
        HostsBlockEnd,
    } {
        if !strings.Contains(firstPass, mustExist) {
            t.Fatalf("hasil hosts tidak memuat %q:\n%s", mustExist, firstPass)
        }
    }

    cleared, err := SyncHostsContent(firstPass, nil)
    if err != nil {
        t.Fatalf("SyncHostsContent kosong gagal: %v", err)
    }
    if strings.Contains(cleared, HostsBlockStart) || strings.Contains(cleared, "proyek-a.test") {
        t.Fatalf("blok LIPL seharusnya terhapus saat daftar domain kosong:\n%s", cleared)
    }
    if !strings.Contains(cleared, "192.168.1.50 nas.local") {
        t.Fatalf("entri manual pengguna ikut terhapus:\n%s", cleared)
    }
}

func TestSyncHostsFileHandlesReadOnlyAndHasManagedDomain(t *testing.T) {
    hostsPath := filepath.Join(t.TempDir(), "hosts")
    if err := os.WriteFile(hostsPath, []byte("127.0.0.1 localhost\r\n"), 0o644); err != nil {
        t.Fatalf("gagal membuat file hosts uji: %v", err)
    }
    if err := os.Chmod(hostsPath, 0o444); err != nil {
        t.Fatalf("gagal mengatur atribut read-only: %v", err)
    }
    t.Cleanup(func() {
        _ = os.Chmod(hostsPath, 0o644)
    })

    if HasManagedDomain(hostsPath, "db.test") {
        t.Fatalf("db.test seharusnya belum terdeteksi sebelum sinkronisasi")
    }

    if err := SyncHostsFile(hostsPath, []string{"toko.test", "db.test"}); err != nil {
        t.Fatalf("SyncHostsFile gagal pada file read-only: %v", err)
    }

    if !HasManagedDomain(hostsPath, "db.test") || !HasManagedDomain(hostsPath, "toko.test") {
        t.Fatalf("HasManagedDomain gagal mendeteksi domain yang baru ditulis")
    }
    if !fileExists(hostsPath + ".lipl.bak") {
        t.Fatalf("file cadangan .lipl.bak seharusnya terbentuk")
    }
}

func TestRegistryAddDetectLaravelAndRelocate(t *testing.T) {
    baseDir := t.TempDir()
    registryPath := filepath.Join(baseDir, "config", "projects.json")

    laravelDir := filepath.Join(baseDir, "drive_d", "UKS Digital")
    if err := os.MkdirAll(filepath.Join(laravelDir, "public"), 0o755); err != nil {
        t.Fatalf("gagal membuat struktur Laravel uji: %v", err)
    }
    if err := os.WriteFile(filepath.Join(laravelDir, "artisan"), []byte("#!/usr/bin/env php\n"), 0o644); err != nil {
        t.Fatalf("gagal membuat file artisan uji: %v", err)
    }
    if err := os.WriteFile(filepath.Join(laravelDir, "public", "index.php"), []byte("<?php echo 'ok';"), 0o644); err != nil {
        t.Fatalf("gagal membuat public/index.php uji: %v", err)
    }

    reg, err := NewRegistry(registryPath)
    if err != nil {
        t.Fatalf("gagal membuat Registry: %v", err)
    }

    project, err := reg.Add(laravelDir, "")
    if err != nil {
        t.Fatalf("Add proyek Laravel gagal: %v", err)
    }
    if project.Domain != "uks-digital.test" {
        t.Fatalf("domain tidak sesuai: dapat %q, harap %q", project.Domain, "uks-digital.test")
    }
    if project.Framework != FrameworkLaravel {
        t.Fatalf("framework tidak terdeteksi Laravel: dapat %q", project.Framework)
    }
    if filepath.Base(project.DocumentRoot) != "public" {
        t.Fatalf("documentRoot Laravel seharusnya mengarah ke folder public: dapat %q", project.DocumentRoot)
    }

    relocatedDir := filepath.Join(baseDir, "drive_e", "uks-moved")
    if err := os.MkdirAll(relocatedDir, 0o755); err != nil {
        t.Fatalf("gagal membuat folder relokasi: %v", err)
    }
    if err := os.WriteFile(filepath.Join(relocatedDir, "index.php"), []byte("<?php"), 0o644); err != nil {
        t.Fatalf("gagal membuat index.php relokasi: %v", err)
    }

    moved, err := reg.Relocate(project.ID, relocatedDir)
    if err != nil {
        t.Fatalf("Relocate proyek gagal: %v", err)
    }
    if moved.Domain != project.Domain {
        t.Fatalf("Relocate tidak boleh mengubah domain proyek: dapat %q", moved.Domain)
    }
    if moved.Framework != FrameworkPHP || moved.DocumentRoot != relocatedDir {
        t.Fatalf("Relocate seharusnya memperbarui documentRoot & framework: %+v", moved)
    }

    sslUpdated, err := reg.SetSSL(project.ID, true)
    if err != nil || !sslUpdated.SSLEnabled {
        t.Fatalf("SetSSL(true) gagal: %+v (%v)", sslUpdated, err)
    }

    reloaded, err := NewRegistry(registryPath)
    if err != nil {
        t.Fatalf("gagal memuat ulang Registry: %v", err)
    }
    got, ok := reloaded.Get(project.ID)
    if !ok || got.RootPath != relocatedDir || !got.SSLEnabled {
        t.Fatalf("proyek setelah reload tidak cocok: %+v", got)
    }
}

func TestNginxGeneratorSyncHTTPHTTPSAndAdminer(t *testing.T) {
    baseDir := t.TempDir()
    sitesDir := filepath.Join(baseDir, "etc", "nginx", "sites-enabled")
    confDir := filepath.Join(baseDir, "etc", "nginx")
    sslDir := filepath.Join(baseDir, "etc", "ssl")
    adminerDir := filepath.Join(baseDir, "bin", "adminer")

    for _, dir := range []string{sitesDir, adminerDir} {
        if err := os.MkdirAll(dir, 0o755); err != nil {
            t.Fatalf("gagal membuat folder uji: %v", err)
        }
    }

    if err := os.WriteFile(filepath.Join(adminerDir, "adminer.php"), []byte("<?php // stub"), 0o644); err != nil {
        t.Fatalf("gagal membuat stub adminer.php: %v", err)
    }

    customFile := filepath.Join(sitesDir, "custom-manual.conf")
    staleFile := filepath.Join(sitesDir, "auto.proyek-lama.test.conf")
    if err := os.WriteFile(customFile, []byte("# aturan manual"), 0o644); err != nil {
        t.Fatalf("gagal membuat file custom: %v", err)
    }
    if err := os.WriteFile(staleFile, []byte("# vhost lama"), 0o644); err != nil {
        t.Fatalf("gagal membuat file stale: %v", err)
    }

    gen, err := NewNginxGenerator(NginxGeneratorConfig{
        SitesEnabledDir: sitesDir,
        NginxConfDir:    confDir,
        SSLDir:          sslDir,
        AdminerDir:      adminerDir,
        HTTPPort:        80,
        HTTPSPort:       443,
    })
    if err != nil {
        t.Fatalf("gagal membuat NginxGenerator: %v", err)
    }

    projects := []Project{
        {
            ID:           "prj_app",
            Name:         "app",
            Domain:       "app.test",
            RootPath:     filepath.Join(baseDir, "app"),
            DocumentRoot: filepath.Join(baseDir, "app", "public"),
            Framework:    FrameworkLaravel,
            SSLEnabled:   true,
            AutoManaged:  true,
        },
    }

    if err := gen.SyncAll(projects); err != nil {
        t.Fatalf("SyncAll Nginx gagal: %v", err)
    }

    generatedPath := filepath.Join(sitesDir, "auto.app.test.conf")
    raw, err := os.ReadFile(generatedPath)
    if err != nil {
        t.Fatalf("vhost auto.app.test.conf tidak terbentuk: %v", err)
    }
    content := string(raw)
    for _, expected := range []string{
        "return 301 https://$host$request_uri;",
        "listen 127.0.0.1:443 ssl;",
        "http2 on;",
        "app.test.crt",
        "app.test.key",
        "fastcgi_param HTTPS on;",
        "fastcgi_pass lipl_php_pool;",
    } {
        if !strings.Contains(content, expected) {
            t.Fatalf("vhost HTTPS tidak memuat %q:\n%s", expected, content)
        }
    }

    adminerVHost := filepath.Join(sitesDir, "auto.db.test.conf")
    adminerRaw, err := os.ReadFile(adminerVHost)
    if err != nil {
        t.Fatalf("vhost auto.db.test.conf seharusnya terbentuk otomatis: %v", err)
    }
    if !strings.Contains(string(adminerRaw), "server_name db.test;") {
        t.Fatalf("vhost Adminer tidak memuat server_name db.test:\n%s", string(adminerRaw))
    }
    if !fileExists(filepath.Join(adminerDir, "index.php")) {
        t.Fatalf("peluncur index.php Adminer seharusnya otomatis dibuat")
    }

    if fileExists(staleFile) {
        t.Fatalf("file stale %s seharusnya otomatis dihapus", staleFile)
    }
    if !fileExists(customFile) {
        t.Fatalf("file konfigurasi manual %s tidak boleh dihapus", customFile)
    }
}