package core

import (
    "fmt"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

func TestReadLogTailAndClear(t *testing.T) {
    logPath := filepath.Join(t.TempDir(), "nginx-error.log")

    // File yang belum ada harus mengembalikan slice kosong tanpa error.
    emptyLines, err := ReadLogTail(logPath, 50)
    if err != nil || len(emptyLines) != 0 {
        t.Fatalf("ReadLogTail pada file belum ada gagal: %v (%v)", emptyLines, err)
    }

    var b strings.Builder
    for i := 1; i <= 10; i++ {
        fmt.Fprintf(&b, "baris-log-%d\r\n", i)
    }
    if err := os.WriteFile(logPath, []byte(b.String()), 0o644); err != nil {
        t.Fatalf("gagal menulis log uji: %v", err)
    }

    lines, err := ReadLogTail(logPath, 3)
    if err != nil {
        t.Fatalf("ReadLogTail gagal: %v", err)
    }
    if len(lines) != 3 || lines[0] != "baris-log-8" || lines[2] != "baris-log-10" {
        t.Fatalf("hasil ekor log tidak sesuai: %v", lines)
    }

    if err := ClearLogFile(logPath); err != nil {
        t.Fatalf("ClearLogFile gagal: %v", err)
    }
    afterClear, err := ReadLogTail(logPath, 10)
    if err != nil || len(afterClear) != 0 {
        t.Fatalf("log seharusnya kosong setelah ClearLogFile: %v (%v)", afterClear, err)
    }
}