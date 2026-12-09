package sysdiag

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/cmdutil"
	"github.com/termux-reinstall/qs-native-go/internal/procstats"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

// Service implements org.termux.QsNative.System on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
	mu       sync.RWMutex
	latest   types.SysDiagPayload
	hasData  bool
}

// New returns a System service.
func New(rishPipe *rish.Pipe) *Service {
	return &Service{rishPipe: rishPipe}
}

type rootSample struct {
	hasCPU    bool
	cpuTotal  uint64
	cpuIdle   uint64
	batPct    int
	batStatus string
	tempC     *float64
	watts     string
	gpuPct    int
}

type rootProbe struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	lines  chan string
	closed chan struct{}
	active bool
}

func startRootProbe() *rootProbe {
	suBin, err := exec.LookPath("su")
	if err != nil {
		return &rootProbe{}
	}
	script := `while IFS= read -r _; do ` +
		`c=''; IFS= read -r c < /proc/stat 2>/dev/null; ` +
		`cap=''; IFS= read -r cap < /sys/class/power_supply/battery/capacity 2>/dev/null; ` +
		`st=''; IFS= read -r st < /sys/class/power_supply/battery/status 2>/dev/null; ` +
		`cur=''; IFS= read -r cur < /sys/class/power_supply/battery/current_now 2>/dev/null; ` +
		`vol=''; IFS= read -r vol < /sys/class/power_supply/battery/voltage_now 2>/dev/null; ` +
		`bt=''; IFS= read -r bt < /sys/class/power_supply/battery/temp 2>/dev/null; ` +
		`gpu=''; IFS= read -r gpu < /sys/class/misc/mali0/device/utilization 2>/dev/null; ` +
		`printf 'S:%s\nB:%s|%s|%s|%s|%s|%s\nE\n' "$c" "$cap" "$st" "$cur" "$vol" "$bt" "$gpu"; ` +
		`done`

	cmd := exec.Command(suBin, "-c", script)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return &rootProbe{}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return &rootProbe{}
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return &rootProbe{}
	}

	lines := make(chan string, 32)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()

	return &rootProbe{
		cmd:    cmd,
		stdin:  stdin,
		lines:  lines,
		closed: closed,
		active: true,
	}
}

func (rp *rootProbe) close() {
	if !rp.active {
		return
	}
	rp.active = false
	if rp.stdin != nil {
		_ = rp.stdin.Close()
		rp.stdin = nil
	}
	if rp.cmd != nil && rp.cmd.Process != nil {
		_ = rp.cmd.Process.Kill()
		_ = rp.cmd.Wait()
	}
}

func (rp *rootProbe) sample() (rootSample, bool) {
	out := rootSample{
		batPct:    -1,
		batStatus: "UNKNOWN",
		gpuPct:    -1,
	}
	if !rp.active {
		return out, false
	}
	if _, err := io.WriteString(rp.stdin, "\n"); err != nil {
		rp.close()
		return out, false
	}

	timer := time.NewTimer(450 * time.Millisecond)
	defer timer.Stop()

	var sLine, bLine string
	gotEnd := false
	for !gotEnd {
		select {
		case <-timer.C:
			return out, false
		case <-rp.closed:
			rp.close()
			return out, false
		case line := <-rp.lines:
			if line == "E" {
				gotEnd = true
			} else if strings.HasPrefix(line, "S:") {
				sLine = strings.TrimPrefix(line, "S:")
			} else if strings.HasPrefix(line, "B:") {
				bLine = strings.TrimPrefix(line, "B:")
			}
		}
	}

	fields := strings.Fields(sLine)
	if len(fields) >= 5 && fields[0] == "cpu" {
		var vals [8]uint64
		for i := 1; i < len(fields) && i <= 8; i++ {
			vals[i-1], _ = strconv.ParseUint(fields[i], 10, 64)
		}
		out.cpuIdle = vals[3] + vals[4]
		for _, v := range vals {
			out.cpuTotal += v
		}
		out.hasCPU = out.cpuTotal > 0
	}

	if bLine != "" {
		parts := strings.Split(bLine, "|")
		if len(parts) >= 1 && parts[0] != "" {
			if v, err := strconv.Atoi(strings.TrimSpace(parts[0])); err == nil {
				out.batPct = v
			}
		}
		if len(parts) >= 2 && strings.TrimSpace(parts[1]) != "" {
			out.batStatus = strings.ToUpper(strings.TrimSpace(parts[1]))
		}
		if len(parts) >= 4 && parts[2] != "" && parts[3] != "" {
			ua, err1 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
			uv, err2 := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
			if err1 == nil && err2 == nil {
				w := (uv / 1_000_000.0) * (ua / 1_000_000.0)
				if math.Abs(w) >= 0.1 {
					out.watts = fmt.Sprintf("%+.1fW", w)
				}
			}
		}
		if len(parts) >= 5 && parts[4] != "" {
			if rawT, err := strconv.ParseFloat(strings.TrimSpace(parts[4]), 64); err == nil {
				t := math.Round(rawT) / 10.0
				out.tempC = &t
			}
		}
		if len(parts) >= 6 && parts[5] != "" {
			if g, err := strconv.Atoi(strings.TrimSpace(parts[5])); err == nil {
				out.gpuPct = g
			}
		}
	}
	return out, out.hasCPU
}

func readMaxTempC() *float64 {
	entries, err := os.ReadDir("/sys/class/thermal")
	if err != nil {
		return nil
	}
	maxC := -1.0
	for _, ent := range entries {
		if !strings.HasPrefix(ent.Name(), "thermal_zone") {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/sys/class/thermal", ent.Name(), "temp"))
		if err != nil {
			continue
		}
		raw, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
		if err != nil {
			continue
		}
		deg := raw
		if deg > 200.0 {
			deg /= 1000.0
		}
		if deg > 5.0 && deg < 120.0 && deg > maxC {
			maxC = deg
		}
	}
	if maxC < 0 {
		return nil
	}
	rounded := math.Round(maxC*10.0) / 10.0
	return &rounded
}

func readBattery(ctx context.Context) (pct int, status string, tempC *float64, watts string) {
	pct = -1
	status = "UNKNOWN"

	if bin, err := exec.LookPath("termux-battery-status"); err == nil {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		out, err := cmdutil.Output(cctx, bin)
		cancel()
		if err == nil {
			var parsed struct {
				Percentage  int      `json:"percentage"`
				Status      string   `json:"status"`
				Temperature *float64 `json:"temperature"`
				Voltage     *float64 `json:"voltage"`
				Current     *float64 `json:"current"`
			}
			if json.Unmarshal(out, &parsed) == nil {
				st := strings.ToUpper(strings.TrimSpace(parsed.Status))
				if st == "" {
					st = "UNKNOWN"
				}
				var tc *float64
				if parsed.Temperature != nil {
					t := math.Round(*parsed.Temperature*10.0) / 10.0
					tc = &t
				}
				var wStr string
				if parsed.Voltage != nil && parsed.Current != nil {
					w := (*parsed.Voltage / 1000.0) * (*parsed.Current / 1_000_000.0)
					if math.Abs(w) >= 0.1 {
						wStr = fmt.Sprintf("%+.1fW", w)
					}
				}
				return parsed.Percentage, st, tc, wStr
			}
		}
	}

	entries, err := os.ReadDir("/sys/class/power_supply")
	if err != nil {
		return pct, status, nil, ""
	}
	for _, ent := range entries {
		dir := filepath.Join("/sys/class/power_supply", ent.Name())
		tb, err := os.ReadFile(filepath.Join(dir, "type"))
		if err != nil || strings.TrimSpace(string(tb)) != "Battery" {
			continue
		}
		cb, err := os.ReadFile(filepath.Join(dir, "capacity"))
		if err != nil {
			continue
		}
		if v, err := strconv.Atoi(strings.TrimSpace(string(cb))); err == nil {
			pct = v
		}
		if sb, err := os.ReadFile(filepath.Join(dir, "status")); err == nil {
			status = strings.ToUpper(strings.TrimSpace(string(sb)))
		}
		break
	}
	return pct, status, nil, ""
}

var (
	reWifiIP    = regexp.MustCompile(`IP:\s*/?([0-9]+\.[0-9]+\.[0-9]+\.[0-9]+)`)
	reWifiState = regexp.MustCompile(`Supplicant state:\s*([A-Z_]+)`)
	reWifiRSSI  = regexp.MustCompile(`RSSI:\s*(-?\d+)`)
	reWifiRate  = regexp.MustCompile(`Link speed:\s*(\d+)\s*Mbps`)
)

func parseDumpsysBattery(raw string) (pct int, status string, tempC *float64, watts string, ok bool) {
	pct = -1
	status = "UNKNOWN"
	var level, scale int
	var hasLevel, hasScale bool
	var voltageMV, currentUA float64
	var hasVolt, hasCurr bool

	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		k, v, found := strings.Cut(trimmed, ":")
		if !found {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "level":
			if n, err := strconv.Atoi(v); err == nil {
				level = n
				hasLevel = true
			}
		case "scale":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				scale = n
				hasScale = true
			}
		case "status":
			switch v {
			case "2":
				status = "CHARGING"
			case "3":
				status = "DISCHARGING"
			case "4":
				status = "NOT_CHARGING"
			case "5":
				status = "FULL"
			default:
				status = "UNKNOWN"
			}
		case "temperature":
			if n, err := strconv.Atoi(v); err == nil {
				t := math.Round(float64(n)) / 10.0
				tempC = &t
			}
		case "voltage":
			if n, err := strconv.ParseFloat(v, 64); err == nil && n > 0 {
				voltageMV = n
				hasVolt = true
			}
		case "current now":
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				currentUA = n
				hasCurr = true
			}
		}
	}
	if !hasLevel {
		return -1, "UNKNOWN", nil, "", false
	}
	if hasScale && scale != 100 {
		pct = int(math.Round(float64(level) * 100.0 / float64(scale)))
	} else {
		pct = level
	}
	if hasVolt && hasCurr {
		w := (voltageMV / 1000.0) * (currentUA / 1_000_000.0)
		if math.Abs(w) >= 0.1 {
			watts = fmt.Sprintf("%+.1fW", w)
		}
	}
	return pct, status, tempC, watts, true
}

func parseCmdWifiStatusQuick(raw string) (ok bool, rate, rssi int, ip string, parsed bool) {
	if !strings.Contains(raw, "Wifi is ") {
		return false, 0, 0, "", false
	}
	if strings.Contains(raw, "Wifi is disabled") || strings.Contains(raw, "Wifi is not connected") {
		return false, 0, 0, "", true
	}
	infoLine := ""
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "WifiInfo:") {
			infoLine = trimmed
			break
		}
	}
	if infoLine == "" {
		return false, 0, 0, "", true
	}
	var state string
	if m := reWifiState.FindStringSubmatch(infoLine); len(m) == 2 {
		state = m[1]
	}
	if m := reWifiIP.FindStringSubmatch(infoLine); len(m) == 2 {
		ip = m[1]
	}
	if m := reWifiRSSI.FindStringSubmatch(infoLine); len(m) == 2 {
		rssi, _ = strconv.Atoi(m[1])
	}
	if m := reWifiRate.FindStringSubmatch(infoLine); len(m) == 2 {
		rate, _ = strconv.Atoi(m[1])
	}
	ok = strings.EqualFold(state, "COMPLETED") && ip != ""
	return ok, rate, rssi, ip, true
}

func readBatteryViaRish(ctx context.Context, pipe *rish.Pipe) (int, string, *float64, string, bool) {
	if pipe == nil {
		return -1, "UNKNOWN", nil, "", false
	}
	cctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	raw, err := pipe.Exec(cctx, "/system/bin/dumpsys battery | head -n 35")
	cancel()
	if err != nil {
		return -1, "UNKNOWN", nil, "", false
	}
	return parseDumpsysBattery(raw)
}

func readSlowViaRish(ctx context.Context, pipe *rish.Pipe) (batOK bool, batPct int, batStatus string, tempC *float64, watts string, wifiParsed bool, wifiOK bool, wifiRate, wifiRSSI int, wifiIP string) {
	batPct = -1
	batStatus = "UNKNOWN"
	if pipe == nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	raw, err := pipe.ExecBg(cctx, "/system/bin/dumpsys battery | head -n 35; echo __QS_WIFI__; cmd wifi status")
	cancel()
	if err != nil {
		return
	}
	batPart, wifiPart, hasSep := strings.Cut(raw, "__QS_WIFI__")
	batPct, batStatus, tempC, watts, batOK = parseDumpsysBattery(batPart)
	if hasSep {
		wifiOK, wifiRate, wifiRSSI, wifiIP, wifiParsed = parseCmdWifiStatusQuick(wifiPart)
	}
	return
}

func readWifiQuick(ctx context.Context, pipe *rish.Pipe) (ok bool, rate, rssi int, ip string) {
	if pipe != nil {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		raw, err := pipe.ExecBg(cctx, "cmd wifi status")
		cancel()
		if err == nil {
			if wOK, wRate, wRSSI, wIP, parsed := parseCmdWifiStatusQuick(raw); parsed {
				return wOK, wRate, wRSSI, wIP
			}
		}
	}
	bin, err := exec.LookPath("termux-wifi-connectioninfo")
	if err != nil {
		return false, 0, 0, ""
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	out, err := cmdutil.Output(cctx, bin)
	cancel()
	if err != nil {
		return false, 0, 0, ""
	}
	var parsed struct {
		SupplicantState string `json:"supplicant_state"`
		LinkSpeedMbps   int    `json:"link_speed_mbps"`
		RSSI            int    `json:"rssi"`
		IP              string `json:"ip"`
	}
	if json.Unmarshal(out, &parsed) != nil {
		return false, 0, 0, ""
	}
	ok = strings.EqualFold(parsed.SupplicantState, "COMPLETED") && parsed.IP != ""
	return ok, parsed.LinkSpeedMbps, parsed.RSSI, parsed.IP
}

// Run starts the background 2s CPU/RAM + 12s battery/wifi polling loop and emits SysDiagUpdated.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	rp := startRootProbe()
	defer rp.close()

	rsPrev, useRoot := rp.sample()
	prevJiffies := uint64(0)
	if !useRoot {
		prevJiffies = procstats.ReadTotalJiffies()
	}
	prevTime := time.Now()

	batPct := -1
	batStatus := "UNKNOWN"
	var tempC *float64
	watts := ""
	gpuPct := -1

	var wifiOK bool
	var wifiRate, wifiRSSI int
	var wifiIP string

	if !useRoot {
		batOK, bp, bs, tc, w, wParsed, wOK, wRate, wRSSI, wIP := readSlowViaRish(ctx, s.rishPipe)
		if batOK {
			batPct, batStatus, tempC, watts = bp, bs, tc, w
		} else {
			batPct, batStatus, tempC, watts = readBattery(ctx)
		}
		if tempC == nil {
			tempC = readMaxTempC()
		}
		if wParsed {
			wifiOK, wifiRate, wifiRSSI, wifiIP = wOK, wRate, wRSSI, wIP
		} else {
			wifiOK, wifiRate, wifiRSSI, wifiIP = readWifiQuick(ctx, nil)
		}
	} else {
		wifiOK, wifiRate, wifiRSSI, wifiIP = readWifiQuick(ctx, s.rishPipe)
	}
	lastSlow := time.Now()

	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			var cpuPct uint8
			if useRoot {
				if rs, ok := rp.sample(); ok && rs.hasCPU {
					dtot := rs.cpuTotal - rsPrev.cpuTotal
					didl := rs.cpuIdle - rsPrev.cpuIdle
					if rs.cpuTotal > rsPrev.cpuTotal && dtot > 0 && dtot >= didl {
						p := math.Round(float64(dtot-didl) * 100.0 / float64(dtot))
						cpuPct = uint8(min(100, max(0, int(p))))
					}
					rsPrev = rs
					if rs.batPct >= 0 {
						batPct = rs.batPct
					}
					batStatus = rs.batStatus
					tempC = rs.tempC
					watts = rs.watts
					gpuPct = rs.gpuPct
				} else {
					useRoot = false
					gpuPct = -1
					prevJiffies = procstats.ReadTotalJiffies()
					prevTime = now
				}
			}

			if !useRoot {
				curJiffies := procstats.ReadTotalJiffies()
				dt := now.Sub(prevTime).Seconds()
				cpuPct = procstats.ComputeCPUPct(prevJiffies, curJiffies, dt, runtime.NumCPU())
				prevJiffies = curJiffies
				prevTime = now
				gpuPct = -1

				if now.Sub(lastSlow) >= 12*time.Second {
					batOK, bp, bs, tc, w, wParsed, wOK, wRate, wRSSI, wIP := readSlowViaRish(ctx, s.rishPipe)
					if batOK {
						batPct, batStatus, tempC, watts = bp, bs, tc, w
					} else {
						batPct, batStatus, tempC, watts = readBattery(ctx)
					}
					if tempC == nil {
						tempC = readMaxTempC()
					}
					if wParsed {
						wifiOK, wifiRate, wifiRSSI, wifiIP = wOK, wRate, wRSSI, wIP
					} else {
						wifiOK, wifiRate, wifiRSSI, wifiIP = readWifiQuick(ctx, nil)
					}
					lastSlow = now
				}
			} else if now.Sub(lastSlow) >= 12*time.Second {
				wifiOK, wifiRate, wifiRSSI, wifiIP = readWifiQuick(ctx, s.rishPipe)
				lastSlow = now
			}

			mem, _ := procstats.ReadMemInfo()
			payload := types.SysDiagPayload{
				CPU:       cpuPct,
				GPU:       gpuPct,
				MemUsed:   mem.UsedGB,
				MemTotal:  mem.TotalGB,
				MemPct:    mem.Pct,
				BatPct:    batPct,
				BatStatus: batStatus,
				TempC:     tempC,
				Watts:     watts,
				WifiOK:    wifiOK,
				WifiRate:  wifiRate,
				WifiRSSI:  wifiRSSI,
				IP:        wifiIP,
			}

			s.mu.Lock()
			s.latest = payload
			s.hasData = true
			s.mu.Unlock()

			if b, err := json.Marshal(payload); err == nil {
				_ = emit("SysDiagUpdated", string(b))
			}
		}
	}
}

// CpuSnapshot is exposed as org.termux.QsNative.System.CpuSnapshot.
func (s *Service) CpuSnapshot() (string, *dbus.Error) {
	s.mu.RLock()
	if s.hasData {
		pct := s.latest.CPU
		s.mu.RUnlock()
		return fmt.Sprintf("%d%%", pct), nil
	}
	s.mu.RUnlock()
	return procstats.CpuSnapshot()
}

// SysDiagSnapshot is exposed as org.termux.QsNative.System.SysDiagSnapshot.
func (s *Service) SysDiagSnapshot() (string, *dbus.Error) {
	s.mu.RLock()
	has := s.hasData
	payload := s.latest
	s.mu.RUnlock()

	if !has {
		mem, _ := procstats.ReadMemInfo()
		batPct, batStatus, tempC, watts, batOK := readBatteryViaRish(context.Background(), s.rishPipe)
		if !batOK {
			batPct, batStatus, tempC, watts = readBattery(context.Background())
		}
		if tempC == nil {
			tempC = readMaxTempC()
		}
		payload = types.SysDiagPayload{
			GPU:       -1,
			MemUsed:   mem.UsedGB,
			MemTotal:  mem.TotalGB,
			MemPct:    mem.Pct,
			BatPct:    batPct,
			BatStatus: batStatus,
			TempC:     tempC,
			Watts:     watts,
		}
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}
