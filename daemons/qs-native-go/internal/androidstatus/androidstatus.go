package androidstatus

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/cmdutil"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

var apiCLIs = []string{
	"termux-battery-status",
	"termux-wifi-connectioninfo",
	"termux-toast",
	"termux-clipboard-get",
	"termux-notification",
	"termux-sensor",
}

// Service implements org.termux.QsNative.Android on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
}

// New returns an Android status service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

func getprop(name string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "getprop", name).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func tcpOpen(host string, port int) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func probeTermuxAPI() types.AndroidStatusPayload {
	ver := os.Getenv("TERMUX_API_VERSION")
	cliCount := 0
	for _, cli := range apiCLIs {
		if _, err := exec.LookPath(cli); err == nil {
			cliCount++
		}
	}
	apiCmds := fmt.Sprintf("%d/%d CLIs", cliCount, len(apiCLIs))

	batBin, err := exec.LookPath("termux-battery-status")
	if err != nil {
		return types.AndroidStatusPayload{
			APIState:  "Missing",
			APIVer:    ver,
			APIDetail: "Install termux-api pkg",
			APICmds:   apiCmds,
		}
	}

	t0 := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	out, err := cmdutil.Output(ctx, batBin)
	cancel()
	ms := uint64(time.Since(t0).Milliseconds())

	if ctx.Err() == context.DeadlineExceeded {
		return types.AndroidStatusPayload{
			APIState:  "Timeout",
			APIVer:    ver,
			APIMs:     2500,
			APIDetail: "Bridge timed out (>2.5s)",
			APICmds:   apiCmds,
		}
	}
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return types.AndroidStatusPayload{
			APIState:  "Offline",
			APIVer:    ver,
			APIMs:     ms,
			APIDetail: "Open Termux:API app",
			APICmds:   apiCmds,
		}
	}

	var data struct {
		Percentage  *int     `json:"percentage"`
		Temperature *float64 `json:"temperature"`
		Voltage     *float64 `json:"voltage"`
		Current     *float64 `json:"current"`
		Health      string   `json:"health"`
		Plugged     string   `json:"plugged"`
	}
	if json.Unmarshal(out, &data) != nil {
		return types.AndroidStatusPayload{
			APIState:  "Offline",
			APIVer:    ver,
			APIDetail: "Bridge error",
			APICmds:   apiCmds,
		}
	}

	var parts []string
	if data.Percentage != nil {
		parts = append(parts, fmt.Sprintf("Bat %d%%", *data.Percentage))
	}
	if data.Temperature != nil {
		parts = append(parts, fmt.Sprintf("%.1f°C", *data.Temperature))
	}
	parts = append(parts, fmt.Sprintf("%dms", ms))

	var powerParts []string
	if data.Voltage != nil && *data.Voltage > 0 && data.Current != nil {
		mv := *data.Voltage
		ua := *data.Current
		w := (mv / 1000.0) * (ua / 1_000_000.0)
		ma := int(math.Round(ua / 1000.0))
		powerParts = append(powerParts,
			fmt.Sprintf("%+.1fW", w),
			fmt.Sprintf("%.2fV", mv/1000.0),
			fmt.Sprintf("%+dmA", ma),
		)
	}

	var healthParts []string
	if h := strings.ToUpper(strings.TrimSpace(data.Health)); h != "" {
		healthParts = append(healthParts, h)
	}
	if p := strings.ToUpper(strings.TrimSpace(data.Plugged)); p != "" {
		healthParts = append(healthParts, p)
	}

	return types.AndroidStatusPayload{
		APIOK:     true,
		APIState:  "Ready",
		APIVer:    ver,
		APIMs:     ms,
		APIDetail: strings.Join(parts, " · "),
		BatPower:  strings.Join(powerParts, " · "),
		BatHealth: strings.Join(healthParts, " · "),
		APICmds:   apiCmds,
	}
}

func (s *Service) probeShizuku() (types.AndroidStatusPayload, string) {
	prefix := os.Getenv("PREFIX")
	if prefix == "" {
		prefix = "/data/data/com.termux/files/usr"
	}
	dexPath := filepath.Join(prefix, "share", "rish-shizuku.dex")
	adbdSvc := getprop("init.svc.adbd")
	if adbdSvc == "" {
		adbdSvc = "unknown"
	}
	adbPort := 5555
	if p, err := strconv.Atoi(getprop("service.adb.tcp.port")); err == nil && p > 0 {
		adbPort = p
	}
	adbTCPOpen := tcpOpen("127.0.0.1", adbPort)
	rel := getprop("ro.build.version.release")
	sdk := getprop("ro.build.version.sdk")
	androidVer := ""
	if rel != "" && sdk != "" {
		androidVer = fmt.Sprintf("Android %s (API %s)", rel, sdk)
	} else if rel != "" {
		androidVer = "Android " + rel
	}

	pl := types.AndroidStatusPayload{
		ShizukuUID: -1,
		ADBTCPOpen: adbTCPOpen,
		ADBPort:    uint16(adbPort),
		ADBDState:  adbdSvc,
		AndroidVer: androidVer,
	}

	info, err := os.Stat(dexPath)
	if err != nil {
		detail := "adbd " + adbdSvc
		if adbTCPOpen {
			detail += fmt.Sprintf(" · :%d open", adbPort)
		}
		pl.ShizukuState = "No rish"
		pl.ShizukuDetail = "No rish · " + detail
		return pl, ""
	}
	mode := info.Mode().Perm()
	if mode&0o222 != 0 {
		if os.Chmod(dexPath, 0o400) == nil {
			mode = 0o400
		}
	}
	pl.DexMode = fmt.Sprintf("%04o", mode)

	probeCmd := `echo UID:$(id -u); ` +
		`ps -A -o PID,RSS,ETIME,NAME 2>/dev/null | grep -m1 shizuku_server | sed 's/^/SHZ_PS:/'; ` +
		`dumpsys package moe.shizuku.privileged.api 2>/dev/null | grep -m1 versionName= | sed 's/^/SHZ_VER:/'; ` +
		`dumpsys package com.termux.api 2>/dev/null | grep -m1 versionName= | sed 's/^/API_VER:/'; ` +
		`echo SE:$(getenforce 2>/dev/null); ` +
		`echo ADBW:$(settings get global adb_wifi_enabled 2>/dev/null)`

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	out, execErr := s.rishPipe.Exec(ctx, probeCmd)
	cancel()
	if execErr != nil {
		detail := "adbd " + adbdSvc
		if adbTCPOpen {
			detail += fmt.Sprintf(" · :%d open", adbPort)
		}
		pl.ShizukuState = "Stopped"
		pl.ShizukuDetail = detail
		return pl, ""
	}

	apiVerPkg := ""
	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(rawLine)
		switch {
		case strings.HasPrefix(line, "UID:"):
			if v, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "UID:"))); err == nil {
				pl.ShizukuUID = v
			}
		case strings.HasPrefix(line, "SHZ_PS:") && strings.Contains(line, "shizuku_server"):
			toks := strings.Fields(strings.TrimPrefix(line, "SHZ_PS:"))
			if len(toks) >= 1 {
				if pid, err := strconv.ParseUint(toks[0], 10, 32); err == nil {
					pl.ShizukuPID = uint32(pid)
				}
			}
			if len(toks) >= 2 {
				if rssKB, err := strconv.ParseFloat(toks[1], 64); err == nil {
					pl.ShzRSSMB = uint64(math.Round(rssKB / 1024.0))
				}
			}
			if len(toks) >= 3 {
				pl.ShzUptime = toks[2]
			}
		case strings.HasPrefix(line, "SHZ_VER:") && strings.Contains(line, "versionName="):
			_, pl.ShizukuVer, _ = strings.Cut(line, "versionName=")
			pl.ShizukuVer = strings.TrimSpace(pl.ShizukuVer)
		case strings.HasPrefix(line, "API_VER:") && strings.Contains(line, "versionName="):
			_, apiVerPkg, _ = strings.Cut(line, "versionName=")
			apiVerPkg = strings.TrimSpace(apiVerPkg)
		case strings.HasPrefix(line, "SE:"):
			pl.SELinux = strings.TrimSpace(strings.TrimPrefix(line, "SE:"))
		case strings.HasPrefix(line, "ADBW:"):
			val := strings.TrimSpace(strings.TrimPrefix(line, "ADBW:"))
			if val == "1" {
				pl.ADBWifi = "On"
			} else if val == "0" {
				pl.ADBWifi = "Off"
			}
		}
	}

	if pl.ShizukuUID == 0 || pl.ShizukuUID == 2000 {
		modeLbl := "ADB"
		if pl.ShizukuUID == 0 {
			modeLbl = "Root"
		}
		detailParts := []string{fmt.Sprintf("UID %d", pl.ShizukuUID)}
		if pl.ShizukuPID > 0 {
			detailParts = append(detailParts, fmt.Sprintf("PID %d", pl.ShizukuPID))
		}
		if adbTCPOpen {
			detailParts = append(detailParts, fmt.Sprintf("TCP :%d", adbPort))
		}
		pl.ShizukuOK = true
		pl.ShizukuState = "Active · " + modeLbl
		pl.ShizukuDetail = strings.Join(detailParts, " · ")
		return pl, apiVerPkg
	}

	low := strings.ToLower(out)
	if strings.Contains(low, "permission") || strings.Contains(low, "denied") || strings.Contains(low, "unauthorized") {
		pl.ShizukuState = "Denied"
		pl.ShizukuDetail = "Grant Termux in Shizuku"
	} else {
		detail := "adbd " + adbdSvc
		if adbTCPOpen {
			detail += fmt.Sprintf(" · :%d open", adbPort)
		}
		pl.ShizukuState = "Stopped"
		pl.ShizukuDetail = detail
	}
	return pl, apiVerPkg
}

// Probe is exposed as org.termux.QsNative.Android.Probe.
func (s *Service) Probe() (string, *dbus.Error) {
	var api, shz types.AndroidStatusPayload
	var apiVerPkg string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		api = probeTermuxAPI()
	}()
	go func() {
		defer wg.Done()
		shz, apiVerPkg = s.probeShizuku()
	}()
	wg.Wait()

	merged := shz
	merged.APIOK = api.APIOK
	merged.APIState = api.APIState
	merged.APIVer = api.APIVer
	if merged.APIVer == "" && apiVerPkg != "" {
		merged.APIVer = apiVerPkg
	}
	merged.APIMs = api.APIMs
	merged.APIDetail = api.APIDetail
	merged.BatPower = api.BatPower
	merged.BatHealth = api.BatHealth
	merged.APICmds = api.APICmds

	b, err := json.Marshal(merged)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

func launchActivity(rishPipe *rish.Pipe, amArgs []string, rishFallback string) *dbus.Error {
	amBin, err := exec.LookPath("am")
	if err != nil {
		amBin = "/system/bin/am"
	}
	if cmd := exec.Command(amBin, amArgs...); cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := rishPipe.Exec(ctx, rishFallback); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// OpenShizuku is exposed as org.termux.QsNative.Android.OpenShizuku.
func (s *Service) OpenShizuku() *dbus.Error {
	return launchActivity(
		s.rishPipe,
		[]string{"start", "-n", "moe.shizuku.privileged.api/moe.shizuku.manager.MainActivity"},
		"am start -n moe.shizuku.privileged.api/moe.shizuku.manager.MainActivity || monkey -p moe.shizuku.privileged.api -c android.intent.category.LAUNCHER 1",
	)
}

// DevSettings is exposed as org.termux.QsNative.Android.DevSettings.
func (s *Service) DevSettings() *dbus.Error {
	return launchActivity(
		s.rishPipe,
		[]string{"start", "-a", "android.settings.APPLICATION_DEVELOPMENT_SETTINGS"},
		"am start -a android.settings.APPLICATION_DEVELOPMENT_SETTINGS",
	)
}
