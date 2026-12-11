//go:build windows

package sys

import (
    "errors"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

func TestBuildToolEnvDeduplicatesAndPreservesCaseInsensitivePath(t *testing.T) {
    base := []string{
        "OS=Windows_NT",
        `Path=C:\Windows\System32;D:\HavenAMP\bin\php\;C:\Program Files\Git\cmd`,
        "TEMP=C:\\Temp",
    }
    baseCopy := append([]string(nil), base...)

    got := BuildToolEnv(
        base,
        `D:\HavenAMP\bin\php`,
        `D:\HavenAMP\bin\mysql\bin\`,
        `d:\havenamp\bin\PHP\`, // duplikat case-insensitive
    )

    // baseEnv tidak boleh termutasi.
    for i := range base {
        if base[i] != baseCopy[i] {
            t.Fatalf("baseEnv termutasi pada indeks %d: %q vs %q", i, base[i], baseCopy[i])
        }
    }

    var pathVal string
    pathCount := 0
    for _, kv := range got {
        if len(kv) >= 5 && strings.EqualFold(kv[:5], "PATH=") {
            pathCount++
            pathVal = kv[5:]
        }
    }
    if pathCount != 1 {
        t.Fatalf("seharusnya ada tepat 1 entri PATH, dapat %d (%v)", pathCount, got)
    }

    parts := strings.Split(pathVal, ";")
    want := []string{
        `D:\HavenAMP\bin\php`,
        `D:\HavenAMP\bin\mysql\bin`,
        `C:\Windows\System32`,
        `C:\Program Files\Git\cmd`,
    }
    if len(parts) != len(want) {
        t.Fatalf("entri PATH tidak sesuai: dapat %v, ingin %v", parts, want)
    }
    for i := range want {
        if parts[i] != want[i] {
            t.Fatalf("indeks %d salah: dapat %q, ingin %q", i, parts[i], want[i])
        }
    }

    // Jika baseEnv tidak punya PATH, entri PATH tetap ditambahkan.
    noPathEnv := BuildToolEnv([]string{"FOO=bar"}, `D:\php`, "", `D:\composer`)
    found := false
    for _, kv := range noPathEnv {
        if kv == `PATH=D:\php;D:\composer` {
            found = true
        }
    }
    if !found {
        t.Fatalf("PATH seharusnya ditambahkan saat baseEnv belum punya PATH: %v", noPathEnv)
    }
}

func TestValidateRegisteredProjectPath(t *testing.T) {
    root := t.TempDir()
    registeredDir := filepath.Join(root, "Sites", "DemoApp")
    unregisteredDir := filepath.Join(root, "Sites", "OtherApp")
    filePath := filepath.Join(root, "file.txt")

    for _, dir := range []string{registeredDir, unregisteredDir} {
        if err := os.MkdirAll(dir, 0o755); err != nil {
            t.Fatalf("gagal membuat folder uji: %v", err)
        }
    }
    if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
        t.Fatalf("gagal membuat file uji: %v", err)
    }

    registry := []string{registeredDir + `\`}

    // Cocok case-insensitive + spasi/trailing slash.
    got, err := ValidateRegisteredProjectPath("  "+strings.ToUpper(registeredDir)+`\`+"  ", registry)
    if err != nil {
        t.Fatalf("ValidateRegisteredProjectPath gagal untuk path terdaftar: %v", err)
    }
    if !strings.EqualFold(got, filepath.Clean(registeredDir)) {
        t.Fatalf("hasil path tidak sesuai: dapat %q, ingin %q", got, registeredDir)
    }

    for _, bad := range []string{
        "",
        "   ",
        unregisteredDir,
        filepath.Join(root, "missing-dir"),
        filePath,
    } {
        if _, err := ValidateRegisteredProjectPath(bad, registry); err == nil {
            t.Fatalf("ValidateRegisteredProjectPath seharusnya menolak %q", bad)
        }
    }
}

func TestResolveVSCodeExecutableMultiLayer(t *testing.T) {
    errNotFound := errors.New("not found")

    t.Run("prefers sibling Code.exe when PATH resolves bin/code.cmd", func(t *testing.T) {
        cmdPath := `C:\Users\Dev\AppData\Local\Programs\Microsoft VS Code\bin\code.cmd`
        exePath := `C:\Users\Dev\AppData\Local\Programs\Microsoft VS Code\Code.exe`

        got, err := ResolveVSCodeExecutable(
            func(name string) (string, error) {
                if name == "code" {
                    return cmdPath, nil
                }
                return "", errNotFound
            },
            func(string) string { return "" },
            func(p string) bool { return strings.EqualFold(p, exePath) },
        )
        if err != nil {
            t.Fatalf("ResolveVSCodeExecutable gagal: %v", err)
        }
        if !strings.EqualFold(got, exePath) {
            t.Fatalf("dapat %q, ingin %q", got, exePath)
        }
    })

    t.Run("falls back to cmd/bat when sibling Code.exe missing", func(t *testing.T) {
        batPath := `C:\Tools\VSCode\bin\code.bat`
        got, err := ResolveVSCodeExecutable(
            func(string) (string, error) { return batPath, nil },
            func(string) string { return "" },
            func(string) bool { return false },
        )
        if err != nil {
            t.Fatalf("ResolveVSCodeExecutable gagal: %v", err)
        }
        if !strings.EqualFold(got, batPath) {
            t.Fatalf("dapat %q, ingin %q", got, batPath)
        }
    })

    t.Run("falls back to LOCALAPPDATA", func(t *testing.T) {
        want := filepath.Join(`C:\Users\Dev\AppData\Local`, "Programs", "Microsoft VS Code", "Code.exe")
        got, err := ResolveVSCodeExecutable(
            func(string) (string, error) { return "", errNotFound },
            func(key string) string {
                if key == "LOCALAPPDATA" {
                    return `C:\Users\Dev\AppData\Local`
                }
                return ""
            },
            func(p string) bool { return strings.EqualFold(p, want) },
        )
        if err != nil {
            t.Fatalf("ResolveVSCodeExecutable gagal: %v", err)
        }
        if got != want {
            t.Fatalf("dapat %q, ingin %q", got, want)
        }
    })

    t.Run("falls back to ProgramFiles", func(t *testing.T) {
        want := filepath.Join(`C:\Program Files`, "Microsoft VS Code", "Code.exe")
        got, err := ResolveVSCodeExecutable(
            func(string) (string, error) { return "", errNotFound },
            func(key string) string {
                if key == "ProgramFiles" {
                    return `C:\Program Files`
                }
                return ""
            },
            func(p string) bool { return strings.EqualFold(p, want) },
        )
        if err != nil {
            t.Fatalf("ResolveVSCodeExecutable gagal: %v", err)
        }
        if got != want {
            t.Fatalf("dapat %q, ingin %q", got, want)
        }
    })

    t.Run("returns friendly error when nowhere found", func(t *testing.T) {
        _, err := ResolveVSCodeExecutable(
            func(string) (string, error) { return "", errNotFound },
            func(string) string { return "" },
            func(string) bool { return false },
        )
        if err == nil {
            t.Fatalf("seharusnya mengembalikan error saat VS Code tidak ditemukan")
        }
        const wantMsg = "VS Code tidak ditemukan di PATH maupun folder instalasi standar Windows; pastikan VS Code sudah terpasang."
        if err.Error() != wantMsg {
            t.Fatalf("pesan error tidak sesuai: dapat %q, ingin %q", err.Error(), wantMsg)
        }
    })
}
