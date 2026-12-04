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

func TestReadLogTailCacheHitInvalidationAndIsolation(t *testing.T) {
    logPath := filepath.Join(t.TempDir(), "cached.log")
    if err := os.WriteFile(logPath, []byte("line-1\nline-2\n"), 0o644); err != nil {
        t.Fatalf("gagal menulis log awal: %v", err)
    }

    first, err := ReadLogTail(logPath, 10)
    if err != nil || len(first) != 2 {
        t.Fatalf("pembacaan pertama gagal: %v (%v)", first, err)
    }
    // Mutasi slice hasil pemanggil tidak boleh merusak cache.
    first[0] = "mutated"

    second, err := ReadLogTail(logPath, 10)
    if err != nil || len(second) != 2 || second[0] != "line-1" {
        t.Fatalf("cache hit tidak mengembalikan salinan bersih: %v (%v)", second, err)
    }

    // Tambahkan baris baru (ukuran berubah) -> cache harus diperbarui.
    f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
    if err != nil {
        t.Fatalf("gagal membuka log untuk append: %v", err)
    }
    _, _ = f.WriteString("line-3\n")
    _ = f.Close()

    third, err := ReadLogTail(logPath, 10)
    if err != nil || len(third) != 3 || third[2] != "line-3" {
        t.Fatalf("cache tidak terinvalidasi setelah append: %v (%v)", third, err)
    }
}

func benchmarkReadLogTailCached(b *testing.B, targetBytes int) {
    logPath := filepath.Join(b.TempDir(), "bench.log")
    line := strings.Repeat("a", 127) + "\n"
    var sb strings.Builder
    for sb.Len() < targetBytes {
        sb.WriteString(line)
    }
    if err := os.WriteFile(logPath, []byte(sb.String()), 0o644); err != nil {
        b.Fatal(err)
    }

    if _, err := ReadLogTail(logPath, 200); err != nil {
        b.Fatal(err)
    }

    b.ReportAllocs()
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        lines, err := ReadLogTail(logPath, 200)
        if err != nil || len(lines) == 0 {
            b.Fatalf("ReadLogTail gagal: %v", err)
        }
    }
}

func BenchmarkReadLogTailCached256KB(b *testing.B) {
    benchmarkReadLogTailCached(b, 256*1024)
}

func BenchmarkReadLogTailCached2MB(b *testing.B) {
    benchmarkReadLogTailCached(b, 2*1024*1024)
}