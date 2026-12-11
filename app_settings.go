//go:build windows

package main

import (
    "fmt"
    "os"
    "path/filepath"

    "havenamp/internal/config"
    "havenamp/internal/setup"
    "havenamp/internal/sys"
)

// SettingsPayload membawa nilai pengaturan yang dikirim dari formulir halaman Pengaturan.
type SettingsPayload struct {
    HTTPPort       int  `json:"httpPort"`
    HTTPSPort      int  `json:"httpsPort"`
    MySQLPort      int  `json:"mysqlPort"`
    PHPCGIBasePort int  `json:"phpCgiBasePort"`
    PHPPoolWorkers int  `json:"phpPoolWorkers"`
    SyncUserPath   bool `json:"syncUserPath"`
    MinimizeToTray bool `json:"minimizeToTray"`
}

// SettingsResult merangkum konfigurasi tersimpan beserta layanan yang direstart otomatis.
type SettingsResult struct {
    Config     config.AppConfig `json:"config"`
    Restarted  []string         `json:"restarted,omitempty"`
    Warnings   []string         `json:"warnings,omitempty"`
    PathSynced bool             `json:"pathSynced"`
}

// GetSettings mengembalikan konfigurasi aplikasi aktif saat ini.
func (a *App) GetSettings() (config.AppConfig, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return config.AppConfig{}, err
    }
    cfg := a.cfg
    a.stateMu.RUnlock()

    return cfg, nil
}

// UpdateSettings memvalidasi perubahan port dan worker, menyimpan ke app.json,
// mencetak ulang file konfigurasi terdampak, dan merestart layanan terkait jika aktif.
func (a *App) UpdateSettings(input SettingsPayload) (SettingsResult, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return SettingsResult{}, err
    }
    prevCfg := a.cfg
    paths := a.paths
    prevNginx := a.nginx
    prevPHP := a.php
    prevMySQL := a.mysql
    registry := a.registry
    a.stateMu.RUnlock()

    nextCfg := prevCfg
    nextCfg.Version = config.CurrentSchemaVersion
    nextCfg.Ports = config.PortsConfig{
        HTTP:       input.HTTPPort,
        HTTPS:      input.HTTPSPort,
        MySQL:      input.MySQLPort,
        PHPCGIBase: input.PHPCGIBasePort,
    }
    nextCfg.PHPPoolWorkers = input.PHPPoolWorkers
    nextCfg.SyncUserPath = input.SyncUserPath
    nextCfg.MinimizeToTray = input.MinimizeToTray

    if err := config.Validate(nextCfg); err != nil {
        return SettingsResult{}, err
    }

    phpChanged := prevCfg.Ports.PHPCGIBase != nextCfg.Ports.PHPCGIBase ||
        prevCfg.PHPPoolWorkers != nextCfg.PHPPoolWorkers
    nginxChanged := prevCfg.Ports.HTTP != nextCfg.Ports.HTTP ||
        prevCfg.Ports.HTTPS != nextCfg.Ports.HTTPS ||
        phpChanged
    mysqlChanged := prevCfg.Ports.MySQL != nextCfg.Ports.MySQL
    pathToggleChanged := prevCfg.SyncUserPath != nextCfg.SyncUserPath

    restartNginx := nginxChanged && prevNginx.Status().Running
    restartPHP := phpChanged && prevPHP.Status().Running
    restartMySQL := mysqlChanged && prevMySQL.Status().Running

    warnings := make([]string, 0)
    if restartNginx {
        if err := prevNginx.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Stop Nginx: %v", err))
        }
    }
    if phpChanged && prevPHP != nil {
        if err := prevPHP.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Stop PHP Pool: %v", err))
        }
    }
    if restartMySQL {
        if err := prevMySQL.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Stop MySQL: %v", err))
        }
    }

    cfgPath := filepath.Join(paths.Root, "config", "app.json")
    if err := config.Save(cfgPath, nextCfg); err != nil {
        return SettingsResult{}, err
    }

    a.stateMu.Lock()
    a.cfg = nextCfg
    if err := a.rebuildVHostGeneratorLocked(); err != nil {
        a.stateMu.Unlock()
        return SettingsResult{}, err
    }
    a.rebuildDriversLocked()
    nginx := a.nginx
    php := a.php
    mysql := a.mysql
    vhostGen := a.vhostGen
    a.stateMu.Unlock()

    if nginxChanged {
        if nginx.IsInstalled() || pathExists(paths.NginxConfFile()) {
            if err := nginx.WriteConfig(); err != nil {
                warnings = append(warnings, fmt.Sprintf("Tulis ulang nginx.conf: %v", err))
            }
        }
        if err := vhostGen.SyncAll(registry.List()); err != nil {
            warnings = append(warnings, fmt.Sprintf("Sinkronisasi vhost Nginx: %v", err))
        }
    }

    if mysqlChanged {
        if mysql.IsInstalled() || pathExists(paths.MySQLConfFile()) {
            if err := mysql.WriteConfig(); err != nil {
                warnings = append(warnings, fmt.Sprintf("Tulis ulang my.ini: %v", err))
            }
        }
    }

    pathSynced := false
    if pathToggleChanged {
        if nextCfg.SyncUserPath {
            desired := make([]string, 0, 2)
            if php.IsInstalled() {
                desired = append(desired, paths.PHPCurrentDir())
            }
            if mysql.IsInstalled() {
                desired = append(desired, filepath.Join(paths.MySQLDir(), "bin"))
            }
            if len(desired) > 0 {
                changed, err := sys.SyncUserPath(desired, paths.BinDir)
                if err != nil {
                    warnings = append(warnings, fmt.Sprintf("Sinkronisasi User PATH: %v", err))
                } else {
                    pathSynced = changed
                }
            }
        } else {
            changed, err := sys.RemoveManagedUserPaths(paths.BinDir)
            if err != nil {
                warnings = append(warnings, fmt.Sprintf("Hapus User PATH HavenAMP: %v", err))
            } else {
                pathSynced = changed
            }
        }
    }

    restarted := make([]string, 0, 3)
    if restartPHP {
        if err := php.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start ulang PHP Pool gagal: %v", err))
        } else {
            restarted = append(restarted, "PHP FastCGI Pool")
        }
    }
    if restartNginx {
        if err := nginx.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start ulang Nginx gagal: %v", err))
        } else {
            restarted = append(restarted, "Nginx")
        }
    }
    if restartMySQL {
        if err := mysql.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start ulang MySQL gagal: %v", err))
        } else {
            restarted = append(restarted, "MySQL")
        }
    }

    result := SettingsResult{
        Config:     nextCfg,
        Restarted:  restarted,
        Warnings:   warnings,
        PathSynced: pathSynced,
    }

    a.refreshTrayTooltip()
    return result, nil
}

// ResetDefaultSettings mengembalikan seluruh port dan preferensi ke standar v1.0.
func (a *App) ResetDefaultSettings() (SettingsResult, error) {
    def := config.DefaultAppConfig()
    return a.UpdateSettings(SettingsPayload{
        HTTPPort:       def.Ports.HTTP,
        HTTPSPort:      def.Ports.HTTPS,
        MySQLPort:      def.Ports.MySQL,
        PHPCGIBasePort: def.Ports.PHPCGIBase,
        PHPPoolWorkers: def.PHPPoolWorkers,
        SyncUserPath:   def.SyncUserPath,
        MinimizeToTray: def.MinimizeToTray,
    })
}

// RunHealthCheck menjalankan audit menyeluruh atas kondisi runtime, konfigurasi, dan port.
func (a *App) RunHealthCheck() (setup.HealthReport, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return setup.HealthReport{}, err
    }
    binDir := a.paths.BinDir
    in := setup.HealthCheckInput{
        RuntimeRoot: a.paths.Root,
        Config:      a.cfg,
        Nginx:       a.nginx,
        PHP:         a.php,
        MySQL:       a.mysql,
        SSLMgr:      a.sslMgr,
    }
    a.stateMu.RUnlock()

    in.HelperPath = findHostsHelperPath(binDir)
    return setup.RunHealthCheck(in), nil
}

func pathExists(path string) bool {
    _, err := os.Stat(path)
    return err == nil
}