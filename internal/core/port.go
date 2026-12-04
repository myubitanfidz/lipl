//go:build windows

package core

import (
    "fmt"
    "net"
    "strconv"
    "strings"
    "unsafe"

    "golang.org/x/sys/windows"
)

const (
    minValidPort             = 1
    maxValidPort             = 65535
    afInet                   = 2
    tcpTableOwnerPIDListener = 3
)

var (
    iphlpapiDLL           = windows.NewLazySystemDLL("iphlpapi.dll")
    procGetExtendedTcpTbl = iphlpapiDLL.NewProc("GetExtendedTcpTable")
)

type mibTCPRowOwnerPID struct {
    State      uint32
    LocalAddr  uint32
    LocalPort  uint32
    RemoteAddr uint32
    RemotePort uint32
    OwningPID  uint32
}

type tcpListener struct {
    pid       int
    localAddr string
}

// PortStatus menjelaskan apakah sebuah port TCP sedang dipakai serta identitas proses pemiliknya.
type PortStatus struct {
    Port        int    `json:"port"`
    InUse       bool   `json:"inUse"`
    PID         int    `json:"pid,omitempty"`
    ProcessName string `json:"processName,omitempty"`
    LocalAddr   string `json:"localAddr,omitempty"`
}

// InspectPort memeriksa apakah port TCP tersedia di antarmuka lokal Windows.
// Jika port terpakai, fungsi melacak PID dan nama aplikasi pemilik port lewat API Win32.
func InspectPort(port int) (PortStatus, error) {
    statuses, err := InspectPorts([]int{port})
    if err != nil {
        if len(statuses) > 0 {
            return statuses[0], err
        }
        return PortStatus{}, err
    }
    return statuses[0], nil
}

// InspectPorts memeriksa beberapa port sekaligus menggunakan satu snapshot tabel TCP
// dan satu snapshot proses Win32 untuk meminimalkan overhead panggilan OS.
func InspectPorts(ports []int) ([]PortStatus, error) {
    for _, port := range ports {
        if port < minValidPort || port > maxValidPort {
            return nil, fmt.Errorf("nomor port di luar rentang valid (%d-%d): %d", minValidPort, maxValidPort, port)
        }
    }

    results := make([]PortStatus, len(ports))
    inUseIndices := make([]int, 0, len(ports))
    for i, port := range ports {
        if canBindLocalTCP(port) {
            results[i] = PortStatus{
                Port:  port,
                InUse: false,
            }
            continue
        }
        results[i] = PortStatus{
            Port:  port,
            InUse: true,
        }
        inUseIndices = append(inUseIndices, i)
    }

    if len(inUseIndices) == 0 {
        return results, nil
    }

    listeners, err := snapshotListeningTCP()
    if err != nil {
        for _, idx := range inUseIndices {
            results[idx].ProcessName = "Tidak dapat melacak proses"
        }
        return results, err
    }

    needProcSnapshot := false
    for _, idx := range inUseIndices {
        if listener, ok := listeners[ports[idx]]; ok {
            results[idx].PID = listener.pid
            results[idx].LocalAddr = listener.localAddr
            if listener.pid > 0 {
                needProcSnapshot = true
            }
        }
    }

    var procNames map[int]string
    var procErr error
    if needProcSnapshot {
        procNames, procErr = snapshotProcessNames()
    }

    for _, idx := range inUseIndices {
        pid := results[idx].PID
        if pid == 0 {
            results[idx].ProcessName = "Reservasi sistem atau Hyper-V/WSL"
            continue
        }
        if procErr == nil {
            if procName, exists := procNames[pid]; exists {
                results[idx].ProcessName = procName
                continue
            }
        }
        results[idx].ProcessName = "Proses tidak dikenali"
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

func snapshotListeningTCP() (map[int]tcpListener, error) {
    var size uint32
    r1, _, _ := procGetExtendedTcpTbl.Call(
        0,
        uintptr(unsafe.Pointer(&size)),
        0,
        afInet,
        tcpTableOwnerPIDListener,
        0,
    )
    if r1 != 0 && r1 != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
        return nil, fmt.Errorf("gagal mengukur tabel TCP listening: %w", windows.Errno(r1))
    }

    var buf []byte
    for attempt := 0; attempt < 5; attempt++ {
        if size < 4 {
            size = 4
        }
        buf = make([]byte, size)
        r1, _, _ = procGetExtendedTcpTbl.Call(
            uintptr(unsafe.Pointer(&buf[0])),
            uintptr(unsafe.Pointer(&size)),
            0,
            afInet,
            tcpTableOwnerPIDListener,
            0,
        )
        if r1 == 0 {
            break
        }
        if r1 != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
            return nil, fmt.Errorf("gagal membaca tabel TCP listening: %w", windows.Errno(r1))
        }
    }
    if r1 != 0 {
        return nil, fmt.Errorf("gagal membaca tabel TCP listening setelah resize: %w", windows.Errno(r1))
    }

    listeners := make(map[int]tcpListener)
    if len(buf) < 4 {
        return listeners, nil
    }

    count := *(*uint32)(unsafe.Pointer(&buf[0]))
    rowSize := int(unsafe.Sizeof(mibTCPRowOwnerPID{}))
    if count == 0 || 4+int(count)*rowSize > len(buf) {
        return listeners, nil
    }

    rows := unsafe.Slice((*mibTCPRowOwnerPID)(unsafe.Pointer(&buf[4])), count)
    for _, row := range rows {
        port := int((row.LocalPort&0xff)<<8 | (row.LocalPort>>8)&0xff)
        ip := net.IPv4(
            byte(row.LocalAddr),
            byte(row.LocalAddr>>8),
            byte(row.LocalAddr>>16),
            byte(row.LocalAddr>>24),
        ).String()
        addr := ip + ":" + strconv.Itoa(port)

        if existing, exists := listeners[port]; exists {
            existingLocal := strings.HasPrefix(existing.localAddr, "127.0.0.1:") || strings.HasPrefix(existing.localAddr, "0.0.0.0:")
            newLocal := ip == "127.0.0.1" || ip == "0.0.0.0"
            if existingLocal || !newLocal {
                continue
            }
        }

        listeners[port] = tcpListener{
            pid:       int(row.OwningPID),
            localAddr: addr,
        }
    }

    return listeners, nil
}