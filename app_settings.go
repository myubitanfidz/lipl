//go:build windows

package main

import (
    "fmt"
    "os"
    "path/filepath"

    "lipl/internal/config"
    "lipl/internal/setup"
    "lipl/internal/sys"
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
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return config.AppConfig{}, a.initErr
    }
    return a.cfg, nil
}

// UpdateSettings memvalidasi perubahan port dan worker, menyimpan ke app.json,
// mencetak ulang file konfigurasi terdampak, dan merestart layanan terkait jika aktif.
func (a *App) UpdateSettings(input SettingsPayload) (SettingsResult, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return SettingsResult{}, err
    }

    prevCfg := a.cfg
    nextCfg := a.cfg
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
        a.mu.Unlock()
        return SettingsResult{}, err
    }

    phpChanged := prevCfg.Ports.PHPCGIBase != nextCfg.Ports.PHPCGIBase ||
        prevCfg.PHPPoolWorkers != nextCfg.PHPPoolWorkers
    nginxChanged := prevCfg.Ports.HTTP != nextCfg.Ports.HTTP ||
        prevCfg.Ports.HTTPS != nextCfg.Ports.HTTPS ||
        phpChanged
    mysqlChanged := prevCfg.Ports.MySQL != nextCfg.Ports.MySQL
    pathToggleChanged := prevCfg.SyncUserPath != nextCfg.SyncUserPath

    restartNginx := nginxChanged && a.nginx.Status().Running
    restartPHP := phpChanged && a.php.Status().Running
    restartMySQL := mysqlChanged && a.mysql.Status().Running

    warnings := make([]string, 0)
    if restartNginx {
        if err := a.nginx.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Stop Nginx: %v", err))
        }
    }
    if restartPHP {
        if err := a.php.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Stop PHP Pool: %v", err))
        }
    }
    if restartMySQL {
        if err := a.mysql.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Stop MySQL: %v", err))
        }
    }

    cfgPath := filepath.Join(a.paths.Root, "config", "app.json")
    if err := config.Save(cfgPath, nextCfg); err != nil {
        a.mu.Unlock()
        return SettingsResult{}, err
    }

    a.cfg = nextCfg
    if err := a.rebuildVHostGeneratorLocked(); err != nil {
        a.mu.Unlock()
        return SettingsResult{}, err
    }
    a.rebuildDriversLocked()

    if nginxChanged {
        if a.nginx.IsInstalled() || pathExists(a.paths.NginxConfFile()) {
            if err := a.nginx.WriteConfig(); err != nil {
                warnings = append(warnings, fmt.Sprintf("Tulis ulang nginx.conf: %v", err))
            }
        }
        if err := a.vhostGen.SyncAll(a.registry.List()); err != nil {
            warnings = append(warnings, fmt.Sprintf("Sinkronisasi vhost Nginx: %v", err))
        }
    }

    if mysqlChanged {
        if a.mysql.IsInstalled() || pathExists(a.paths.MySQLConfFile()) {
            if err := a.mysql.WriteConfig(); err != nil {
                warnings = append(warnings, fmt.Sprintf("Tulis ulang my.ini: %v", err))
            }
        }
    }

    pathSynced := false
    if pathToggleChanged {
        if nextCfg.SyncUserPath {
            desired := make([]string, 0, 2)
            if a.php.IsInstalled() {
                desired = append(desired, a.paths.PHPCurrentDir())
            }
            if a.mysql.IsInstalled() {
                desired = append(desired, filepath.Join(a.paths.MySQLDir(), "bin"))
            }
            if len(desired) > 0 {
                changed, err := sys.SyncUserPath(desired, a.paths.BinDir)
                if err != nil {
                    warnings = append(warnings, fmt.Sprintf("Sinkronisasi User PATH: %v", err))
                } else {
                    pathSynced = changed
                }
            }
        } else {
            changed, err := sys.RemoveManagedUserPaths(a.paths.BinDir)
            if err != nil {
                warnings = append(warnings, fmt.Sprintf("Hapus User PATH lipl: %v", err))
            } else {
                pathSynced = changed
            }
        }
    }

    restarted := make([]string, 0, 3)
    if restartPHP {
        if err := a.php.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start ulang PHP Pool gagal: %v", err))
        } else {
            restarted = append(restarted, "PHP FastCGI Pool")
        }
    }
    if restartNginx {
        if err := a.nginx.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start ulang Nginx gagal: %v", err))
        } else {
            restarted = append(restarted, "Nginx")
        }
    }
    if restartMySQL {
        if err := a.mysql.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start ulang MySQL gagal: %v", err))
        } else {
            restarted = append(restarted, "MySQL")
        }
    }

    result := SettingsResult{
        Config:     a.cfg,
        Restarted:  restarted,
        Warnings:   warnings,
        PathSynced: pathSynced,
    }
    a.mu.Unlock()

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
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return setup.HealthReport{}, err
    }
    in := setup.HealthCheckInput{
        RuntimeRoot: a.paths.Root,
        Config:      a.cfg,
        HelperPath:  a.findHostsHelperPath(),
        Nginx:       a.nginx,
        PHP:         a.php,
        MySQL:       a.mysql,
        SSLMgr:      a.sslMgr,
    }
    a.mu.Unlock()

    return setup.RunHealthCheck(in), nil
}

func pathExists(path string) bool {
    _, err := os.Stat(path)
    return err == nil
}