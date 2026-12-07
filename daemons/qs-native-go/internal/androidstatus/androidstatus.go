package androidstatus

import (
	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
)

// Service implements org.termux.QsNative.Android on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
}

// New returns a scaffolded Android status service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

// Probe is exposed as org.termux.QsNative.Android.Probe.
func (s *Service) Probe() (string, *dbus.Error) {
	// TODO(exercise): Port parallel Termux:API + Shizuku/adbd probe from
	// daemons/qs-native-rs/src/android_status.rs, routing Shizuku checks over s.rishPipe
	// when available and returning types.AndroidStatusPayload JSON.
	return "", bus.NotImplemented("Android.Probe")
}

// OpenShizuku is exposed as org.termux.QsNative.Android.OpenShizuku.
func (s *Service) OpenShizuku() *dbus.Error {
	// TODO(exercise): Launch Shizuku app via am start / termux-open.
	return bus.NotImplemented("Android.OpenShizuku")
}

// DevSettings is exposed as org.termux.QsNative.Android.DevSettings.
func (s *Service) DevSettings() *dbus.Error {
	// TODO(exercise): Open Android Developer Options via am start.
	return bus.NotImplemented("Android.DevSettings")
}
