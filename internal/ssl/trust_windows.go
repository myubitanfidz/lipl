//go:build windows

package ssl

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
    createNoWindowFlag uint32 = 0x08000000
    certutilTimeout           = 10 * time.Second
)

// IsRootCATrusted memeriksa apakah Root CA sudah terpasang di Windows Local Machine Root Store.
// Operasi baca ini berjalan tanpa memerlukan hak Administrator.
func IsRootCATrusted(commonName string) bool {
    if strings.TrimSpace(commonName) == "" {
        return false
    }

    ctx, cancel := context.WithTimeout(context.Background(), certutilTimeout)
    defer cancel()

    cmd := newHiddenCertutil(ctx, "-verifystore", "Root", commonName)
    return cmd.Run() == nil
}

// TrustCertInWindowsStore memasang sertifikat .crt ke Windows Local Machine Trusted Root Store.
// Fungsi ini wajib dipanggil dari proses berelevasi Administrator (havenamp-hosts.exe).
func TrustCertInWindowsStore(certPath string) error {
    cleaned := filepath.Clean(strings.TrimSpace(certPath))
    if cleaned == "" || !fileExists(cleaned) {
        return fmt.Errorf("file sertifikat Root CA tidak ditemukan di %s", certPath)
    }
    ext := strings.ToLower(filepath.Ext(cleaned))
    if ext != ".crt" && ext != ".cer" && ext != ".pem" {
        return fmt.Errorf("ekstensi file sertifikat %q tidak diizinkan", ext)
    }

    ctx, cancel := context.WithTimeout(context.Background(), certutilTimeout)
    defer cancel()

    cmd := newHiddenCertutil(ctx, "-addstore", "-f", "Root", cleaned)
    output, err := cmd.CombinedOutput()
    if err != nil {
        return fmt.Errorf("certutil gagal memasang Root CA (%s): %w", strings.TrimSpace(string(output)), err)
    }
    return nil
}

// UntrustCertInWindowsStore menghapus sertifikat Root CA dari Windows Trusted Root Store.
func UntrustCertInWindowsStore(commonName string) error {
    trimmed := strings.TrimSpace(commonName)
    if trimmed == "" {
        return errors.New("nama CommonName Root CA tidak boleh kosong")
    }

    ctx, cancel := context.WithTimeout(context.Background(), certutilTimeout)
    defer cancel()

    cmd := newHiddenCertutil(ctx, "-delstore", "Root", trimmed)
    output, err := cmd.CombinedOutput()
    if err != nil {
        return fmt.Errorf("certutil gagal menghapus Root CA (%s): %w", strings.TrimSpace(string(output)), err)
    }
    return nil
}

func newHiddenCertutil(ctx context.Context, args ...string) *exec.Cmd {
    cmd := exec.CommandContext(ctx, system32ExePath("certutil.exe"), args...)
    cmd.SysProcAttr = &syscall.SysProcAttr{
        HideWindow:    true,
        CreationFlags: createNoWindowFlag,
    }
    return cmd
}

func system32ExePath(name string) string {
    root := strings.TrimSpace(os.Getenv("SystemRoot"))
    if root == "" {
        root = `C:\Windows`
    }
    return filepath.Join(root, "System32", name)
}