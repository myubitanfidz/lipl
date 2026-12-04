//go:build windows

package main

import (
    "os"
    "path/filepath"
    "strings"
    "testing"
)

func TestAppDashboardProjectsAndLogsIntegration(t *testing.T) {
    baseDir := t.TempDir()
    runtimeRoot := filepath.Join(baseDir, "runtime")

    // Siapkan stub adminer.php untuk memverifikasi auto-vhost db.test dan launcher index.php.
    adminerDir := filepath.Join(runtimeRoot, "bin", "adminer")
    if err := os.MkdirAll(adminerDir, 0o755); err != nil {
        t.Fatalf("gagal membuat folder adminer uji: %v", err)
    }
    if err := os.WriteFile(filepath.Join(adminerDir, "adminer.php"), []byte("<?php // stub"), 0o644); err != nil {
        t.Fatalf("gagal membuat stub adminer.php: %v", err)
    }

    app := newAppWithRuntimeRoot(runtimeRoot)

    dash, err := app.GetDashboardState()
    if err != nil {
        t.Fatalf("GetDashboardState gagal: %v", err)
    }
    if len(dash.Services) != 3 {
        t.Fatalf("seharusnya ada 3 layanan inti (nginx, php, mysql), dapat %d", len(dash.Services))
    }
    if dash.Ready {
        t.Fatalf("dashboard seharusnya belum Ready saat binary runtime kosong")
    }

    dbInfo, err := app.GetDatabaseInfo()
    if err != nil || !dbInfo.AdminerAvailable || dbInfo.AdminerDomain != "db.test" {
        t.Fatalf("GetDatabaseInfo Adminer tidak sesuai: %+v (%v)", dbInfo, err)
    }

    projectDir := filepath.Join(baseDir, "projects", "portal-uks")
    if err := os.MkdirAll(filepath.Join(projectDir, "public"), 0o755); err != nil {
        t.Fatalf("gagal membuat folder proyek uji: %v", err)
    }
    if err := os.WriteFile(filepath.Join(projectDir, "artisan"), []byte("#!/usr/bin/env php\n"), 0o644); err != nil {
        t.Fatalf("gagal membuat artisan uji: %v", err)
    }
    if err := os.WriteFile(filepath.Join(projectDir, "public", "index.php"), []byte("<?php echo 'hi';"), 0o644); err != nil {
        t.Fatalf("gagal membuat public/index.php uji: %v", err)
    }

    addRes, err := app.AddProject(projectDir, "")
    if err != nil {
        t.Fatalf("AddProject gagal: %v", err)
    }
    if addRes.Project == nil || addRes.Project.Domain != "portal-uks.test" || addRes.Project.Framework != "laravel" {
        t.Fatalf("hasil AddProject tidak sesuai: %+v", addRes.Project)
    }

    vhostFile := filepath.Join(runtimeRoot, "etc", "nginx", "sites-enabled", "auto.portal-uks.test.conf")
    if _, err := os.Stat(vhostFile); err != nil {
        t.Fatalf("file vhost %s seharusnya terbentuk: %v", vhostFile, err)
    }

    adminerVHost := filepath.Join(runtimeRoot, "etc", "nginx", "sites-enabled", "auto.db.test.conf")
    if _, err := os.Stat(adminerVHost); err != nil {
        t.Fatalf("vhost Adminer %s seharusnya otomatis terbentuk: %v", adminerVHost, err)
    }
    if _, err := os.Stat(filepath.Join(adminerDir, "index.php")); err != nil {
        t.Fatalf("peluncur index.php Adminer seharusnya otomatis terbentuk: %v", err)
    }

    sslRes, err := app.ToggleProjectSSL(addRes.Project.ID, true)
    if err != nil {
        t.Fatalf("ToggleProjectSSL(true) gagal: %v", err)
    }
    if sslRes.Project == nil || !sslRes.Project.SSLEnabled {
        t.Fatalf("proyek seharusnya berstatus SSLEnabled=true")
    }

    certFile := filepath.Join(runtimeRoot, "etc", "ssl", "portal-uks.test.crt")
    if _, err := os.Stat(certFile); err != nil {
        t.Fatalf("sertifikat domain %s seharusnya terbentuk: %v", certFile, err)
    }
    vhostRaw, err := os.ReadFile(vhostFile)
    if err != nil || !strings.Contains(string(vhostRaw), "listen 127.0.0.1:443 ssl;") {
        t.Fatalf("vhost HTTPS belum memuat listen SSL:\n%s", string(vhostRaw))
    }

    movedDir := filepath.Join(baseDir, "moved", "portal-uks-v2")
    if err := os.MkdirAll(movedDir, 0o755); err != nil {
        t.Fatalf("gagal membuat folder relokasi: %v", err)
    }
    relocRes, err := app.RelocateProject(addRes.Project.ID, movedDir)
    if err != nil {
        t.Fatalf("RelocateProject gagal: %v", err)
    }
    if relocRes.Project.RootPath != movedDir {
        t.Fatalf("RootPath setelah relokasi tidak cocok: %s", relocRes.Project.RootPath)
    }

    logFile := filepath.Join(runtimeRoot, "logs", "nginx-error.log")
    if err := os.MkdirAll(filepath.Dir(logFile), 0o755); err != nil {
        t.Fatalf("gagal membuat folder logs: %v", err)
    }
    if err := os.WriteFile(logFile, []byte("err-1\nerr-2\n"), 0o644); err != nil {
        t.Fatalf("gagal menulis log uji: %v", err)
    }

    logContent, err := app.ReadLog("nginx-error", 10)
    if err != nil || len(logContent.Lines) != 2 {
        t.Fatalf("ReadLog tidak sesuai: %+v (%v)", logContent, err)
    }
    if err := app.ClearLog("nginx-error"); err != nil {
        t.Fatalf("ClearLog gagal: %v", err)
    }

    if _, err := app.RemoveProject(addRes.Project.ID); err != nil {
        t.Fatalf("RemoveProject gagal: %v", err)
    }
    if _, err := os.Stat(vhostFile); !os.IsNotExist(err) {
        t.Fatalf("file vhost seharusnya terhapus setelah RemoveProject")
    }
}

func TestAppMinimizeToTrayPreferencePersistence(t *testing.T) {
    runtimeRoot := filepath.Join(t.TempDir(), "runtime")
    app := newAppWithRuntimeRoot(runtimeRoot)

    if err := app.SetMinimizeToTray(false); err != nil {
        t.Fatalf("SetMinimizeToTray(false) gagal: %v", err)
    }

    reloaded := newAppWithRuntimeRoot(runtimeRoot)
    dash, err := reloaded.GetDashboardState()
    if err != nil {
        t.Fatalf("GetDashboardState gagal: %v", err)
    }
    if dash.Config.MinimizeToTray {
        t.Fatalf("MinimizeToTray seharusnya tersimpan sebagai false")
    }

    if err := reloaded.SetMinimizeToTray(true); err != nil {
        t.Fatalf("SetMinimizeToTray(true) gagal: %v", err)
    }
}