package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/termux-reinstall/qs-native-go/internal/androidstatus"
	"github.com/termux-reinstall/qs-native-go/internal/audio"
	"github.com/termux-reinstall/qs-native-go/internal/bluetooth"
	"github.com/termux-reinstall/qs-native-go/internal/brightness"
	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/clipboard"
	"github.com/termux-reinstall/qs-native-go/internal/notifications"
	"github.com/termux-reinstall/qs-native-go/internal/power"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/sysdiag"
	"github.com/termux-reinstall/qs-native-go/internal/types"
	"github.com/termux-reinstall/qs-native-go/internal/ui"
	"github.com/termux-reinstall/qs-native-go/internal/weather"
	"github.com/termux-reinstall/qs-native-go/internal/wifi"
	"github.com/termux-reinstall/qs-native-go/internal/wlworkspaces"
	"github.com/termux-reinstall/qs-native-go/internal/x11"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: qs-native-go [--dbus-addr ADDR] <daemon|cpu|battery|sys-diag|hide-cursor|submenu-watch|wl-workspaces|wl-windows|media-stream|media-status|media-action|focus-status|focus-toggle|calendar|android-status|wifi|notifications|weather|audio|audio-stream|brightness|bluetooth|clipboard|power|ui|ui-stream>")
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("qs-native-go", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dbusAddr := fs.String("dbus-addr", "", "override singular D-Bus socket address (default: $"+bus.EnvSocketAddr+" or session bus)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	rest := fs.Args()
	if len(rest) == 0 {
		usage()
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sub, subArgs := rest[0], rest[1:]
	if sub == "daemon" {
		if err := runDaemon(ctx, *dbusAddr); err != nil {
			fmt.Fprintf(os.Stderr, "qs-native-go daemon: %v\n", err)
			return 1
		}
		return 0
	}

	if err := runClient(ctx, *dbusAddr, sub, subArgs); err != nil {
		fmt.Fprintf(os.Stderr, "qs-native-go %s: %v\n", sub, err)
		return 1
	}
	return 0
}

func initAndroidLocalTZ() {
	if os.Getenv("TZ") != "" || time.Local.String() != "UTC" {
		return
	}
	out, err := exec.Command("date", "+%z").Output()
	if err != nil {
		return
	}
	s := strings.TrimSpace(string(out))
	if len(s) != 5 || (s[0] != '+' && s[0] != '-') {
		return
	}
	hh, err1 := strconv.Atoi(s[1:3])
	mm, err2 := strconv.Atoi(s[3:5])
	if err1 != nil || err2 != nil {
		return
	}
	off := (hh*60 + mm) * 60
	if s[0] == '-' {
		off = -off
	}
	name := s
	if prop, err := exec.Command("getprop", "persist.sys.timezone").Output(); err == nil {
		if tz := strings.TrimSpace(string(prop)); tz != "" {
			name = tz
		}
	}
	time.Local = time.FixedZone(name, off)
}

func runDaemon(ctx context.Context, dbusAddr string) error {
	initAndroidLocalTZ()
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(24 << 20)
	}
	rishSvc := rish.New()
	sysSvc := sysdiag.New(rishSvc.Pipe())
	androidSvc := androidstatus.New(rishSvc.Pipe())
	wifiSvc := wifi.New(rishSvc.Pipe())
	notifSvc := notifications.New(rishSvc.Pipe())
	weatherSvc := weather.New()
	wlSvc := wlworkspaces.New()
	x11Svc := x11.New()
	audioSvc := audio.New(rishSvc.Pipe())
	brightnessSvc := brightness.New(rishSvc.Pipe())
	btSvc := bluetooth.New(rishSvc.Pipe())
	clipSvc := clipboard.New()
	powerSvc := power.New(rishSvc.Pipe())
	uiSvc := ui.New()

	srv, err := bus.Start(ctx, dbusAddr, bus.Handlers{
		System:        sysSvc,
		Rish:          rishSvc,
		Android:       androidSvc,
		Wifi:          wifiSvc,
		Notifications: notifSvc,
		Weather:       weatherSvc,
		Wayland:       wlSvc,
		X11:           x11Svc,
		Audio:         audioSvc,
		Brightness:    brightnessSvc,
		Bluetooth:     btSvc,
		Clipboard:     clipSvc,
		Power:         powerSvc,
		Ui:            uiSvc,
	})
	if err != nil {
		return err
	}
	defer func() { _ = srv.Close() }()

	x11Svc.SetEmitter(func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceX11, sig, vals...)
	})
	uiSvc.SetEmitter(func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceUi, sig, vals...)
	})

	go sysSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceSystem, sig, vals...)
	})
	go rishSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceRish, sig, vals...)
	})
	go notifSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceNotifications, sig, vals...)
	})
	go wlSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceWayland, sig, vals...)
	})
	go audioSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceAudio, sig, vals...)
	})
	go brightnessSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceBrightness, sig, vals...)
	})
	go btSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceBluetooth, sig, vals...)
	})
	go clipSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceClipboard, sig, vals...)
	})

	<-ctx.Done()
	return nil
}

func runClient(ctx context.Context, dbusAddr, sub string, args []string) error {
	c, err := bus.Dial(dbusAddr)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	switch sub {
	case "cpu":
		if len(args) > 0 && args[0] == "--polybar" {
			return runPolybarCPU(ctx, c)
		}
		return printStringCall(c.CallString(ctx, bus.IfaceSystem, "CpuSnapshot"))
	case "battery":
		return runBattery(ctx, c, len(args) > 0 && args[0] == "--polybar")
	case "sys-diag":
		if out, err := c.CallString(ctx, bus.IfaceSystem, "SysDiagSnapshot"); err == nil && out != "" {
			fmt.Println(out)
		}
		return c.Subscribe(ctx, bus.IfaceSystem, "SysDiagUpdated", printFirstArg)
	case "hide-cursor":
		if len(args) > 0 && args[0] == "stop" {
			return c.CallVoid(ctx, bus.IfaceX11, "StopHideCursor")
		}
		return c.CallVoid(ctx, bus.IfaceX11, "StartHideCursor")
	case "submenu-watch":
		return runSubmenuWatch(ctx, c, args)
	case "wl-workspaces":
		if out, err := c.CallString(ctx, bus.IfaceWayland, "Workspaces"); err == nil && out != "" {
			fmt.Println(out)
		}
		return c.Subscribe(ctx, bus.IfaceWayland, "WorkspacesUpdated", printFirstArg)
	case "wl-windows":
		if out, err := c.CallString(ctx, bus.IfaceWayland, "Windows"); err == nil && out != "" {
			fmt.Println(out)
		}
		return c.Subscribe(ctx, bus.IfaceWayland, "WindowsUpdated", printFirstArg)
	case "media-stream":
		if out, err := c.CallString(ctx, bus.IfaceRish, "MediaStatus"); err == nil && out != "" {
			fmt.Println(out)
		}
		return c.Subscribe(ctx, bus.IfaceRish, "MediaUpdated", printFirstArg)
	case "media-status":
		return printStringCall(c.CallString(ctx, bus.IfaceRish, "MediaStatus"))
	case "media-action":
		if len(args) < 1 {
			return fmt.Errorf("media-action requires an action (play-pause|next|prev)")
		}
		return c.CallVoid(ctx, bus.IfaceRish, "MediaAction", args[0])
	case "focus-status":
		return printStringCall(c.CallString(ctx, bus.IfaceRish, "FocusStatus"))
	case "focus-toggle":
		return printStringCall(c.CallString(ctx, bus.IfaceRish, "FocusToggle"))
	case "calendar":
		if len(args) >= 2 {
			startMs, err1 := strconv.ParseInt(args[0], 10, 64)
			endMs, err2 := strconv.ParseInt(args[1], 10, 64)
			if err1 != nil || err2 != nil {
				return fmt.Errorf("invalid calendar range %v", args[:2])
			}
			return printStringCall(c.CallString(ctx, bus.IfaceRish, "CalendarRange", startMs, endMs))
		}
		days := int32(7)
		if len(args) > 0 {
			if n, convErr := strconv.Atoi(args[0]); convErr == nil {
				days = int32(n)
			}
		}
		return printStringCall(c.CallString(ctx, bus.IfaceRish, "Calendar", days))
	case "android-status":
		return dispatchAndroid(ctx, c, args)
	case "wifi":
		return dispatchWifi(ctx, c, args)
	case "notifications":
		return dispatchNotifications(ctx, c, args)
	case "weather":
		return printStringCall(c.CallString(ctx, bus.IfaceWeather, "Current"))
	case "audio":
		return dispatchAudio(ctx, c, args)
	case "audio-stream":
		if out, err := c.CallString(ctx, bus.IfaceAudio, "Status"); err == nil && out != "" {
			fmt.Println(out)
		}
		return c.Subscribe(ctx, bus.IfaceAudio, "AudioUpdated", printFirstArg)
	case "brightness":
		return dispatchBrightness(ctx, c, args)
	case "bluetooth":
		return dispatchBluetooth(ctx, c, args)
	case "clipboard":
		return dispatchClipboard(ctx, c, args)
	case "power":
		return dispatchPower(ctx, c, args)
	case "ui":
		if len(args) < 1 {
			return fmt.Errorf("ui requires an action")
		}
		return c.CallVoid(ctx, bus.IfaceUi, "Trigger", args[0])
	case "ui-stream":
		return c.Subscribe(ctx, bus.IfaceUi, "UiAction", printFirstArg)
	case "stream-all":
		return runStreamAll(ctx, c)
	default:
		return fmt.Errorf("unknown subcommand %q", sub)
	}
}

func dispatchAndroid(ctx context.Context, c *bus.Client, args []string) error {
	action := "probe"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "probe":
		return printStringCall(c.CallString(ctx, bus.IfaceAndroid, "Probe"))
	case "open-shizuku":
		return c.CallVoid(ctx, bus.IfaceAndroid, "OpenShizuku")
	case "dev-settings":
		return c.CallVoid(ctx, bus.IfaceAndroid, "DevSettings")
	default:
		return fmt.Errorf("unknown android-status action %q", action)
	}
}

func dispatchWifi(ctx context.Context, c *bus.Client, args []string) error {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "status":
		return printStringCall(c.CallString(ctx, bus.IfaceWifi, "Status"))
	case "scan":
		rescan := len(args) > 1 && args[1] == "--rescan"
		return printStringCall(c.CallString(ctx, bus.IfaceWifi, "Scan", rescan))
	case "toggle":
		target := "toggle"
		if len(args) > 1 {
			target = args[1]
		}
		return c.CallVoid(ctx, bus.IfaceWifi, "Toggle", target)
	case "connect":
		if len(args) < 2 {
			return fmt.Errorf("wifi connect requires an SSID")
		}
		if len(args) >= 3 {
			return c.CallVoid(ctx, bus.IfaceWifi, "ConnectWithSecurity", args[1], args[2])
		}
		return c.CallVoid(ctx, bus.IfaceWifi, "Connect", args[1])
	case "settings":
		return c.CallVoid(ctx, bus.IfaceWifi, "OpenSettings")
	default:
		return fmt.Errorf("unknown wifi action %q", action)
	}
}

func dispatchNotifications(ctx context.Context, c *bus.Client, args []string) error {
	action := "list"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "list":
		return printStringCall(c.CallString(ctx, bus.IfaceNotifications, "List"))
	case "snooze":
		if len(args) < 2 {
			return fmt.Errorf("notifications snooze requires a key")
		}
		return c.CallVoid(ctx, bus.IfaceNotifications, "Snooze", args[1])
	case "open":
		if len(args) < 2 {
			return fmt.Errorf("notifications open requires a package name")
		}
		return c.CallVoid(ctx, bus.IfaceNotifications, "Open", args[1])
	case "dismiss-all":
		return c.CallVoid(ctx, bus.IfaceNotifications, "DismissAll")
	default:
		return fmt.Errorf("unknown notifications action %q", action)
	}
}

func dispatchAudio(ctx context.Context, c *bus.Client, args []string) error {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "status":
		return printStringCall(c.CallString(ctx, bus.IfaceAudio, "Status"))
	case "stream":
		if out, err := c.CallString(ctx, bus.IfaceAudio, "Status"); err == nil && out != "" {
			fmt.Println(out)
		}
		return c.Subscribe(ctx, bus.IfaceAudio, "AudioUpdated", printFirstArg)
	case "mute":
		return c.CallVoid(ctx, bus.IfaceAudio, "ToggleMute")
	case "set":
		if len(args) < 2 {
			return fmt.Errorf("audio set requires a percentage")
		}
		n, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("invalid volume percentage %q: %w", args[1], err)
		}
		return c.CallVoid(ctx, bus.IfaceAudio, "SetVolume", int32(n))
	case "adjust":
		if len(args) < 2 {
			return fmt.Errorf("audio adjust requires a delta")
		}
		n, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("invalid volume delta %q: %w", args[1], err)
		}
		return c.CallVoid(ctx, bus.IfaceAudio, "AdjustVolume", int32(n))
	default:
		return fmt.Errorf("unknown audio action %q", action)
	}
}

func dispatchBrightness(ctx context.Context, c *bus.Client, args []string) error {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "status":
		return printStringCall(c.CallString(ctx, bus.IfaceBrightness, "Status"))
	case "set":
		if len(args) < 2 {
			return fmt.Errorf("brightness set requires a percentage")
		}
		n, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("invalid brightness percentage %q: %w", args[1], err)
		}
		return c.CallVoid(ctx, bus.IfaceBrightness, "Set", int32(n))
	case "adjust":
		if len(args) < 2 {
			return fmt.Errorf("brightness adjust requires a delta")
		}
		n, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("invalid brightness delta %q: %w", args[1], err)
		}
		return c.CallVoid(ctx, bus.IfaceBrightness, "Adjust", int32(n))
	case "auto":
		enabled := len(args) > 1 && (args[1] == "on" || args[1] == "true" || args[1] == "1")
		return c.CallVoid(ctx, bus.IfaceBrightness, "SetAuto", enabled)
	default:
		return fmt.Errorf("unknown brightness action %q", action)
	}
}

func dispatchBluetooth(ctx context.Context, c *bus.Client, args []string) error {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "status":
		return printStringCall(c.CallString(ctx, bus.IfaceBluetooth, "Status"))
	case "connected":
		return printStringCall(c.CallString(ctx, bus.IfaceBluetooth, "ConnectedDevices"))
	case "stream":
		if out, err := c.CallString(ctx, bus.IfaceBluetooth, "Status"); err == nil && out != "" {
			fmt.Println(out)
		}
		return c.Subscribe(ctx, bus.IfaceBluetooth, "BluetoothUpdated", printFirstArg)
	case "toggle":
		target := "toggle"
		if len(args) > 1 {
			target = args[1]
		}
		return c.CallVoid(ctx, bus.IfaceBluetooth, "Toggle", target)
	case "settings":
		return c.CallVoid(ctx, bus.IfaceBluetooth, "OpenSettings")
	default:
		return fmt.Errorf("unknown bluetooth action %q", action)
	}
}

func dispatchClipboard(ctx context.Context, c *bus.Client, args []string) error {
	action := "list"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "list":
		limit := int32(50)
		if len(args) > 1 {
			if n, err := strconv.Atoi(args[1]); err == nil {
				limit = int32(n)
			}
		}
		return printStringCall(c.CallString(ctx, bus.IfaceClipboard, "List", limit))
	case "select":
		if len(args) < 2 {
			return fmt.Errorf("clipboard select requires an id")
		}
		return c.CallVoid(ctx, bus.IfaceClipboard, "Select", args[1])
	case "delete":
		if len(args) < 2 {
			return fmt.Errorf("clipboard delete requires an id")
		}
		return c.CallVoid(ctx, bus.IfaceClipboard, "Delete", args[1])
	case "clear":
		return c.CallVoid(ctx, bus.IfaceClipboard, "Clear")
	default:
		return fmt.Errorf("unknown clipboard action %q", action)
	}
}

func dispatchPower(ctx context.Context, c *bus.Client, args []string) error {
	action := "capabilities"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "capabilities":
		return printStringCall(c.CallString(ctx, bus.IfacePower, "Capabilities"))
	case "logout":
		return c.CallVoid(ctx, bus.IfacePower, "Logout")
	case "reboot":
		return c.CallVoid(ctx, bus.IfacePower, "Reboot")
	case "shutdown":
		return c.CallVoid(ctx, bus.IfacePower, "Shutdown")
	case "sleep":
		return c.CallVoid(ctx, bus.IfacePower, "Sleep")
	default:
		return fmt.Errorf("unknown power action %q", action)
	}
}

func printStringCall(out string, err error) error {
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func emitStreamLine(topic, raw string) {
	if raw == "" {
		return
	}
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		fmt.Printf("{\"topic\":%q,\"data\":%s}\n", topic, trimmed)
		return
	}
	b, err := json.Marshal(trimmed)
	if err != nil {
		return
	}
	fmt.Printf("{\"topic\":%q,\"data\":%s}\n", topic, string(b))
}

func runStreamAll(ctx context.Context, c *bus.Client) error {
	// Emit initial snapshots for all live topics on one connection.
	type snap struct {
		topic  string
		iface  string
		method string
	}
	snaps := []snap{
		{"workspaces", bus.IfaceWayland, "Workspaces"},
		{"windows", bus.IfaceWayland, "Windows"},
		{"sysdiag", bus.IfaceSystem, "SysDiagSnapshot"},
		{"audio", bus.IfaceAudio, "Status"},
		{"media", bus.IfaceRish, "MediaStatus"},
		{"bluetooth", bus.IfaceBluetooth, "Status"},
		{"brightness", bus.IfaceBrightness, "Status"},
	}
	for _, sp := range snaps {
		if out, err := c.CallString(ctx, sp.iface, sp.method); err == nil && out != "" {
			emitStreamLine(sp.topic, out)
		}
	}

	return c.SubscribeAll(ctx, func(name string, body []any) {
		if len(body) == 0 {
			return
		}
		s, ok := body[0].(string)
		if !ok || s == "" {
			return
		}
		switch name {
		case bus.IfaceUi + ".UiAction":
			emitStreamLine("ui", s)
		case bus.IfaceWayland + ".WorkspacesUpdated":
			emitStreamLine("workspaces", s)
		case bus.IfaceWayland + ".WindowsUpdated":
			emitStreamLine("windows", s)
		case bus.IfaceAudio + ".AudioUpdated":
			emitStreamLine("audio", s)
		case bus.IfaceSystem + ".SysDiagUpdated":
			emitStreamLine("sysdiag", s)
		case bus.IfaceRish + ".MediaUpdated":
			emitStreamLine("media", s)
		case bus.IfaceBluetooth + ".BluetoothUpdated":
			emitStreamLine("bluetooth", s)
		case bus.IfaceNotifications + ".NotificationsUpdated":
			emitStreamLine("notifications", s)
		case bus.IfaceBrightness + ".BrightnessUpdated":
			emitStreamLine("brightness", s)
		}
	})
}

func printFirstArg(body []any) {
	if len(body) > 0 {
		fmt.Println(body[0])
	}
}

func formatPolybarCPU(pct uint8) string {
	col := "#94e2d5"
	if pct >= 80 {
		col = "#f38ba8"
	} else if pct >= 50 {
		col = "#fab387"
	}
	return fmt.Sprintf("%%{F%s}\uf4bc%%{F-} %d%%", col, pct)
}

func runPolybarCPU(ctx context.Context, c *bus.Client) error {
	if out, err := c.CallString(ctx, bus.IfaceSystem, "SysDiagSnapshot"); err == nil && out != "" {
		var pl types.SysDiagPayload
		if json.Unmarshal([]byte(out), &pl) == nil {
			fmt.Println(formatPolybarCPU(pl.CPU))
		}
	}
	return c.Subscribe(ctx, bus.IfaceSystem, "SysDiagUpdated", func(body []any) {
		if len(body) == 0 {
			return
		}
		js, ok := body[0].(string)
		if !ok {
			return
		}
		var pl types.SysDiagPayload
		if json.Unmarshal([]byte(js), &pl) == nil {
			fmt.Println(formatPolybarCPU(pl.CPU))
		}
	})
}

func runBattery(ctx context.Context, c *bus.Client, polybar bool) error {
	out, err := c.CallString(ctx, bus.IfaceSystem, "SysDiagSnapshot")
	if err != nil {
		if polybar {
			fmt.Println("BAT --")
			return nil
		}
		return err
	}
	var pl types.SysDiagPayload
	if err := json.Unmarshal([]byte(out), &pl); err != nil {
		if polybar {
			fmt.Println("BAT --")
			return nil
		}
		return err
	}
	if !polybar {
		fmt.Println(out)
		return nil
	}
	if pl.BatPct < 0 {
		fmt.Println("BAT --")
		return nil
	}
	icon, color := "\uf244", "#f38ba8"
	switch {
	case strings.EqualFold(pl.BatStatus, "CHARGING"):
		icon, color = "\uf0e7", "#a6e3a1"
	case pl.BatPct >= 85:
		icon, color = "\uf240", "#a6e3a1"
	case pl.BatPct >= 60:
		icon, color = "\uf241", "#94e2d5"
	case pl.BatPct >= 35:
		icon, color = "\uf242", "#cdd6f4"
	case pl.BatPct >= 15:
		icon, color = "\uf243", "#fab387"
	}
	fmt.Printf("%%{F%s}%s %d%%%%{F-}\n", color, icon, pl.BatPct)
	return nil
}

func runSubmenuWatch(ctx context.Context, c *bus.Client, args []string) error {
	if err := c.CallVoid(ctx, bus.IfaceX11, "StartSubmenuWatch", args); err != nil {
		return err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = c.CallVoid(stopCtx, bus.IfaceX11, "StopSubmenuWatch")
		cancel()
	}()

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	return c.Subscribe(subCtx, bus.IfaceX11, "SubmenuClose", func(_ []any) {
		fmt.Println("CLOSE")
		cancel()
	})
}
