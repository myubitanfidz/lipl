//go:build windows

package share

import (
    "bufio"
    "context"
    "errors"
    "fmt"
    "io"
    "net/http"
    "os"
    "os/exec"
    "path/filepath"
    "regexp"
    "sort"
    "strings"
    "sync"
    "syscall"
    "time"

    "lipl/internal/core"
)

const (
    // CloudflaredDownloadURL adalah rilis resmi Windows 64-bit dari repositori cloudflare/cloudflared.
    CloudflaredDownloadURL = "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-windows-amd64.exe"

    createNoWindowFlag  uint32 = 0x08000000
    defaultStartTimeout        = 25 * time.Second
    defaultStopTimeout         = 5 * time.Second
    downloadTimeout            = 5 * time.Minute
    minValidBinaryBytes        = 1024 * 1024 // Pastikan hasil unduhan bukan halaman error HTML kecil
    maxScannerLineBytes        = 256 * 1024
    maxTailLines               = 8
    binaryMissCacheTTL         = 30 * time.Second
)

var tryCloudflareURLPattern = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// StartOptions mendefinisikan target origin lokal yang akan dibagikan melalui Quick Tunnel.
type StartOptions struct {
    ProjectID  string
    Domain     string
    TargetURL  string
    OriginHost string
    UseHTTPS   bool
}

// TunnelInfo merangkum satu sesi tunnel aktif untuk ditampilkan pada kartu proyek.
type TunnelInfo struct {
    ProjectID string    `json:"projectId"`
    Domain    string    `json:"domain"`
    PublicURL string    `json:"publicUrl"`
    TargetURL string    `json:"targetUrl"`
    PID       int       `json:"pid"`
    Running   bool      `json:"running"`
    StartedAt time.Time `json:"startedAt,omitempty"`
    LastError string    `json:"lastError,omitempty"`
}

// Status merangkum ketersediaan binary cloudflared dan daftar tunnel aktif saat ini.
type Status struct {
    Installed   bool         `json:"installed"`
    BinaryPath  string       `json:"binaryPath"`
    ActiveCount int          `json:"activeCount"`
    Tunnels     []TunnelInfo `json:"tunnels"`
}

// DownloadProgress merangkum progres unduhan binary cloudflared untuk UI.
type DownloadProgress struct {
    Downloaded int64 `json:"downloaded"`
    Total      int64 `json:"total"`
    Percent    int   `json:"percent"`
}

type activeTunnel struct {
    info      TunnelInfo
    cmd       *exec.Cmd
    done      chan struct{}
    lastLines []string
    tailMu    sync.Mutex
}

// Manager mengelola banyak sesi Cloudflare Quick Tunnel (maksimal satu per proyek)
// secara aman terhadap konkurensi dan bebas proses yatim.
type Manager struct {
    binDir          string
    logsDir         string
    startTimeout    time.Duration
    downloadURL     string
    httpClient      *http.Client
    minBinaryBytes  int64
    mu              sync.Mutex
    tunnels         map[string]*activeTunnel
    starting        map[string]struct{}
    buildCmd        func(binary string, opts StartOptions) *exec.Cmd
    binCacheMu      sync.Mutex
    cachedBinPath   string
    cachedMissUntil time.Time
    cbMu            sync.RWMutex
    onStatusChange  func(Status)
    onDownloadProg  func(DownloadProgress)
}

// NewManager membuat pengelola tunnel yang mencari cloudflared di runtime/bin atau PATH.
func NewManager(binDir string, logsDir string) *Manager {
    m := &Manager{
        binDir:         binDir,
        logsDir:        logsDir,
        startTimeout:   defaultStartTimeout,
        downloadURL:    CloudflaredDownloadURL,
        httpClient:     http.DefaultClient,
        minBinaryBytes: minValidBinaryBytes,
        tunnels:        make(map[string]*activeTunnel),
        starting:       make(map[string]struct{}),
    }
    m.buildCmd = defaultTunnelCommand
    return m
}

// SetCallbacks mendaftarkan callback opsional untuk perubahan status tunnel dan progres unduhan.
func (m *Manager) SetCallbacks(onStatusChange func(Status), onDownloadProgress func(DownloadProgress)) {
    m.cbMu.Lock()
    m.onStatusChange = onStatusChange
    m.onDownloadProg = onDownloadProgress
    m.cbMu.Unlock()
}

func (m *Manager) emitStatusChange() {
    m.cbMu.RLock()
    fn := m.onStatusChange
    m.cbMu.RUnlock()
    if fn != nil {
        fn(m.Status())
    }
}

func (m *Manager) emitDownloadProgress(p DownloadProgress) {
    m.cbMu.RLock()
    fn := m.onDownloadProg
    m.cbMu.RUnlock()
    if fn != nil {
        fn(p)
    }
}

// ExtractTryCloudflareURL mengambil URL publik trycloudflare.com pertama dari baris log cloudflared.
func ExtractTryCloudflareURL(line string) (string, bool) {
    match := tryCloudflareURLPattern.FindString(strings.ToLower(line))
    if match == "" {
        return "", false
    }
    return match, true
}

// BuildTunnelArgs menyusun argumen CLI cloudflared agar Host header cocok dengan vhost Nginx lokal.
func BuildTunnelArgs(opts StartOptions) []string {
    args := []string{
        "tunnel",
        "--no-autoupdate",
        "--edge-ip-version", "4",
        "--protocol", "http2",
        "--url", opts.TargetURL,
    }
    if strings.TrimSpace(opts.OriginHost) != "" {
        args = append(args, "--http-host-header", opts.OriginHost)
    }
    if opts.UseHTTPS {
        if strings.TrimSpace(opts.OriginHost) != "" {
            args = append(args, "--origin-server-name", opts.OriginHost)
        }
        args = append(args, "--no-tls-verify")
    }
    return args
}

// ManagedBinaryPath mengembalikan lokasi simpan portabel untuk cloudflared.exe di runtime/bin.
func (m *Manager) ManagedBinaryPath() string {
    return filepath.Join(m.binDir, "cloudflared", "cloudflared.exe")
}

// FindBinary mencari cloudflared.exe di direktori portabel runtime/bin lalu jatuh ke PATH sistem.
// Hasil pencarian di-cache agar polling status berkala tidak memindai seluruh direktori PATH berulang kali.
func (m *Manager) FindBinary() string {
    m.binCacheMu.Lock()
    cached := m.cachedBinPath
    missUntil := m.cachedMissUntil
    m.binCacheMu.Unlock()

    if cached != "" && fileExists(cached) {
        return cached
    }

    candidates := []string{
        m.ManagedBinaryPath(),
        filepath.Join(m.binDir, "cloudflared.exe"),
    }
    for _, candidate := range candidates {
        if fileExists(candidate) {
            m.setCachedBinary(candidate)
            return candidate
        }
    }

    if cached == "" && time.Now().Before(missUntil) {
        return ""
    }

    if found, err := exec.LookPath("cloudflared.exe"); err == nil {
        m.setCachedBinary(found)
        return found
    }

    m.binCacheMu.Lock()
    m.cachedBinPath = ""
    m.cachedMissUntil = time.Now().Add(binaryMissCacheTTL)
    m.binCacheMu.Unlock()
    return ""
}

func (m *Manager) setCachedBinary(path string) {
    m.binCacheMu.Lock()
    m.cachedBinPath = path
    m.cachedMissUntil = time.Time{}
    m.binCacheMu.Unlock()
}

// Status mengembalikan ketersediaan binary cloudflared dan seluruh sesi tunnel yang sedang aktif.
func (m *Manager) Status() Status {
    binPath := m.FindBinary()

    m.mu.Lock()
    tunnels := make([]TunnelInfo, 0, len(m.tunnels))
    for _, item := range m.tunnels {
        if item.info.Running {
            tunnels = append(tunnels, item.info)
        }
    }
    m.mu.Unlock()

    sort.Slice(tunnels, func(i, j int) bool {
        return tunnels[i].Domain < tunnels[j].Domain
    })

    return Status{
        Installed:   binPath != "",
        BinaryPath:  binPath,
        ActiveCount: len(tunnels),
        Tunnels:     tunnels,
    }
}

// DownloadBinary mengunduh rilis resmi cloudflared-windows-amd64.exe ke runtime/bin/cloudflared/
// secara atomik serta memverifikasi header executable Windows (MZ).
func (m *Manager) DownloadBinary(ctx context.Context) (string, error) {
    dstPath := m.ManagedBinaryPath()
    dstDir := filepath.Dir(dstPath)
    if err := os.MkdirAll(dstDir, 0o755); err != nil {
        return "", fmt.Errorf("gagal membuat folder cloudflared: %w", err)
    }

    dlCtx, cancel := ensureTimeout(ctx, downloadTimeout)
    defer cancel()

    dlURL := m.downloadURL
    if dlURL == "" {
        dlURL = CloudflaredDownloadURL
    }
    client := m.httpClient
    if client == nil {
        client = http.DefaultClient
    }
    minBytes := m.minBinaryBytes
    if minBytes <= 0 {
        minBytes = minValidBinaryBytes
    }

    req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, dlURL, nil)
    if err != nil {
        return "", fmt.Errorf("gagal menyiapkan permintaan unduh cloudflared: %w", err)
    }
    req.Header.Set("User-Agent", "lipl-local-dev/1.0")

    resp, err := client.Do(req)
    if err != nil {
        return "", fmt.Errorf("gagal mengunduh cloudflared dari GitHub: %w", err)
    }
    defer func() {
        _ = resp.Body.Close()
    }()

    if resp.StatusCode != http.StatusOK {
        return "", fmt.Errorf("server GitHub mengembalikan status HTTP %d saat mengunduh cloudflared", resp.StatusCode)
    }

    outFile, err := os.CreateTemp(dstDir, "cloudflared-*.tmp")
    if err != nil {
        return "", fmt.Errorf("gagal membuat file sementara di %s: %w", dstDir, err)
    }
    tmpPath := outFile.Name()
    renamed := false
    defer func() {
        if !renamed {
            _ = os.Remove(tmpPath)
        }
    }()

    total := resp.ContentLength
    var written int64
    buf := make([]byte, 32*1024)
    lastEmitAt := time.Time{}
    lastPercent := -1

    for {
        n, readErr := resp.Body.Read(buf)
        if n > 0 {
            if _, writeErr := outFile.Write(buf[:n]); writeErr != nil {
                _ = outFile.Close()
                return "", fmt.Errorf("gagal menulis file unduhan cloudflared: %w", writeErr)
            }
            written += int64(n)
            percent := 0
            if total > 0 {
                percent = int(written * 100 / total)
                if percent > 100 {
                    percent = 100
                }
            }
            now := time.Now()
            if lastEmitAt.IsZero() || now.Sub(lastEmitAt) >= 100*time.Millisecond || (total > 0 && percent-lastPercent >= 2) {
                lastEmitAt = now
                lastPercent = percent
                m.emitDownloadProgress(DownloadProgress{
                    Downloaded: written,
                    Total:      total,
                    Percent:    percent,
                })
            }
        }
        if readErr == io.EOF {
            break
        }
        if readErr != nil {
            _ = outFile.Close()
            return "", fmt.Errorf("unduhan cloudflared terputus: %w", readErr)
        }
    }

    if err := outFile.Close(); err != nil {
        return "", fmt.Errorf("gagal menutup file unduhan cloudflared: %w", err)
    }
    if written < minBytes {
        return "", fmt.Errorf("ukuran file cloudflared terlalu kecil (%d byte), unduhan kemungkinan tidak utuh", written)
    }
    if !hasWindowsPEHeader(tmpPath) {
        return "", errors.New("file yang diunduh bukan executable Windows yang valid")
    }

    if err := os.Rename(tmpPath, dstPath); err != nil {
        return "", fmt.Errorf("gagal menyimpan cloudflared.exe ke %s: %w", dstPath, err)
    }
    renamed = true

    finalPercent := 100
    if total <= 0 {
        total = written
    }
    m.emitDownloadProgress(DownloadProgress{
        Downloaded: written,
        Total:      total,
        Percent:    finalPercent,
    })

    m.setCachedBinary(dstPath)
    m.emitStatusChange()
    return dstPath, nil
}

// Start menyalakan Quick Tunnel untuk satu proyek dan menunggu hingga URL publik
// trycloudflare.com berhasil dibaca dari output cloudflared.
func (m *Manager) Start(ctx context.Context, opts StartOptions) (TunnelInfo, error) {
    if strings.TrimSpace(opts.ProjectID) == "" || strings.TrimSpace(opts.TargetURL) == "" {
        return TunnelInfo{}, errors.New("ProjectID dan TargetURL wajib diisi untuk memulai tunnel")
    }

    m.mu.Lock()
    if existing, exists := m.tunnels[opts.ProjectID]; exists && existing.info.Running {
        info := existing.info
        m.mu.Unlock()
        return info, nil
    }
    if _, busy := m.starting[opts.ProjectID]; busy {
        m.mu.Unlock()
        return TunnelInfo{}, fmt.Errorf("tunnel untuk proyek %q sedang dalam proses dinyalakan", opts.ProjectID)
    }
    if m.starting == nil {
        m.starting = make(map[string]struct{})
    }
    m.starting[opts.ProjectID] = struct{}{}
    m.mu.Unlock()

    released := false
    defer func() {
        if released {
            return
        }
        m.mu.Lock()
        delete(m.starting, opts.ProjectID)
        m.mu.Unlock()
    }()

    binPath := m.FindBinary()
    if binPath == "" {
        return TunnelInfo{}, errors.New("cloudflared.exe belum ditemukan; klik Unduh cloudflared Otomatis terlebih dahulu")
    }

    logFile, err := openTunnelLog(m.logsDir)
    if err != nil {
        return TunnelInfo{}, err
    }

    pr, pw := io.Pipe()
    cmd := m.buildCmd(binPath, opts)
    cmd.Stdout = pw
    cmd.Stderr = pw

    if err := cmd.Start(); err != nil {
        _ = pw.Close()
        _ = pr.Close()
        closeQuietly(logFile)
        return TunnelInfo{}, fmt.Errorf("gagal menjalankan cloudflared: %w", err)
    }

    startedAt := time.Now().UTC()
    pid := cmd.Process.Pid
    entry := &activeTunnel{
        info: TunnelInfo{
            ProjectID: opts.ProjectID,
            Domain:    opts.Domain,
            TargetURL: opts.TargetURL,
            PID:       pid,
            Running:   true,
            StartedAt: startedAt,
        },
        cmd:  cmd,
        done: make(chan struct{}),
    }

    urlCh := make(chan string, 1)
    readerDone := make(chan struct{})

    go m.drainOutput(pr, logFile, entry, urlCh, readerDone)
    go m.waitExit(opts.ProjectID, entry, pw, logFile, readerDone)

    m.mu.Lock()
    m.tunnels[opts.ProjectID] = entry
    delete(m.starting, opts.ProjectID)
    released = true
    m.mu.Unlock()

    waitCtx, cancel := ensureTimeout(ctx, m.startTimeout)
    defer cancel()

    select {
    case publicURL := <-urlCh:
        m.mu.Lock()
        entry.info.PublicURL = publicURL
        result := entry.info
        m.mu.Unlock()
        m.emitStatusChange()
        return result, nil

    case <-entry.done:
        return TunnelInfo{}, fmt.Errorf("cloudflared berhenti sebelum URL publik terbentuk (%s)", entry.tailSummary())

    case <-waitCtx.Done():
        _ = m.Stop(opts.ProjectID)
        return TunnelInfo{}, fmt.Errorf("batas waktu menunggu URL trycloudflare.com habis (%s)", entry.tailSummary())
    }
}

// Stop menghentikan pohon proses cloudflared milik satu proyek.
func (m *Manager) Stop(projectID string) error {
    m.mu.Lock()
    entry, exists := m.tunnels[projectID]
    if !exists {
        m.mu.Unlock()
        return nil
    }
    pid := entry.info.PID
    done := entry.done
    m.mu.Unlock()

    killErr := core.KillProcessTree(pid)
    if killErr != nil && entry.cmd != nil && entry.cmd.Process != nil {
        killErr = entry.cmd.Process.Kill()
    }

    select {
    case <-done:
        return nil
    case <-time.After(defaultStopTimeout):
        if killErr != nil {
            return fmt.Errorf("gagal menghentikan tunnel proyek %q (PID %d): %w", projectID, pid, killErr)
        }
        return fmt.Errorf("tunnel proyek %q (PID %d) melewati batas waktu berhenti", projectID, pid)
    }
}

// StopAll menghentikan seluruh sesi Quick Tunnel yang sedang berjalan.
func (m *Manager) StopAll() error {
    m.mu.Lock()
    ids := make([]string, 0, len(m.tunnels))
    for id := range m.tunnels {
        ids = append(ids, id)
    }
    m.mu.Unlock()

    var errs []error
    for _, id := range ids {
        if err := m.Stop(id); err != nil {
            errs = append(errs, err)
        }
    }
    return errors.Join(errs...)
}

func (m *Manager) drainOutput(
    pr *io.PipeReader,
    logFile *os.File,
    entry *activeTunnel,
    urlCh chan<- string,
    readerDone chan<- struct{},
) {
    defer close(readerDone)
    defer func() {
        _ = pr.Close()
    }()

    scanner := bufio.NewScanner(pr)
    scanner.Buffer(make([]byte, 0, 16*1024), maxScannerLineBytes)

    urlSent := false
    for scanner.Scan() {
        line := scanner.Text()
        if logFile != nil {
            _, _ = fmt.Fprintf(logFile, "[%s] %s\n", entry.info.Domain, line)
        }

        trimmed := strings.TrimSpace(line)
        if trimmed != "" {
            entry.appendTail(trimmed)
        }

        if !urlSent {
            if url, ok := ExtractTryCloudflareURL(line); ok {
                urlSent = true
                urlCh <- url
            }
        }
    }
}

func (m *Manager) waitExit(
    projectID string,
    entry *activeTunnel,
    pw *io.PipeWriter,
    logFile *os.File,
    readerDone <-chan struct{},
) {
    exitErr := entry.cmd.Wait()
    _ = pw.Close()
    <-readerDone
    closeQuietly(logFile)

    m.mu.Lock()
    entry.info.Running = false
    if exitErr != nil {
        entry.info.LastError = exitErr.Error()
    }
    if current, ok := m.tunnels[projectID]; ok && current == entry {
        delete(m.tunnels, projectID)
    }
    close(entry.done)
    m.mu.Unlock()
    m.emitStatusChange()
}

func (a *activeTunnel) appendTail(line string) {
    a.tailMu.Lock()
    defer a.tailMu.Unlock()

    a.lastLines = append(a.lastLines, line)
    if len(a.lastLines) > maxTailLines {
        a.lastLines = a.lastLines[len(a.lastLines)-maxTailLines:]
    }
}

func (a *activeTunnel) tailSummary() string {
    a.tailMu.Lock()
    defer a.tailMu.Unlock()

    if len(a.lastLines) == 0 {
        return "periksa koneksi internet dan log cloudflared"
    }
    return strings.Join(a.lastLines, " | ")
}

func defaultTunnelCommand(binary string, opts StartOptions) *exec.Cmd {
    cmd := exec.Command(binary, BuildTunnelArgs(opts)...)
    cmd.SysProcAttr = &syscall.SysProcAttr{
        HideWindow:    true,
        CreationFlags: createNoWindowFlag,
    }
    return cmd
}

func openTunnelLog(logsDir string) (*os.File, error) {
    if strings.TrimSpace(logsDir) == "" {
        return nil, nil
    }
    if err := os.MkdirAll(logsDir, 0o755); err != nil {
        return nil, fmt.Errorf("gagal membuat folder log tunnel %s: %w", logsDir, err)
    }
    logPath := filepath.Join(logsDir, "cloudflared.log")
    file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
    if err != nil {
        return nil, fmt.Errorf("gagal membuka log tunnel %s: %w", logPath, err)
    }
    return file, nil
}

func hasWindowsPEHeader(path string) bool {
    file, err := os.Open(path)
    if err != nil {
        return false
    }
    defer func() {
        _ = file.Close()
    }()

    var header [2]byte
    if _, err := io.ReadFull(file, header[:]); err != nil {
        return false
    }
    return header[0] == 'M' && header[1] == 'Z'
}

func ensureTimeout(ctx context.Context, fallback time.Duration) (context.Context, context.CancelFunc) {
    if ctx == nil {
        return context.WithTimeout(context.Background(), fallback)
    }
    if _, hasDeadline := ctx.Deadline(); hasDeadline {
        return ctx, func() {}
    }
    return context.WithTimeout(ctx, fallback)
}

func closeQuietly(file *os.File) {
    if file != nil {
        _ = file.Close()
    }
}

func fileExists(path string) bool {
    info, err := os.Stat(path)
    return err == nil && !info.IsDir()
}