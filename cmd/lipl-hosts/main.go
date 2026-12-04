//go:build windows

package main

import (
    "bufio"
    "context"
    "errors"
    "flag"
    "fmt"
    "os"
    "os/exec"
    "strings"
    "syscall"
    "time"

    "lipl/internal/ssl"
    "lipl/internal/vhost"
)

const (
    createNoWindowFlag uint32 = 0x08000000
    dnsFlushTimeout           = 5 * time.Second
)

func main() {
    action := flag.String("action", "sync", "aksi yang dijalankan (sync | trust-ca | untrust-ca)")
    domainsFile := flag.String("domains-file", "", "path file teks berisi daftar domain (satu per baris)")
    hostsFile := flag.String("hosts-file", vhost.DefaultWindowsHostsPath, "path target file hosts Windows")
    certFile := flag.String("cert-file", "", "path file sertifikat Root CA (.crt) untuk dipasang ke Windows Root Store")
    caName := flag.String("ca-name", ssl.RootCACommonName, "CommonName Root CA untuk penghapusan dari Windows Root Store")
    skipFlush := flag.Bool("skip-flush", false, "lewati pembersihan cache DNS (untuk pengujian)")
    flag.Parse()

    if err := run(*action, *domainsFile, *hostsFile, *certFile, *caName, *skipFlush); err != nil {
        fmt.Fprintf(os.Stderr, "lipl-hosts error: %v\n", err)
        os.Exit(1)
    }
}

func run(action, domainsFile, hostsFile, certFile, caName string, skipFlush bool) error {
    switch action {
    case "sync":
        if strings.TrimSpace(domainsFile) == "" {
            return errors.New("flag -domains-file wajib diisi")
        }
        domains, err := readDomainsFile(domainsFile)
        if err != nil {
            return err
        }
        if err := vhost.SyncHostsFile(hostsFile, domains); err != nil {
            return err
        }
        if !skipFlush {
            if err := flushWindowsDNS(); err != nil {
                return fmt.Errorf("file hosts diperbarui tetapi flush DNS gagal: %w", err)
            }
        }
        return nil

    case "trust-ca":
        if strings.TrimSpace(certFile) == "" {
            return errors.New("flag -cert-file wajib diisi untuk aksi trust-ca")
        }
        return ssl.TrustCertInWindowsStore(certFile)

    case "untrust-ca":
        return ssl.UntrustCertInWindowsStore(caName)

    default:
        return fmt.Errorf("aksi %q tidak dikenali", action)
    }
}

func readDomainsFile(path string) ([]string, error) {
    file, err := os.Open(path)
    if err != nil {
        return nil, fmt.Errorf("gagal membuka file daftar domain %s: %w", path, err)
    }
    defer func() {
        _ = file.Close()
    }()

    domains := make([]string, 0)
    scanner := bufio.NewScanner(file)
    for scanner.Scan() {
        line := strings.TrimSpace(scanner.Text())
        if line == "" || strings.HasPrefix(line, "#") {
            continue
        }
        domains = append(domains, line)
    }
    if err := scanner.Err(); err != nil {
        return nil, fmt.Errorf("gagal membaca file daftar domain %s: %w", path, err)
    }
    return domains, nil
}

func flushWindowsDNS() error {
    dnsapi := syscall.NewLazyDLL("dnsapi.dll")
    proc := dnsapi.NewProc("DnsFlushResolverCache")
    if err := proc.Find(); err == nil {
        ret, _, _ := proc.Call()
        if ret != 0 {
            return nil
        }
    }

    ctx, cancel := context.WithTimeout(context.Background(), dnsFlushTimeout)
    defer cancel()

    cmd := exec.CommandContext(ctx, "ipconfig", "/flushdns")
    cmd.SysProcAttr = &syscall.SysProcAttr{
        HideWindow:    true,
        CreationFlags: createNoWindowFlag,
    }
    output, err := cmd.CombinedOutput()
    if err != nil {
        return fmt.Errorf("ipconfig /flushdns gagal (%s): %w", strings.TrimSpace(string(output)), err)
    }
    return nil
}