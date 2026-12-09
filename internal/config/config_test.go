package config

import (
    "encoding/json"
    "path/filepath"
    "strings"
    "testing"
)

func TestValidateAppConfig(t *testing.T) {
    valid := DefaultAppConfig()
    if err := Validate(valid); err != nil {
        t.Fatalf("DefaultAppConfig seharusnya valid, dapat error: %v", err)
    }

    clashHTTPS := DefaultAppConfig()
    clashHTTPS.Ports.HTTPS = 80
    if err := Validate(clashHTTPS); err == nil {
        t.Fatalf("bentrok port HTTP dan HTTPS seharusnya ditolak")
    }

    clashPHPRange := DefaultAppConfig()
    clashPHPRange.Ports.PHPCGIBase = 3304
    clashPHPRange.PHPPoolWorkers = 4 // mencakup 3304, 3305, 3306 (bentrok MySQL)
    if err := Validate(clashPHPRange); err == nil {
        t.Fatalf("bentrok rentang port PHP dengan MySQL seharusnya ditolak")
    }

    tooManyWorkers := DefaultAppConfig()
    tooManyWorkers.PHPPoolWorkers = 32
    if err := Validate(tooManyWorkers); err == nil {
        t.Fatalf("worker PHP melebihi batas maksimal seharusnya ditolak")
    }

    overflowPort := DefaultAppConfig()
    overflowPort.Ports.PHPCGIBase = 65534
    overflowPort.PHPPoolWorkers = 4
    if err := Validate(overflowPort); err == nil {
        t.Fatalf("rentang port PHP melebihi 65535 seharusnya ditolak")
    }

    validNgrok := DefaultAppConfig()
    validNgrok.ShareProvider = ProviderNgrok
    if err := Validate(validNgrok); err != nil {
        t.Fatalf("ShareProvider ngrok seharusnya valid, dapat error: %v", err)
    }

    emptyProvider := DefaultAppConfig()
    emptyProvider.ShareProvider = ""
    if err := Validate(emptyProvider); err != nil {
        t.Fatalf("ShareProvider kosong seharusnya valid sebagai bawaan, dapat error: %v", err)
    }

    invalidProvider := DefaultAppConfig()
    invalidProvider.ShareProvider = "localtunnel"
    if err := Validate(invalidProvider); err == nil {
        t.Fatalf("ShareProvider tidak dikenal seharusnya ditolak oleh Validate")
    }
}

func TestSaveLoadRoundTripsShareProviderAndHidesNgrokTokenFromJSONMarshal(t *testing.T) {
    tmpDir := t.TempDir()
    cfgPath := filepath.Join(tmpDir, "config", "app.json")

    const secretToken = "2abcXYZ_secret_ngrok_token_987654321"
    cfg := DefaultAppConfig()
    cfg.ShareProvider = "  NGROK  "
    cfg.SetNgrokAuthToken("  " + secretToken + "  ")

    if !cfg.HasNgrokAuthToken() || cfg.NgrokAuthToken() != secretToken {
        t.Fatalf("SetNgrokAuthToken tidak menyimpan token yang sudah di-trim dengan benar")
    }

    ipcBytes, err := json.Marshal(cfg)
    if err != nil {
        t.Fatalf("json.Marshal(AppConfig) gagal: %v", err)
    }
    if strings.Contains(string(ipcBytes), secretToken) || strings.Contains(string(ipcBytes), "ngrokAuthToken") {
        t.Fatalf("json.Marshal(AppConfig) TIDAK BOLEH membocorkan ngrokAuthToken ke UI: %s", string(ipcBytes))
    }

    if err := Save(cfgPath, cfg); err != nil {
        t.Fatalf("Save gagal: %v", err)
    }

    loaded, err := Load(cfgPath)
    if err != nil {
        t.Fatalf("Load gagal: %v", err)
    }
    if loaded.ShareProvider != ProviderNgrok {
        t.Fatalf("ShareProvider setelah Load = %q, harap %q", loaded.ShareProvider, ProviderNgrok)
    }
    if !loaded.HasNgrokAuthToken() || loaded.NgrokAuthToken() != secretToken {
        t.Fatalf("NgrokAuthToken setelah Load tidak cocok: has=%v got=%q", loaded.HasNgrokAuthToken(), loaded.NgrokAuthToken())
    }

    loadedIPCBytes, err := json.Marshal(loaded)
    if err != nil {
        t.Fatalf("json.Marshal(loaded) gagal: %v", err)
    }
    if strings.Contains(string(loadedIPCBytes), secretToken) || strings.Contains(string(loadedIPCBytes), "ngrokAuthToken") {
        t.Fatalf("json.Marshal(loaded) membocorkan ngrokAuthToken: %s", string(loadedIPCBytes))
    }
}
