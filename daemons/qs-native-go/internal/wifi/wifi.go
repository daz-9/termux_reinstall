package wifi

import (
	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
)

// Service implements org.termux.QsNative.Wifi on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
}

// New returns a scaffolded Wi-Fi service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

// Status is exposed as org.termux.QsNative.Wifi.Status.
func (s *Service) Status() (string, *dbus.Error) {
	// TODO(exercise): Port from daemons/qs-native-rs/src/wifi.rs and return
	// types.WifiStatusPayload JSON.
	return "", bus.NotImplemented("Wifi.Status")
}

// Scan is exposed as org.termux.QsNative.Wifi.Scan.
func (s *Service) Scan(rescan bool) (string, *dbus.Error) {
	_ = rescan
	// TODO(exercise): Port rish + termux-wifi-scaninfo fallback from
	// daemons/qs-native-rs/src/wifi.rs and return types.WifiScanPayload JSON.
	return "", bus.NotImplemented("Wifi.Scan")
}

// Toggle is exposed as org.termux.QsNative.Wifi.Toggle ("on" | "off" | "toggle").
func (s *Service) Toggle(target string) *dbus.Error {
	_ = target
	// TODO(exercise): Port Wi-Fi enable/disable via s.rishPipe.
	return bus.NotImplemented("Wifi.Toggle")
}

// Connect is exposed as org.termux.QsNative.Wifi.Connect.
func (s *Service) Connect(ssid string) *dbus.Error {
	_ = ssid
	// TODO(exercise): Port open/saved network connect from daemons/qs-native-rs/src/wifi.rs.
	return bus.NotImplemented("Wifi.Connect")
}

// OpenSettings is exposed as org.termux.QsNative.Wifi.OpenSettings.
func (s *Service) OpenSettings() *dbus.Error {
	// TODO(exercise): Launch Android Wi-Fi settings activity.
	return bus.NotImplemented("Wifi.OpenSettings")
}
