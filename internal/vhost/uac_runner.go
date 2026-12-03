//go:build windows

package vhost

import (
    "context"
    "errors"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "syscall"
    "time"
)

const (
    createNoWindowFlag  uint32 = 0x08000000
    uacCancelledCode           = 1223
    defaultHelperExpiry        = 30 * time.Second
)

// ErrUACCancelled menandakan pengguna menolak dialog persetujuan Administrator Windows.
var ErrUACCancelled = errors.New("elevasi UAC dibatalkan oleh pengguna")

// RunHostsHelperElevated menjalankan binary lipl-hosts.exe dengan elevasi UAC
// sambil menjaga proses GUI utama lipl.exe tetap berjalan sebagai user biasa.
func RunHostsHelperElevated(ctx context.Context, helperExePath string, tmpDir string, domains []string) error {
    if !fileExists(helperExePath) {
        return fmt.Errorf("binary helper hosts tidak ditemukan di %s", helperExePath)
    }

    validated, err := sanitizeDomainList(domains)
    if err != nil {
        return err
    }

    absHelper, err := filepath.Abs(helperExePath)
    if err != nil {
        return fmt.Errorf("gagal menyelesaikan path absolut helper: %w", err)
    }

    if err := os.MkdirAll(tmpDir, 0o755); err != nil {
        return fmt.Errorf("gagal membuat folder sementara %s: %w", tmpDir, err)
    }

    tmpFile, err := os.CreateTemp(tmpDir, "lipl-hosts-*.txt")
    if err != nil {
        return fmt.Errorf("gagal membuat file daftar domain sementara: %w", err)
    }
    tmpPath := tmpFile.Name()
    defer func() {
        _ = os.Remove(tmpPath)
    }()

    payload := strings.Join(validated, "\n")
    if payload != "" {
        payload += "\n"
    }
    if _, err := tmpFile.WriteString(payload); err != nil {
        _ = tmpFile.Close()
        return fmt.Errorf("gagal menulis daftar domain sementara: %w", err)
    }
    if err := tmpFile.Close(); err != nil {
        return fmt.Errorf("gagal menutup file daftar domain sementara: %w", err)
    }

    runCtx := ctx
    var cancel context.CancelFunc
    if _, hasDeadline := ctx.Deadline(); !hasDeadline {
        runCtx, cancel = context.WithTimeout(ctx, defaultHelperExpiry)
        defer cancel()
    }

    psScript := fmt.Sprintf(
        "$ErrorActionPreference='Stop'; try { $p = Start-Process -FilePath '%s' -ArgumentList @('-action','sync','-domains-file','%s') -Verb RunAs -PassThru -Wait; exit $p.ExitCode } catch { [Console]::Error.WriteLine($_.Exception.Message); exit %d }",
        escapePowerShellSingleQuote(absHelper),
        escapePowerShellSingleQuote(tmpPath),
        uacCancelledCode,
    )

    cmd := exec.CommandContext(
        runCtx,
        "powershell.exe",
        "-NoProfile",
        "-NonInteractive",
        "-WindowStyle", "Hidden",
        "-Command", psScript,
    )
    cmd.SysProcAttr = &syscall.SysProcAttr{
        HideWindow:    true,
        CreationFlags: createNoWindowFlag,
    }

    output, err := cmd.CombinedOutput()
    if err == nil {
        return nil
    }

    var exitErr *exec.ExitError
    if errors.As(err, &exitErr) && exitErr.ExitCode() == uacCancelledCode {
        return ErrUACCancelled
    }

    detail := strings.TrimSpace(string(output))
    return fmt.Errorf("lipl-hosts gagal dijalankan (%s): %w", detail, err)
}

func escapePowerShellSingleQuote(value string) string {
    return strings.ReplaceAll(value, "'", "''")
}