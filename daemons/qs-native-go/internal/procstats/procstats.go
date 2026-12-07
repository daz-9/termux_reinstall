package procstats

import (
	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

// MemInfo holds parsed /proc/meminfo statistics.
type MemInfo struct {
	UsedGB  string
	TotalGB string
	Pct     uint8
}

// ReadTotalJiffies sums utime + stime across readable /proc/<pid>/stat entries.
// Needed on Android/Termux because SELinux denies unprivileged reads of /proc/stat.
//
// TODO(exercise): Port from daemons/qs-native-rs/src/proc_stats.rs.
func ReadTotalJiffies() uint64 {
	return 0
}

// ReadMemInfo reads /proc/meminfo and computes MemTotal / MemAvailable.
//
// TODO(exercise): Port from daemons/qs-native-rs/src/proc_stats.rs.
func ReadMemInfo() (MemInfo, error) {
	return MemInfo{}, bus.NotImplemented("procstats.ReadMemInfo")
}

// ComputeCPUPct calculates clamped CPU usage [0..100] from two jiffies samples.
//
// TODO(exercise): Port from daemons/qs-native-rs/src/proc_stats.rs.
func ComputeCPUPct(prev, now uint64, dtSecs float64, ncpu int) uint8 {
	_, _, _, _ = prev, now, dtSecs, ncpu
	return 0
}

// CpuSnapshot returns the current Polybar-compatible CPU percentage string or JSON.
// Exported on D-Bus interface org.termux.QsNative.System.
func CpuSnapshot() (string, *dbus.Error) {
	// TODO(exercise): Sample ReadTotalJiffies over a short interval (or read cached
	// sample from sysdiag's background loop) and return the formatted CPU usage.
	return "", bus.NotImplemented("System.CpuSnapshot")
}
