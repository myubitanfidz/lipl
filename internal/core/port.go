//go:build windows

package core

import (
    "context"
    "fmt"
    "net"
    "strconv"
    "strings"
)

const (
    minValidPort = 1
    maxValidPort = 65535
)

// PortStatus menjelaskan apakah sebuah port TCP sedang dipakai serta identitas proses pemiliknya.
type PortStatus struct {
    Port        int    `json:"port"`
    InUse       bool   `json:"inUse"`
    PID         int    `json:"pid,omitempty"`
    ProcessName string `json:"processName,omitempty"`
    LocalAddr   string `json:"localAddr,omitempty"`
}

// InspectPort memeriksa apakah port TCP tersedia di antarmuka lokal Windows.
// Jika port terpakai, fungsi melacak PID dan nama aplikasi pemilik port lewat netstat dan tasklist.
func InspectPort(port int) (PortStatus, error) {
    if port < minValidPort || port > maxValidPort {
        return PortStatus{}, fmt.Errorf("nomor port di luar rentang valid (%d-%d): %d", minValidPort, maxValidPort, port)
    }

    if canBindLocalTCP(port) {
        return PortStatus{
            Port:  port,
            InUse: false,
        }, nil
    }

    pid, localAddr, err := findListeningPID(port)
    if err != nil {
        return PortStatus{
            Port:        port,
            InUse:       true,
            ProcessName: "Tidak dapat melacak proses",
        }, err
    }

    status := PortStatus{
        Port:      port,
        InUse:     true,
        PID:       pid,
        LocalAddr: localAddr,
    }

    if pid == 0 {
        status.ProcessName = "Reservasi sistem atau Hyper-V/WSL"
        return status, nil
    }

    procName, exists, lookupErr := LookupProcessName(pid)
    if lookupErr == nil && exists {
        status.ProcessName = procName
    } else {
        status.ProcessName = "Proses tidak dikenali"
    }

    return status, nil
}

// InspectPorts memeriksa beberapa port sekaligus secara berurutan (misalnya 80, 443, 3306).
func InspectPorts(ports []int) ([]PortStatus, error) {
    results := make([]PortStatus, 0, len(ports))
    for _, port := range ports {
        status, err := InspectPort(port)
        if err != nil {
            return results, err
        }
        results = append(results, status)
    }
    return results, nil
}

// FreePort menghentikan proses yang sedang menduduki port tujuan, kecuali PID sistem kritis Windows.
func FreePort(port int) error {
    status, err := InspectPort(port)
    if err != nil {
        return err
    }
    if !status.InUse {
        return nil
    }
    if status.PID < minKillablePID {
        return fmt.Errorf("port %d dipakai oleh proses sistem (%s, PID %d) dan tidak boleh dihentikan paksa", port, status.ProcessName, status.PID)
    }

    return KillProcessTree(status.PID)
}

func canBindLocalTCP(port int) bool {
    addresses := []string{
        fmt.Sprintf("127.0.0.1:%d", port),
        fmt.Sprintf("0.0.0.0:%d", port),
    }

    for _, addr := range addresses {
        listener, err := net.Listen("tcp4", addr)
        if err != nil {
            return false
        }
        _ = listener.Close()
    }
    return true
}

func findListeningPID(port int) (int, string, error) {
    ctx, cancel := context.WithTimeout(context.Background(), systemCommandTimeout)
    defer cancel()

    cmd := newHiddenCommand(ctx, "netstat", "-ano", "-p", "tcp")
    output, err := cmd.Output()
    if err != nil {
        return 0, "", fmt.Errorf("gagal menjalankan netstat untuk port %d: %w", port, err)
    }

    targetPort := strconv.Itoa(port)
    lines := strings.Split(string(output), "\n")
    for _, line := range lines {
        fields := strings.Fields(line)
        if len(fields) < 5 {
            continue
        }

        proto := fields[0]
        localAddr := fields[1]
        state := fields[3]
        pidText := fields[4]

        if !strings.EqualFold(proto, "TCP") || !strings.EqualFold(state, "LISTENING") {
            continue
        }

        _, parsedPort, splitErr := net.SplitHostPort(localAddr)
        if splitErr != nil || parsedPort != targetPort {
            continue
        }

        pid, convErr := strconv.Atoi(pidText)
        if convErr != nil {
            continue
        }

        return pid, localAddr, nil
    }

    return 0, "", nil
}