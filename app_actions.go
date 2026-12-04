//go:build windows

package main

import (
    "context"
    "errors"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "time"

    wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

    "lipl/internal/config"
    "lipl/internal/core"
    "lipl/internal/db"
    "lipl/internal/drivers"
    "lipl/internal/installer"
    "lipl/internal/setup"
    "lipl/internal/share"
    "lipl/internal/ssl"
    "lipl/internal/sys"
    "lipl/internal/vhost"
)

// ProjectSyncResult dikembalikan setiap kali daftar proyek berubah agar UI tahu
// apakah file hosts dan reload Nginx berhasil atau ada catatan peringatan.
type ProjectSyncResult struct {
    Project     *vhost.Project  `json:"project,omitempty"`
    Projects    []vhost.Project `json:"projects"`
    HostsSynced bool            `json:"hostsSynced"`
    NginxReload bool            `json:"nginxReloaded"`
    Warning     string          `json:"warning,omitempty"`
}

// DatabaseOverview menyediakan informasi koneksi MySQL dan ketersediaan Adminer.
type DatabaseOverview struct {
    MySQL            drivers.ServiceStatus `json:"mysql"`
    Host             string                `json:"host"`
    Port             int                   `json:"port"`
    DefaultUser      string                `json:"defaultUser"`
    DataDir          string                `json:"dataDir"`
    AdminerAvailable bool                  `json:"adminerAvailable"`
    AdminerPath      string                `json:"adminerPath"`
    AdminerDomain    string                `json:"adminerDomain"`
    AdminerURL       string                `json:"adminerUrl"`
}

// ModuleCard menampilkan modul inti maupun modul opsional masa depan (PostgreSQL, Apache).
type ModuleCard struct {
    ID          string `json:"id"`
    Name        string `json:"name"`
    Category    string `json:"category"`
    Installed   bool   `json:"installed"`
    Active      bool   `json:"active"`
    ComingSoon  bool   `json:"comingSoon"`
    Description string `json:"description"`
    BinaryPath  string `json:"binaryPath"`
}

// ModulesState merangkum daftar versi PHP, ekstensi php.ini, dan katalog modul server.
type ModulesState struct {
    ActivePHPVersion string             `json:"activePhpVersion"`
    PHPIniPath       string             `json:"phpIniPath"`
    PHPVersions      []sys.PHPVersion   `json:"phpVersions"`
    PHPExtensions    []sys.PHPExtension `json:"phpExtensions"`
    Modules          []ModuleCard       `json:"modules"`
}

// LogSource mendefinisikan satu tab sumber log pada halaman Log & Port.
type LogSource struct {
    ID    string `json:"id"`
    Label string `json:"label"`
    Path  string `json:"path"`
}

// LogContent membawa isi ekor log yang ditampilkan pada Live Log Viewer.
type LogContent struct {
    SourceID string   `json:"sourceId"`
    Path     string   `json:"path"`
    Lines    []string `json:"lines"`
}

// GetShareStatus mengembalikan status ketersediaan cloudflared dan daftar Quick Tunnel aktif.
func (a *App) GetShareStatus() (share.Status, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return share.Status{}, err
    }
    mgr := a.shareMgr
    a.mu.Unlock()

    return mgr.Status(), nil
}

// DownloadCloudflared mengunduh binary resmi cloudflared-windows-amd64.exe ke runtime/bin/cloudflared.
func (a *App) DownloadCloudflared() (share.Status, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return share.Status{}, err
    }
    mgr := a.shareMgr
    a.mu.Unlock()

    if _, err := mgr.DownloadBinary(context.Background()); err != nil {
        return share.Status{}, err
    }
    return mgr.Status(), nil
}

// StartProjectShare membuka Cloudflare Quick Tunnel sementara ke vhost lokal proyek.
func (a *App) StartProjectShare(projectID string) (share.TunnelInfo, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return share.TunnelInfo{}, err
    }

    project, ok := a.registry.Get(projectID)
    if !ok {
        a.mu.Unlock()
        return share.TunnelInfo{}, fmt.Errorf("proyek dengan ID %q tidak ditemukan", projectID)
    }
    if !a.nginx.Status().Running {
        a.mu.Unlock()
        return share.TunnelInfo{}, errors.New("Nginx sedang berhenti; nyalakan layanan terlebih dahulu sebelum membagikan proyek")
    }

    httpPort := a.cfg.Ports.HTTP
    httpsPort := a.cfg.Ports.HTTPS
    mgr := a.shareMgr
    a.mu.Unlock()

    targetURL := fmt.Sprintf("http://127.0.0.1:%d", httpPort)
    if project.SSLEnabled {
        targetURL = fmt.Sprintf("https://127.0.0.1:%d", httpsPort)
    }

    return mgr.Start(context.Background(), share.StartOptions{
        ProjectID:  project.ID,
        Domain:     project.Domain,
        TargetURL:  targetURL,
        OriginHost: project.Domain,
        UseHTTPS:   project.SSLEnabled,
    })
}

// StopProjectShare menghentikan Cloudflare Quick Tunnel milik satu proyek.
func (a *App) StopProjectShare(projectID string) error {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return err
    }
    mgr := a.shareMgr
    a.mu.Unlock()

    return mgr.Stop(projectID)
}

// StopAllShares menghentikan seluruh Cloudflare Quick Tunnel aktif.
func (a *App) StopAllShares() error {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return err
    }
    mgr := a.shareMgr
    a.mu.Unlock()

    return mgr.StopAll()
}

// OpenExternalURL membuka URL publik (khusus skema http:// atau https://) di browser default.
func (a *App) OpenExternalURL(rawURL string) error {
    cleaned := strings.TrimSpace(rawURL)
    if !strings.HasPrefix(cleaned, "https://") && !strings.HasPrefix(cleaned, "http://") {
        return errors.New("URL harus diawali http:// atau https://")
    }

    a.mu.Lock()
    ctx := a.ctx
    a.mu.Unlock()
    return openURL(ctx, cleaned)
}

// GetSSLStatus mengembalikan status Root CA lokal dan kepercayaannya pada Windows.
func (a *App) GetSSLStatus() (ssl.Status, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ssl.Status{}, a.initErr
    }
    return a.sslMgr.Status(), nil
}

// TrustLocalRootCA mencetak Root CA lokal bila belum ada, lalu memasangnya
// ke Windows Trusted Root Store melalui dialog UAC lipl-hosts.exe.
func (a *App) TrustLocalRootCA() (ssl.Status, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return ssl.Status{}, err
    }
    pair, err := a.sslMgr.EnsureRootCA()
    helperPath := a.findHostsHelperPath()
    a.mu.Unlock()

    if err != nil {
        return ssl.Status{}, err
    }
    if helperPath == "" {
        return ssl.Status{}, errors.New("lipl-hosts.exe tidak ditemukan; bangun ulang dengan build.ps1")
    }

    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    err = vhost.RunTrustCAElevated(ctx, helperPath, pair.CertPath)
    cancel()
    if err != nil {
        return ssl.Status{}, err
    }

    return a.GetSSLStatus()
}

// ToggleProjectSSL mengaktifkan atau menonaktifkan HTTPS untuk satu proyek,
// mencetak sertifikat leaf otomatis, memperbarui vhost Nginx, dan reload tanpa memicu UAC.
func (a *App) ToggleProjectSSL(id string, enabled bool) (ProjectSyncResult, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ProjectSyncResult{}, a.initErr
    }

    project, ok := a.registry.Get(id)
    if !ok {
        return ProjectSyncResult{}, fmt.Errorf("proyek dengan ID %q tidak ditemukan", id)
    }

    if enabled {
        if _, err := a.sslMgr.EnsureDomainCert(project.Domain); err != nil {
            return ProjectSyncResult{}, err
        }
    }

    updated, err := a.registry.SetSSL(id, enabled)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := a.syncVHostsOnlyLocked()
    result.Project = &updated

    if enabled && !a.sslMgr.Status().RootTrusted {
        note := "HTTPS aktif pada Nginx, tetapi Root CA belum dipasang ke Windows (klik Pasang Root CA agar browser tidak menampilkan peringatan)"
        if result.Warning != "" {
            result.Warning += " | " + note
        } else {
            result.Warning = note
        }
    }

    return result, nil
}

// ListProjects mengembalikan seluruh proyek yang terdaftar lintas folder/drive.
func (a *App) ListProjects() ([]vhost.Project, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return nil, a.initErr
    }
    return a.registry.List(), nil
}

// PickFolderDialog membuka dialog pemilih folder native Windows.
func (a *App) PickFolderDialog(title string) (string, error) {
    if err := a.ensureWailsContext(); err != nil {
        return "", err
    }
    if strings.TrimSpace(title) == "" {
        title = "Pilih Folder Proyek"
    }

    return wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{
        Title: title,
    })
}

// PickSQLFileDialog membuka dialog native Windows untuk memilih file .sql.
func (a *App) PickSQLFileDialog(title string) (string, error) {
    if err := a.ensureWailsContext(); err != nil {
        return "", err
    }
    if strings.TrimSpace(title) == "" {
        title = "Pilih File SQL untuk Diimpor"
    }

    return wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
        Title: title,
        Filters: []wailsRuntime.FileFilter{
            {DisplayName: "File SQL (*.sql)", Pattern: "*.sql"},
        },
    })
}

// PickZipFileDialog membuka dialog native Windows untuk memilih file .zip binary server.
func (a *App) PickZipFileDialog(title string) (string, error) {
    if err := a.ensureWailsContext(); err != nil {
        return "", err
    }
    if strings.TrimSpace(title) == "" {
        title = "Pilih Arsip ZIP PHP NTS, Nginx, atau MySQL"
    }

    return wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
        Title: title,
        Filters: []wailsRuntime.FileFilter{
            {DisplayName: "Arsip ZIP (*.zip)", Pattern: "*.zip"},
        },
    })
}

// SaveSQLFileDialog membuka dialog native Windows untuk menentukan lokasi simpan ekspor .sql.
func (a *App) SaveSQLFileDialog(defaultFilename string) (string, error) {
    if err := a.ensureWailsContext(); err != nil {
        return "", err
    }
    if strings.TrimSpace(defaultFilename) == "" {
        defaultFilename = "backup.sql"
    }
    if !strings.HasSuffix(strings.ToLower(defaultFilename), ".sql") {
        defaultFilename += ".sql"
    }

    return wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
        Title:           "Simpan Ekspor Database SQL",
        DefaultFilename: defaultFilename,
        Filters: []wailsRuntime.FileFilter{
            {DisplayName: "File SQL (*.sql)", Pattern: "*.sql"},
        },
    })
}

// InspectBinaryZip menganalisis isi file ZIP tanpa mengekstrak untuk pratinjau di UI.
func (a *App) InspectBinaryZip(zipPath string) (installer.PackageInfo, error) {
    return installer.InspectZip(zipPath)
}

// InstallBinaryZip mengekstrak dan memangkas arsip ZIP PHP NTS, Nginx, atau MySQL ke runtime/bin,
// menghentikan sementara layanan terkait bila sedang aktif, dan menyalakannya kembali sesudah swap.
func (a *App) InstallBinaryZip(zipPath string, activateAfterInstall bool) (installer.InstallResult, error) {
    info, err := installer.InspectZip(zipPath)
    if err != nil {
        return installer.InstallResult{}, err
    }

    a.mu.Lock()
    if a.initErr != nil {
        initErr := a.initErr
        a.mu.Unlock()
        return installer.InstallResult{}, initErr
    }

    var restartDriver drivers.ServiceDriver
    switch info.Kind {
    case installer.KindNginx:
        if a.nginx.Status().Running {
            if err := a.nginx.Stop(); err != nil {
                a.mu.Unlock()
                return installer.InstallResult{}, fmt.Errorf("gagal menghentikan Nginx sebelum pembaruan: %w", err)
            }
            restartDriver = a.nginx
        }
    case installer.KindMySQL:
        if a.mysql.Status().Running {
            if err := a.mysql.Stop(); err != nil {
                a.mu.Unlock()
                return installer.InstallResult{}, fmt.Errorf("gagal menghentikan MySQL sebelum pembaruan: %w", err)
            }
            restartDriver = a.mysql
        }
    case installer.KindPHP:
        sameActive := strings.EqualFold(a.cfg.ActivePHPVersion, info.VersionName)
        if (sameActive || activateAfterInstall) && a.php.Status().Running {
            if err := a.php.Stop(); err != nil {
                a.mu.Unlock()
                return installer.InstallResult{}, fmt.Errorf("gagal menghentikan worker PHP sebelum pembaruan: %w", err)
            }
            restartDriver = a.php
        }
    }

    res, installErr := installer.InstallZip(installer.InstallOptions{
        ZipPath: zipPath,
        BinDir:  a.paths.BinDir,
        TmpDir:  a.paths.TmpDir,
    })
    if installErr != nil {
        if restartDriver != nil {
            _ = restartDriver.Start()
        }
        a.mu.Unlock()
        a.refreshTrayTooltip()
        return installer.InstallResult{}, installErr
    }

    if info.Kind == installer.KindPHP {
        shouldActivate := activateAfterInstall || a.cfg.ActivePHPVersion == ""
        if shouldActivate {
            targetDir, err := sys.SwitchPHPVersion(a.paths.PHPDir(), res.VersionName)
            if err != nil {
                a.mu.Unlock()
                return res, fmt.Errorf("paket PHP terpasang, tetapi gagal memindahkan junction aktif: %w", err)
            }
            if err := a.php.InitIfNeeded(); err != nil {
                a.mu.Unlock()
                return res, fmt.Errorf("paket PHP terpasang, tetapi inisialisasi php.ini gagal: %w", err)
            }
            iniPath := filepath.Join(targetDir, "php.ini")
            if _, statErr := os.Stat(iniPath); statErr == nil {
                _, _ = sys.EnableAvailableExtensions(iniPath, targetDir, setup.DefaultPHPExtensions)
            }

            a.cfg.ActivePHPVersion = res.VersionName
            cfgPath := filepath.Join(a.paths.Root, "config", "app.json")
            if err := config.Save(cfgPath, a.cfg); err != nil {
                a.mu.Unlock()
                return res, fmt.Errorf("paket PHP terpasang, tetapi gagal menyimpan app.json: %w", err)
            }
            res.Activated = true
        }
    }

    if restartDriver != nil {
        if err := restartDriver.Start(); err != nil {
            a.mu.Unlock()
            a.refreshTrayTooltip()
            return res, fmt.Errorf("paket berhasil dipasang, tetapi gagal menyalakan kembali %s: %w", restartDriver.DisplayName(), err)
        }
        res.Restarted = true
    }

    a.mu.Unlock()
    a.refreshTrayTooltip()
    return res, nil
}

// AddProject mendaftarkan folder proyek baru, mencetak vhost Nginx, reload Nginx bila aktif,
// lalu mencoba memperbarui file hosts Windows.
func (a *App) AddProject(rootPath string, customDomain string) (ProjectSyncResult, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ProjectSyncResult{}, a.initErr
    }

    project, err := a.registry.Add(rootPath, customDomain)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := a.syncVHostsAndHostsLocked()
    result.Project = &project
    return result, nil
}

// RelocateProject memindahkan jalur folder proyek yang sudah terdaftar ke lokasi/drive baru.
func (a *App) RelocateProject(id string, newRootPath string) (ProjectSyncResult, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ProjectSyncResult{}, a.initErr
    }

    project, err := a.registry.Relocate(id, newRootPath)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := a.syncVHostsAndHostsLocked()
    result.Project = &project
    return result, nil
}

// RemoveProject menghentikan tunnel terkait jika ada, menghapus proyek dari Registry,
// membersihkan vhost auto, dan menyinkronkan hosts.
func (a *App) RemoveProject(id string) (ProjectSyncResult, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ProjectSyncResult{}, a.initErr
    }

    if a.shareMgr != nil {
        _ = a.shareMgr.Stop(id)
    }

    removed, err := a.registry.Remove(id)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := a.syncVHostsAndHostsLocked()
    result.Project = &removed
    return result, nil
}

// SyncAllVHostsAndHosts menyinkronkan ulang seluruh konfigurasi vhost Nginx dan file hosts.
func (a *App) SyncAllVHostsAndHosts() (ProjectSyncResult, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ProjectSyncResult{}, a.initErr
    }
    return a.syncVHostsAndHostsLocked(), nil
}

// OpenProjectInBrowser membuka domain proyek di browser default Windows dengan skema HTTP atau HTTPS.
func (a *App) OpenProjectInBrowser(domain string) error {
    if err := vhost.ValidateDomain(domain); err != nil {
        return err
    }

    a.mu.Lock()
    httpPort := a.cfg.Ports.HTTP
    httpsPort := a.cfg.Ports.HTTPS
    ctx := a.ctx
    sslEnabled := false
    if a.registry != nil {
        if project, found := a.registry.FindByDomain(domain); found {
            sslEnabled = project.SSLEnabled
        }
    }
    a.mu.Unlock()

    var url string
    if sslEnabled {
        url = fmt.Sprintf("https://%s", domain)
        if httpsPort != 443 && httpsPort > 0 {
            url = fmt.Sprintf("https://%s:%d", domain, httpsPort)
        }
    } else {
        url = fmt.Sprintf("http://%s", domain)
        if httpPort != 80 && httpPort > 0 {
            url = fmt.Sprintf("http://%s:%d", domain, httpPort)
        }
    }

    return openURL(ctx, url)
}

// OpenAdminer memastikan peluncur lokal & vhost db.test siap, menyinkronkan file hosts
// hanya jika db.test belum terdaftar, lalu membuka http://db.test di browser.
func (a *App) OpenAdminer() (ActionResult, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return ActionResult{}, err
    }

    adminerDir := a.adminerDirLocked()
    if !vhost.HasAdminerBinary(adminerDir) {
        a.mu.Unlock()
        return ActionResult{}, fmt.Errorf("file adminer.php tidak ditemukan di %s", adminerDir)
    }

    syncRes := a.syncVHostsOnlyLocked()
    warnings := make([]string, 0)
    if syncRes.Warning != "" {
        warnings = append(warnings, syncRes.Warning)
    }

    if !a.nginx.Status().Running || !a.php.Status().Running {
        warnings = append(warnings, "Pastikan layanan Nginx dan PHP sedang aktif agar http://db.test dapat diakses")
    }

    needHostsSync := !vhost.HasManagedDomain(vhost.DefaultWindowsHostsPath, vhost.DefaultAdminerDomain)
    helperPath := a.findHostsHelperPath()
    tmpDir := a.paths.TmpDir
    domains := a.collectManagedDomainsLocked()
    httpPort := a.cfg.Ports.HTTP
    ctx := a.ctx
    a.mu.Unlock()

    if needHostsSync {
        if helperPath == "" {
            warnings = append(warnings, "lipl-hosts.exe tidak ditemukan; tambahkan 127.0.0.1 db.test secara manual atau bangun ulang helper")
        } else {
            uacCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
            err := vhost.RunHostsHelperElevated(uacCtx, helperPath, tmpDir, domains)
            cancel()
            if err != nil {
                if errors.Is(err, vhost.ErrUACCancelled) {
                    warnings = append(warnings, "Elevasi UAC dibatalkan; domain db.test belum terdaftar di file hosts")
                } else {
                    warnings = append(warnings, fmt.Sprintf("Gagal mendaftarkan db.test ke hosts: %v", err))
                }
            }
        }
    }

    url := formatHTTPURL(vhost.DefaultAdminerDomain, httpPort)
    if err := openURL(ctx, url); err != nil {
        return ActionResult{}, err
    }

    return ActionResult{
        Success:  len(warnings) == 0,
        Message:  fmt.Sprintf("Membuka Adminer di %s", url),
        Warnings: warnings,
    }, nil
}

// ListDatabases mengembalikan daftar seluruh database pengguna dari MySQL lokal.
func (a *App) ListDatabases() ([]db.DatabaseInfo, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return nil, err
    }
    if !a.mysql.Status().Running {
        a.mu.Unlock()
        return []db.DatabaseInfo{}, nil
    }
    mgr := a.dbMgr
    a.mu.Unlock()

    return mgr.ListDatabases(context.Background())
}

// CreateDatabase membuat database baru pada MySQL lokal.
func (a *App) CreateDatabase(name string) error {
    mgr, err := a.requireRunningDBManager()
    if err != nil {
        return err
    }
    return mgr.CreateDatabase(context.Background(), name)
}

// DropDatabase menghapus satu database pengguna pada MySQL lokal.
func (a *App) DropDatabase(name string) error {
    mgr, err := a.requireRunningDBManager()
    if err != nil {
        return err
    }
    return mgr.DropDatabase(context.Background(), name)
}

// ImportDatabaseSQL mengimpor file .sql ke database target secara streaming.
func (a *App) ImportDatabaseSQL(dbName string, sqlFilePath string) error {
    mgr, err := a.requireRunningDBManager()
    if err != nil {
        return err
    }
    return mgr.ImportSQL(context.Background(), dbName, sqlFilePath)
}

// ExportDatabaseSQL mengekspor satu database ke file .sql secara atomik.
func (a *App) ExportDatabaseSQL(dbName string, outFilePath string) error {
    mgr, err := a.requireRunningDBManager()
    if err != nil {
        return err
    }
    return mgr.ExportSQL(context.Background(), dbName, outFilePath)
}

func (a *App) requireRunningDBManager() (*db.MySQLManager, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return nil, a.initErr
    }
    if !a.mysql.Status().Running {
        return nil, errors.New("MySQL sedang berhenti; nyalakan MySQL terlebih dahulu")
    }
    return a.dbMgr, nil
}

// OpenFolderInExplorer membuka folder tertentu di Windows Explorer.
func (a *App) OpenFolderInExplorer(targetPath string) error {
    if strings.TrimSpace(targetPath) == "" {
        return errors.New("path folder tidak boleh kosong")
    }

    absPath, err := filepath.Abs(targetPath)
    if err != nil {
        return err
    }
    if _, err := os.Stat(absPath); err != nil {
        return fmt.Errorf("folder %s tidak ditemukan: %w", absPath, err)
    }

    return exec.Command("explorer.exe", absPath).Start()
}

// OpenRuntimeFolder membuka direktori runtime/ utama di Windows Explorer.
func (a *App) OpenRuntimeFolder() error {
    a.mu.Lock()
    root := a.paths.Root
    a.mu.Unlock()
    return a.OpenFolderInExplorer(root)
}

// OpenTerminal meluncurkan Windows Terminal (atau PowerShell) dengan PHP & MySQL aktif
// disuntikkan ke urutan terdepan PATH khusus sesi terminal tersebut.
func (a *App) OpenTerminal() error {
    a.mu.Lock()
    phpDir := a.paths.PHPCurrentDir()
    mysqlBinDir := filepath.Join(a.paths.MySQLDir(), "bin")
    workDir := a.paths.Root
    a.mu.Unlock()

    sessionPath := strings.Join([]string{phpDir, mysqlBinDir, os.Getenv("PATH")}, ";")
    env := append(os.Environ(), "PATH="+sessionPath)

    var cmd *exec.Cmd
    if wtPath, err := exec.LookPath("wt.exe"); err == nil {
        cmd = exec.Command(wtPath, "-d", workDir)
    } else {
        cmd = exec.Command("cmd.exe", "/C", "start", "powershell.exe", "-NoExit")
        cmd.Dir = workDir
    }
    cmd.Env = env
    return cmd.Start()
}

// GetDatabaseInfo mengembalikan ringkasan layanan MySQL dan ketersediaan Adminer.
func (a *App) GetDatabaseInfo() (DatabaseOverview, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return DatabaseOverview{}, a.initErr
    }

    adminerDir := a.adminerDirLocked()
    adminerPath := filepath.Join(adminerDir, "adminer.php")
    available := vhost.HasAdminerBinary(adminerDir)

    return DatabaseOverview{
        MySQL:            a.mysql.Status(),
        Host:             "127.0.0.1",
        Port:             a.cfg.Ports.MySQL,
        DefaultUser:      "root",
        DataDir:          a.paths.MySQLDataDir(),
        AdminerAvailable: available,
        AdminerPath:      adminerPath,
        AdminerDomain:    vhost.DefaultAdminerDomain,
        AdminerURL:       formatHTTPURL(vhost.DefaultAdminerDomain, a.cfg.Ports.HTTP),
    }, nil
}

// GetModulesState membaca versi PHP, daftar ekstensi php.ini, serta kartu modul server.
func (a *App) GetModulesState() (ModulesState, error) {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return ModulesState{}, a.initErr
    }

    versions, err := sys.ListPHPVersions(a.paths.PHPDir())
    if err != nil {
        return ModulesState{}, err
    }

    activeVersion := a.cfg.ActivePHPVersion
    for _, v := range versions {
        if v.Active {
            activeVersion = v.Name
            break
        }
    }

    iniPath := filepath.Join(a.paths.PHPCurrentDir(), "php.ini")
    extensions := make([]sys.PHPExtension, 0)
    if _, statErr := os.Stat(iniPath); statErr == nil {
        if parsed, parseErr := sys.ParsePHPExtensions(iniPath, a.paths.PHPCurrentDir()); parseErr == nil {
            extensions = parsed
        }
    }

    nginxSt := a.nginx.Status()
    phpSt := a.php.Status()
    mysqlSt := a.mysql.Status()
    shareSt := a.shareMgr.Status()

    cloudflaredPath := shareSt.BinaryPath
    if cloudflaredPath == "" {
        cloudflaredPath = a.shareMgr.ManagedBinaryPath()
    }

    modules := []ModuleCard{
        {
            ID:          "nginx",
            Name:        "Nginx",
            Category:    "Web Server",
            Installed:   nginxSt.Installed,
            Active:      nginxSt.Running,
            Description: "Web server utama berkinerja ringan dengan auto virtual host .test.",
            BinaryPath:  a.paths.NginxBinary(),
        },
        {
            ID:          "php",
            Name:        "PHP FastCGI Pool",
            Category:    "Runtime",
            Installed:   phpSt.Installed,
            Active:      phpSt.Running,
            Description: "Pool 4 worker php-cgi.exe anti macet dengan Directory Junction switcher.",
            BinaryPath:  a.paths.PHPCurrentDir(),
        },
        {
            ID:          "mysql",
            Name:        "MySQL Server",
            Category:    "Database",
            Installed:   mysqlSt.Installed,
            Active:      mysqlSt.Running,
            Description: "Database relasional utama dengan inisialisasi otomatis dan graceful stop.",
            BinaryPath:  a.paths.MySQLBinary(),
        },
        {
            ID:          "cloudflared",
            Name:        "Cloudflare Tunnel",
            Category:    "Share Publik",
            Installed:   shareSt.Installed,
            Active:      shareSt.ActiveCount > 0,
            Description: "Berbagi proyek lokal ke URL publik HTTPS sementara (trycloudflare.com) tanpa akun.",
            BinaryPath:  cloudflaredPath,
        },
        {
            ID:          "postgresql",
            Name:        "PostgreSQL",
            Category:    "Database",
            Installed:   false,
            Active:      false,
            ComingSoon:  true,
            Description: "Modul opsional yang siap diaktifkan nanti tanpa merombak arsitektur inti.",
            BinaryPath:  filepath.Join(a.paths.BinDir, "postgresql"),
        },
        {
            ID:          "apache",
            Name:        "Apache HTTP Server",
            Category:    "Web Server",
            Installed:   false,
            Active:      false,
            ComingSoon:  true,
            Description: "Modul web server cadangan khusus proyek yang bergantung pada file .htaccess.",
            BinaryPath:  filepath.Join(a.paths.BinDir, "apache"),
        },
    }

    return ModulesState{
        ActivePHPVersion: activeVersion,
        PHPIniPath:       iniPath,
        PHPVersions:      versions,
        PHPExtensions:    extensions,
        Modules:          modules,
    }, nil
}

// SwitchPHPVersion memindahkan junction bin/php/current dan merestart worker PHP bila sedang aktif.
func (a *App) SwitchPHPVersion(versionName string) error {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return a.initErr
    }

    wasRunning := a.php.Status().Running
    if wasRunning {
        if err := a.php.Stop(); err != nil {
            return fmt.Errorf("gagal menghentikan worker PHP sebelum berpindah versi: %w", err)
        }
    }

    if _, err := sys.SwitchPHPVersion(a.paths.PHPDir(), versionName); err != nil {
        return err
    }

    if err := a.php.InitIfNeeded(); err != nil {
        return err
    }

    a.cfg.ActivePHPVersion = versionName
    cfgPath := filepath.Join(a.paths.Root, "config", "app.json")
    if err := config.Save(cfgPath, a.cfg); err != nil {
        return err
    }

    if wasRunning {
        return a.php.Start()
    }
    return nil
}

// TogglePHPExtension mengaktifkan atau menonaktifkan ekstensi pada php.ini versi aktif.
func (a *App) TogglePHPExtension(extName string, enabled bool) error {
    a.mu.Lock()
    defer a.mu.Unlock()

    if a.initErr != nil {
        return a.initErr
    }

    if err := a.php.InitIfNeeded(); err != nil {
        return err
    }

    iniPath := filepath.Join(a.paths.PHPCurrentDir(), "php.ini")
    if err := sys.SetPHPExtension(iniPath, extName, enabled); err != nil {
        return err
    }

    if a.php.Status().Running {
        return a.php.Reload()
    }
    return nil
}

// GetLogSources mengembalikan daftar file log utama yang dapat dipantau di UI.
func (a *App) GetLogSources() []LogSource {
    a.mu.Lock()
    logsDir := a.paths.LogsDir
    a.mu.Unlock()

    return []LogSource{
        {ID: "nginx-error", Label: "Nginx Error", Path: filepath.Join(logsDir, "nginx-error.log")},
        {ID: "nginx-access", Label: "Nginx Access", Path: filepath.Join(logsDir, "nginx-access.log")},
        {ID: "php-cgi", Label: "PHP-CGI", Path: filepath.Join(logsDir, "php-cgi.log")},
        {ID: "mysql-error", Label: "MySQL Error", Path: filepath.Join(logsDir, "mysql-error.log")},
        {ID: "cloudflared", Label: "Cloudflare Tunnel", Path: filepath.Join(logsDir, "cloudflared.log")},
    }
}

// ReadLog membaca ekor log terbaru untuk sourceID tertentu.
func (a *App) ReadLog(sourceID string, maxLines int) (LogContent, error) {
    source, ok := a.findLogSource(sourceID)
    if !ok {
        return LogContent{}, fmt.Errorf("sumber log %q tidak ditemukan", sourceID)
    }

    lines, err := core.ReadLogTail(source.Path, maxLines)
    if err != nil {
        return LogContent{}, err
    }

    return LogContent{
        SourceID: source.ID,
        Path:     source.Path,
        Lines:    lines,
    }, nil
}

// ClearLog mengosongkan isi file log untuk sourceID tertentu.
func (a *App) ClearLog(sourceID string) error {
    source, ok := a.findLogSource(sourceID)
    if !ok {
        return fmt.Errorf("sumber log %q tidak ditemukan", sourceID)
    }
    return core.ClearLogFile(source.Path)
}

// InspectCorePorts memeriksa status port TCP inti (HTTP, HTTPS, MySQL, dan pool PHP).
func (a *App) InspectCorePorts() ([]core.PortStatus, error) {
    a.mu.Lock()
    if a.initErr != nil {
        err := a.initErr
        a.mu.Unlock()
        return nil, err
    }
    ports := []int{a.cfg.Ports.HTTP, a.cfg.Ports.HTTPS, a.cfg.Ports.MySQL}
    ports = append(ports, a.php.WorkerPorts()...)
    a.mu.Unlock()

    return core.InspectPorts(ports)
}

// FreeConflictingPort menghentikan proses non-sistem yang sedang menduduki port target.
func (a *App) FreeConflictingPort(port int) error {
    return core.FreePort(port)
}

func (a *App) collectManagedDomainsLocked() []string {
    domains := a.registry.Domains()
    if vhost.HasAdminerBinary(a.adminerDirLocked()) {
        domains = append(domains, vhost.DefaultAdminerDomain)
    }
    return domains
}

func (a *App) syncVHostsOnlyLocked() ProjectSyncResult {
    projects := a.registry.List()
    warnings := make([]string, 0)
    reloaded := false

    if err := a.vhostGen.SyncAll(projects); err != nil {
        warnings = append(warnings, fmt.Sprintf("Generator vhost Nginx gagal: %v", err))
    } else if a.nginx.Status().Running {
        if err := a.nginx.Reload(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Reload Nginx gagal: %v", err))
        } else {
            reloaded = true
        }
    }

    return ProjectSyncResult{
        Projects:    projects,
        HostsSynced: true,
        NginxReload: reloaded,
        Warning:     strings.Join(warnings, " | "),
    }
}

func (a *App) syncVHostsAndHostsLocked() ProjectSyncResult {
    result := a.syncVHostsOnlyLocked()
    result.HostsSynced = false

    warnings := make([]string, 0, 2)
    if result.Warning != "" {
        warnings = append(warnings, result.Warning)
    }

    helperPath := a.findHostsHelperPath()
    if helperPath == "" {
        warnings = append(warnings, "lipl-hosts.exe belum tersedia; vhost Nginx tersimpan namun file hosts belum diperbarui")
    } else {
        ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
        err := vhost.RunHostsHelperElevated(ctx, helperPath, a.paths.TmpDir, a.collectManagedDomainsLocked())
        cancel()

        if err == nil {
            result.HostsSynced = true
        } else if errors.Is(err, vhost.ErrUACCancelled) {
            warnings = append(warnings, "Elevasi UAC dibatalkan; klik Sinkronkan Hosts nanti untuk memperbarui domain")
        } else {
            warnings = append(warnings, fmt.Sprintf("Sinkronisasi file hosts gagal: %v", err))
        }
    }

    result.Warning = strings.Join(warnings, " | ")
    return result
}

func (a *App) findLogSource(sourceID string) (LogSource, bool) {
    for _, src := range a.GetLogSources() {
        if src.ID == sourceID {
            return src, true
        }
    }
    return LogSource{}, false
}

func formatHTTPURL(domain string, httpPort int) string {
    if httpPort > 0 && httpPort != 80 {
        return fmt.Sprintf("http://%s:%d", domain, httpPort)
    }
    return fmt.Sprintf("http://%s", domain)
}

func openURL(ctx context.Context, url string) error {
    if ctx != nil {
        wailsRuntime.BrowserOpenURL(ctx, url)
        return nil
    }
    return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}