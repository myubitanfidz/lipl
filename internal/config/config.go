package config

import (
    "encoding/json"
    "errors"
    "fmt"
    "os"
    "path/filepath"
)

const (
    CurrentSchemaVersion = "0.1.0"
    DefaultHTTPPort      = 80
    DefaultHTTPSPort     = 443
    DefaultMySQLPort     = 3306
    DefaultPHPCGIBase    = 9001
    DefaultPHPWorkers    = 4
)

// PortsConfig menyimpan daftar port TCP yang dipakai layanan inti lipl.
type PortsConfig struct {
    HTTP       int `json:"http"`
    HTTPS      int `json:"https"`
    MySQL      int `json:"mysql"`
    PHPCGIBase int `json:"phpCgiBase"`
}

// AppConfig menyimpan preferensi global aplikasi pada runtime/config/app.json.
type AppConfig struct {
    Version           string      `json:"version"`
    FirstRunCompleted bool        `json:"firstRunCompleted"`
    ActiveWebServer   string      `json:"activeWebServer"`
    ActivePHPVersion  string      `json:"activePhpVersion"`
    Ports             PortsConfig `json:"ports"`
    PHPPoolWorkers    int         `json:"phpPoolWorkers"`
    SyncUserPath      bool        `json:"syncUserPath"`
    MinimizeToTray    bool        `json:"minimizeToTray"`
}

// DefaultAppConfig mengembalikan konfigurasi awal yang siap pakai tanpa ubah manual.
func DefaultAppConfig() AppConfig {
    return AppConfig{
        Version:           CurrentSchemaVersion,
        FirstRunCompleted: false,
        ActiveWebServer:   "nginx",
        ActivePHPVersion:  "",
        Ports: PortsConfig{
            HTTP:       DefaultHTTPPort,
            HTTPS:      DefaultHTTPSPort,
            MySQL:      DefaultMySQLPort,
            PHPCGIBase: DefaultPHPCGIBase,
        },
        PHPPoolWorkers: DefaultPHPWorkers,
        SyncUserPath:   true,
        MinimizeToTray: true,
    }
}

// Load membaca app.json dari filePath atau mengembalikan nilai bawaan jika file belum ada.
func Load(filePath string) (AppConfig, error) {
    if filePath == "" {
        return AppConfig{}, errors.New("path file konfigurasi tidak boleh kosong")
    }

    cfg := DefaultAppConfig()
    raw, err := os.ReadFile(filePath)
    if err != nil {
        if errors.Is(err, os.ErrNotExist) {
            return cfg, nil
        }
        return AppConfig{}, fmt.Errorf("gagal membaca konfigurasi %s: %w", filePath, err)
    }
    if len(raw) == 0 {
        return cfg, nil
    }

    if err := json.Unmarshal(raw, &cfg); err != nil {
        return AppConfig{}, fmt.Errorf("format JSON konfigurasi %s rusak: %w", filePath, err)
    }

    normalizeDefaults(&cfg)
    return cfg, nil
}

// Save menyimpan AppConfig secara atomik melalui file sementara agar tidak korup saat crash.
func Save(filePath string, cfg AppConfig) error {
    if filePath == "" {
        return errors.New("path file konfigurasi tidak boleh kosong")
    }
    normalizeDefaults(&cfg)

    if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
        return fmt.Errorf("gagal membuat direktori konfigurasi: %w", err)
    }

    payload, err := json.MarshalIndent(cfg, "", "  ")
    if err != nil {
        return fmt.Errorf("gagal menyusun JSON konfigurasi: %w", err)
    }
    payload = append(payload, '\n')

    tmpPath := filePath + ".tmp"
    if err := os.WriteFile(tmpPath, payload, 0o644); err != nil {
        return fmt.Errorf("gagal menulis file sementara konfigurasi: %w", err)
    }
    if err := os.Rename(tmpPath, filePath); err != nil {
        _ = os.Remove(tmpPath)
        return fmt.Errorf("gagal mengganti file konfigurasi secara atomik: %w", err)
    }
    return nil
}

func normalizeDefaults(cfg *AppConfig) {
    if cfg.Version == "" {
        cfg.Version = CurrentSchemaVersion
    }
    if cfg.ActiveWebServer == "" {
        cfg.ActiveWebServer = "nginx"
    }
    if cfg.Ports.HTTP <= 0 {
        cfg.Ports.HTTP = DefaultHTTPPort
    }
    if cfg.Ports.HTTPS <= 0 {
        cfg.Ports.HTTPS = DefaultHTTPSPort
    }
    if cfg.Ports.MySQL <= 0 {
        cfg.Ports.MySQL = DefaultMySQLPort
    }
    if cfg.Ports.PHPCGIBase <= 0 {
        cfg.Ports.PHPCGIBase = DefaultPHPCGIBase
    }
    if cfg.PHPPoolWorkers <= 0 {
        cfg.PHPPoolWorkers = DefaultPHPWorkers
    }
}