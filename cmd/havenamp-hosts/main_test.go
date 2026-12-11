//go:build windows

package main

import (
    "os"
    "path/filepath"
    "testing"

    "havenamp/internal/vhost"
)

func TestRunRejectsCustomHostsFileWhenElevated(t *testing.T) {
    orig := isProcessElevated
    t.Cleanup(func() { isProcessElevated = orig })
    isProcessElevated = func() bool { return true }

    tmp := t.TempDir()
    domainsFile := filepath.Join(tmp, "domains.txt")
    if err := os.WriteFile(domainsFile, []byte("app.test\n"), 0o644); err != nil {
        t.Fatalf("gagal menulis domains.txt: %v", err)
    }

    customHosts := filepath.Join(tmp, "hosts")
    if err := run("sync", domainsFile, customHosts, "", "", true); err == nil {
        t.Fatalf("run seharusnya menolak -hosts-file kustom saat proses berelevasi")
    }

    if !isDefaultWindowsHostsPath(vhost.DefaultWindowsHostsPath) {
        t.Fatalf("isDefaultWindowsHostsPath seharusnya menerima DefaultWindowsHostsPath")
    }
    if isDefaultWindowsHostsPath(customHosts) {
        t.Fatalf("isDefaultWindowsHostsPath seharusnya menolak path kustom")
    }
}
