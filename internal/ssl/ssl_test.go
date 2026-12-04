package ssl

import (
    "crypto/x509"
    "testing"
)

func TestRootCAAndDomainCertVerificationChain(t *testing.T) {
    mgr, err := NewManager(t.TempDir())
    if err != nil {
        t.Fatalf("NewManager gagal: %v", err)
    }

    rootPair, err := mgr.EnsureRootCA()
    if err != nil {
        t.Fatalf("EnsureRootCA gagal: %v", err)
    }

    caCert, _, err := loadCertAndKey(rootPair.CertPath, rootPair.KeyPath)
    if err != nil {
        t.Fatalf("gagal memuat ulang Root CA: %v", err)
    }
    if !caCert.IsCA || caCert.Subject.CommonName != RootCACommonName {
        t.Fatalf("properti Root CA tidak sesuai: IsCA=%v CN=%q", caCert.IsCA, caCert.Subject.CommonName)
    }

    // Memanggil EnsureRootCA ulang harus memakai ulang sertifikat dengan nomor seri sama.
    secondRoot, err := mgr.EnsureRootCA()
    if err != nil {
        t.Fatalf("EnsureRootCA kedua gagal: %v", err)
    }
    caCert2, _, err := loadCertAndKey(secondRoot.CertPath, secondRoot.KeyPath)
    if err != nil || caCert2.SerialNumber.Cmp(caCert.SerialNumber) != 0 {
        t.Fatalf("Root CA seharusnya dipakai ulang tanpa cetak ulang")
    }

    leafPair, err := mgr.EnsureDomainCert("uks-digital.test")
    if err != nil {
        t.Fatalf("EnsureDomainCert gagal: %v", err)
    }
    leafCert, _, err := loadCertAndKey(leafPair.CertPath, leafPair.KeyPath)
    if err != nil {
        t.Fatalf("gagal memuat ulang sertifikat domain: %v", err)
    }

    roots := x509.NewCertPool()
    roots.AddCert(caCert)

    for _, host := range []string{"uks-digital.test", "api.uks-digital.test"} {
        if _, err := leafCert.Verify(x509.VerifyOptions{
            DNSName:   host,
            Roots:     roots,
            KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
        }); err != nil {
            t.Fatalf("verifikasi rantai sertifikat gagal untuk %s: %v", host, err)
        }
    }
}

func TestManagerStatusTrustCacheAndInvalidation(t *testing.T) {
    mgr, err := NewManager(t.TempDir())
    if err != nil {
        t.Fatalf("NewManager gagal: %v", err)
    }
    if _, err := mgr.EnsureRootCA(); err != nil {
        t.Fatalf("EnsureRootCA gagal: %v", err)
    }

    calls := 0
    mgr.checkTrust = func(string) bool {
        calls++
        return calls == 1
    }

    first := mgr.Status()
    second := mgr.Status()
    if !first.RootTrusted || !second.RootTrusted || calls != 1 {
        t.Fatalf("cache trust tidak bekerja: first=%v second=%v calls=%d", first.RootTrusted, second.RootTrusted, calls)
    }

    mgr.InvalidateTrustCache()
    third := mgr.Status()
    if third.RootTrusted || calls != 2 {
        t.Fatalf("invalidasi cache seharusnya memicu cek ulang: third=%v calls=%d", third.RootTrusted, calls)
    }
}