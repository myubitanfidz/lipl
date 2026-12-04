//go:build windows

package db

import (
    "context"
    "os"
    "path/filepath"
    "testing"
)

func TestValidateDatabaseNameSafety(t *testing.T) {
    validNames := []string{"laravel_lipl", "uks_digital_2026", "app1"}
    for _, name := range validNames {
        if err := ValidateDatabaseName(name); err != nil {
            t.Fatalf("nama database valid %q seharusnya lolos, dapat: %v", name, err)
        }
    }

    invalidNames := []string{
        "",
        "mysql",
        "information_schema",
        "performance_schema",
        "sys",
        "db-pakai-dash",
        "db; DROP DATABASE other;",
        "spasi nama",
        "`quoted`",
    }
    for _, name := range invalidNames {
        if err := ValidateDatabaseName(name); err == nil {
            t.Fatalf("nama database tidak aman/sistem %q seharusnya ditolak", name)
        }
    }
}

func TestParseDatabaseListOutput(t *testing.T) {
    sample := "laravel_app\t14\t2.45\r\nuks_digital\t0\t0.00\r\n"
    parsed := parseDatabaseListOutput(sample)

    if len(parsed) != 2 {
        t.Fatalf("jumlah database seharusnya 2, dapat %d", len(parsed))
    }
    if parsed[0].Name != "laravel_app" || parsed[0].Tables != 14 || parsed[0].SizeMB != 2.45 {
        t.Fatalf("baris 1 tidak sesuai: %+v", parsed[0])
    }
    if parsed[1].Name != "uks_digital" || parsed[1].Tables != 0 || parsed[1].SizeMB != 0 {
        t.Fatalf("baris 2 tidak sesuai: %+v", parsed[1])
    }
}

func TestImportSQLValidatesInputBeforeRunningBinary(t *testing.T) {
    mgr := NewMySQLManager(MySQLManagerConfig{MySQLBinDir: t.TempDir()})

    txtFile := filepath.Join(t.TempDir(), "notes.txt")
    if err := os.WriteFile(txtFile, []byte("SELECT 1;"), 0o644); err != nil {
        t.Fatalf("gagal membuat file uji: %v", err)
    }

    if err := mgr.ImportSQL(context.Background(), "laravel_app", txtFile); err == nil {
        t.Fatalf("ImportSQL seharusnya menolak ekstensi selain .sql")
    }
    if err := mgr.ImportSQL(context.Background(), "mysql", txtFile); err == nil {
        t.Fatalf("ImportSQL seharusnya menolak database sistem mysql")
    }
}