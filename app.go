//go:build windows

package main

import (
    "context"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "sync"
    "sync/atomic"
    "time"

    wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

    "lipl/internal/config"
    "lipl/internal/core"
    "lipl/internal/db"
    "lipl/internal/drivers"
    "lipl/internal/setup"
    "lipl/internal/share"
    "lipl/internal/ssl"
    "lipl/internal/sys"
    "lipl/internal/vhost"
)

const serviceStopTimeout = 6 * time.Second

// DashboardState merangkum seluruh status inti untuk ditampilkan di menu Beranda.
type DashboardState struct {
    RuntimeRoot     string                  `json:"runtimeRoot"`
    Config          config.AppConfig        `json:"config"`
    Services        []drivers.ServiceStatus `json:"services"`
    ProjectCount    int                     `json:"projectCount"`
    MissingBinaries []string                `json:"missingBinaries"`
    HelperAvailable bool                    `json:"helperAvailable"`
    Ready           bool                    `json:"ready"`
}

// ActionResult menyimpan ringkasan hasil operasi gabungan seperti Start All / Stop All.
type ActionResult struct {
    Success  bool     `json:"success"`
    Message  string   `json:"message"`
    Warnings []string `json:"warnings,omitempty"`
}

// App adalah objek utama yang metode publiknya diekspos oleh Wails ke frontend React.
type App struct {
    ctx         context.Context
    mu          sync.Mutex
    runtimeRoot string
    paths       drivers.RuntimePaths
    cfg         config.AppConfig
    pm          *core.ProcessManager
    nginx       *drivers.NginxDriver
    php         *drivers.PHPDriver
    mysql       *drivers.MySQLDriver
    dbMgr       *db.MySQLManager
    registry    *vhost.Registry
    vhostGen    *vhost.NginxGenerator
    sslMgr      *ssl.Manager
    shareMgr    *share.Manager
    tray        *sys.Tray
    quitting    atomic.Bool
    initErr     error
}

// NewApp membuat instance App dengan deteksi otomatis direktori runtime portabel.
func NewApp() *App {
    return newAppWithRuntimeRoot(resolveRuntimeRoot())
}

func newAppWithRuntimeRoot(runtimeRoot string) *App {
    app := &App{
        runtimeRoot: runtimeRoot,
    }
    app.initErr = app.initializeLocked()
    return app
}

func (a *App) startup(ctx context.Context) {
    a.mu.Lock()
    a.ctx = ctx
    if a.pm != nil {
        _, _ = a.pm.CleanupOrphans()
    }
    a.mu.Unlock()

    a.startSystemTray()

    wailsRuntime.OnFileDrop(ctx, func(x, y int, droppedPaths []string) {
        if len(droppedPaths) == 0 {
            return
        }
        wailsRuntime.EventsEmit(ctx, "lipl:file-drop", droppedPaths)
    })
}

func (a *App) beforeClose(ctx context.Context) bool {
    if a.quitting.Load() {
        return false
    }

    a.mu.Lock()
    shouldHide := a.cfg.MinimizeToTray && a.tray != nil
    a.mu.Unlock()

    if shouldHide {
        wailsRuntime.EventsEmit(ctx, "lipl:window-visibility", map[string]bool{"visible": false})
        wailsRuntime.WindowHide(ctx)
        return true
    }
    return false
}

func (a *App) shutdown(ctx context.Context) {
    a.mu.Lock()
    tray := a.tray
    a.tray = nil
    shareMgr := a.shareMgr
    a.mu.Unlock()

    if tray != nil {
        tray.Close()
    }
    if shareMgr != nil {
        _ = shareMgr.StopAll()
    }

    _, _ = a.StopAllServices()
}

// ShowWindow memunculkan kembali jendela utama lipl dari System Tray atau kondisi minimize.
func (a *App) ShowWindow() {
    a.mu.Lock()
    ctx := a.ctx
    a.mu.Unlock()

    if ctx == nil {
        return
    }
    wailsRuntime.WindowUnminimise(ctx)
    wailsRuntime.WindowShow(ctx)
    wailsRuntime.EventsEmit(ctx, "lipl:window-visibility", map[string]bool{"visible": true})
}

// QuitApp mengakhiri aplikasi sepenuhnya (melewati MinimizeToTray) dan memicu shutdown layanan.
func (a *App) QuitApp() {
    a.quitting.Store(true)

    a.mu.Lock()
    ctx := a.ctx
    a.mu.Unlock()

    if ctx != nil {
        wailsRuntime.Quit(ctx)
    }
}

// SetMinimizeToTray mengubah dan menyimpan preferensi sembunyikan ke System Tray saat jendela ditutup.
func (a *App) SetMinimizeToTray(enabled bool) error {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return a.initErr
    }

    a.cfg.MinimizeToTray = enabled
    cfgPath := filepath.Join(a.paths.Root, "config", "app.json")
    return config.Save(cfgPath, a.cfg)
}

func (a *App) initializeLocked() error {
    a.paths = drivers.NewRuntimePaths(a.runtimeRoot)

    cfgPath := filepath.Join(a.paths.Root, "config", "app.json")
    cfg, err := config.Load(cfgPath)
    if err != nil {
        return err
    }
    a.cfg = cfg

    if a.pm == nil {
        pm, err := core.NewProcessManager(filepath.Join(a.paths.TmpDir, "pids.json"))
        if err != nil {
            return err
        }
        a.pm = pm
    }

    reg, err := vhost.NewRegistry(filepath.Join(a.paths.Root, "config", "projects.json"))
    if err != nil {
        return err
    }
    a.registry = reg

    sslDir := filepath.Join(a.paths.EtcDir, "ssl")
    sslMgr, err := ssl.NewManager(sslDir)
    if err != nil {
        return err
    }
    a.sslMgr = sslMgr

    a.shareMgr = share.NewManager(a.paths.BinDir, a.paths.LogsDir)

    if err := a.rebuildVHostGeneratorLocked(); err != nil {
        return err
    }

    a.rebuildDriversLocked()
    return nil
}

func (a *App) rebuildVHostGeneratorLocked() error {
    gen, err := vhost.NewNginxGenerator(vhost.NginxGeneratorConfig{
        SitesEnabledDir: a.paths.NginxSitesEnabledDir(),
        NginxConfDir:    a.paths.NginxConfDir(),
        SSLDir:          filepath.Join(a.paths.EtcDir, "ssl"),
        AdminerDir:      a.adminerDirLocked(),
        AdminerDomain:   vhost.DefaultAdminerDomain,
        HTTPPort:        a.cfg.Ports.HTTP,
        HTTPSPort:       a.cfg.Ports.HTTPS,
    })
    if err != nil {
        return err
    }
    a.vhostGen = gen
    return nil
}

func (a *App) rebuildDriversLocked() {
    a.php = drivers.NewPHPDriver(a.pm, drivers.PHPConfig{
        Paths:       a.paths,
        BasePort:    a.cfg.Ports.PHPCGIBase,
        WorkerCount: a.cfg.PHPPoolWorkers,
    })
    a.nginx = drivers.NewNginxDriver(a.pm, drivers.NginxConfig{
        Paths:          a.paths,
        HTTPPort:       a.cfg.Ports.HTTP,
        HTTPSPort:      a.cfg.Ports.HTTPS,
        PHPWorkerPorts: a.php.WorkerPorts(),
    })
    a.mysql = drivers.NewMySQLDriver(a.pm, drivers.MySQLConfig{
        Paths: a.paths,
        Port:  a.cfg.Ports.MySQL,
    })
    a.dbMgr = db.NewMySQLManager(db.MySQLManagerConfig{
        MySQLBinDir: filepath.Join(a.paths.MySQLDir(), "bin"),
        Host:        "127.0.0.1",
        Port:        a.cfg.Ports.MySQL,
        User:        "root",
    })
}

func (a *App) adminerDirLocked() string {
    return filepath.Join(a.paths.BinDir, "adminer")
}

func (a *App) startSystemTray() {
    tray, err := sys.StartTray(sys.TrayConfig{
        Tooltip:      "lipl - Lingkungan Pengembangan Lokal",
        IconPath:     a.findTrayIconPath(),
        OnShowWindow: a.ShowWindow,
        OnStartAll: func() {
            res, err := a.StartAllServices()
            if err != nil {
                a.emitStateNotice("err", err.Error())
                return
            }
            tone := "ok"
            if !res.Success {
                tone = "warn"
            }
            a.emitStateNotice(tone, res.Message)
        },
        OnStopAll: func() {
            res, err := a.StopAllServices()
            if err != nil {
                a.emitStateNotice("err", err.Error())
                return
            }
            a.emitStateNotice("ok", res.Message)
        },
        OnOpenTerminal: func() {
            _ = a.OpenTerminal()
        },
        OnOpenRuntime: func() {
            _ = a.OpenRuntimeFolder()
        },
        OnQuit: a.QuitApp,
    })
    if err != nil {
        return
    }

    a.mu.Lock()
    a.tray = tray
    a.mu.Unlock()

    a.refreshTrayTooltip()
}

func (a *App) emitStateNotice(tone string, message string) {
    a.mu.Lock()
    ctx := a.ctx
    a.mu.Unlock()

    if ctx == nil {
        return
    }
    wailsRuntime.EventsEmit(ctx, "lipl:state-changed", map[string]string{
        "tone":    tone,
        "message": message,
    })
}

func (a *App) refreshTrayTooltip() {
    a.mu.Lock()
    tray := a.tray
    if tray == nil || a.initErr != nil {
        a.mu.Unlock()
        return
    }
    running := 0
    for _, drv := range []drivers.ServiceDriver{a.nginx, a.php, a.mysql} {
        if drv != nil && drv.Status().Running {
            running++
        }
    }
    a.mu.Unlock()

    tip := "lipl - Semua layanan berhenti"
    if running > 0 {
        tip = fmt.Sprintf("lipl - %d dari 3 layanan aktif", running)
    }
    _ = tray.UpdateTooltip(tip)
}

// GetDashboardState mengembalikan kondisi terbaru seluruh layanan dan kesiapan runtime.
func (a *App) GetDashboardState() (DashboardState, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return DashboardState{}, a.initErr
    }

    services := []drivers.ServiceStatus{
        a.nginx.Status(),
        a.php.Status(),
        a.mysql.Status(),
    }

    missing := make([]string, 0, 3)
    for _, st := range services {
        if !st.Installed {
            missing = append(missing, st.ID)
        }
    }

    return DashboardState{
        RuntimeRoot:     a.paths.Root,
        Config:          a.cfg,
        Services:        services,
        ProjectCount:    len(a.registry.List()),
        MissingBinaries: missing,
        HelperAvailable: a.findHostsHelperPath() != "",
        Ready:           len(missing) == 0,
    }, nil
}

// RunFirstTimeSetup mengeksekusi inisialisasi otomatis (struktur folder, PHP junction,
// ekstensi php.ini standar, Nginx, MySQL, vhost Adminer, dan sinkronisasi User PATH).
func (a *App) RunFirstTimeSetup() (setup.Report, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return setup.Report{}, a.initErr
    }

    report, err := setup.Run(setup.Options{
        RuntimeRoot: a.paths.Root,
    })
    if err != nil {
        return report, err
    }

    a.cfg = report.Config
    _ = a.rebuildVHostGeneratorLocked()
    a.rebuildDriversLocked()
    _ = a.vhostGen.SyncAll(a.registry.List())
    return report, nil
}

// StartAllServices menyalakan PHP pool, Nginx, dan MySQL secara berurutan untuk layanan yang terpasang.
func (a *App) StartAllServices() (ActionResult, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return ActionResult{}, err
    }

    _ = a.vhostGen.SyncAll(a.registry.List())

    ordered := []drivers.ServiceDriver{a.php, a.nginx, a.mysql}
    warnings := make([]string, 0)
    startedCount := 0

    for _, drv := range ordered {
        if !drv.IsInstalled() {
            warnings = append(warnings, fmt.Sprintf("%s dilewati karena binary belum terpasang", drv.DisplayName()))
            continue
        }
        if err := drv.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("%s gagal menyala: %v", drv.DisplayName(), err))
            continue
        }
        startedCount++
    }
    a.mu.Unlock()

    a.refreshTrayTooltip()

    if startedCount == 0 && len(warnings) > 0 {
        return ActionResult{
            Success:  false,
            Message:  "Belum ada layanan yang berhasil menyala",
            Warnings: warnings,
        }, nil
    }

    msg := fmt.Sprintf("%d layanan aktif dan siap digunakan", startedCount)
    if len(warnings) > 0 {
        msg = fmt.Sprintf("%d layanan aktif dengan beberapa peringatan", startedCount)
    }

    return ActionResult{
        Success:  len(warnings) == 0,
        Message:  msg,
        Warnings: warnings,
    }, nil
}

// StopAllServices mematikan tunnel aktif, Nginx, PHP pool, dan MySQL secara halus.
func (a *App) StopAllServices() (ActionResult, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return ActionResult{}, err
    }

    shareMgr := a.shareMgr
    ordered := []drivers.ServiceDriver{a.nginx, a.php, a.mysql}
    warnings := make([]string, 0)

    if shareMgr != nil {
        if err := shareMgr.StopAll(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Cloudflare Tunnel: %v", err))
        }
    }

    for _, drv := range ordered {
        if err := drv.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("%s: %v", drv.DisplayName(), err))
        }
    }

    if a.pm != nil {
        if err := a.pm.StopAll(serviceStopTimeout); err != nil {
            warnings = append(warnings, err.Error())
        }
    }
    a.mu.Unlock()

    a.refreshTrayTooltip()

    return ActionResult{
        Success:  len(warnings) == 0,
        Message:  "Seluruh layanan telah dihentikan",
        Warnings: warnings,
    }, nil
}

// StartService menyalakan satu layanan spesifik (nginx, php, atau mysql).
func (a *App) StartService(serviceID string) error {
    a.mu.Lock()
    drv, err := a.getDriverLocked(serviceID)
    if err != nil {
        a.mu.Unlock()
        return err
    }
    if serviceID == "nginx" && a.vhostGen != nil {
        _ = a.vhostGen.SyncAll(a.registry.List())
    }
    err = drv.Start()
    a.mu.Unlock()

    a.refreshTrayTooltip()
    return err
}

// StopService menghentikan satu layanan spesifik.
func (a *App) StopService(serviceID string) error {
    a.mu.Lock()
    drv, err := a.getDriverLocked(serviceID)
    if err != nil {
        a.mu.Unlock()
        return err
    }
    err = drv.Stop()
    a.mu.Unlock()

    a.refreshTrayTooltip()
    return err
}

// ReloadService memuat ulang satu layanan spesifik tanpa mengganggu layanan lain.
func (a *App) ReloadService(serviceID string) error {
    a.mu.Lock()
    defer a.mu.Unlock()

    drv, err := a.getDriverLocked(serviceID)
    if err != nil {
        return err
    }
    return drv.Reload()
}

func (a *App) getDriverLocked(serviceID string) (drivers.ServiceDriver, error) {
    if a.initErr != nil {
        return nil, a.initErr
    }

    switch serviceID {
    case "nginx":
        return a.nginx, nil
    case "php":
        return a.php, nil
    case "mysql":
        return a.mysql, nil
    default:
        return nil, fmt.Errorf("layanan %q tidak dikenali", serviceID)
    }
}

func resolveRuntimeRoot() string {
    if cwd, err := os.Getwd(); err == nil {
        devRuntime := filepath.Join(cwd, "runtime")
        if info, statErr := os.Stat(devRuntime); statErr == nil && info.IsDir() {
            return devRuntime
        }
    }

    if exePath, err := os.Executable(); err == nil {
        return filepath.Join(filepath.Dir(exePath), "runtime")
    }

    return "runtime"
}

func (a *App) findHostsHelperPath() string {
    candidates := make([]string, 0, 3)
    if exePath, err := os.Executable(); err == nil {
        candidates = append(candidates, filepath.Join(filepath.Dir(exePath), "lipl-hosts.exe"))
    }
    candidates = append(candidates, filepath.Join(a.paths.BinDir, "lipl-hosts.exe"))
    if cwd, err := os.Getwd(); err == nil {
        candidates = append(candidates, filepath.Join(cwd, "build", "bin", "lipl-hosts.exe"))
    }

    for _, candidate := range candidates {
        info, err := os.Stat(candidate)
        if err == nil && !info.IsDir() {
            return candidate
        }
    }
    return ""
}

func (a *App) findTrayIconPath() string {
    candidates := make([]string, 0, 3)
    if exePath, err := os.Executable(); err == nil {
        candidates = append(candidates, filepath.Join(filepath.Dir(exePath), "icon.ico"))
    }
    if cwd, err := os.Getwd(); err == nil {
        candidates = append(candidates, filepath.Join(cwd, "build", "windows", "icon.ico"))
    }
    candidates = append(candidates, filepath.Join(a.paths.Root, "icon.ico"))

    for _, candidate := range candidates {
        info, err := os.Stat(candidate)
        if err == nil && !info.IsDir() {
            return candidate
        }
    }
    return ""
}

func (a *App) ensureWailsContext() error {
    if a.ctx == nil {
        return errors.New("konteks jendela Wails belum siap")
    }
    return nil
}