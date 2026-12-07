package notifications

import (
	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
)

// Service implements org.termux.QsNative.Notifications on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
}

// New returns a scaffolded Notifications service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

// List is exposed as org.termux.QsNative.Notifications.List.
func (s *Service) List() (string, *dbus.Error) {
	// TODO(exercise): Port termux-notification-list + rish dumpsys fallback from
	// daemons/qs-native-rs/src/notifications.rs and return types.NotificationsPayload JSON.
	return "", bus.NotImplemented("Notifications.List")
}

// Snooze is exposed as org.termux.QsNative.Notifications.Snooze.
func (s *Service) Snooze(key string) *dbus.Error {
	_ = key
	// TODO(exercise): Port notification snooze/dismiss via s.rishPipe.
	return bus.NotImplemented("Notifications.Snooze")
}

// Open is exposed as org.termux.QsNative.Notifications.Open.
func (s *Service) Open(pkg string) *dbus.Error {
	_ = pkg
	// TODO(exercise): Launch app package via monkey / am start.
	return bus.NotImplemented("Notifications.Open")
}
