package bluetooth

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

// Service implements org.termux.QsNative.Bluetooth on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
	emitFn   func(signal string, values ...any) error
}

// New returns a Bluetooth service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

func (s *Service) query() types.BluetoothStatusPayload {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	raw, err := s.rishPipe.Exec(ctx, "dumpsys bluetooth_manager | head -n 45")
	if err != nil {
		return types.BluetoothStatusPayload{OK: false, Devices: []types.BluetoothDevice{}}
	}

	enabled := strings.Contains(raw, "enabled: true") || strings.Contains(raw, "state: ON")
	connected := strings.Contains(raw, "ConnectionState: CONNECTED") || strings.Contains(raw, "mActiveDevice:")
	return types.BluetoothStatusPayload{
		OK:        true,
		Enabled:   enabled,
		Connected: connected,
		Devices:   []types.BluetoothDevice{},
	}
}

// Run keeps the service lifecycle bound to ctx.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.emitFn = emit
	<-ctx.Done()
}

// Status is exposed as org.termux.QsNative.Bluetooth.Status.
func (s *Service) Status() (string, *dbus.Error) {
	pl := s.query()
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
		enable = !s.query().Enabled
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
	if s.emitFn != nil {
		if b, err := json.Marshal(s.query()); err == nil {
			_ = s.emitFn("BluetoothUpdated", string(b))
		}
	}
	return nil
}

// OpenSettings is exposed as org.termux.QsNative.Bluetooth.OpenSettings.
func (s *Service) OpenSettings() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, "am start -a android.settings.BLUETOOTH_SETTINGS"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}
