package wifi

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/cmdutil"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

// Service implements org.termux.QsNative.Wifi on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
}

// New returns a Wi-Fi service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

var (
	reScanLine     = regexp.MustCompile(`^\s*([0-9a-fA-F:]{17})\s+(\d+)\s+(-?\d+)\s+\S+\s*(.*?)\s*(\[.*\])?\s*$`)
	reSavedNetwork = regexp.MustCompile(`^\d+\s+(.+?)\s+(open|owe|wpa\S*|wep\S*)\s*$`)
)

func bandForFreq(freq uint32) string {
	switch {
	case freq >= 5925:
		return "6 GHz"
	case freq >= 4900:
		return "5 GHz"
	case freq >= 2400:
		return "2.4 GHz"
	default:
		return ""
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func dedupSortNetworks(entries []types.WifiNetwork) []types.WifiNetwork {
	bySSID := make(map[string]types.WifiNetwork, len(entries))
	for _, it := range entries {
		if it.SSID == "" {
			continue
		}
		if prev, ok := bySSID[it.SSID]; !ok || it.RSSI > prev.RSSI {
			bySSID[it.SSID] = it
		}
	}
	out := make([]types.WifiNetwork, 0, len(bySSID))
	for _, it := range bySSID {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RSSI > out[j].RSSI
	})
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

var (
	reCmdWifiSSID  = regexp.MustCompile(`SSID:\s*"([^"]*)"`)
	reCmdWifiIP    = regexp.MustCompile(`IP:\s*/?([0-9]+\.[0-9]+\.[0-9]+\.[0-9]+)`)
	reCmdWifiState = regexp.MustCompile(`Supplicant state:\s*([A-Z_]+)`)
	reCmdWifiRSSI  = regexp.MustCompile(`RSSI:\s*(-?\d+)`)
	reCmdWifiRate  = regexp.MustCompile(`Link speed:\s*(\d+)\s*Mbps`)
	reCmdWifiFreq  = regexp.MustCompile(`Frequency:\s*(\d+)\s*MHz`)
)

func parseCmdWifiStatus(raw string) (types.WifiStatusPayload, bool) {
	if !strings.Contains(raw, "Wifi is ") {
		return types.WifiStatusPayload{}, false
	}
	if strings.Contains(raw, "Wifi is disabled") {
		return types.WifiStatusPayload{OK: false, Enabled: false}, true
	}
	enabled := strings.Contains(raw, "Wifi is enabled")
	infoLine := ""
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "WifiInfo:") {
			infoLine = trimmed
			break
		}
	}
	if infoLine == "" {
		return types.WifiStatusPayload{OK: false, Enabled: enabled}, true
	}
	var ssid, ip, state string
	var rssi, rate int
	var freq uint32
	if m := reCmdWifiSSID.FindStringSubmatch(infoLine); len(m) == 2 {
		ssid = strings.TrimSpace(m[1])
		if ssid == "<unknown ssid>" {
			ssid = ""
		}
	}
	if m := reCmdWifiIP.FindStringSubmatch(infoLine); len(m) == 2 {
		ip = m[1]
	}
	if m := reCmdWifiState.FindStringSubmatch(infoLine); len(m) == 2 {
		state = strings.ToUpper(strings.TrimSpace(m[1]))
	}
	if m := reCmdWifiRSSI.FindStringSubmatch(infoLine); len(m) == 2 {
		rssi, _ = strconv.Atoi(m[1])
	}
	if m := reCmdWifiRate.FindStringSubmatch(infoLine); len(m) == 2 {
		rate, _ = strconv.Atoi(m[1])
	}
	if m := reCmdWifiFreq.FindStringSubmatch(infoLine); len(m) == 2 {
		if f, err := strconv.ParseUint(m[1], 10, 32); err == nil {
			freq = uint32(f)
		}
	}
	ok := state == "COMPLETED" && ip != ""
	return types.WifiStatusPayload{
		OK:       ok,
		Enabled:  enabled || ok,
		SSID:     ssid,
		IP:       ip,
		RSSI:     rssi,
		RateMbps: rate,
		FreqMHz:  freq,
		Band:     bandForFreq(freq),
	}, true
}

func (s *Service) queryStatus() types.WifiStatusPayload {
	if s.rishPipe != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		raw, err := s.rishPipe.Exec(ctx, "cmd wifi status")
		cancel()
		if err == nil {
			if pl, ok := parseCmdWifiStatus(raw); ok {
				return pl
			}
		}
	}
	if bin, err := exec.LookPath("termux-wifi-connectioninfo"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		out, err := cmdutil.Output(ctx, bin)
		cancel()
		if err == nil {
			var parsed struct {
				SSID            string `json:"ssid"`
				IP              string `json:"ip"`
				RSSI            int    `json:"rssi"`
				LinkSpeedMbps   int    `json:"link_speed_mbps"`
				FrequencyMHz    uint32 `json:"frequency_mhz"`
				SupplicantState string `json:"supplicant_state"`
			}
			if json.Unmarshal(out, &parsed) == nil {
				ssid := strings.TrimSpace(strings.Trim(parsed.SSID, "\""))
				if ssid == "<unknown ssid>" {
					ssid = ""
				}
				state := strings.ToUpper(strings.TrimSpace(parsed.SupplicantState))
				ip := strings.TrimSpace(parsed.IP)
				enabled := state != "UNINITIALIZED" && state != "INTERFACE_DISABLED"
				ok := state == "COMPLETED" && ip != ""
				return types.WifiStatusPayload{
					OK:       ok,
					Enabled:  enabled,
					SSID:     ssid,
					IP:       ip,
					RSSI:     parsed.RSSI,
					RateMbps: parsed.LinkSpeedMbps,
					FreqMHz:  parsed.FrequencyMHz,
					Band:     bandForFreq(parsed.FrequencyMHz),
				}
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := s.rishPipe.Exec(ctx, "dumpsys wifi | head -n 30")
	if err != nil {
		return types.WifiStatusPayload{OK: false}
	}
	enabled := strings.Contains(raw, "Wi-Fi is enabled")
	return types.WifiStatusPayload{OK: enabled, Enabled: enabled}
}

// Status is exposed as org.termux.QsNative.Wifi.Status.
func (s *Service) Status() (string, *dbus.Error) {
	b, err := json.Marshal(s.queryStatus())
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

func (s *Service) scanViaRish(rescan bool) (types.WifiScanPayload, bool) {
	prefix := ""
	if rescan {
		prefix = "cmd wifi start-scan >/dev/null 2>&1; "
	}
	cmd := prefix + "cmd wifi list-scan-results; echo __NETS__; cmd wifi list-networks"
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	raw, err := s.rishPipe.Exec(ctx, cmd)
	cancel()
	if err != nil || strings.TrimSpace(raw) == "" {
		return types.WifiScanPayload{}, false
	}

	saved := make(map[string]struct{})
	var rawItems []types.WifiNetwork
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "BSSID") || strings.HasPrefix(trimmed, "Network Id") {
			continue
		}
		if m := reSavedNetwork.FindStringSubmatch(trimmed); len(m) == 3 {
			saved[strings.TrimSpace(m[1])] = struct{}{}
			continue
		}
		m := reScanLine.FindStringSubmatch(line)
		if len(m) < 5 {
			continue
		}
		freq64, _ := strconv.ParseUint(m[2], 10, 32)
		freq := uint32(freq64)
		rssi, _ := strconv.Atoi(m[3])
		ssid := strings.TrimSpace(m[4])
		if ssid == "" {
			continue
		}
		flags := strings.ToUpper(m[5])
		secure := false
		for _, tok := range []string{"WPA", "RSN", "WEP", "EAP", "SAE", "PSK"} {
			if strings.Contains(flags, tok) {
				secure = true
				break
			}
		}
		secType := "open"
		if !secure {
			if strings.Contains(flags, "OWE") {
				secType = "owe"
			}
		} else if strings.Contains(flags, "SAE") {
			secType = "wpa3"
		} else {
			secType = "wpa2"
		}
		rawItems = append(rawItems, types.WifiNetwork{
			SSID:    ssid,
			RSSI:    rssi,
			Freq:    freq,
			Band:    bandForFreq(freq),
			Secure:  secure,
			SecType: secType,
		})
	}

	for i := range rawItems {
		if _, ok := saved[rawItems[i].SSID]; ok {
			rawItems[i].Saved = true
		}
	}
	nets := dedupSortNetworks(rawItems)
	note := ""
	if len(nets) == 0 {
		note = "No nearby networks found"
	}
	return types.WifiScanPayload{
		Networks: nets,
		Note:     note,
		Source:   "rish",
	}, true
}

func scanViaTermuxAPI() types.WifiScanPayload {
	bin, err := exec.LookPath("termux-wifi-scaninfo")
	if err != nil {
		return types.WifiScanPayload{
			Networks: []types.WifiNetwork{},
			Note:     "Install Termux:API or start Shizuku",
			Source:   "none",
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3500*time.Millisecond)
	out, err := cmdutil.Output(ctx, bin)
	cancel()
	if err != nil {
		return types.WifiScanPayload{
			Networks: []types.WifiNetwork{},
			Note:     "Wi-Fi scan failed",
			Source:   "none",
		}
	}

	var apiErr struct {
		APIError string `json:"API_ERROR"`
	}
	if json.Unmarshal(out, &apiErr) == nil && apiErr.APIError != "" {
		return types.WifiScanPayload{
			Networks: []types.WifiNetwork{},
			Note:     apiErr.APIError,
			Source:   "termux-api",
		}
	}

	var raw []struct {
		SSID         string `json:"ssid"`
		RSSI         int    `json:"rssi"`
		FreqMHz      uint32 `json:"frequency_mhz"`
		Capabilities string `json:"capabilities"`
	}
	if json.Unmarshal(out, &raw) != nil {
		return types.WifiScanPayload{
			Networks: []types.WifiNetwork{},
			Note:     "No nearby networks found",
			Source:   "termux-api",
		}
	}

	var items []types.WifiNetwork
	for _, ap := range raw {
		ssid := strings.TrimSpace(ap.SSID)
		if ssid == "" || ssid == "<unknown ssid>" {
			continue
		}
		caps := strings.ToUpper(ap.Capabilities)
		secure := false
		for _, tok := range []string{"WPA", "RSN", "WEP", "EAP", "SAE", "PSK"} {
			if strings.Contains(caps, tok) {
				secure = true
				break
			}
		}
		secType := "open"
		if !secure {
			if strings.Contains(caps, "OWE") {
				secType = "owe"
			}
		} else {
			secType = "wpa2"
		}
		items = append(items, types.WifiNetwork{
			SSID:    ssid,
			RSSI:    ap.RSSI,
			Freq:    ap.FreqMHz,
			Band:    bandForFreq(ap.FreqMHz),
			Secure:  secure,
			SecType: secType,
		})
	}
	nets := dedupSortNetworks(items)
	note := ""
	if len(nets) == 0 {
		note = "No nearby networks found"
	}
	return types.WifiScanPayload{
		Networks: nets,
		Note:     note,
		Source:   "termux-api",
	}
}

// Scan is exposed as org.termux.QsNative.Wifi.Scan.
func (s *Service) Scan(rescan bool) (string, *dbus.Error) {
	pl, ok := s.scanViaRish(rescan)
	if !ok {
		pl = scanViaTermuxAPI()
	}
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// Toggle is exposed as org.termux.QsNative.Wifi.Toggle ("on" | "off" | "toggle").
func (s *Service) Toggle(target string) *dbus.Error {
	enable := target == "on"
	if target == "" || target == "toggle" {
		enable = !s.queryStatus().Enabled
	}
	arg := "disabled"
	if enable {
		arg = "enabled"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	_, err := s.rishPipe.Exec(ctx, "cmd wifi set-wifi-enabled "+arg)
	cancel()
	if err == nil {
		return nil
	}

	if tBin, lookErr := exec.LookPath("termux-wifi-enable"); lookErr == nil {
		val := "false"
		if enable {
			val = "true"
		}
		if runErr := exec.Command(tBin, val).Run(); runErr == nil {
			return nil
		}
	}
	return dbus.MakeFailedError(err)
}

// Connect is exposed as org.termux.QsNative.Wifi.Connect.
func (s *Service) Connect(ssid string) *dbus.Error {
	return s.ConnectWithSecurity(ssid, "open")
}

// ConnectWithSecurity is exposed as org.termux.QsNative.Wifi.ConnectWithSecurity.
func (s *Service) ConnectWithSecurity(ssid, secType string) *dbus.Error {
	if strings.TrimSpace(ssid) == "" {
		return s.OpenSettings()
	}
	sec := "open"
	if secType == "owe" {
		sec = "owe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := fmt.Sprintf("cmd wifi connect-network %s %s", shellQuote(ssid), sec)
	if _, err := s.rishPipe.Exec(ctx, cmd); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// OpenSettings is exposed as org.termux.QsNative.Wifi.OpenSettings.
func (s *Service) OpenSettings() *dbus.Error {
	amBin, err := exec.LookPath("am")
	if err != nil {
		amBin = "/system/bin/am"
	}
	if cmd := exec.Command(amBin, "start", "-a", "android.settings.WIFI_SETTINGS"); cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, "am start -a android.settings.WIFI_SETTINGS"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}
