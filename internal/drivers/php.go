//go:build windows

package drivers

import (
    "context"
    "errors"
    "fmt"
    "path/filepath"
    "sync"
    "time"

    "lipl/internal/core"
)

const (
    phpDriverID            = "php"
    defaultPHPBasePort     = 9001
    defaultPHPWorkerCount  = 4
    defaultPHPCheckPeriod  = 1 * time.Second
    defaultPHPStopTimeout  = 5 * time.Second
    maxConsecutiveRestarts = 5
)

// PHPConfig mengatur lokasi versi PHP aktif, port awal pool FastCGI, dan jumlah worker.
type PHPConfig struct {
    Paths         RuntimePaths
    VersionDir    string
    BasePort      int
    WorkerCount   int
    CheckInterval time.Duration
    StopTimeout   time.Duration
}

// PHPDriver mengelola kumpulan proses php-cgi.exe di Windows lengkap dengan
// supervisor yang menghidupkan ulang worker jika berhenti tiba-tiba.
type PHPDriver struct {
    pm              *core.ProcessManager
    cfg             PHPConfig
    mu              sync.Mutex
    running         bool
    lastError       string
    stopCh          chan struct{}
    wg              sync.WaitGroup
    buildWorkerSpec func(index int, port int) core.ProcessSpec
}

// NewPHPDriver membuat driver pool PHP-CGI dengan 4 worker bawaan pada port 9001-9004.
func NewPHPDriver(pm *core.ProcessManager, cfg PHPConfig) *PHPDriver {
    if cfg.BasePort <= 0 {
        cfg.BasePort = defaultPHPBasePort
    }
    if cfg.WorkerCount <= 0 {
        cfg.WorkerCount = defaultPHPWorkerCount
    }
    if cfg.CheckInterval <= 0 {
        cfg.CheckInterval = defaultPHPCheckPeriod
    }
    if cfg.StopTimeout <= 0 {
        cfg.StopTimeout = defaultPHPStopTimeout
    }

    driver := &PHPDriver{
        pm:  pm,
        cfg: cfg,
    }
    driver.buildWorkerSpec = driver.defaultWorkerSpec
    return driver
}

func (d *PHPDriver) ID() string          { return phpDriverID }
func (d *PHPDriver) DisplayName() string { return "PHP FastCGI Pool" }
func (d *PHPDriver) IsInstalled() bool   { return fileExists(d.cgiBinaryPath()) }

func (d *PHPDriver) LogFiles() []string {
    return []string{
        filepath.Join(d.cfg.Paths.LogsDir, "php-cgi.log"),
    }
}

// WorkerPorts mengembalikan daftar port TCP yang digunakan oleh seluruh worker php-cgi.
func (d *PHPDriver) WorkerPorts() []int {
    ports := make([]int, 0, d.cfg.WorkerCount)
    for i := 0; i < d.cfg.WorkerCount; i++ {
        ports = append(ports, d.cfg.BasePort+i)
    }
    return ports
}

// ValidateBinary memastikan php-cgi.exe tersedia dan merespons perintah -v.
func (d *PHPDriver) ValidateBinary() error {
    if !d.IsInstalled() {
        return fmt.Errorf("binary php-cgi.exe tidak ditemukan di %s", d.cgiBinaryPath())
    }

    ctx, cancel := context.WithTimeout(context.Background(), defaultCmdTimeout)
    defer cancel()

    out, err := runHiddenCommand(ctx, d.activePHPDir(), d.cgiBinaryPath(), "-v")
    if err != nil {
        return fmt.Errorf("validasi binary PHP gagal (%s): %w", out, err)
    }
    return nil
}

// InitIfNeeded menyiapkan folder log dan menyalin php.ini-development menjadi php.ini
// apabila file php.ini belum ada.
func (d *PHPDriver) InitIfNeeded() error {
    if err := ensureDirs(d.cfg.Paths.LogsDir); err != nil {
        return err
    }

    phpDir := d.activePHPDir()
    iniPath := filepath.Join(phpDir, "php.ini")
    devIniPath := filepath.Join(phpDir, "php.ini-development")
    _, err := copyFileIfMissing(devIniPath, iniPath)
    return err
}

// Start menyalakan seluruh worker php-cgi.exe pada port berurutan dan mengaktifkan supervisor.
func (d *PHPDriver) Start() error {
    if !d.IsInstalled() {
        return fmt.Errorf("PHP belum terpasang di %s", d.cgiBinaryPath())
    }
    if err := d.InitIfNeeded(); err != nil {
        return err
    }

    d.mu.Lock()
    if d.running {
        d.mu.Unlock()
        return nil
    }
    d.mu.Unlock()

    ports := d.WorkerPorts()
    portStatuses, err := core.InspectPorts(ports)
    if err != nil {
        return fmt.Errorf("gagal memeriksa port PHP pool: %w", err)
    }
    for _, st := range portStatuses {
        if st.InUse {
            return fmt.Errorf("port PHP worker %d sedang dipakai oleh %s (PID %d)", st.Port, st.ProcessName, st.PID)
        }
    }

    startedIDs := make([]string, 0, len(ports))
    for idx, port := range ports {
        spec := d.buildWorkerSpec(idx, port)
        if _, err := d.pm.Start(spec); err != nil {
            for _, id := range startedIDs {
                _ = d.pm.Stop(id, d.cfg.StopTimeout)
            }
            return fmt.Errorf("gagal menyalakan PHP worker #%d di port %d: %w", idx+1, port, err)
        }
        startedIDs = append(startedIDs, spec.ID)
    }

    d.mu.Lock()
    stopCh := make(chan struct{})
    d.stopCh = stopCh
    d.running = true
    d.lastError = ""
    d.wg.Add(1)
    d.mu.Unlock()

    go d.superviseWorkers(stopCh)
    return nil
}

// Stop mematikan supervisor terlebih dahulu, lalu menghentikan seluruh worker php-cgi.exe.
func (d *PHPDriver) Stop() error {
    d.mu.Lock()
    if d.stopCh != nil {
        close(d.stopCh)
        d.stopCh = nil
    }
    d.running = false
    d.mu.Unlock()

    d.wg.Wait()

    var errs []error
    for i := 0; i < d.cfg.WorkerCount; i++ {
        if err := d.pm.Stop(workerProcessID(i), d.cfg.StopTimeout); err != nil {
            errs = append(errs, err)
        }
    }
    return errors.Join(errs...)
}

// Reload memulai ulang seluruh worker agar perubahan versi PHP atau php.ini langsung berlaku.
func (d *PHPDriver) Reload() error {
    if err := d.Stop(); err != nil {
        return err
    }
    return d.Start()
}

func (d *PHPDriver) Status() ServiceStatus {
    pids := make([]int, 0, d.cfg.WorkerCount)
    for i := 0; i < d.cfg.WorkerCount; i++ {
        info := d.pm.Status(workerProcessID(i))
        if info.Running && info.PID > 0 {
            pids = append(pids, info.PID)
        }
    }

    d.mu.Lock()
    lastErr := d.lastError
    d.mu.Unlock()

    return ServiceStatus{
        ID:        d.ID(),
        Name:      d.DisplayName(),
        Installed: d.IsInstalled(),
        Running:   len(pids) > 0,
        Port:      d.cfg.BasePort,
        PIDs:      pids,
        LastError: lastErr,
    }
}

func (d *PHPDriver) superviseWorkers(stopCh <-chan struct{}) {
    defer d.wg.Done()

    ticker := time.NewTicker(d.cfg.CheckInterval)
    defer ticker.Stop()

    restartCounts := make(map[int]int, d.cfg.WorkerCount)

    for {
        select {
        case <-stopCh:
            return
        case <-ticker.C:
            d.healDeadWorkers(restartCounts)
        }
    }
}

func (d *PHPDriver) healDeadWorkers(restartCounts map[int]int) {
    ports := d.WorkerPorts()
    for idx, port := range ports {
        id := workerProcessID(idx)
        if d.pm.Status(id).Running {
            restartCounts[idx] = 0
            continue
        }

        // Cegah loop restart tanpa henti jika binary rusak atau konfigurasi php.ini keliru.
        if restartCounts[idx] >= maxConsecutiveRestarts {
            d.setLastError(fmt.Sprintf("worker %s berhenti berulang kali (maks %d percobaan)", id, maxConsecutiveRestarts))
            continue
        }

        portStatus, err := core.InspectPort(port)
        if err != nil || portStatus.InUse {
            continue
        }

        spec := d.buildWorkerSpec(idx, port)
        if _, err := d.pm.Start(spec); err != nil {
            restartCounts[idx]++
            d.setLastError(fmt.Sprintf("gagal menghidupkan ulang %s: %v", id, err))
            continue
        }

        restartCounts[idx]++
    }
}

func (d *PHPDriver) setLastError(msg string) {
    d.mu.Lock()
    d.lastError = msg
    d.mu.Unlock()
}

func (d *PHPDriver) activePHPDir() string {
    if d.cfg.VersionDir != "" {
        return d.cfg.VersionDir
    }
    return d.cfg.Paths.PHPCurrentDir()
}

func (d *PHPDriver) cgiBinaryPath() string {
    return filepath.Join(d.activePHPDir(), "php-cgi.exe")
}

func (d *PHPDriver) defaultWorkerSpec(index int, port int) core.ProcessSpec {
    phpDir := d.activePHPDir()
    return core.ProcessSpec{
        ID:         workerProcessID(index),
        BinaryPath: d.cgiBinaryPath(),
        Args:       []string{"-b", fmt.Sprintf("127.0.0.1:%d", port)},
        WorkDir:    phpDir,
        Env: []string{
            "PHP_FCGI_MAX_REQUESTS=0",
            "PHPRC=" + phpDir,
        },
        LogPath: filepath.Join(d.cfg.Paths.LogsDir, "php-cgi.log"),
    }
}

func workerProcessID(index int) string {
    return fmt.Sprintf("php-cgi-%d", index+1)
}