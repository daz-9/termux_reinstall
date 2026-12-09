package bluetooth

import (
	"context"
	"encoding/json"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

const pollInterval = 10 * time.Second

var (
	reBondedLine = regexp.MustCompile(
		`^\s*([0-9A-Fa-fX]{2}(?::[0-9A-Fa-fX]{2}){5})\([^)]*\)\s*=>\s*[^\[]+\[\s*([^\]]+?)\s*\]\s*\[0x([0-9A-Fa-f]+)\]\s*\[ACL\s+BR/EDR:([YN])\s+LE:([YN])\]\s*\[[^\]]*\]\s*(.*)$`,
	)
	reAddrPrefix    = regexp.MustCompile(`^\s*([0-9A-Fa-fX]{2}(?::[0-9A-Fa-fX]{2}){5})\b`)
	reActiveDevLine = regexp.MustCompile(`^\s*([0-9A-Fa-fX]{2}(?::[0-9A-Fa-fX]{2}){5}):\s*(.+?)(?:\s*<-\s*(ACTIVE))?\s*$`)
	reActiveSummary = regexp.MustCompile(`^\s*Active:\s*([0-9A-Fa-fX]{2}(?::[0-9A-Fa-fX]{2}){5}):\s*(.+?)\s*$`)
	reHidLine       = regexp.MustCompile(`^\s*([0-9A-Fa-fX]{2}(?::[0-9A-Fa-fX]{2}){5})\s*:.*HID connection state=(\d+)\s+HOGP connection state=(\d+)`)
	reMainBattery   = regexp.MustCompile(`main_battery=(\d+)`)
)

// Service implements org.termux.QsNative.Bluetooth on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe

	mu       sync.Mutex
	emitFn   bus.EmitFunc
	lastJSON string
}

// New returns a Bluetooth service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

func (s *Service) query(bg bool) types.BluetoothStatusPayload {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	var (
		raw string
		err error
	)
	if bg {
		raw, err = s.rishPipe.ExecBg(ctx, "dumpsys bluetooth_manager")
	} else {
		raw, err = s.rishPipe.Exec(ctx, "dumpsys bluetooth_manager")
	}
	if err != nil {
		return types.BluetoothStatusPayload{OK: false, Devices: []types.BluetoothDevice{}}
	}
	return ParseDumpsys(raw)
}

func (s *Service) maybeEmit(pl types.BluetoothStatusPayload) (string, error) {
	b, err := json.Marshal(pl)
	if err != nil {
		return "", err
	}
	js := string(b)

	s.mu.Lock()
	changed := js != s.lastJSON
	if changed {
		s.lastJSON = js
	}
	emit := s.emitFn
	s.mu.Unlock()

	if changed && emit != nil {
		_ = emit("BluetoothUpdated", js)
	}
	return js, nil
}

// Run monitors Bluetooth state changes and emits BluetoothUpdated when state changes.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.mu.Lock()
	s.emitFn = emit
	s.mu.Unlock()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pl := s.query(true)
			if pl.OK {
				_, _ = s.maybeEmit(pl)
			}
		}
	}
}

// Status is exposed as org.termux.QsNative.Bluetooth.Status.
func (s *Service) Status() (string, *dbus.Error) {
	pl := s.query(false)
	js, err := s.maybeEmit(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return js, nil
}

// ConnectedDevices is exposed as org.termux.QsNative.Bluetooth.ConnectedDevices.
// It returns a BluetoothStatusPayload JSON filtered to currently connected devices.
func (s *Service) ConnectedDevices() (string, *dbus.Error) {
	pl := s.query(false)
	_, _ = s.maybeEmit(pl)

	connected := make([]types.BluetoothDevice, 0, pl.ConnectedCount)
	for _, d := range pl.Devices {
		if d.Connected {
			connected = append(connected, d)
		}
	}
	pl.Devices = connected
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// Toggle is exposed as org.termux.QsNative.Bluetooth.Toggle ("on", "off", "toggle").
func (s *Service) Toggle(target string) *dbus.Error {
	enable := target == "on"
	if target == "" || target == "toggle" {
		enable = !s.query(false).Enabled
	}
	cmd := "svc bluetooth disable"
	if enable {
		cmd = "svc bluetooth enable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, cmd); err != nil {
		return dbus.MakeFailedError(err)
	}
	_, _ = s.maybeEmit(s.query(false))
	return nil
}

// OpenSettings is exposed as org.termux.QsNative.Bluetooth.OpenSettings.
func (s *Service) OpenSettings() *dbus.Error {
	if err := exec.Command("am", "start", "-a", "android.settings.BLUETOOTH_SETTINGS").Run(); err == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, "am start -a android.settings.BLUETOOTH_SETTINGS"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

type devAcc struct {
	dev      types.BluetoothDevice
	profiles map[string]struct{}
}

// ParseDumpsys parses Android `dumpsys bluetooth_manager` output into a structured BluetoothStatusPayload.
func ParseDumpsys(raw string) types.BluetoothStatusPayload {
	out := types.BluetoothStatusPayload{
		OK:      true,
		Devices: []types.BluetoothDevice{},
	}
	if strings.TrimSpace(raw) == "" {
		out.OK = false
		return out
	}

	lines := strings.Split(raw, "\n")
	for i := 0; i < len(lines) && i < 60; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "enabled: true" || trimmed == "state: ON" {
			out.Enabled = true
			break
		}
		if trimmed == "enabled: false" || trimmed == "state: OFF" {
			out.Enabled = false
		}
	}
	if !out.Enabled && strings.Contains(raw, "\n  State: ON\n") {
		out.Enabled = true
	}
	if !out.Enabled {
		return out
	}

	devs := make(map[string]*devAcc)
	getOrCreate := func(addr, name string) *devAcc {
		key := strings.ToUpper(strings.TrimSpace(addr))
		if d, ok := devs[key]; ok {
			if d.dev.Name == "" && name != "" && name != "null" {
				d.dev.Name = name
			}
			return d
		}
		cleanName := strings.TrimSpace(name)
		if cleanName == "null" {
			cleanName = ""
		}
		d := &devAcc{
			dev: types.BluetoothDevice{
				Address: key,
				Name:    cleanName,
			},
			profiles: make(map[string]struct{}),
		}
		devs[key] = d
		return d
	}

	addProfile := func(d *devAcc, profile string) {
		if profile != "" {
			d.profiles[profile] = struct{}{}
		}
	}

	const (
		secNone = iota
		secBonded
		secActiveMgr
		secHidHost
		secBatterySvc
		secHeadsetSvc
	)
	section := secNone
	activeProfile := ""
	inActiveConnected := false
	var lastBonded *devAcc
	curBatteryDev := ""
	curHeadsetDev := ""
	activeAudioName := ""
	activeHfpName := ""

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Detect top-level section transitions.
		switch {
		case strings.HasPrefix(trimmed, "Bonded devices:"):
			section = secBonded
			lastBonded = nil
			continue
		case strings.HasPrefix(trimmed, "Devices in DB:") || strings.HasPrefix(trimmed, "Other devices:"):
			if section == secBonded {
				section = secNone
				lastBonded = nil
			}
		case trimmed == "BluetoothActiveDeviceManager":
			section = secActiveMgr
			activeProfile = ""
			inActiveConnected = false
			continue
		case trimmed == "Profile: HidHostService":
			section = secHidHost
			continue
		case trimmed == "Profile: BatteryService":
			section = secBatterySvc
			curBatteryDev = ""
			continue
		case trimmed == "Profile: HeadsetService":
			section = secHeadsetSvc
			curHeadsetDev = ""
			continue
		case strings.HasPrefix(trimmed, "Profile: ") || strings.HasPrefix(trimmed, "ScanMode:"):
			section = secNone
			activeProfile = ""
			inActiveConnected = false
			continue
		}

		// Parse custom metadata battery level anywhere in dumpsys.
		if strings.Contains(line, "main_battery=") && !strings.Contains(line, "main_battery=null") {
			if am := reAddrPrefix.FindStringSubmatch(line); len(am) == 2 {
				if bm := reMainBattery.FindStringSubmatch(line); len(bm) == 2 {
					if pct, err := strconv.Atoi(bm[1]); err == nil && pct >= 0 && pct <= 100 {
						if d, ok := devs[strings.ToUpper(am[1])]; ok && d.dev.BatteryPct == nil {
							v := pct
							d.dev.BatteryPct = &v
						}
					}
				}
			}
		}

		switch section {
		case secBonded:
			if m := reBondedLine.FindStringSubmatch(line); len(m) == 7 {
				addr := m[1]
				transport := strings.TrimSpace(m[2])
				codHex := m[3]
				aclBREDR := m[4] == "Y"
				aclLE := m[5] == "Y"
				name := strings.TrimSpace(m[6])

				d := getOrCreate(addr, name)
				d.dev.Transport = transport
				if aclBREDR || aclLE {
					d.dev.Connected = true
				}
				if cod, err := strconv.ParseUint(codHex, 16, 32); err == nil {
					d.dev.Kind = classifyCoD(uint32(cod))
				}
				lastBonded = d
				continue
			}
			if lastBonded != nil && (strings.HasPrefix(trimmed, "[BR/EDR UUIDs]:") || strings.HasPrefix(trimmed, "[LE UUIDs")) {
				if lastBonded.dev.Kind == "" || lastBonded.dev.Kind == "other" {
					if k := classifyUUIDs(trimmed); k != "" {
						lastBonded.dev.Kind = k
					}
				}
			}

		case secActiveMgr:
			switch trimmed {
			case "A2DP:":
				activeProfile = "A2DP"
				inActiveConnected = false
				continue
			case "HFP:":
				activeProfile = "HFP"
				inActiveConnected = false
				continue
			case "LE Audio:":
				activeProfile = "LE_AUDIO"
				inActiveConnected = false
				continue
			case "HA:", "LE HA:":
				activeProfile = "HA"
				inActiveConnected = false
				continue
			}
			if strings.HasPrefix(trimmed, "Connected:") {
				inActiveConnected = !strings.HasSuffix(trimmed, " 0")
				continue
			}
			if strings.HasPrefix(trimmed, "Active:") {
				inActiveConnected = false
				if m := reActiveSummary.FindStringSubmatch(line); len(m) == 3 {
					d := getOrCreate(m[1], m[2])
					d.dev.Connected = true
					d.dev.Active = true
					addProfile(d, activeProfile)
					if activeProfile == "A2DP" || activeProfile == "LE_AUDIO" {
						activeAudioName = d.dev.Name
					} else if activeProfile == "HFP" && activeHfpName == "" {
						activeHfpName = d.dev.Name
					}
				}
				continue
			}
			if strings.HasPrefix(trimmed, "Fallback:") || strings.HasPrefix(trimmed, "Most recent:") || strings.HasPrefix(trimmed, "Pending active:") {
				inActiveConnected = false
				continue
			}
			if inActiveConnected {
				if m := reActiveDevLine.FindStringSubmatch(line); len(m) == 4 {
					d := getOrCreate(m[1], m[2])
					d.dev.Connected = true
					addProfile(d, activeProfile)
					if m[3] == "ACTIVE" {
						d.dev.Active = true
						if activeProfile == "A2DP" || activeProfile == "LE_AUDIO" {
							activeAudioName = d.dev.Name
						} else if activeProfile == "HFP" && activeHfpName == "" {
							activeHfpName = d.dev.Name
						}
					}
				}
			}

		case secHidHost:
			if m := reHidLine.FindStringSubmatch(line); len(m) == 4 {
				hidState, _ := strconv.Atoi(m[2])
				hogpState, _ := strconv.Atoi(m[3])
				if hidState == 2 || hogpState == 2 {
					d := getOrCreate(m[1], "")
					d.dev.Connected = true
					if hidState == 2 {
						addProfile(d, "HID")
					}
					if hogpState == 2 {
						addProfile(d, "HOGP")
					}
					if d.dev.Kind == "" || d.dev.Kind == "other" {
						d.dev.Kind = "input"
					}
				}
			}

		case secBatterySvc:
			if strings.HasPrefix(trimmed, "mDevice:") {
				curBatteryDev = strings.TrimSpace(strings.TrimPrefix(trimmed, "mDevice:"))
			} else if curBatteryDev != "" && strings.Contains(trimmed, "BatteryStateMachine") && strings.Contains(trimmed, "state=Connected") {
				if d, ok := devs[strings.ToUpper(curBatteryDev)]; ok {
					addProfile(d, "BATTERY")
				}
			}

		case secHeadsetSvc:
			if strings.HasPrefix(trimmed, "mCurrentDevice:") {
				curHeadsetDev = strings.TrimSpace(strings.TrimPrefix(trimmed, "mCurrentDevice:"))
			} else if curHeadsetDev != "" && strings.HasPrefix(trimmed, "mBatteryLevel:") {
				valStr := strings.TrimSpace(strings.TrimPrefix(trimmed, "mBatteryLevel:"))
				if pct, err := strconv.Atoi(valStr); err == nil && pct >= 0 && pct <= 100 {
					if d, ok := devs[strings.ToUpper(curHeadsetDev)]; ok {
						v := pct
						d.dev.BatteryPct = &v
					}
				}
			}
		}
	}

	result := make([]types.BluetoothDevice, 0, len(devs))
	connectedCount := 0
	for _, acc := range devs {
		if acc.dev.Name == "" {
			acc.dev.Name = acc.dev.Address
		}
		if acc.dev.Kind == "" {
			acc.dev.Kind = "other"
		}
		if len(acc.profiles) > 0 {
			profs := make([]string, 0, len(acc.profiles))
			for p := range acc.profiles {
				profs = append(profs, p)
			}
			sort.Strings(profs)
			acc.dev.Profiles = profs
		}
		if acc.dev.Connected {
			connectedCount++
		}
		result = append(result, acc.dev)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].Connected != result[j].Connected {
			return result[i].Connected
		}
		if result[i].Active != result[j].Active {
			return result[i].Active
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	out.Devices = result
	out.ConnectedCount = connectedCount
	out.Connected = connectedCount > 0

	switch {
	case activeAudioName != "":
		out.ActiveDevice = activeAudioName
	case activeHfpName != "":
		out.ActiveDevice = activeHfpName
	case connectedCount > 0:
		out.ActiveDevice = result[0].Name
	}

	return out
}

func classifyCoD(cod uint32) string {
	major := (cod >> 8) & 0x1F
	switch major {
	case 0x01:
		return "computer"
	case 0x02:
		return "phone"
	case 0x04:
		return "audio"
	case 0x05:
		minor := (cod >> 6) & 0x03
		switch minor {
		case 0x01:
			return "keyboard"
		case 0x02:
			return "mouse"
		default:
			return "input"
		}
	case 0x07:
		return "wearable"
	default:
		return "other"
	}
}

func classifyUUIDs(line string) string {
	upper := strings.ToUpper(line)
	switch {
	case strings.Contains(upper, "AUDIOSINK") || strings.Contains(upper, "HANDSFREE ") || strings.Contains(upper, "HSP "):
		return "audio"
	case strings.Contains(upper, "HOGP") || strings.Contains(upper, "HID"):
		return "input"
	case strings.Contains(upper, "AUDIOSOURCE") || strings.Contains(upper, "HSP_AG"):
		return "phone"
	default:
		return ""
	}
}
