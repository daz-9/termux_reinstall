package procstats

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// MemInfo holds parsed /proc/meminfo statistics.
type MemInfo struct {
	UsedGB  string
	TotalGB string
	Pct     uint8
}

// ReadTotalJiffies sums utime + stime across readable /proc/<pid>/stat entries.
// Needed on Android/Termux because SELinux denies unprivileged reads of /proc/stat.
func ReadTotalJiffies() uint64 {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	var total uint64
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", name, "stat"))
		if err != nil {
			continue
		}
		s := string(data)
		rparen := strings.LastIndexByte(s, ')')
		if rparen < 0 || rparen+2 >= len(s) {
			continue
		}
		fields := strings.Fields(s[rparen+2:])
		// After ") state ...", fields[11] is utime (field 14) and fields[12] is stime (field 15).
		if len(fields) < 13 {
			continue
		}
		utime, err1 := strconv.ParseUint(fields[11], 10, 64)
		stime, err2 := strconv.ParseUint(fields[12], 10, 64)
		if err1 == nil && err2 == nil {
			total += utime + stime
		}
	}
	return total
}

// ReadMemInfo reads /proc/meminfo and computes MemTotal / MemAvailable.
func ReadMemInfo() (MemInfo, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return MemInfo{}, err
	}
	var totalKB, availKB uint64
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			totalKB = val
		case "MemAvailable:":
			availKB = val
		}
	}
	if totalKB == 0 {
		return MemInfo{}, fmt.Errorf("MemTotal not found")
	}
	if availKB > totalKB {
		availKB = totalKB
	}
	usedKB := totalKB - availKB
	pct := uint8(math.Round(float64(usedKB) * 100.0 / float64(totalKB)))
	usedGB := fmt.Sprintf("%.1fG", float64(usedKB)/1048576.0)
	totalGB := fmt.Sprintf("%.1fG", float64(totalKB)/1048576.0)
	return MemInfo{
		UsedGB:  usedGB,
		TotalGB: totalGB,
		Pct:     pct,
	}, nil
}

// ComputeCPUPct calculates clamped CPU usage [0..100] from two jiffies samples.
func ComputeCPUPct(prev, now uint64, dtSecs float64, ncpu int) uint8 {
	if now <= prev || dtSecs <= 0 || ncpu <= 0 {
		return 0
	}
	const userHz = 100.0
	delta := float64(now - prev)
	pct := (delta / (dtSecs * userHz * float64(ncpu))) * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return uint8(math.Round(pct))
}

// CpuSnapshot returns the current Polybar-compatible CPU percentage string.
func CpuSnapshot() (string, *dbus.Error) {
	p1 := ReadTotalJiffies()
	time.Sleep(150 * time.Millisecond)
	p2 := ReadTotalJiffies()
	pct := ComputeCPUPct(p1, p2, 0.15, runtime.NumCPU())
	return fmt.Sprintf("%d%%", pct), nil
}
