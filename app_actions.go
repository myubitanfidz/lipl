//go:build windows

package main

import (
    "context"
    "errors"
    "fmt"
    "net/url"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "time"

    wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

    "havenamp/internal/composer"
    "havenamp/internal/config"
    "havenamp/internal/core"
    "havenamp/internal/db"
    "havenamp/internal/drivers"
    "havenamp/internal/installer"
    "havenamp/internal/project"
    "havenamp/internal/setup"
    "havenamp/internal/share"
    "havenamp/internal/ssl"
    "havenamp/internal/sys"
    "havenamp/internal/updater"
    "havenamp/internal/vhost"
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

// GetShareStatus mengembalikan status ketersediaan penyedia tunnel dan daftar sesi tunnel aktif.
func (a *App) GetShareStatus() (share.Status, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return share.Status{}, err
    }
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    return mgr.Status(), nil
}

// SetShareProvider mengubah penyedia tunnel aktif (cloudflare atau ngrok) dan menyimpannya ke app.json.
func (a *App) SetShareProvider(provider string) (share.Status, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    norm, err := share.NormalizeProvider(provider)
    if err != nil {
        return share.Status{}, err
    }

    a.stateMu.RLock()
    if a.initErr != nil {
        initErr := a.initErr
        a.stateMu.RUnlock()
        return share.Status{}, initErr
    }
    paths := a.paths
    nextCfg := a.cfg
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    nextCfg.ShareProvider = norm
    cfgPath := filepath.Join(paths.Root, "config", "app.json")
    if err := config.Save(cfgPath, nextCfg); err != nil {
        return share.Status{}, err
    }

    a.stateMu.Lock()
    a.cfg.ShareProvider = norm
    a.stateMu.Unlock()

    if err := mgr.SetProvider(norm); err != nil {
        return share.Status{}, err
    }
    return mgr.Status(), nil
}

// DownloadCloudflared mengunduh binary resmi cloudflared-windows-amd64.exe ke runtime/bin/cloudflared.
func (a *App) DownloadCloudflared() (share.Status, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return share.Status{}, err
    }
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    if _, err := mgr.DownloadBinary(context.Background()); err != nil {
        return share.Status{}, err
    }
    return mgr.Status(), nil
}

// DownloadNgrok mengunduh dan mengekstrak binary resmi ngrok v3 ke runtime/bin/ngrok secara portabel.
func (a *App) DownloadNgrok() (share.Status, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return share.Status{}, err
    }
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    if _, err := mgr.DownloadNgrok(context.Background()); err != nil {
        return share.Status{}, err
    }
    return mgr.Status(), nil
}

// SaveNgrokAuthToken memvalidasi serta menyimpan authtoken ngrok ke runtime/etc/ngrok/ngrok.yml dan app.json.
func (a *App) SaveNgrokAuthToken(token string) (share.Status, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    validToken, err := share.ValidateNgrokAuthToken(token)
    if err != nil {
        return share.Status{}, err
    }

    a.stateMu.RLock()
    if a.initErr != nil {
        initErr := a.initErr
        a.stateMu.RUnlock()
        return share.Status{}, initErr
    }
    paths := a.paths
    nextCfg := a.cfg
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    if err := mgr.ConfigureNgrokAuthToken(validToken); err != nil {
        return share.Status{}, err
    }

    nextCfg.SetNgrokAuthToken(validToken)
    cfgPath := filepath.Join(paths.Root, "config", "app.json")
    if err := config.Save(cfgPath, nextCfg); err != nil {
        return share.Status{}, err
    }

    a.stateMu.Lock()
    a.cfg.SetNgrokAuthToken(validToken)
    a.stateMu.Unlock()

    return mgr.Status(), nil
}

// StartProjectShare membuka tunnel publik sementara ke vhost lokal proyek memakai penyedia aktif.
func (a *App) StartProjectShare(projectID string) (share.TunnelInfo, error) {
    return a.StartProjectShareWithProvider(projectID, "")
}

// StartProjectShareWithProvider membuka tunnel publik sementara ke vhost lokal proyek memakai penyedia pilihan.
func (a *App) StartProjectShareWithProvider(projectID string, provider string) (share.TunnelInfo, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return share.TunnelInfo{}, err
    }
    registry := a.registry
    nginx := a.nginx
    httpPort := a.cfg.Ports.HTTP
    httpsPort := a.cfg.Ports.HTTPS
    cfgProvider := a.cfg.ShareProvider
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    chosenProvider := strings.TrimSpace(provider)
    if chosenProvider == "" {
        chosenProvider = mgr.Provider()
        if chosenProvider == "" {
            chosenProvider = cfgProvider
        }
    }
    normProvider, err := share.NormalizeProvider(chosenProvider)
    if err != nil {
        return share.TunnelInfo{}, err
    }

    project, ok := registry.Get(projectID)
    if !ok {
        return share.TunnelInfo{}, fmt.Errorf("proyek dengan ID %q tidak ditemukan", projectID)
    }
    if !nginx.Status().Running {
        return share.TunnelInfo{}, errors.New("Nginx sedang berhenti; nyalakan layanan terlebih dahulu sebelum membagikan proyek")
    }

    targetURL := fmt.Sprintf("http://127.0.0.1:%d", httpPort)
    if project.SSLEnabled {
        targetURL = fmt.Sprintf("https://127.0.0.1:%d", httpsPort)
    }

    return mgr.Start(context.Background(), share.StartOptions{
        Provider:   normProvider,
        ProjectID:  project.ID,
        Domain:     project.Domain,
        TargetURL:  targetURL,
        OriginHost: project.Domain,
        HTTPPort:   httpPort,
        UseHTTPS:   project.SSLEnabled,
    })
}

// StopProjectShare menghentikan sesi tunnel publik milik satu proyek.
func (a *App) StopProjectShare(projectID string) error {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return err
    }
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    return mgr.Stop(projectID)
}

// StopAllShares menghentikan seluruh sesi tunnel publik aktif.
func (a *App) StopAllShares() error {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return err
    }
    mgr := a.shareMgr
    a.stateMu.RUnlock()

    return mgr.StopAll()
}

// OpenExternalURL membuka URL publik (khusus skema http:// atau https://) di browser default.
func (a *App) OpenExternalURL(rawURL string) error {
    validated, err := validateExternalURL(rawURL)
    if err != nil {
        return err
    }

    a.stateMu.RLock()
    ctx := a.ctx
    a.stateMu.RUnlock()
    return openURL(ctx, validated)
}

func validateExternalURL(rawURL string) (string, error) {
    cleaned := strings.TrimSpace(rawURL)
    parsed, err := url.Parse(cleaned)
    if err != nil {
        return "", fmt.Errorf("URL tidak valid: %w", err)
    }
    scheme := strings.ToLower(parsed.Scheme)
    if (scheme != "http" && scheme != "https") || strings.TrimSpace(parsed.Host) == "" || parsed.Hostname() == "" {
        return "", errors.New("URL harus menggunakan skema http/https dengan host yang valid")
    }
    return parsed.String(), nil
}

// GetSSLStatus mengembalikan status Root CA lokal dan kepercayaannya pada Windows.
func (a *App) GetSSLStatus() (ssl.Status, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ssl.Status{}, err
    }
    sslMgr := a.sslMgr
    a.stateMu.RUnlock()

    return sslMgr.Status(), nil
}

// TrustLocalRootCA mencetak Root CA lokal bila belum ada, lalu memasangnya
// ke Windows Trusted Root Store melalui dialog UAC havenamp-hosts.exe.
func (a *App) TrustLocalRootCA() (ssl.Status, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ssl.Status{}, err
    }
    sslMgr := a.sslMgr
    binDir := a.paths.BinDir
    a.stateMu.RUnlock()

    pair, err := sslMgr.EnsureRootCA()
    if err != nil {
        return ssl.Status{}, err
    }
    helperPath := findHostsHelperPath(binDir)
    if helperPath == "" {
        return ssl.Status{}, errors.New("havenamp-hosts.exe tidak ditemukan; bangun ulang dengan build.ps1")
    }

    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    err = vhost.RunTrustCAElevated(ctx, helperPath, pair.CertPath)
    cancel()
    if err != nil {
        return ssl.Status{}, err
    }

    sslMgr.InvalidateTrustCache()
    return sslMgr.Status(), nil
}

// ToggleProjectSSL mengaktifkan atau menonaktifkan HTTPS untuk satu proyek,
// mencetak sertifikat leaf otomatis, memperbarui vhost Nginx, dan reload tanpa memicu UAC.
func (a *App) ToggleProjectSSL(id string, enabled bool) (ProjectSyncResult, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ProjectSyncResult{}, err
    }
    registry := a.registry
    sslMgr := a.sslMgr
    vhostGen := a.vhostGen
    nginx := a.nginx
    a.stateMu.RUnlock()

    project, ok := registry.Get(id)
    if !ok {
        return ProjectSyncResult{}, fmt.Errorf("proyek dengan ID %q tidak ditemukan", id)
    }

    if enabled {
        if _, err := sslMgr.EnsureDomainCert(project.Domain); err != nil {
            return ProjectSyncResult{}, err
        }
    }

    updated, err := registry.SetSSL(id, enabled)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := syncVHostsOnly(registry, vhostGen, nginx)
    result.Project = &updated

    if enabled && !sslMgr.Status().RootTrusted {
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
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return nil, err
    }
    registry := a.registry
    a.stateMu.RUnlock()

    return registry.List(), nil
}

// PickFolderDialog membuka dialog pemilih folder native Windows.
func (a *App) PickFolderDialog(title string) (string, error) {
    ctx, err := a.wailsContext()
    if err != nil {
        return "", err
    }
    if strings.TrimSpace(title) == "" {
        title = "Pilih Folder Proyek"
    }

    return wailsRuntime.OpenDirectoryDialog(ctx, wailsRuntime.OpenDialogOptions{
        Title: title,
    })
}

// PickSQLFileDialog membuka dialog native Windows untuk memilih file .sql.
func (a *App) PickSQLFileDialog(title string) (string, error) {
    ctx, err := a.wailsContext()
    if err != nil {
        return "", err
    }
    if strings.TrimSpace(title) == "" {
        title = "Pilih File SQL untuk Diimpor"
    }

    return wailsRuntime.OpenFileDialog(ctx, wailsRuntime.OpenDialogOptions{
        Title: title,
        Filters: []wailsRuntime.FileFilter{
            {DisplayName: "File SQL (*.sql)", Pattern: "*.sql"},
        },
    })
}

// PickZipFileDialog membuka dialog native Windows untuk memilih file .zip runtime atau adminer.php.
func (a *App) PickZipFileDialog(title string) (string, error) {
    ctx, err := a.wailsContext()
    if err != nil {
        return "", err
    }
    if strings.TrimSpace(title) == "" {
        title = "Pilih Arsip ZIP Runtime atau adminer.php"
    }

    return wailsRuntime.OpenFileDialog(ctx, wailsRuntime.OpenDialogOptions{
        Title: title,
        Filters: []wailsRuntime.FileFilter{
            {DisplayName: "Paket Runtime & Adminer (*.zip, *.php)", Pattern: "*.zip;*.php"},
        },
    })
}

// SaveSQLFileDialog membuka dialog native Windows untuk menentukan lokasi simpan ekspor .sql.
func (a *App) SaveSQLFileDialog(defaultFilename string) (string, error) {
    ctx, err := a.wailsContext()
    if err != nil {
        return "", err
    }
    if strings.TrimSpace(defaultFilename) == "" {
        defaultFilename = "backup.sql"
    }
    if !strings.HasSuffix(strings.ToLower(defaultFilename), ".sql") {
        defaultFilename += ".sql"
    }

    return wailsRuntime.SaveFileDialog(ctx, wailsRuntime.SaveDialogOptions{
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

    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        initErr := a.initErr
        a.stateMu.RUnlock()
        return installer.InstallResult{}, initErr
    }
    cfg := a.cfg
    paths := a.paths
    nginx := a.nginx
    mysql := a.mysql
    php := a.php
    a.stateMu.RUnlock()

    var restartDriver drivers.ServiceDriver
    switch info.Kind {
    case installer.KindNginx:
        if nginx.Status().Running {
            if err := nginx.Stop(); err != nil {
                return installer.InstallResult{}, fmt.Errorf("gagal menghentikan Nginx sebelum pembaruan: %w", err)
            }
            restartDriver = nginx
        }
    case installer.KindMySQL:
        if mysql.Status().Running {
            if err := mysql.Stop(); err != nil {
                return installer.InstallResult{}, fmt.Errorf("gagal menghentikan MySQL sebelum pembaruan: %w", err)
            }
            restartDriver = mysql
        }
    case installer.KindPHP:
        sameActive := strings.EqualFold(cfg.ActivePHPVersion, info.VersionName)
        if (sameActive || activateAfterInstall) && php.Status().Running {
            if err := php.Stop(); err != nil {
                return installer.InstallResult{}, fmt.Errorf("gagal menghentikan worker PHP sebelum pembaruan: %w", err)
            }
            restartDriver = php
        }
    }

    res, installErr := installer.InstallZip(installer.InstallOptions{
        ZipPath: zipPath,
        BinDir:  paths.BinDir,
        TmpDir:  paths.TmpDir,
    })
    if installErr != nil {
        if restartDriver != nil {
            _ = restartDriver.Start()
        }
        a.refreshTrayTooltip()
        return installer.InstallResult{}, installErr
    }

    if a.versionCache != nil {
        switch info.Kind {
        case installer.KindNginx:
            a.versionCache.Invalidate(paths.NginxBinary())
            a.warmBinaryVersionsAsync(paths, true, false)
        case installer.KindMySQL:
            a.versionCache.Invalidate(paths.MySQLBinary())
            a.warmBinaryVersionsAsync(paths, false, true)
        }
    }

    if info.Kind == installer.KindPHP {
        shouldActivate := activateAfterInstall || cfg.ActivePHPVersion == ""
        if shouldActivate {
            targetDir, err := sys.SwitchPHPVersion(paths.PHPDir(), res.VersionName)
            if err != nil {
                return res, fmt.Errorf("paket PHP terpasang, tetapi gagal memindahkan junction aktif: %w", err)
            }
            if err := php.InitIfNeeded(); err != nil {
                return res, fmt.Errorf("paket PHP terpasang, tetapi inisialisasi php.ini gagal: %w", err)
            }
            iniPath := filepath.Join(targetDir, "php.ini")
            if _, statErr := os.Stat(iniPath); statErr == nil {
                _, _ = sys.EnableAvailableExtensions(iniPath, targetDir, setup.DefaultPHPExtensions)
            }

            cfg.ActivePHPVersion = res.VersionName
            cfgPath := filepath.Join(paths.Root, "config", "app.json")
            if err := config.Save(cfgPath, cfg); err != nil {
                return res, fmt.Errorf("paket PHP terpasang, tetapi gagal menyimpan app.json: %w", err)
            }

            a.stateMu.Lock()
            a.cfg.ActivePHPVersion = res.VersionName
            a.stateMu.Unlock()
            res.Activated = true
        }
    }

    if info.Kind == installer.KindAdminer {
        _, _ = vhost.EnsureAdminerAssets(adminerDirForPaths(paths))
    }

    if restartDriver != nil {
        if err := restartDriver.Start(); err != nil {
            a.refreshTrayTooltip()
            return res, fmt.Errorf("paket berhasil dipasang, tetapi gagal menyalakan kembali %s: %w", restartDriver.DisplayName(), err)
        }
        res.Restarted = true
    }

    a.refreshTrayTooltip()
    return res, nil
}

// AddProject mendaftarkan folder proyek baru, mencetak vhost Nginx, reload Nginx bila aktif,
// lalu mencoba memperbarui file hosts Windows.
func (a *App) AddProject(rootPath string, customDomain string) (ProjectSyncResult, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ProjectSyncResult{}, err
    }
    registry := a.registry
    vhostGen := a.vhostGen
    nginx := a.nginx
    paths := a.paths
    runHosts := a.runHostsHelper
    a.stateMu.RUnlock()

    project, err := registry.Add(rootPath, customDomain)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := syncVHostsAndHosts(registry, vhostGen, nginx, paths, runHosts)
    result.Project = &project
    return result, nil
}

// RelocateProject memindahkan jalur folder proyek yang sudah terdaftar ke lokasi/drive baru.
func (a *App) RelocateProject(id string, newRootPath string) (ProjectSyncResult, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ProjectSyncResult{}, err
    }
    registry := a.registry
    vhostGen := a.vhostGen
    nginx := a.nginx
    paths := a.paths
    runHosts := a.runHostsHelper
    a.stateMu.RUnlock()

    project, err := registry.Relocate(id, newRootPath)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := syncVHostsAndHosts(registry, vhostGen, nginx, paths, runHosts)
    result.Project = &project
    return result, nil
}

// RemoveProject menghentikan tunnel terkait jika ada, menghapus proyek dari Registry,
// membersihkan vhost auto, dan menyinkronkan hosts.
func (a *App) RemoveProject(id string) (ProjectSyncResult, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ProjectSyncResult{}, err
    }
    shareMgr := a.shareMgr
    registry := a.registry
    vhostGen := a.vhostGen
    nginx := a.nginx
    paths := a.paths
    runHosts := a.runHostsHelper
    a.stateMu.RUnlock()

    if shareMgr != nil {
        _ = shareMgr.Stop(id)
    }

    removed, err := registry.Remove(id)
    if err != nil {
        return ProjectSyncResult{}, err
    }

    result := syncVHostsAndHosts(registry, vhostGen, nginx, paths, runHosts)
    result.Project = &removed
    return result, nil
}

// SyncAllVHostsAndHosts menyinkronkan ulang seluruh konfigurasi vhost Nginx dan file hosts.
func (a *App) SyncAllVHostsAndHosts() (ProjectSyncResult, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ProjectSyncResult{}, err
    }
    registry := a.registry
    vhostGen := a.vhostGen
    nginx := a.nginx
    paths := a.paths
    runHosts := a.runHostsHelper
    a.stateMu.RUnlock()

    return syncVHostsAndHosts(registry, vhostGen, nginx, paths, runHosts), nil
}

// OpenProjectInBrowser membuka domain proyek di browser default Windows dengan skema HTTP atau HTTPS.
func (a *App) OpenProjectInBrowser(domain string) error {
    if err := vhost.ValidateDomain(domain); err != nil {
        return err
    }

    a.stateMu.RLock()
    httpPort := a.cfg.Ports.HTTP
    httpsPort := a.cfg.Ports.HTTPS
    ctx := a.ctx
    registry := a.registry
    a.stateMu.RUnlock()

    sslEnabled := false
    if registry != nil {
        if project, found := registry.FindByDomain(domain); found {
            sslEnabled = project.SSLEnabled
        }
    }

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
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ActionResult{}, err
    }
    paths := a.paths
    registry := a.registry
    vhostGen := a.vhostGen
    nginx := a.nginx
    php := a.php
    httpPort := a.cfg.Ports.HTTP
    ctx := a.ctx
    runHosts := a.runHostsHelper
    a.stateMu.RUnlock()

    adminerDir := adminerDirForPaths(paths)
    if !vhost.HasAdminerBinary(adminerDir) {
        return ActionResult{}, fmt.Errorf("file adminer.php tidak ditemukan di %s", adminerDir)
    }

    syncRes := syncVHostsOnly(registry, vhostGen, nginx)
    warnings := make([]string, 0)
    if syncRes.Warning != "" {
        warnings = append(warnings, syncRes.Warning)
    }

    if !nginx.Status().Running || !php.Status().Running {
        warnings = append(warnings, "Pastikan layanan Nginx dan PHP sedang aktif agar http://db.test dapat diakses")
    }

    needHostsSync := !vhost.HasManagedDomain(vhost.DefaultWindowsHostsPath, vhost.DefaultAdminerDomain)
    helperPath := findHostsHelperPath(paths.BinDir)
    domains := collectManagedDomains(registry, paths)

    if needHostsSync {
        if helperPath == "" {
            warnings = append(warnings, "havenamp-hosts.exe tidak ditemukan; tambahkan 127.0.0.1 db.test secara manual atau bangun ulang helper")
        } else {
            if runHosts == nil {
                runHosts = vhost.RunHostsHelperElevated
            }
            uacCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
            err := runHosts(uacCtx, helperPath, paths.TmpDir, domains)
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
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return nil, err
    }
    mysql := a.mysql
    mgr := a.dbMgr
    a.stateMu.RUnlock()

    if !mysql.Status().Running {
        return []db.DatabaseInfo{}, nil
    }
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
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return nil, err
    }
    mysql := a.mysql
    mgr := a.dbMgr
    a.stateMu.RUnlock()

    if !mysql.Status().Running {
        return nil, errors.New("MySQL sedang berhenti; nyalakan MySQL terlebih dahulu")
    }
    return mgr, nil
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
    info, err := os.Stat(absPath)
    if err != nil {
        return fmt.Errorf("folder %s tidak ditemukan: %w", absPath, err)
    }
    if !info.IsDir() {
        return fmt.Errorf("path %s bukan direktori", absPath)
    }

    cmd := exec.Command("explorer.exe", absPath)
    if err := cmd.Start(); err != nil {
        return err
    }
    go func() {
        _ = cmd.Wait()
    }()
    return nil
}

// OpenRuntimeFolder membuka direktori runtime/ utama di Windows Explorer.
func (a *App) OpenRuntimeFolder() error {
    a.stateMu.RLock()
    root := a.paths.Root
    a.stateMu.RUnlock()
    return a.OpenFolderInExplorer(root)
}

// OpenTerminal meluncurkan Windows Terminal (atau PowerShell) dengan PHP & MySQL aktif
// disuntikkan ke urutan terdepan PATH khusus sesi terminal tersebut.
func (a *App) OpenTerminal() error {
    a.stateMu.RLock()
    phpDir := a.paths.PHPCurrentDir()
    mysqlBinDir := filepath.Join(a.paths.MySQLDir(), "bin")
    workDir := a.paths.Root
    a.stateMu.RUnlock()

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
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return DatabaseOverview{}, err
    }
    mysql := a.mysql
    cfg := a.cfg
    paths := a.paths
    a.stateMu.RUnlock()

    adminerDir := adminerDirForPaths(paths)
    adminerPath := filepath.Join(adminerDir, "adminer.php")
    available := vhost.HasAdminerBinary(adminerDir)

    return DatabaseOverview{
        MySQL:            mysql.Status(),
        Host:             "127.0.0.1",
        Port:             cfg.Ports.MySQL,
        DefaultUser:      "root",
        DataDir:          paths.MySQLDataDir(),
        AdminerAvailable: available,
        AdminerPath:      adminerPath,
        AdminerDomain:    vhost.DefaultAdminerDomain,
        AdminerURL:       formatHTTPURL(vhost.DefaultAdminerDomain, cfg.Ports.HTTP),
    }, nil
}

// GetModulesState membaca versi PHP, daftar ekstensi php.ini, serta kartu modul server.
func (a *App) GetModulesState() (ModulesState, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return ModulesState{}, err
    }
    paths := a.paths
    activeVersion := a.cfg.ActivePHPVersion
    nginx := a.nginx
    php := a.php
    mysql := a.mysql
    shareMgr := a.shareMgr
    a.stateMu.RUnlock()

    versions, err := sys.ListPHPVersions(paths.PHPDir())
    if err != nil {
        return ModulesState{}, err
    }

    for _, v := range versions {
        if v.Active {
            activeVersion = v.Name
            break
        }
    }

    iniPath := filepath.Join(paths.PHPCurrentDir(), "php.ini")
    extensions := make([]sys.PHPExtension, 0)
    if _, statErr := os.Stat(iniPath); statErr == nil {
        if parsed, parseErr := sys.ParsePHPExtensions(iniPath, paths.PHPCurrentDir()); parseErr == nil {
            extensions = parsed
        }
    }

    nginxSt := nginx.Status()
    phpSt := php.Status()
    mysqlSt := mysql.Status()
    shareSt := shareMgr.Status()

    cloudflaredPath := shareSt.CloudflareBinaryPath
    if cloudflaredPath == "" {
        cloudflaredPath = shareMgr.ManagedBinaryPath()
    }
    ngrokPath := shareSt.NgrokBinaryPath
    if ngrokPath == "" {
        ngrokPath = shareMgr.ManagedNgrokBinaryPath()
    }
    cfActive, ngrokActive := false, false
    for _, t := range shareSt.Tunnels {
        if t.Provider == share.ProviderNgrok {
            ngrokActive = true
        } else {
            cfActive = true
        }
    }

    modules := []ModuleCard{
        {
            ID:          "nginx",
            Name:        "Nginx",
            Category:    "Web Server",
            Installed:   nginxSt.Installed,
            Active:      nginxSt.Running,
            Description: "Web server utama berkinerja ringan dengan auto virtual host .test.",
            BinaryPath:  paths.NginxBinary(),
        },
        {
            ID:          "php",
            Name:        "PHP FastCGI Pool",
            Category:    "Runtime",
            Installed:   phpSt.Installed,
            Active:      phpSt.Running,
            Description: "Pool 4 worker php-cgi.exe anti macet dengan Directory Junction switcher.",
            BinaryPath:  paths.PHPCurrentDir(),
        },
        {
            ID:          "mysql",
            Name:        "MySQL Server",
            Category:    "Database",
            Installed:   mysqlSt.Installed,
            Active:      mysqlSt.Running,
            Description: "Database relasional utama dengan inisialisasi otomatis dan graceful stop.",
            BinaryPath:  paths.MySQLBinary(),
        },
        {
            ID:          "cloudflared",
            Name:        "Cloudflare Tunnel",
            Category:    "Share Publik",
            Installed:   shareSt.CloudflareInstalled,
            Active:      cfActive,
            Description: "Berbagi proyek lokal ke URL publik HTTPS sementara (trycloudflare.com) tanpa akun.",
            BinaryPath:  cloudflaredPath,
        },
        {
            ID:          "ngrok",
            Name:        "ngrok Tunnel",
            Category:    "Share Publik",
            Installed:   shareSt.NgrokInstalled,
            Active:      ngrokActive,
            Description: "Penyedia tunnel HTTPS alternatif portabel dengan konfigurasi terisolasi di runtime/etc/ngrok.",
            BinaryPath:  ngrokPath,
        },
        {
            ID:          "postgresql",
            Name:        "PostgreSQL",
            Category:    "Database",
            Installed:   false,
            Active:      false,
            ComingSoon:  true,
            Description: "Modul opsional yang siap diaktifkan nanti tanpa merombak arsitektur inti.",
            BinaryPath:  filepath.Join(paths.BinDir, "postgresql"),
        },
        {
            ID:          "apache",
            Name:        "Apache HTTP Server",
            Category:    "Web Server",
            Installed:   false,
            Active:      false,
            ComingSoon:  true,
            Description: "Modul web server cadangan khusus proyek yang bergantung pada file .htaccess.",
            BinaryPath:  filepath.Join(paths.BinDir, "apache"),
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
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return err
    }
    php := a.php
    paths := a.paths
    cfg := a.cfg
    a.stateMu.RUnlock()

    wasRunning := php.Status().Running
    if wasRunning {
        if err := php.Stop(); err != nil {
            return fmt.Errorf("gagal menghentikan worker PHP sebelum berpindah versi: %w", err)
        }
    }

    if _, err := sys.SwitchPHPVersion(paths.PHPDir(), versionName); err != nil {
        return err
    }

    if err := php.InitIfNeeded(); err != nil {
        return err
    }

    cfg.ActivePHPVersion = versionName
    cfgPath := filepath.Join(paths.Root, "config", "app.json")
    if err := config.Save(cfgPath, cfg); err != nil {
        return err
    }

    a.stateMu.Lock()
    a.cfg.ActivePHPVersion = versionName
    a.stateMu.Unlock()

    if wasRunning {
        err := php.Start()
        a.refreshTrayTooltip()
        return err
    }
    return nil
}

// TogglePHPExtension mengaktifkan atau menonaktifkan ekstensi pada php.ini versi aktif.
func (a *App) TogglePHPExtension(extName string, enabled bool) error {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return err
    }
    php := a.php
    paths := a.paths
    a.stateMu.RUnlock()

    if err := php.InitIfNeeded(); err != nil {
        return err
    }

    iniPath := filepath.Join(paths.PHPCurrentDir(), "php.ini")
    if err := sys.SetPHPExtension(iniPath, extName, enabled); err != nil {
        return err
    }

    if php.Status().Running {
        return php.Reload()
    }
    return nil
}

// GetLogSources mengembalikan daftar file log utama yang dapat dipantau di UI.
func (a *App) GetLogSources() []LogSource {
    a.stateMu.RLock()
    logsDir := a.paths.LogsDir
    a.stateMu.RUnlock()

    return []LogSource{
        {ID: "nginx-error", Label: "Nginx Error", Path: filepath.Join(logsDir, "nginx-error.log")},
        {ID: "nginx-access", Label: "Nginx Access", Path: filepath.Join(logsDir, "nginx-access.log")},
        {ID: "php-cgi", Label: "PHP-CGI", Path: filepath.Join(logsDir, "php-cgi.log")},
        {ID: "mysql-error", Label: "MySQL Error", Path: filepath.Join(logsDir, "mysql-error.log")},
        {ID: "cloudflared", Label: "Cloudflare Tunnel", Path: filepath.Join(logsDir, "cloudflared.log")},
        {ID: "ngrok", Label: "ngrok Tunnel", Path: filepath.Join(logsDir, "ngrok.log")},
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
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return nil, err
    }
    ports := []int{a.cfg.Ports.HTTP, a.cfg.Ports.HTTPS, a.cfg.Ports.MySQL}
    ports = append(ports, a.php.WorkerPorts()...)
    a.stateMu.RUnlock()

    return core.InspectPorts(ports)
}

// FreeConflictingPort menghentikan proses non-sistem yang sedang menduduki port target.
func (a *App) FreeConflictingPort(port int) error {
    return core.FreePort(port)
}

func adminerDirForPaths(paths drivers.RuntimePaths) string {
    return filepath.Join(paths.BinDir, "adminer")
}

func collectManagedDomains(registry *vhost.Registry, paths drivers.RuntimePaths) []string {
    domains := registry.Domains()
    if vhost.HasAdminerBinary(adminerDirForPaths(paths)) {
        domains = append(domains, vhost.DefaultAdminerDomain)
    }
    return domains
}

func syncVHostsOnly(registry *vhost.Registry, vhostGen *vhost.NginxGenerator, nginx *drivers.NginxDriver) ProjectSyncResult {
    projects := registry.List()
    warnings := make([]string, 0)
    reloaded := false

    if err := vhostGen.SyncAll(projects); err != nil {
        warnings = append(warnings, fmt.Sprintf("Generator vhost Nginx gagal: %v", err))
    } else if nginx.Status().Running {
        if err := nginx.Reload(); err != nil {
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

func syncVHostsAndHosts(
    registry *vhost.Registry,
    vhostGen *vhost.NginxGenerator,
    nginx *drivers.NginxDriver,
    paths drivers.RuntimePaths,
    runHosts func(ctx context.Context, helperExePath string, tmpDir string, domains []string) error,
) ProjectSyncResult {
    result := syncVHostsOnly(registry, vhostGen, nginx)
    result.HostsSynced = false

    warnings := make([]string, 0, 2)
    if result.Warning != "" {
        warnings = append(warnings, result.Warning)
    }

    helperPath := findHostsHelperPath(paths.BinDir)
    if helperPath == "" {
        warnings = append(warnings, "havenamp-hosts.exe belum tersedia; vhost Nginx tersimpan namun file hosts belum diperbarui")
    } else {
        if runHosts == nil {
            runHosts = vhost.RunHostsHelperElevated
        }
        ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
        err := runHosts(ctx, helperPath, paths.TmpDir, collectManagedDomains(registry, paths))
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

// GetAppVersion mengembalikan versi aplikasi HavenAMP yang tersemat saat build.
func (a *App) GetAppVersion() string {
    return config.AppVersion
}

// CheckForUpdates memeriksa ketersediaan rilis terbaru HavenAMP dari GitHub Releases.
func (a *App) CheckForUpdates() (updater.UpdateCheckResult, error) {
    a.stateMu.RLock()
    baseCtx := a.ctx
    a.stateMu.RUnlock()
    if baseCtx == nil {
        baseCtx = context.Background()
    }
    ctx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
    defer cancel()

    return updater.NewClient(config.AppVersion).CheckLatest(ctx)
}

// ApplyUpdateAsset mengunduh paket rilis dari URL tepercaya lalu menerapkan pembaruan
// komponen runtime secara in-place atau mendelegasikan penggantian biner inti ke helper.
func (a *App) ApplyUpdateAsset(assetName string, downloadURL string) (updater.ApplyResult, error) {
    if err := updater.ValidateDownloadURL(downloadURL, updater.DefaultAllowedHosts(), false); err != nil {
        return updater.ApplyResult{}, err
    }

    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return updater.ApplyResult{}, err
    }
    ctx := a.ctx
    paths := a.paths
    cfg := a.cfg
    nginx := a.nginx
    php := a.php
    mysql := a.mysql
    shareMgr := a.shareMgr
    pm := a.pm
    versionCache := a.versionCache
    a.stateMu.RUnlock()

    emitProgress := func(ev updater.ProgressEvent) {
        if ctx != nil {
            wailsRuntime.EventsEmit(ctx, "updater:progress", ev)
        }
    }
    emitStage := func(stage, message string, percent int) {
        emitProgress(updater.ProgressEvent{
            Stage:   stage,
            Message: message,
            Percent: percent,
        })
    }

    workDir := filepath.Join(paths.TmpDir, "update", fmt.Sprintf("run-%d", time.Now().UnixNano()))
    safeName := sanitizeUpdateAssetName(assetName)
    zipPath := filepath.Join(workDir, safeName)

    dlBaseCtx := ctx
    if dlBaseCtx == nil {
        dlBaseCtx = context.Background()
    }
    dlCtx, dlCancel := context.WithTimeout(dlBaseCtx, 15*time.Minute)
    defer dlCancel()

    client := updater.NewClient(config.AppVersion)
    emitStage("validating", "Memverifikasi manifest checksums.sha256...", 2)
    latest, err := client.CheckLatest(dlCtx)
    if err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, fmt.Errorf("gagal memeriksa rilis terbaru untuk verifikasi SHA256: %w", err)
    }
    if strings.TrimSpace(latest.ChecksumsURL) == "" {
        err := errors.New("rilis tidak menyertakan manifest checksums.sha256")
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, err
    }
    checksums, err := client.FetchChecksums(dlCtx, latest.ChecksumsURL)
    if err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, fmt.Errorf("gagal mengunduh manifest checksums.sha256: %w", err)
    }
    expectedSHA256, err := updater.LookupChecksum(checksums, assetName)
    if err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, err
    }

    if err := client.DownloadAsset(dlCtx, downloadURL, zipPath, expectedSHA256, emitProgress); err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, err
    }

    staged, err := updater.StageAndValidateZip(zipPath, workDir, emitProgress)
    if err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, err
    }

    hasComp := func(target updater.ComponentKind) bool {
        for _, c := range staged.Components {
            if c == target {
                return true
            }
        }
        return false
    }

    if !staged.HasCoreExe {
        defer os.RemoveAll(workDir)

        var stoppedDrivers []drivers.ServiceDriver
        restartStopped := func() ([]string, error) {
            var restarted []string
            var errs []string
            for _, drv := range stoppedDrivers {
                if err := drv.Start(); err != nil {
                    errs = append(errs, fmt.Sprintf("%s: %v", drv.DisplayName(), err))
                    continue
                }
                restarted = append(restarted, drv.ID())
            }
            if len(errs) > 0 {
                return restarted, errors.New(strings.Join(errs, "; "))
            }
            return restarted, nil
        }

        componentDrivers := []struct {
            comp   updater.ComponentKind
            driver drivers.ServiceDriver
        }{
            {updater.ComponentNginx, nginx},
            {updater.ComponentPHP, php},
            {updater.ComponentMySQL, mysql},
        }
        for _, item := range componentDrivers {
            if !hasComp(item.comp) || item.driver == nil || !item.driver.Status().Running {
                continue
            }
            if err := item.driver.Stop(); err != nil {
                _, _ = restartStopped()
                a.refreshTrayTooltip()
                stopErr := fmt.Errorf("gagal menghentikan %s sebelum pembaruan: %w", item.driver.DisplayName(), err)
                emitStage("error", stopErr.Error(), 0)
                return updater.ApplyResult{}, stopErr
            }
            stoppedDrivers = append(stoppedDrivers, item.driver)
        }

        emitStage("applying", "Menerapkan pembaruan komponen runtime...", 85)
        applied, err := updater.ApplyRuntimeComponents(staged, filepath.Dir(paths.Root), paths.Root, vhost.EnsureAdminerAssets)
        if err != nil {
            _, _ = restartStopped()
            a.refreshTrayTooltip()
            emitStage("error", err.Error(), 0)
            return updater.ApplyResult{}, err
        }

        if versionCache != nil {
            invNginx := hasComp(updater.ComponentNginx)
            invMySQL := hasComp(updater.ComponentMySQL)
            if invNginx {
                versionCache.Invalidate(paths.NginxBinary())
            }
            if invMySQL {
                versionCache.Invalidate(paths.MySQLBinary())
            }
            if invNginx || invMySQL {
                a.warmBinaryVersionsAsync(paths, invNginx, invMySQL)
            }
        }

        if (staged.Component == updater.ComponentPHP || hasComp(updater.ComponentPHP)) && staged.PHPVersion != "" {
            if cfg.ActivePHPVersion == "" || strings.EqualFold(cfg.ActivePHPVersion, staged.PHPVersion) {
                if _, err := sys.SwitchPHPVersion(paths.PHPDir(), staged.PHPVersion); err != nil {
                    _, _ = restartStopped()
                    a.refreshTrayTooltip()
                    emitStage("error", err.Error(), 0)
                    return updater.ApplyResult{}, fmt.Errorf("komponen PHP diperbarui, tetapi gagal menyelaraskan junction aktif: %w", err)
                }
                if php != nil {
                    if err := php.InitIfNeeded(); err != nil {
                        _, _ = restartStopped()
                        a.refreshTrayTooltip()
                        emitStage("error", err.Error(), 0)
                        return updater.ApplyResult{}, fmt.Errorf("komponen PHP diperbarui, tetapi inisialisasi php.ini gagal: %w", err)
                    }
                }
                if cfg.ActivePHPVersion == "" {
                    cfg.ActivePHPVersion = staged.PHPVersion
                    _ = config.Save(filepath.Join(paths.Root, "config", "app.json"), cfg)
                    a.stateMu.Lock()
                    a.cfg.ActivePHPVersion = staged.PHPVersion
                    a.stateMu.Unlock()
                }
            }
        }

        restartedNames, restartErr := restartStopped()
        a.refreshTrayTooltip()
        if restartErr != nil {
            emitStage("error", restartErr.Error(), 0)
            return updater.ApplyResult{
                Success:           false,
                RequiresRestart:   false,
                Kind:              staged.Kind,
                Component:         staged.Component,
                AppliedFiles:      applied,
                RestartedServices: restartedNames,
                Message:           restartErr.Error(),
            }, restartErr
        }

        emitStage("done", "Pembaruan komponen berhasil diterapkan", 100)
        return updater.ApplyResult{
            Success:           true,
            RequiresRestart:   false,
            Kind:              staged.Kind,
            Component:         staged.Component,
            AppliedFiles:      applied,
            RestartedServices: restartedNames,
            Message:           "Pembaruan komponen berhasil diterapkan.",
        }, nil
    }

    emitStage("applying", "Menghentikan layanan dan menyiapkan pembaruan inti...", 85)
    if shareMgr != nil {
        _ = shareMgr.StopAll()
    }
    for _, drv := range []drivers.ServiceDriver{nginx, php, mysql} {
        if drv != nil {
            _ = drv.Stop()
        }
    }
    if pm != nil {
        _ = pm.StopAll(serviceStopTimeout)
    }
    a.refreshTrayTooltip()

    var applied []string
    if len(staged.Components) > 0 {
        applied, err = updater.ApplyRuntimeComponents(staged, filepath.Dir(paths.Root), paths.Root, vhost.EnsureAdminerAssets)
        if err != nil {
            _ = os.RemoveAll(workDir)
            emitStage("error", err.Error(), 0)
            return updater.ApplyResult{}, err
        }
    }

    exePath, err := os.Executable()
    if err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, fmt.Errorf("gagal menentukan path executable: %w", err)
    }
    appDir := filepath.Dir(exePath)

    pid := os.Getpid()
    scriptPath, manifestPath, err := updater.WriteUpdateHelper(workDir, appDir, exePath, staged.CoreStageDir, pid)
    if err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, err
    }

    if err := updater.LaunchUpdateHelper(scriptPath, manifestPath, pid); err != nil {
        _ = os.RemoveAll(workDir)
        emitStage("error", err.Error(), 0)
        return updater.ApplyResult{}, err
    }

    emitStage("restarting", "Pembaruan siap diterapkan. Aplikasi akan dimulai ulang...", 100)
    go func() {
        time.Sleep(250 * time.Millisecond)
        a.QuitApp()
    }()

    return updater.ApplyResult{
        Success:          true,
        RequiresRestart:  true,
        Kind:             staged.Kind,
        Component:        staged.Component,
        AppliedFiles:     applied,
        HelperScriptPath: scriptPath,
        Message:          "Pembaruan siap diterapkan. Aplikasi akan dimulai ulang...",
    }, nil
}

func sanitizeUpdateAssetName(assetName string) string {
    base := filepath.Base(strings.TrimSpace(assetName))
    if base == "" || base == "." || base == ".." || base == string(filepath.Separator) || !strings.HasSuffix(strings.ToLower(base), ".zip") {
        return "update-package.zip"
    }
    return base
}

func (a *App) registeredProjectRoots() ([]string, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return nil, err
    }
    registry := a.registry
    a.stateMu.RUnlock()

    projects := registry.List()
    roots := make([]string, 0, len(projects))
    for _, p := range projects {
        roots = append(roots, p.RootPath)
    }
    return roots, nil
}

// OpenProjectTerminal membuka terminal siap pakai (PHP, MySQL, Composer di PATH) di folder proyek terdaftar.
func (a *App) OpenProjectTerminal(projectPath string) error {
    roots, err := a.registeredProjectRoots()
    if err != nil {
        return err
    }
    validPath, err := sys.ValidateRegisteredProjectPath(projectPath, roots)
    if err != nil {
        return err
    }

    a.stateMu.RLock()
    phpDir := a.paths.PHPCurrentDir()
    mysqlBinDir := filepath.Join(a.paths.MySQLDir(), "bin")
    composerDir := filepath.Join(a.paths.BinDir, "composer")
    a.stateMu.RUnlock()

    return sys.OpenProjectTerminal(validPath, phpDir, mysqlBinDir, composerDir)
}

// OpenProjectInVSCode membuka folder proyek terdaftar di VS Code dengan PATH HavenAMP disuntikkan.
func (a *App) OpenProjectInVSCode(projectPath string) error {
    roots, err := a.registeredProjectRoots()
    if err != nil {
        return err
    }
    validPath, err := sys.ValidateRegisteredProjectPath(projectPath, roots)
    if err != nil {
        return err
    }

    a.stateMu.RLock()
    phpDir := a.paths.PHPCurrentDir()
    mysqlBinDir := filepath.Join(a.paths.MySQLDir(), "bin")
    composerDir := filepath.Join(a.paths.BinDir, "composer")
    a.stateMu.RUnlock()

    return sys.OpenProjectInVSCode(validPath, phpDir, mysqlBinDir, composerDir)
}

// GetPHPQuickConfig membaca preset cepat php.ini (upload_max_filesize, post_max_size, memory_limit, display_errors).
func (a *App) GetPHPQuickConfig() (sys.PHPQuickConfig, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return sys.PHPQuickConfig{}, err
    }
    php := a.php
    paths := a.paths
    a.stateMu.RUnlock()

    if err := php.InitIfNeeded(); err != nil {
        return sys.PHPQuickConfig{}, err
    }
    iniPath := filepath.Join(paths.PHPCurrentDir(), "php.ini")
    return sys.ReadPHPQuickConfig(iniPath)
}

// UpdatePHPQuickConfig memperbarui preset cepat php.ini lalu mereload PHP-CGI bila sedang aktif.
func (a *App) UpdatePHPQuickConfig(input sys.PHPQuickConfig) (sys.PHPQuickConfig, error) {
    a.opMu.Lock()
    defer a.opMu.Unlock()

    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return sys.PHPQuickConfig{}, err
    }
    php := a.php
    paths := a.paths
    a.stateMu.RUnlock()

    if err := php.InitIfNeeded(); err != nil {
        return sys.PHPQuickConfig{}, err
    }
    iniPath := filepath.Join(paths.PHPCurrentDir(), "php.ini")
    updated, err := sys.UpdatePHPQuickConfig(iniPath, input)
    if err != nil {
        return sys.PHPQuickConfig{}, err
    }

    if php.Status().Running {
        if err := php.Reload(); err != nil {
            return updated, fmt.Errorf("php.ini tersimpan, namun reload PHP-CGI gagal: %w", err)
        }
    }
    return updated, nil
}

// GetPortConflicts mendeteksi konflik port aktif layanan inti terhadap proses Windows lain.
func (a *App) GetPortConflicts() ([]core.PortConflictInfo, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return nil, err
    }
    cfg := a.cfg
    paths := a.paths
    php := a.php
    nginx := a.nginx
    mysql := a.mysql
    registry := a.registry
    a.stateMu.RUnlock()

    checkHTTPS := false
    if registry != nil {
        for _, p := range registry.List() {
            if p.SSLEnabled {
                checkHTTPS = true
                break
            }
        }
    }
    var phpPorts []int
    if php != nil {
        phpPorts = php.WorkerPorts()
    }
    return core.DetectPortConflictsWithRuntime(
        cfg.Ports.HTTP,
        cfg.Ports.HTTPS,
        cfg.Ports.MySQL,
        checkHTTPS,
        phpPorts,
        a.ownServicePIDs(nginx, php, mysql),
        core.DefaultRuntimeBinDirs(paths.BinDir),
        nil,
    )
}

// SwitchToSafePorts memindahkan port layanan yang bentrok ke port aman yang tersedia,
// menyimpan konfigurasi, menyinkronkan vhost Nginx, dan menyalakan ulang layanan terdampak.
func (a *App) SwitchToSafePorts() (SettingsResult, error) {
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

    var phpPorts []int
    if prevPHP != nil {
        phpPorts = prevPHP.WorkerPorts()
    }
    plan, err := core.ResolveSafePortsWithRuntime(
        prevCfg.Ports.HTTP,
        prevCfg.Ports.HTTPS,
        prevCfg.Ports.MySQL,
        phpPorts,
        a.ownServicePIDs(prevNginx, prevPHP, prevMySQL),
        core.DefaultRuntimeBinDirs(paths.BinDir),
        nil,
    )
    if err != nil {
        return SettingsResult{}, err
    }
    if !plan.Changed {
        return SettingsResult{Config: prevCfg}, nil
    }

    nextCfg := prevCfg
    nextCfg.Version = config.CurrentSchemaVersion
    nextCfg.Ports.HTTP = plan.HTTP
    nextCfg.Ports.HTTPS = plan.HTTPS
    nextCfg.Ports.MySQL = plan.MySQL

    if err := config.Validate(nextCfg); err != nil {
        return SettingsResult{}, err
    }

    nginxChanged := prevCfg.Ports.HTTP != nextCfg.Ports.HTTP || prevCfg.Ports.HTTPS != nextCfg.Ports.HTTPS
    mysqlChanged := prevCfg.Ports.MySQL != nextCfg.Ports.MySQL

    warnings := make([]string, 0)
    if nginxChanged && prevNginx != nil && prevNginx.Status().Running {
        if err := prevNginx.Stop(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Stop Nginx: %v", err))
        }
    }
    if mysqlChanged && prevMySQL != nil && prevMySQL.Status().Running {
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
    mysql := a.mysql
    vhostGen := a.vhostGen
    a.stateMu.Unlock()

    if nginxChanged {
        if nginx.IsInstalled() || pathExists(paths.NginxConfFile()) {
            if err := nginx.WriteConfig(); err != nil {
                warnings = append(warnings, fmt.Sprintf("Tulis ulang nginx.conf: %v", err))
            }
        }
        if vhostGen != nil && registry != nil {
            if err := vhostGen.SyncAll(registry.List()); err != nil {
                warnings = append(warnings, fmt.Sprintf("Sinkronisasi vhost Nginx: %v", err))
            }
        }
    }
    if mysqlChanged {
        if mysql.IsInstalled() || pathExists(paths.MySQLConfFile()) {
            if err := mysql.WriteConfig(); err != nil {
                warnings = append(warnings, fmt.Sprintf("Tulis ulang my.ini: %v", err))
            }
        }
    }

    restarted := make([]string, 0, 2)
    if nginxChanged && nginx.IsInstalled() {
        if err := nginx.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start Nginx: %v", err))
        } else {
            restarted = append(restarted, "Nginx")
        }
    }
    if mysqlChanged && mysql.IsInstalled() {
        if err := mysql.Start(); err != nil {
            warnings = append(warnings, fmt.Sprintf("Start MySQL: %v", err))
        } else {
            restarted = append(restarted, "MySQL")
        }
    }

    a.refreshTrayTooltip()
    return SettingsResult{
        Config:    nextCfg,
        Restarted: restarted,
        Warnings:  warnings,
    }, nil
}

// IsRootCATrusted mengembalikan status apakah Root CA HavenAMP sudah dipercaya oleh store Windows.
func (a *App) IsRootCATrusted() bool {
    a.stateMu.RLock()
    if a.initErr != nil || a.sslMgr == nil {
        a.stateMu.RUnlock()
        return false
    }
    sslMgr := a.sslMgr
    a.stateMu.RUnlock()

    return sslMgr.IsRootCATrusted()
}

// GetDefaultProjectsDir mengembalikan direktori default untuk proyek baru di sebelah runtime/.
func (a *App) GetDefaultProjectsDir() string {
    a.stateMu.RLock()
    root := a.paths.Root
    a.stateMu.RUnlock()
    return filepath.Join(filepath.Dir(root), "www")
}

// CreateProject membuat proyek baru (starter, empty, atau laravel) beserta auto-DB dan sinkronisasi vhost.
func (a *App) CreateProject(req project.CreateRequest) (project.CreateResult, error) {
    a.stateMu.RLock()
    if a.initErr != nil {
        err := a.initErr
        a.stateMu.RUnlock()
        return project.CreateResult{}, err
    }
    baseCtx := a.ctx
    paths := a.paths
    cfg := a.cfg
    registry := a.registry
    php := a.php
    a.stateMu.RUnlock()

    emitCtx := baseCtx
    if baseCtx == nil {
        baseCtx = context.Background()
    }

    a.createMu.Lock()
    if a.createCancel != nil {
        a.createMu.Unlock()
        return project.CreateResult{}, errors.New("proses pembuatan proyek lain masih berjalan")
    }
    createCtx, cancel := context.WithCancel(baseCtx)
    a.createCancel = cancel
    a.createMu.Unlock()

    defer func() {
        cancel()
        a.createMu.Lock()
        a.createCancel = nil
        a.createMu.Unlock()
    }()

    if strings.EqualFold(strings.TrimSpace(req.Template), "laravel") && php != nil && php.IsInstalled() {
        a.opMu.Lock()
        initErr := php.InitIfNeeded()
        a.opMu.Unlock()
        if initErr != nil {
            return project.CreateResult{}, initErr
        }
    }

    phpDir := paths.PHPCurrentDir()
    phpExe := filepath.Join(phpDir, "php.exe")
    composerDir := filepath.Join(paths.BinDir, "composer")

    deps := project.Dependencies{
        DefaultParentDir: filepath.Join(filepath.Dir(paths.Root), "www"),
        PHPDir:           phpDir,
        PHPExePath:       phpExe,
        PHPIniPath:       filepath.Join(phpDir, "php.ini"),
        MySQLBinDir:      filepath.Join(paths.MySQLDir(), "bin"),
        ComposerDir:      composerDir,
        HTTPPort:         cfg.Ports.HTTP,
        MySQLPort:        cfg.Ports.MySQL,
        Registry:         registry,
        Composer:         composer.NewManager(composerDir, phpExe),
        EnsureMySQLRunning: func() error {
            a.opMu.Lock()
            defer a.opMu.Unlock()
            a.stateMu.RLock()
            curMySQL := a.mysql
            a.stateMu.RUnlock()
            if curMySQL == nil || !curMySQL.IsInstalled() {
                return errors.New("MySQL belum terpasang")
            }
            if curMySQL.Status().Running {
                return nil
            }
            return curMySQL.Start()
        },
        CreateDatabase: func(ctx context.Context, dbName string) error {
            a.stateMu.RLock()
            curDBMgr := a.dbMgr
            a.stateMu.RUnlock()
            if curDBMgr == nil {
                return errors.New("pengelola MySQL belum siap")
            }
            return curDBMgr.CreateDatabaseIfNotExists(ctx, dbName)
        },
        ReloadPHPIfNeeded: func() error {
            a.opMu.Lock()
            defer a.opMu.Unlock()
            a.stateMu.RLock()
            curPHP := a.php
            a.stateMu.RUnlock()
            if curPHP != nil && curPHP.Status().Running {
                return curPHP.Reload()
            }
            return nil
        },
        SyncProject: func(_ vhost.Project) (bool, bool, string) {
            a.opMu.Lock()
            defer a.opMu.Unlock()
            a.stateMu.RLock()
            curReg := a.registry
            curVHostGen := a.vhostGen
            curNginx := a.nginx
            curPaths := a.paths
            curRunHosts := a.runHostsHelper
            a.stateMu.RUnlock()
            syncRes := syncVHostsAndHosts(curReg, curVHostGen, curNginx, curPaths, curRunHosts)
            return syncRes.HostsSynced, syncRes.NginxReload, syncRes.Warning
        },
        OnProgress: func(ev project.CreateProgressEvent) {
            if emitCtx != nil {
                wailsRuntime.EventsEmit(emitCtx, "project:create-progress", ev)
            }
        },
    }

    return project.Create(createCtx, req, deps)
}

// CancelProjectCreate membatalkan proses scaffolding proyek yang sedang berjalan.
func (a *App) CancelProjectCreate() error {
    a.createMu.Lock()
    cancel := a.createCancel
    a.createMu.Unlock()
    if cancel != nil {
        cancel()
    }
    return nil
}
