//go:build windows

package drivers

import (
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"

    "lipl/internal/core"
)

// Pastikan seluruh driver memenuhi kontrak ServiceDriver saat kompilasi.
var (
    _ ServiceDriver = (*NginxDriver)(nil)
    _ ServiceDriver = (*PHPDriver)(nil)
    _ ServiceDriver = (*MySQLDriver)(nil)
)

func TestNginxDriverInitGeneratesConfigAndSupportFiles(t *testing.T) {
    runtimeRoot := filepath.Join(t.TempDir(), "runtime")
    paths := NewRuntimePaths(runtimeRoot)

    if err := ensureDirs(filepath.Join(paths.NginxDir(), "conf")); err != nil {
        t.Fatalf("gagal menyiapkan folder nginx uji: %v", err)
    }
    if err := os.WriteFile(paths.NginxBinary(), []byte("stub"), 0o644); err != nil {
        t.Fatalf("gagal membuat stub nginx.exe: %v", err)
    }
    if err := os.WriteFile(filepath.Join(paths.NginxDir(), "conf", "mime.types"), []byte("types { text/plain txt; }\n"), 0o644); err != nil {
        t.Fatalf("gagal membuat mime.types uji: %v", err)
    }

    pm, err := core.NewProcessManager(filepath.Join(paths.TmpDir, "pids.json"))
    if err != nil {
        t.Fatalf("gagal membuat ProcessManager: %v", err)
    }

    driver := NewNginxDriver(pm, NginxConfig{
        Paths:          paths,
        HTTPPort:       8080,
        PHPWorkerPorts: []int{9001, 9002},
    })

    if !driver.IsInstalled() {
        t.Fatalf("IsInstalled seharusnya true saat stub nginx.exe ada")
    }
    if err := driver.InitIfNeeded(); err != nil {
        t.Fatalf("InitIfNeeded Nginx gagal: %v", err)
    }

    confRaw, err := os.ReadFile(paths.NginxConfFile())
    if err != nil {
        t.Fatalf("gagal membaca nginx.conf: %v", err)
    }
    conf := string(confRaw)

    for _, expected := range []string{
        "listen       127.0.0.1:8080 default_server;",
        "server 127.0.0.1:9001",
        "server 127.0.0.1:9002",
        "sites-enabled/*.conf",
    } {
        if !strings.Contains(conf, expected) {
            t.Fatalf("nginx.conf tidak memuat %q:\n%s", expected, conf)
        }
    }

    if !fileExists(filepath.Join(paths.NginxConfDir(), "mime.types")) {
        t.Fatalf("mime.types seharusnya tersalin ke etc/nginx")
    }
    if !fileExists(filepath.Join(paths.NginxConfDir(), "fastcgi_params")) {
        t.Fatalf("fallback fastcgi_params seharusnya terbentuk di etc/nginx")
    }
}

func TestMySQLDriverConfigAndDataDirDetection(t *testing.T) {
    runtimeRoot := filepath.Join(t.TempDir(), "runtime")
    paths := NewRuntimePaths(runtimeRoot)

    if err := ensureDirs(filepath.Dir(paths.MySQLBinary()), paths.MySQLDataDir()); err != nil {
        t.Fatalf("gagal menyiapkan folder mysql uji: %v", err)
    }
    if err := os.WriteFile(paths.MySQLBinary(), []byte("stub"), 0o644); err != nil {
        t.Fatalf("gagal membuat stub mysqld.exe: %v", err)
    }

    pm, err := core.NewProcessManager(filepath.Join(paths.TmpDir, "pids.json"))
    if err != nil {
        t.Fatalf("gagal membuat ProcessManager: %v", err)
    }

    driver := NewMySQLDriver(pm, MySQLConfig{
        Paths:          paths,
        Port:           3307,
        BufferPoolSize: "64M",
    })

    if !driver.IsInstalled() {
        t.Fatalf("IsInstalled seharusnya true saat stub mysqld.exe ada")
    }
    if err := driver.WriteConfig(); err != nil {
        t.Fatalf("WriteConfig MySQL gagal: %v", err)
    }

    iniRaw, err := os.ReadFile(paths.MySQLConfFile())
    if err != nil {
        t.Fatalf("gagal membaca my.ini: %v", err)
    }
    ini := string(iniRaw)
    for _, expected := range []string{
        "port=3307",
        "bind-address=127.0.0.1",
        "innodb_buffer_pool_size=64M",
    } {
        if !strings.Contains(ini, expected) {
            t.Fatalf("my.ini tidak memuat %q:\n%s", expected, ini)
        }
    }

    initialized, err := isMySQLDataInitialized(paths.MySQLDataDir())
    if err != nil {
        t.Fatalf("isMySQLDataInitialized error: %v", err)
    }
    if initialized {
        t.Fatalf("direktori data kosong seharusnya belum dianggap terinisialisasi")
    }

    if err := os.WriteFile(filepath.Join(paths.MySQLDataDir(), "mysql.ibd"), []byte("data"), 0o644); err != nil {
        t.Fatalf("gagal membuat penanda mysql.ibd: %v", err)
    }
    initialized, err = isMySQLDataInitialized(paths.MySQLDataDir())
    if err != nil || !initialized {
        t.Fatalf("direktori data dengan mysql.ibd seharusnya terdeteksi sudah terinisialisasi")
    }
}

func TestPHPDriverPoolLifecycleAndSupervisorRestart(t *testing.T) {
    runtimeRoot := filepath.Join(t.TempDir(), "runtime")
    paths := NewRuntimePaths(runtimeRoot)

    if err := ensureDirs(paths.PHPCurrentDir()); err != nil {
        t.Fatalf("gagal membuat folder php current uji: %v", err)
    }
    if err := os.WriteFile(filepath.Join(paths.PHPCurrentDir(), "php-cgi.exe"), []byte("stub"), 0o644); err != nil {
        t.Fatalf("gagal membuat stub php-cgi.exe: %v", err)
    }
    if err := os.WriteFile(filepath.Join(paths.PHPCurrentDir(), "php.ini-development"), []byte("[PHP]\n"), 0o644); err != nil {
        t.Fatalf("gagal membuat php.ini-development uji: %v", err)
    }

    pm, err := core.NewProcessManager(filepath.Join(paths.TmpDir, "pids.json"))
    if err != nil {
        t.Fatalf("gagal membuat ProcessManager: %v", err)
    }

    driver := NewPHPDriver(pm, PHPConfig{
        Paths:         paths,
        BasePort:      19101,
        WorkerCount:   2,
        CheckInterval: 200 * time.Millisecond,
    })

    // Ganti command worker dengan ping.exe khusus untuk menguji pool & supervisor di Windows.
    driver.buildWorkerSpec = func(index int, port int) core.ProcessSpec {
        return core.ProcessSpec{
            ID:         workerProcessID(index),
            BinaryPath: "ping.exe",
            Args:       []string{"-n", "25", "127.0.0.1"},
            LogPath:    filepath.Join(paths.LogsDir, "php-cgi.log"),
        }
    }

    if err := driver.Start(); err != nil {
        t.Fatalf("PHPDriver.Start gagal: %v", err)
    }
    t.Cleanup(func() {
        _ = driver.Stop()
    })

    if !fileExists(filepath.Join(paths.PHPCurrentDir(), "php.ini")) {
        t.Fatalf("InitIfNeeded seharusnya menyalin php.ini-development ke php.ini")
    }

    status := driver.Status()
    if !status.Running || len(status.PIDs) != 2 {
        t.Fatalf("status pool PHP tidak sesuai: %+v", status)
    }

    firstPID := pm.Status("php-cgi-1").PID
    if err := pm.Stop("php-cgi-1", 5*time.Second); err != nil {
        t.Fatalf("gagal mensimulasikan crash worker 1: %v", err)
    }

    // Tunggu supervisor menghidupkan ulang worker 1 secara otomatis dengan PID baru.
    restarted := false
    deadline := time.Now().Add(3 * time.Second)
    for time.Now().Before(deadline) {
        info := pm.Status("php-cgi-1")
        if info.Running && info.PID > 0 && info.PID != firstPID {
            restarted = true
            break
        }
        time.Sleep(150 * time.Millisecond)
    }
    if !restarted {
        t.Fatalf("supervisor PHPDriver gagal menghidupkan ulang worker 1 yang mati")
    }

    if err := driver.Stop(); err != nil {
        t.Fatalf("PHPDriver.Stop gagal: %v", err)
    }
    if driver.Status().Running {
        t.Fatalf("seluruh worker PHP seharusnya sudah berhenti setelah Stop()")
    }
}