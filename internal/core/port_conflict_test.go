//go:build windows

package core

import (
    "errors"
    "testing"
)

func TestFindNextAvailablePort(t *testing.T) {
    reserved := map[int]bool{8080: true}
    busy := map[int]bool{8081: true, 8000: true}

    port, err := FindNextAvailablePort(
        []int{8080, 8081, 8000, 8888},
        8090,
        reserved,
        func(p int) bool { return busy[p] },
    )
    if err != nil {
        t.Fatalf("FindNextAvailablePort gagal: %v", err)
    }
    if port != 8888 {
        t.Fatalf("port salah: dapat %d, ingin 8888", port)
    }

    // Jika semua kandidat sibuk, pakai fallbackStart..65535.
    port, err = FindNextAvailablePort(
        []int{8080, 8081},
        8090,
        map[int]bool{8090: true},
        func(p int) bool { return p == 8080 || p == 8081 || p == 8091 },
    )
    if err != nil {
        t.Fatalf("FindNextAvailablePort fallback gagal: %v", err)
    }
    if port != 8092 {
        t.Fatalf("port fallback salah: dapat %d, ingin 8092", port)
    }
}

func TestDetectPortConflictsSkipsOwnPIDAndSuggestsUniquePorts(t *testing.T) {
    busy := map[int]PortStatus{
        80:   {Port: 80, InUse: true, PID: 4001, ProcessName: "System"},
        443:  {Port: 443, InUse: true, PID: 1001, ProcessName: "nginx.exe"}, // milik sendiri -> abaikan
        3306: {Port: 3306, InUse: true, PID: 5002, ProcessName: "mysqld.exe"},
        8080: {Port: 8080, InUse: true, PID: 6001, ProcessName: "node.exe"},
        9000: {Port: 9000, InUse: true, PID: 7001, ProcessName: "php-cgi.exe"},
    }

    mockInspect := func(ports []int) ([]PortStatus, error) {
        out := make([]PortStatus, 0, len(ports))
        for _, p := range ports {
            if st, ok := busy[p]; ok {
                out = append(out, st)
            } else {
                out = append(out, PortStatus{Port: p, InUse: false})
            }
        }
        return out, nil
    }

    ownPIDs := map[int]bool{1001: true}
    conflicts, err := DetectPortConflicts(80, 443, 3306, true, []int{9000}, ownPIDs, mockInspect)
    if err != nil {
        t.Fatalf("DetectPortConflicts gagal: %v", err)
    }

    if len(conflicts) != 3 {
        t.Fatalf("seharusnya ada 3 bentrok (80, 3306, 9000), dapat %d: %+v", len(conflicts), conflicts)
    }

    if conflicts[0].ServiceID != "nginx" || conflicts[0].Port != 80 || conflicts[0].SuggestedPort != 8081 {
        t.Fatalf("bentrok HTTP tidak sesuai: %+v", conflicts[0])
    }
    if conflicts[1].ServiceID != "mysql" || conflicts[1].Port != 3306 || conflicts[1].SuggestedPort != 3307 {
        t.Fatalf("bentrok MySQL tidak sesuai: %+v", conflicts[1])
    }
    if conflicts[2].ServiceID != "php" || conflicts[2].Port != 9000 || conflicts[2].SuggestedPort != 9001 {
        t.Fatalf("bentrok PHP tidak sesuai: %+v", conflicts[2])
    }

    // Jika checkHTTPS == false dan port 443 milik proses lain, 443 tidak dilaporkan.
    busy[443] = PortStatus{Port: 443, InUse: true, PID: 9999, ProcessName: "vmware.exe"}
    conflictsNoHTTPS, err := DetectPortConflicts(80, 443, 3306, false, nil, ownPIDs, mockInspect)
    if err != nil {
        t.Fatalf("DetectPortConflicts tanpa HTTPS gagal: %v", err)
    }
    for _, c := range conflictsNoHTTPS {
        if c.Port == 443 {
            t.Fatalf("port 443 seharusnya tidak dicek saat checkHTTPS=false")
        }
    }
}

func TestResolveSafePortsAvoidsWorkerAndSiblingCollisions(t *testing.T) {
    busy := map[int]PortStatus{
        80:   {Port: 80, InUse: true, PID: 4, ProcessName: "System"},
        8080: {Port: 8080, InUse: true, PID: 777, ProcessName: "iis.exe"},
    }

    mockInspect := func(ports []int) ([]PortStatus, error) {
        out := make([]PortStatus, 0, len(ports))
        for _, p := range ports {
            if st, ok := busy[p]; ok {
                out = append(out, st)
            } else {
                out = append(out, PortStatus{Port: p, InUse: false})
            }
        }
        return out, nil
    }

    // Port 8081 dipakai sebagai phpWorkerPort sehingga HTTP harus melompat ke 8000.
    plan, err := ResolveSafePorts(80, 443, 3306, []int{8081, 9000}, nil, mockInspect)
    if err != nil {
        t.Fatalf("ResolveSafePorts gagal: %v", err)
    }
    if !plan.Changed {
        t.Fatalf("plan.Changed seharusnya true")
    }
    if plan.HTTP != 8000 || plan.HTTPS != 443 || plan.MySQL != 3306 {
        t.Fatalf("rencana port tidak sesuai: %+v", plan)
    }
    if len(plan.Conflicts) != 1 || plan.Conflicts[0].SuggestedPort != 8000 {
        t.Fatalf("daftar konflik tidak sesuai: %+v", plan.Conflicts)
    }

    // Jika tidak ada bentrok, Changed == false.
    cleanPlan, err := ResolveSafePorts(8088, 8443, 3307, []int{9000}, nil, mockInspect)
    if err != nil {
        t.Fatalf("ResolveSafePorts bersih gagal: %v", err)
    }
    if cleanPlan.Changed || len(cleanPlan.Conflicts) != 0 {
        t.Fatalf("seharusnya tidak ada perubahan: %+v", cleanPlan)
    }

    // Uji error dari inspect diteruskan.
    _, err = ResolveSafePorts(80, 443, 3306, nil, nil, func([]int) ([]PortStatus, error) {
        return nil, errors.New("inspect gagal")
    })
    if err == nil {
        t.Fatalf("ResolveSafePorts seharusnya meneruskan error inspect")
    }
}

func TestPortConflictErrorMessage(t *testing.T) {
    err := &PortConflictError{
        Info: PortConflictInfo{
            ServiceID:   "nginx",
            ServiceName: "Nginx",
            Port:        80,
            PID:         4,
            ProcessName: "System",
            Message:     "port 80 sedang dipakai oleh System (PID 4)",
        },
    }
    if err.Error() != "port 80 sedang dipakai oleh System (PID 4)" {
        t.Fatalf("pesan error tidak sesuai: %q", err.Error())
    }
}
