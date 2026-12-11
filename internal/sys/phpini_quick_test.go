package sys

import (
    "os"
    "path/filepath"
    "strings"
    "testing"
)

func TestReadPHPQuickConfigDefaultsAndLastActiveWins(t *testing.T) {
    iniPath := filepath.Join(t.TempDir(), "php.ini")
    content := strings.Join([]string{
        "[PHP]",
        "; upload_max_filesize = 2M",
        "; display_errors = On",
        "upload_max_filesize = 16M",
        "upload_max_filesize = 128M ; batas akhir aktif",
        "display_errors = yes",
    }, "\n")
    if err := os.WriteFile(iniPath, []byte(content), 0o644); err != nil {
        t.Fatalf("gagal menulis php.ini uji: %v", err)
    }

    cfg, err := ReadPHPQuickConfig(iniPath)
    if err != nil {
        t.Fatalf("ReadPHPQuickConfig gagal: %v", err)
    }

    if cfg.UploadMaxFilesize != "128M" {
        t.Fatalf("uploadMaxFilesize salah: dapat %q, ingin 128M", cfg.UploadMaxFilesize)
    }
    if cfg.PostMaxSize != "64M" {
        t.Fatalf("postMaxSize fallback salah: dapat %q, ingin 64M", cfg.PostMaxSize)
    }
    if cfg.MemoryLimit != "256M" {
        t.Fatalf("memoryLimit fallback salah: dapat %q, ingin 256M", cfg.MemoryLimit)
    }
    if !cfg.DisplayErrors {
        t.Fatalf("displayErrors seharusnya true untuk nilai 'yes'")
    }
}

func TestUpdatePHPQuickConfigPreservesCommentsAndSyncsPostMaxSize(t *testing.T) {
    dir := t.TempDir()
    iniPath := filepath.Join(dir, "php.ini")
    initial := strings.Join([]string{
        "; Komentar header penting",
        "[PHP]",
        "upload_max_filesize = 8M ; komentar inline upload",
        "upload_max_filesize = 16M ; baris aktif terakhir",
        "; post_max_size = 8M ; komentar inline post",
        "memory_limit = 128M",
        "; >>> HAVENAMP_CUSTOM_BLOCK",
        "opcache.enable=1",
        "; <<< HAVENAMP_CUSTOM_BLOCK",
    }, "\r\n") + "\r\n"

    if err := os.WriteFile(iniPath, []byte(initial), 0o644); err != nil {
        t.Fatalf("gagal menulis php.ini uji: %v", err)
    }

    updated, err := UpdatePHPQuickConfig(iniPath, PHPQuickConfig{
        UploadMaxFilesize: " 256m ",
        PostMaxSize:       "2M", // harus dioverride sama dengan UploadMaxFilesize
        MemoryLimit:       " 1g ",
        DisplayErrors:     true,
    })
    if err != nil {
        t.Fatalf("UpdatePHPQuickConfig gagal: %v", err)
    }

    if updated.UploadMaxFilesize != "256M" || updated.PostMaxSize != "256M" || updated.MemoryLimit != "1G" || !updated.DisplayErrors {
        t.Fatalf("nilai ter-normalisasi tidak sesuai: %+v", updated)
    }

    raw, err := os.ReadFile(iniPath)
    if err != nil {
        t.Fatalf("gagal membaca php.ini hasil: %v", err)
    }
    text := string(raw)

    if !strings.Contains(text, "\r\n") {
        t.Fatalf("akhiran baris CRLF seharusnya dipertahankan")
    }
    for _, want := range []string{
        "; Komentar header penting",
        "upload_max_filesize = 8M ; komentar inline upload",
        "upload_max_filesize = 256M ; baris aktif terakhir",
        "post_max_size = 256M ; komentar inline post",
        "memory_limit = 1G",
        "display_errors = On",
        "; >>> HAVENAMP_CUSTOM_BLOCK",
        "opcache.enable=1",
        "; <<< HAVENAMP_CUSTOM_BLOCK",
    } {
        if !strings.Contains(text, want) {
            t.Fatalf("php.ini hasil tidak memuat %q:\n%s", want, text)
        }
    }

    if _, err := os.Stat(iniPath + ".tmp"); !os.IsNotExist(err) {
        t.Fatalf("file sementara .tmp seharusnya sudah bersih")
    }

    // Pastikan terbaca ulang dengan konsisten.
    readBack, err := ReadPHPQuickConfig(iniPath)
    if err != nil {
        t.Fatalf("ReadPHPQuickConfig ulang gagal: %v", err)
    }
    if readBack != updated {
        t.Fatalf("hasil baca ulang tidak cocok: dapat %+v, ingin %+v", readBack, updated)
    }
}

func TestUpdatePHPQuickConfigValidation(t *testing.T) {
    iniPath := filepath.Join(t.TempDir(), "php.ini")
    if err := os.WriteFile(iniPath, []byte("[PHP]\nmemory_limit = 256M\n"), 0o644); err != nil {
        t.Fatalf("gagal menulis php.ini uji: %v", err)
    }

    // memory_limit = -1 harus diterima.
    got, err := UpdatePHPQuickConfig(iniPath, PHPQuickConfig{
        UploadMaxFilesize: "64M",
        MemoryLimit:       "-1",
        DisplayErrors:     false,
    })
    if err != nil {
        t.Fatalf("memory_limit=-1 seharusnya valid: %v", err)
    }
    if got.MemoryLimit != "-1" {
        t.Fatalf("memoryLimit salah: dapat %q, ingin -1", got.MemoryLimit)
    }

    badCases := []PHPQuickConfig{
        {UploadMaxFilesize: "0M", MemoryLimit: "256M"},
        {UploadMaxFilesize: "-1", MemoryLimit: "256M"},
        {UploadMaxFilesize: "64X", MemoryLimit: "256M"},
        {UploadMaxFilesize: "64M", MemoryLimit: "0M"},
        {UploadMaxFilesize: "64M", MemoryLimit: "-2"},
        {UploadMaxFilesize: "64M", MemoryLimit: "abc"},
    }
    for _, tc := range badCases {
        if _, err := UpdatePHPQuickConfig(iniPath, tc); err == nil {
            t.Fatalf("input tidak valid %+v seharusnya ditolak", tc)
        }
    }
}
