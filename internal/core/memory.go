//go:build windows

package core

import (
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32MemDLL               = windows.NewLazySystemDLL("kernel32.dll")
	procK32GetProcessMemoryInfo = kernel32MemDLL.NewProc("K32GetProcessMemoryInfo")
)

type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// GetProcessWorkingSetMB membaca WorkingSetSize proses via Win32 K32GetProcessMemoryInfo
// tanpa spawning subprocess. Mengembalikan 0 jika PID tidak valid atau proses sudah berhenti.
func GetProcessWorkingSetMB(pid int) float64 {
	if pid <= 0 {
		return 0
	}

	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer func() {
		_ = windows.CloseHandle(h)
	}()

	var pmc processMemoryCounters
	pmc.CB = uint32(unsafe.Sizeof(pmc))
	ret, _, _ := procK32GetProcessMemoryInfo.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&pmc)),
		uintptr(pmc.CB),
	)
	if ret == 0 || pmc.WorkingSetSize == 0 {
		return 0
	}

	mb := float64(pmc.WorkingSetSize) / (1024 * 1024)
	return math.Round(mb*10) / 10
}
