package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/termux-reinstall/qs-native-go/internal/androidstatus"
	"github.com/termux-reinstall/qs-native-go/internal/audio"
	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/notifications"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/sysdiag"
	"github.com/termux-reinstall/qs-native-go/internal/weather"
	"github.com/termux-reinstall/qs-native-go/internal/wifi"
	"github.com/termux-reinstall/qs-native-go/internal/wlworkspaces"
	"github.com/termux-reinstall/qs-native-go/internal/x11"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: qs-native-go [--dbus-addr ADDR] <daemon|cpu|sys-diag|hide-cursor|submenu-watch|wl-workspaces|media-stream|media-status|focus-status|focus-toggle|calendar|android-status|wifi|notifications|weather|audio-stream>")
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

func runDaemon(ctx context.Context, dbusAddr string) error {
	sysSvc := sysdiag.New()
	rishSvc := rish.New()
	androidSvc := androidstatus.New(rishSvc.Pipe())
	wifiSvc := wifi.New(rishSvc.Pipe())
	notifSvc := notifications.New(rishSvc.Pipe())
	weatherSvc := weather.New()
	wlSvc := wlworkspaces.New()
	x11Svc := x11.New()
	audioSvc := audio.New()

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
	})
	if err != nil {
		return err
	}
	defer func() { _ = srv.Close() }()

	go sysSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceSystem, sig, vals...)
	})
	go rishSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceRish, sig, vals...)
	})
	go wlSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceWayland, sig, vals...)
	})
	go audioSvc.Run(ctx, func(sig string, vals ...any) error {
		return srv.Emit(bus.IfaceAudio, sig, vals...)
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
		return printStringCall(c.CallString(ctx, bus.IfaceSystem, "CpuSnapshot"))
	case "sys-diag":
		return c.Subscribe(ctx, bus.IfaceSystem, "SysDiagUpdated", printFirstArg)
	case "hide-cursor":
		return c.CallVoid(ctx, bus.IfaceX11, "StartHideCursor")
	case "submenu-watch":
		return c.CallVoid(ctx, bus.IfaceX11, "StartSubmenuWatch", args)
	case "wl-workspaces":
		return c.Subscribe(ctx, bus.IfaceWayland, "WorkspacesUpdated", printFirstArg)
	case "media-stream":
		return c.Subscribe(ctx, bus.IfaceRish, "MediaUpdated", printFirstArg)
	case "media-status":
		return printStringCall(c.CallString(ctx, bus.IfaceRish, "MediaStatus"))
	case "focus-status":
		return printStringCall(c.CallString(ctx, bus.IfaceRish, "FocusStatus"))
	case "focus-toggle":
		return printStringCall(c.CallString(ctx, bus.IfaceRish, "FocusToggle"))
	case "calendar":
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
	case "audio-stream":
		return c.Subscribe(ctx, bus.IfaceAudio, "AudioUpdated", printFirstArg)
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
	default:
		return fmt.Errorf("unknown notifications action %q", action)
	}
}

func printStringCall(out string, err error) error {
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func printFirstArg(body []any) {
	if len(body) > 0 {
		fmt.Println(body[0])
	}
}
