package ssl

import "testing"

func TestManagerIsRootCATrusted(t *testing.T) {
    mgr, err := NewManager(t.TempDir())
    if err != nil {
        t.Fatalf("NewManager gagal: %v", err)
    }

    calls := 0
    trusted := true
    mgr.checkTrust = func(commonName string) bool {
        calls++
        if commonName != RootCACommonName {
            t.Fatalf("commonName salah: dapat %q, ingin %q", commonName, RootCACommonName)
        }
        return trusted
    }

    if mgr.IsRootCATrusted() {
        t.Fatalf("IsRootCATrusted seharusnya false saat file Root CA belum ada")
    }
    if calls != 0 {
        t.Fatalf("checkTrust seharusnya tidak dipanggil bila Root CA belum ada, calls=%d", calls)
    }

    if _, err := mgr.EnsureRootCA(); err != nil {
        t.Fatalf("EnsureRootCA gagal: %v", err)
    }

    if !mgr.IsRootCATrusted() {
        t.Fatalf("IsRootCATrusted seharusnya true saat Root CA ada dan dipercaya")
    }
    if calls != 1 {
        t.Fatalf("checkTrust seharusnya dipanggil 1 kali, calls=%d", calls)
    }

    trusted = false
    mgr.InvalidateTrustCache()
    if mgr.IsRootCATrusted() {
        t.Fatalf("IsRootCATrusted seharusnya false setelah cache diinvalidasi dan store tidak mempercayai CA")
    }
    if calls != 2 {
        t.Fatalf("checkTrust seharusnya dipanggil ulang setelah invalidasi cache, calls=%d", calls)
    }
}
