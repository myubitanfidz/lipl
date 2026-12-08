//go:build windows

package share

import (
    "bytes"
    "context"
    "net/http"
    "net/http/httptest"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "sync"
    "sync/atomic"
    "syscall"
    "testing"
    "time"
)

func TestExtractTryCloudflareURL(t *testing.T) {
    bannerLine := "2026-12-03T10:00:01Z INF |  https://quiet-marble-otter.trycloudflare.com  |"
    url, ok := ExtractTryCloudflareURL(bannerLine)
    if !ok || url != "https://quiet-marble-otter.trycloudflare.com" {
        t.Fatalf("gagal mengekstrak URL trycloudflare: dapat (%q, %v)", url, ok)
    }

    if _, ok := ExtractTryCloudflareURL("2026-12-03T10:00:01Z INF Requesting new quick Tunnel..."); ok {
        t.Fatalf("baris tanpa URL seharusnya tidak cocok")
    }
}

func TestBuildTunnelArgsHTTPAndHTTPS(t *testing.T) {
    httpArgs := strings.Join(BuildTunnelArgs(StartOptions{
        TargetURL:  "http://127.0.0.1:80",
        OriginHost: "uks-digital.test",
        UseHTTPS:   false,
    }), " ")

    for _, want := range []string{
        "tunnel",
        "--no-autoupdate",
        "--edge-ip-version 4",
        "--protocol http2",
        "--url http://127.0.0.1:80",
        "--http-host-header uks-digital.test",
    } {
        if !strings.Contains(httpArgs, want) {
            t.Fatalf("argumen HTTP tidak memuat %q: %s", want, httpArgs)
        }
    }
    if strings.Contains(httpArgs, "--no-tls-verify") {
        t.Fatalf("argumen HTTP tidak boleh menyertakan --no-tls-verify: %s", httpArgs)
    }

    httpsArgs := strings.Join(BuildTunnelArgs(StartOptions{
        TargetURL:  "https://127.0.0.1:443",
        OriginHost: "uks-digital.test",
        UseHTTPS:   true,
    }), " ")

    for _, want := range []string{
        "--url https://127.0.0.1:443",
        "--http-host-header uks-digital.test",
        "--origin-server-name uks-digital.test",
        "--no-tls-verify",
    } {
        if !strings.Contains(httpsArgs, want) {
            t.Fatalf("argumen HTTPS tidak memuat %q: %s", want, httpsArgs)
        }
    }
}

func TestManagerStartCaptureURLAndStopWithMockProcess(t *testing.T) {
    tmp := t.TempDir()
    binDir := filepath.Join(tmp, "bin")
    logsDir := filepath.Join(tmp, "logs")

    // Siapkan stub binary cloudflared agar FindBinary() menemukan file tanpa akses internet.
    stubBin := filepath.Join(binDir, "cloudflared", "cloudflared.exe")
    if err := os.MkdirAll(filepath.Dir(stubBin), 0o755); err != nil {
        t.Fatalf("gagal membuat folder stub cloudflared: %v", err)
    }
    if err := os.WriteFile(stubBin, []byte("MZ-stub"), 0o644); err != nil {
        t.Fatalf("gagal membuat stub cloudflared.exe: %v", err)
    }

    mgr := NewManager(binDir, logsDir)
    mgr.startTimeout = 8 * time.Second
    mgr.buildCmd = func(_ string, _ StartOptions) *exec.Cmd {
        cmd := exec.Command("cmd.exe", "/C", "echo https://demo-lipl-test.trycloudflare.com & ping -n 20 127.0.0.1 >nul")
        cmd.SysProcAttr = &syscall.SysProcAttr{
            HideWindow:    true,
            CreationFlags: createNoWindowFlag,
        }
        return cmd
    }
    t.Cleanup(func() {
        _ = mgr.StopAll()
    })

    info, err := mgr.Start(context.Background(), StartOptions{
        ProjectID:  "prj_demo",
        Domain:     "demo.test",
        TargetURL:  "http://127.0.0.1:80",
        OriginHost: "demo.test",
    })
    if err != nil {
        t.Fatalf("Manager.Start gagal: %v", err)
    }
    if !info.Running || info.PublicURL != "https://demo-lipl-test.trycloudflare.com" || info.PID <= 0 {
        t.Fatalf("hasil Manager.Start tidak sesuai: %+v", info)
    }

    status := mgr.Status()
    if !status.Installed || status.ActiveCount != 1 {
        t.Fatalf("Status setelah start tidak sesuai: %+v", status)
    }

    if err := mgr.StopAll(); err != nil {
        t.Fatalf("StopAll gagal: %v", err)
    }
    if after := mgr.Status(); after.ActiveCount != 0 {
        t.Fatalf("semua tunnel seharusnya berhenti setelah StopAll: %+v", after)
    }
}

func TestManagerFindBinaryCachesAndInvalidatesOnRemove(t *testing.T) {
    tmp := t.TempDir()
    binDir := filepath.Join(tmp, "bin")
    logsDir := filepath.Join(tmp, "logs")
    stubBin := filepath.Join(binDir, "cloudflared", "cloudflared.exe")
    if err := os.MkdirAll(filepath.Dir(stubBin), 0o755); err != nil {
        t.Fatalf("gagal membuat folder stub: %v", err)
    }
    if err := os.WriteFile(stubBin, []byte("MZ-stub"), 0o644); err != nil {
        t.Fatalf("gagal menulis stub: %v", err)
    }

    mgr := NewManager(binDir, logsDir)
    got := mgr.FindBinary()
    if got != stubBin {
        t.Fatalf("FindBinary() = %q, harap %q", got, stubBin)
    }
    if mgr.cachedBinPath != stubBin {
        t.Fatalf("cache binary seharusnya terisi %q, dapat %q", stubBin, mgr.cachedBinPath)
    }

    // Hapus file dan pastikan cache tidak lagi mengembalikan path yang sudah hilang.
    if err := os.Remove(stubBin); err != nil {
        t.Fatalf("gagal menghapus stub: %v", err)
    }
    t.Setenv("PATH", tmp)
    gotAfterRemove := mgr.FindBinary()
    if gotAfterRemove != "" {
        t.Fatalf("FindBinary() setelah file dihapus seharusnya kosong, dapat %q", gotAfterRemove)
    }
    if mgr.cachedMissUntil.IsZero() {
        t.Fatalf("cachedMissUntil seharusnya terisi saat binary tidak ditemukan")
    }
}

func BenchmarkManagerFindBinaryCached(b *testing.B) {
    tmp := b.TempDir()
    binDir := filepath.Join(tmp, "bin")
    stubBin := filepath.Join(binDir, "cloudflared", "cloudflared.exe")
    if err := os.MkdirAll(filepath.Dir(stubBin), 0o755); err != nil {
        b.Fatal(err)
    }
    if err := os.WriteFile(stubBin, []byte("MZ-stub"), 0o644); err != nil {
        b.Fatal(err)
    }

    mgr := NewManager(binDir, filepath.Join(tmp, "logs"))
    _ = mgr.FindBinary()

    b.ReportAllocs()
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        if mgr.FindBinary() == "" {
            b.Fatal("expected cached binary path")
        }
    }
}

func TestManagerConcurrentStartSameProjectPreventsDuplicateSpawn(t *testing.T) {
    tmp := t.TempDir()
    binDir := filepath.Join(tmp, "bin")
    stubBin := filepath.Join(binDir, "cloudflared", "cloudflared.exe")
    if err := os.MkdirAll(filepath.Dir(stubBin), 0o755); err != nil {
        t.Fatalf("gagal membuat folder stub: %v", err)
    }
    if err := os.WriteFile(stubBin, []byte("MZ-stub"), 0o644); err != nil {
        t.Fatalf("gagal menulis stub: %v", err)
    }

    mgr := NewManager(binDir, filepath.Join(tmp, "logs"))
    mgr.startTimeout = 5 * time.Second
    var spawns atomic.Int32
    mgr.buildCmd = func(_ string, _ StartOptions) *exec.Cmd {
        spawns.Add(1)
        cmd := exec.Command("cmd.exe", "/C", "echo https://race-guard-test.trycloudflare.com && ping -n 20 127.0.0.1 >nul")
        cmd.SysProcAttr = &syscall.SysProcAttr{
            HideWindow:    true,
            CreationFlags: createNoWindowFlag,
        }
        return cmd
    }
    t.Cleanup(func() {
        _ = mgr.StopAll()
    })

    opts := StartOptions{
        ProjectID: "proj-race",
        Domain:    "race.test",
        TargetURL: "http://127.0.0.1:80",
    }

    const callers = 4
    var wg sync.WaitGroup
    errs := make([]error, callers)
    gate := make(chan struct{})
    wg.Add(callers)
    for i := 0; i < callers; i++ {
        go func(idx int) {
            defer wg.Done()
            <-gate
            _, errs[idx] = mgr.Start(context.Background(), opts)
        }(i)
    }
    close(gate)
    wg.Wait()

    if got := spawns.Load(); got != 1 {
        t.Fatalf("buildCmd seharusnya hanya dipanggil 1x untuk ProjectID sama, dapat %d (errs=%v)", got, errs)
    }
}

func TestDownloadBinaryAtomicSaveAndRejectsNonPE(t *testing.T) {
    t.Run("atomic save valid PE with progress callback", func(t *testing.T) {
        payload := append([]byte{'M', 'Z'}, bytes.Repeat([]byte{'A'}, 4094)...)
        srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            w.WriteHeader(http.StatusOK)
            _, _ = w.Write(payload)
        }))
        defer srv.Close()

        tmp := t.TempDir()
        mgr := NewManager(filepath.Join(tmp, "bin"), filepath.Join(tmp, "logs"))
        mgr.downloadURL = srv.URL
        mgr.httpClient = srv.Client()
        mgr.minBinaryBytes = 1024

        var gotProgress []DownloadProgress
        var statusEmitted atomic.Bool
        var mu sync.Mutex
        mgr.SetCallbacks(
            func(st Status) {
                if st.Installed {
                    statusEmitted.Store(true)
                }
            },
            func(p DownloadProgress) {
                mu.Lock()
                gotProgress = append(gotProgress, p)
                mu.Unlock()
            },
        )

        dst, err := mgr.DownloadBinary(context.Background())
        if err != nil {
            t.Fatalf("DownloadBinary gagal: %v", err)
        }
        data, err := os.ReadFile(dst)
        if err != nil || !bytes.Equal(data, payload) {
            t.Fatalf("isi binary hasil unduhan tidak cocok (err=%v, len=%d)", err, len(data))
        }
        entries, err := os.ReadDir(filepath.Dir(dst))
        if err != nil {
            t.Fatalf("gagal membaca direktori target: %v", err)
        }
        for _, e := range entries {
            if strings.HasSuffix(e.Name(), ".tmp") {
                t.Fatalf("file sementara tertinggal setelah atomic rename: %s", e.Name())
            }
        }
        mu.Lock()
        defer mu.Unlock()
        if len(gotProgress) == 0 || gotProgress[len(gotProgress)-1].Percent != 100 {
            t.Fatalf("progres unduhan tidak mencapai 100%%: %+v", gotProgress)
        }
        if !statusEmitted.Load() {
            t.Fatalf("callback status Installed tidak dipicu setelah unduhan selesai")
        }
    })

    t.Run("rejects non-PE payload and cleans temp file", func(t *testing.T) {
        payload := bytes.Repeat([]byte("<html>error</html>"), 128)
        srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            w.WriteHeader(http.StatusOK)
            _, _ = w.Write(payload)
        }))
        defer srv.Close()

        tmp := t.TempDir()
        mgr := NewManager(filepath.Join(tmp, "bin"), filepath.Join(tmp, "logs"))
        mgr.downloadURL = srv.URL
        mgr.httpClient = srv.Client()
        mgr.minBinaryBytes = 1024

        if _, err := mgr.DownloadBinary(context.Background()); err == nil {
            t.Fatalf("DownloadBinary seharusnya menolak payload non-PE")
        }
        if _, err := os.Stat(mgr.ManagedBinaryPath()); !os.IsNotExist(err) {
            t.Fatalf("file tujuan tidak boleh terbuat saat payload non-PE ditolak")
        }
        entries, err := os.ReadDir(filepath.Dir(mgr.ManagedBinaryPath()))
        if err != nil {
            t.Fatalf("gagal membaca direktori target: %v", err)
        }
        if len(entries) != 0 {
            t.Fatalf("direktori target seharusnya bersih dari file sementara, ditemukan %d file", len(entries))
        }
    })
}