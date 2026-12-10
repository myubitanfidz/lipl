//go:build windows

package core

import (
    "errors"
    "fmt"
)

var (
    defaultHTTPCandidates  = []int{8080, 8081, 8000, 8888, 8088}
    defaultHTTPSCandidates = []int{8443, 8444, 9443, 8445}
    defaultMySQLCandidates = []int{3307, 3308, 3309, 3310}
    defaultPHPCandidates   = []int{9000, 9001, 9002, 9003, 9004, 9005, 9006, 9007, 9008, 9009}
)

// PortConflictInfo merangkum detail bentrok port beserta saran port pengganti.
type PortConflictInfo struct {
    ServiceID     string `json:"serviceId"`
    ServiceName   string `json:"serviceName"`
    Port          int    `json:"port"`
    PID           int    `json:"pid"`
    ProcessName   string `json:"processName"`
    SuggestedPort int    `json:"suggestedPort,omitempty"`
    Message       string `json:"message"`
}

// PortConflictError adalah error terstruktur ketika layanan gagal start karena port terpakai.
type PortConflictError struct {
    Info PortConflictInfo
}

func (e *PortConflictError) Error() string {
    return e.Info.Message
}

// SafePortPlan berisi hasil resolusi port non-bentrok untuk HTTP, HTTPS, dan MySQL.
type SafePortPlan struct {
    HTTP      int                `json:"http"`
    HTTPS     int                `json:"https"`
    MySQL     int                `json:"mysql"`
    Conflicts []PortConflictInfo `json:"conflicts"`
    Changed   bool               `json:"changed"`
}

// FindNextAvailablePort mencari port bebas pertama dari daftar candidates lalu fallbackStart..65535
// dengan melewati port pada reserved dan yang terdeteksi sedang dipakai.
func FindNextAvailablePort(candidates []int, fallbackStart int, reserved map[int]bool, isPortInUse func(int) bool) (int, error) {
    for _, port := range candidates {
        if port < minValidPort || port > maxValidPort {
            continue
        }
        if reserved != nil && reserved[port] {
            continue
        }
        if isPortInUse != nil && isPortInUse(port) {
            continue
        }
        return port, nil
    }

    if fallbackStart < minValidPort {
        fallbackStart = minValidPort
    }
    for port := fallbackStart; port <= maxValidPort; port++ {
        if reserved != nil && reserved[port] {
            continue
        }
        if isPortInUse != nil && isPortInUse(port) {
            continue
        }
        return port, nil
    }

    return 0, errors.New("tidak ada port TCP bebas yang tersedia")
}

// DetectPortConflicts memeriksa port layanan aktif serta memberi saran port pengganti bila bentrok
// dengan proses lain (PID pada ownPIDs diabaikan).
func DetectPortConflicts(
    httpPort, httpsPort, mysqlPort int,
    checkHTTPS bool,
    phpWorkerPorts []int,
    ownPIDs map[int]bool,
    inspect func([]int) ([]PortStatus, error),
) ([]PortConflictInfo, error) {
    if inspect == nil {
        inspect = InspectPorts
    }

    targetPorts := collectValidPorts(httpPort, condPort(checkHTTPS, httpsPort), mysqlPort, phpWorkerPorts)
    statusByPort := make(map[int]PortStatus, len(targetPorts)+20)
    if len(targetPorts) > 0 {
        statuses, err := inspect(targetPorts)
        if err != nil {
            return nil, err
        }
        for _, st := range statuses {
            statusByPort[st.Port] = st
        }
    }

    reserved := make(map[int]bool, len(targetPorts)+4)
    for _, p := range targetPorts {
        reserved[p] = true
    }

    candidateSeed := make([]int, 0, len(defaultHTTPCandidates)+len(defaultHTTPSCandidates)+len(defaultMySQLCandidates)+len(defaultPHPCandidates))
    candidateSeed = append(candidateSeed, defaultHTTPCandidates...)
    if checkHTTPS {
        candidateSeed = append(candidateSeed, defaultHTTPSCandidates...)
    }
    candidateSeed = append(candidateSeed, defaultMySQLCandidates...)
    if len(phpWorkerPorts) > 0 {
        candidateSeed = append(candidateSeed, defaultPHPCandidates...)
    }
    if missing := filterMissingPorts(candidateSeed, statusByPort); len(missing) > 0 {
        candStatuses, err := inspect(missing)
        if err != nil {
            return nil, err
        }
        for _, st := range candStatuses {
            statusByPort[st.Port] = st
        }
    }

    isPortInUse := makePortInUseChecker(statusByPort, ownPIDs, inspect)

    type portCheck struct {
        serviceID     string
        serviceName   string
        port          int
        candidates    []int
        fallbackStart int
    }

    checks := make([]portCheck, 0, 3+len(phpWorkerPorts))
    if httpPort > 0 {
        checks = append(checks, portCheck{"nginx", "Nginx", httpPort, defaultHTTPCandidates, 8090})
    }
    if checkHTTPS && httpsPort > 0 {
        checks = append(checks, portCheck{"nginx-https", "Nginx HTTPS", httpsPort, defaultHTTPSCandidates, 8450})
    }
    if mysqlPort > 0 {
        checks = append(checks, portCheck{"mysql", "MySQL", mysqlPort, defaultMySQLCandidates, 3311})
    }
    for _, phpPort := range phpWorkerPorts {
        if phpPort > 0 {
            checks = append(checks, portCheck{"php", "PHP-CGI", phpPort, defaultPHPCandidates, 9010})
        }
    }

    conflicts := make([]PortConflictInfo, 0)
    for _, item := range checks {
        st, ok := statusByPort[item.port]
        if !ok || !st.InUse || (ownPIDs != nil && ownPIDs[st.PID]) {
            continue
        }

        suggested, err := FindNextAvailablePort(item.candidates, item.fallbackStart, reserved, isPortInUse)
        if err == nil {
            reserved[suggested] = true
        }

        procName := st.ProcessName
        if procName == "" {
            procName = "proses lain"
        }
        conflicts = append(conflicts, PortConflictInfo{
            ServiceID:     item.serviceID,
            ServiceName:   item.serviceName,
            Port:          item.port,
            PID:           st.PID,
            ProcessName:   procName,
            SuggestedPort: suggested,
            Message:       fmt.Sprintf("Port %s %d sedang dipakai oleh %s (PID %d)", item.serviceName, item.port, procName, st.PID),
        })
    }

    return conflicts, nil
}

// ResolveSafePorts menghitung port aman non-bentrok untuk HTTP, HTTPS, dan MySQL
// tanpa menabrak port worker PHP maupun satu sama lain.
func ResolveSafePorts(
    httpPort, httpsPort, mysqlPort int,
    phpWorkerPorts []int,
    ownPIDs map[int]bool,
    inspect func([]int) ([]PortStatus, error),
) (SafePortPlan, error) {
    if inspect == nil {
        inspect = InspectPorts
    }

    plan := SafePortPlan{
        HTTP:  httpPort,
        HTTPS: httpsPort,
        MySQL: mysqlPort,
    }

    toInspect := collectValidPorts(httpPort, httpsPort, mysqlPort, nil)
    toInspect = append(toInspect, defaultHTTPCandidates...)
    toInspect = append(toInspect, defaultHTTPSCandidates...)
    toInspect = append(toInspect, defaultMySQLCandidates...)
    toInspect = dedupeValidPorts(toInspect)

    statusByPort := make(map[int]PortStatus, len(toInspect))
    if len(toInspect) > 0 {
        statuses, err := inspect(toInspect)
        if err != nil {
            return SafePortPlan{}, err
        }
        for _, st := range statuses {
            statusByPort[st.Port] = st
        }
    }

    isPortInUse := makePortInUseChecker(statusByPort, ownPIDs, inspect)

    reserved := make(map[int]bool, len(phpWorkerPorts)+3)
    for _, phpPort := range phpWorkerPorts {
        if phpPort >= minValidPort && phpPort <= maxValidPort {
            reserved[phpPort] = true
        }
    }

    resolveOne := func(serviceID, serviceName string, current int, candidates []int, fallbackStart int) (int, error) {
        inRange := current >= minValidPort && current <= maxValidPort
        occupied := !inRange || reserved[current] || isPortInUse(current)
        if !occupied {
            reserved[current] = true
            return current, nil
        }

        nextPort, err := FindNextAvailablePort(candidates, fallbackStart, reserved, isPortInUse)
        if err != nil {
            return 0, err
        }
        reserved[nextPort] = true
        plan.Changed = true

        st := statusByPort[current]
        pid := 0
        procName := "Konfigurasi port internal"
        msg := fmt.Sprintf("Port %s %d bentrok dengan alokasi port layanan lain", serviceName, current)
        if st.InUse && !(ownPIDs != nil && ownPIDs[st.PID]) {
            pid = st.PID
            procName = st.ProcessName
            if procName == "" {
                procName = "proses lain"
            }
            msg = fmt.Sprintf("Port %s %d sedang dipakai oleh %s (PID %d)", serviceName, current, procName, st.PID)
        }

        plan.Conflicts = append(plan.Conflicts, PortConflictInfo{
            ServiceID:     serviceID,
            ServiceName:   serviceName,
            Port:          current,
            PID:           pid,
            ProcessName:   procName,
            SuggestedPort: nextPort,
            Message:       msg,
        })
        return nextPort, nil
    }

    var err error
    if plan.HTTP, err = resolveOne("nginx", "Nginx", plan.HTTP, defaultHTTPCandidates, 8090); err != nil {
        return SafePortPlan{}, err
    }
    if plan.HTTPS, err = resolveOne("nginx-https", "Nginx HTTPS", plan.HTTPS, defaultHTTPSCandidates, 8450); err != nil {
        return SafePortPlan{}, err
    }
    if plan.MySQL, err = resolveOne("mysql", "MySQL", plan.MySQL, defaultMySQLCandidates, 3311); err != nil {
        return SafePortPlan{}, err
    }

    return plan, nil
}

func makePortInUseChecker(statusByPort map[int]PortStatus, ownPIDs map[int]bool, inspect func([]int) ([]PortStatus, error)) func(int) bool {
    return func(port int) bool {
        if st, ok := statusByPort[port]; ok {
            return st.InUse && !(ownPIDs != nil && ownPIDs[st.PID])
        }
        statuses, err := inspect([]int{port})
        if err != nil || len(statuses) == 0 {
            return true
        }
        st := statuses[0]
        statusByPort[port] = st
        return st.InUse && !(ownPIDs != nil && ownPIDs[st.PID])
    }
}

func condPort(enabled bool, port int) int {
    if !enabled {
        return 0
    }
    return port
}

func collectValidPorts(httpPort, httpsPort, mysqlPort int, extra []int) []int {
    raw := make([]int, 0, 3+len(extra))
    raw = append(raw, httpPort, httpsPort, mysqlPort)
    raw = append(raw, extra...)
    return dedupeValidPorts(raw)
}

func dedupeValidPorts(ports []int) []int {
    seen := make(map[int]struct{}, len(ports))
    out := make([]int, 0, len(ports))
    for _, p := range ports {
        if p < minValidPort || p > maxValidPort {
            continue
        }
        if _, ok := seen[p]; ok {
            continue
        }
        seen[p] = struct{}{}
        out = append(out, p)
    }
    return out
}

func filterMissingPorts(ports []int, existing map[int]PortStatus) []int {
    seen := make(map[int]struct{}, len(ports))
    out := make([]int, 0, len(ports))
    for _, p := range ports {
        if p < minValidPort || p > maxValidPort {
            continue
        }
        if _, ok := existing[p]; ok {
            continue
        }
        if _, dup := seen[p]; dup {
            continue
        }
        seen[p] = struct{}{}
        out = append(out, p)
    }
    return out
}
