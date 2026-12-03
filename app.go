//go:build windows

package main

import (
    "context"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "sync"
    "time"

    wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

    "lipl/internal/config"
    "lipl/internal/core"
    "lipl/internal/drivers"
    "lipl/internal/setup"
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
    registry    *vhost.Registry
    vhostGen    *vhost.NginxGenerator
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

    wailsRuntime.OnFileDrop(ctx, func(x, y int, droppedPaths []string) {
        if len(droppedPaths) == 0 {
            return
        }
        wailsRuntime.EventsEmit(ctx, "lipl:file-drop", droppedPaths)
    })
}

func (a *App) shutdown(ctx context.Context) {
    _, _ = a.StopAllServices()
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

    gen, err := vhost.NewNginxGenerator(vhost.NginxGeneratorConfig{
        SitesEnabledDir: a.paths.NginxSitesEnabledDir(),
        NginxConfDir:    a.paths.NginxConfDir(),
        HTTPPort:        a.cfg.Ports.HTTP,
    })
    if err != nil {
        return err
    }
    a.vhostGen = gen

    a.rebuildDriversLocked()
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
// ekstensi php.ini standar, Nginx, MySQL, dan sinkronisasi User PATH).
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
    a.rebuildDriversLocked()
    return report, nil
}

// StartAllServices menyalakan PHP pool, Nginx, dan MySQL secara berurutan untuk layanan yang terpasang.
func (a *App) StartAllServices() (ActionResult, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ActionResult{}, a.initErr
    }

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

// StopAllServices mematikan Nginx, PHP pool, dan MySQL secara halus.
func (a *App) StopAllServices() (ActionResult, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ActionResult{}, a.initErr
    }

    ordered := []drivers.ServiceDriver{a.nginx, a.php, a.mysql}
    warnings := make([]string, 0)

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

    return ActionResult{
        Success:  len(warnings) == 0,
        Message:  "Seluruh layanan telah dihentikan",
        Warnings: warnings,
    }, nil
}

// StartService menyalakan satu layanan spesifik (nginx, php, atau mysql).
func (a *App) StartService(serviceID string) error {
    a.mu.Lock()
    defer a.mu.Unlock()

    drv, err := a.getDriverLocked(serviceID)
    if err != nil {
        return err
    }
    return drv.Start()
}

// StopService menghentikan satu layanan spesifik.
func (a *App) StopService(serviceID string) error {
    a.mu.Lock()
    defer a.mu.Unlock()

    drv, err := a.getDriverLocked(serviceID)
    if err != nil {
        return err
    }
    return drv.Stop()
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

func (a *App) ensureWailsContext() error {
    if a.ctx == nil {
        return errors.New("konteks jendela Wails belum siap")
    }
    return nil
}