package x11

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

// Service implements org.termux.QsNative.X11 on the singular D-Bus socket.
type Service struct {
	// TODO(exercise): Manage cancelable goroutines for hide-cursor and submenu-watch.
}

// New returns a scaffolded X11 service.
func New() *Service {
	return &Service{}
}

// TermuxX11SocketPath resolves $TMPDIR/.X11-unix/X<num> from a DISPLAY string (e.g. ":0.0").
func TermuxX11SocketPath(display string) (string, bool) {
	if !strings.HasPrefix(display, ":") {
		return "", false
	}
	num, _, _ := strings.Cut(strings.TrimPrefix(display, ":"), ".")
	if num == "" {
		return "", false
	}
	if _, err := strconv.Atoi(num); err != nil {
		return "", false
	}
	tmp := os.Getenv("TMPDIR")
	if tmp == "" {
		tmp = "/data/data/com.termux/files/usr/tmp"
	}
	return filepath.Join(tmp, ".X11-unix", "X"+num), true
}

// StartHideCursor is exposed as org.termux.QsNative.X11.StartHideCursor.
func (s *Service) StartHideCursor() *dbus.Error {
	// TODO(exercise): Connect to TermuxX11SocketPath (e.g. via github.com/jezek/xgb)
	// and port XFixesHideCursor / XFixesShowCursor idle logic from daemons/native/qs_native.c.
	return bus.NotImplemented("X11.StartHideCursor")
}

// StopHideCursor is exposed as org.termux.QsNative.X11.StopHideCursor.
func (s *Service) StopHideCursor() *dbus.Error {
	// TODO(exercise): Cancel running hide-cursor watcher goroutine.
	return bus.NotImplemented("X11.StopHideCursor")
}

// StartSubmenuWatch is exposed as org.termux.QsNative.X11.StartSubmenuWatch.
func (s *Service) StartSubmenuWatch(args []string) *dbus.Error {
	_ = args
	// TODO(exercise): Subscribe to XI_RawButtonPress via XInput2 and emit X11.SubmenuClose
	// signal on D-Bus when taps land outside the active popup/dock.
	return bus.NotImplemented("X11.StartSubmenuWatch")
}

// StopSubmenuWatch is exposed as org.termux.QsNative.X11.StopSubmenuWatch.
func (s *Service) StopSubmenuWatch() *dbus.Error {
	// TODO(exercise): Cancel running submenu-watch goroutine.
	return bus.NotImplemented("X11.StopSubmenuWatch")
}
