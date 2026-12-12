//go:build windows

package sys

import (
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "testing"
    "unsafe"
)

func TestWin64TrayStructAlignment(t *testing.T) {
    if runtime.GOARCH != "amd64" {
        t.Skip("pemeriksaan ukuran struct khusus windows/amd64")
    }

    if got := unsafe.Sizeof(wndClassExW{}); got != 80 {
        t.Fatalf("ukuran WNDCLASSEXW tidak sesuai ABI x64: dapat %d, harap 80", got)
    }
    if got := unsafe.Sizeof(winMsg{}); got != 48 {
        t.Fatalf("ukuran MSG tidak sesuai ABI x64: dapat %d, harap 48", got)
    }
    if got := unsafe.Sizeof(notifyIconDataW{}); got != 976 {
        t.Fatalf("ukuran NOTIFYICONDATAW tidak sesuai ABI x64: dapat %d, harap 976", got)
    }
}

func TestTrayLifecycleStartUpdateAndClose(t *testing.T) {
    tray, err := StartTray(TrayConfig{
        Tooltip: "HavenAMP - Uji System Tray",
    })
    if err != nil {
        if strings.Contains(err.Error(), "Shell_NotifyIconW(NIM_ADD)") {
            t.Skipf("melewati uji System Tray pada sesi non-interaktif/tanpa Explorer taskbar: %v", err)
        }
        t.Fatalf("StartTray gagal: %v", err)
    }
    t.Cleanup(func() {
        tray.Close()
    })

    if err := tray.UpdateTooltip("HavenAMP - 2 layanan aktif"); err != nil {
        t.Fatalf("UpdateTooltip gagal: %v", err)
    }

    // Memanggil Close dua kali harus aman (idempoten).
    tray.Close()
    tray.Close()
}

func TestLoadTrayIconFromEmbeddedICO(t *testing.T) {
    icoPath := filepath.Join("..", "..", "build", "windows", "icon.ico")
    raw, err := os.ReadFile(icoPath)
    if err != nil {
        t.Fatalf("gagal membaca %s: %v", icoPath, err)
    }

    hIcon, owns := loadTrayIconFromICOBytes(raw)
    if hIcon == 0 || !owns {
        t.Fatalf("loadTrayIconFromICOBytes gagal membuat HICON dari icon.ico (hIcon=%v, owns=%v)", hIcon, owns)
    }
    _, _, _ = procDestroyIcon.Call(uintptr(hIcon))

    if badH, badOwns := loadTrayIconFromICOBytes([]byte("not-an-ico")); badH != 0 || badOwns {
        t.Fatalf("data bukan ICO seharusnya ditolak (hIcon=%v, owns=%v)", badH, badOwns)
    }
}