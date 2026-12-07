package power

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

// Service implements org.termux.QsNative.Power on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
}

// New returns a Power service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

// Capabilities is exposed as org.termux.QsNative.Power.Capabilities.
func (s *Service) Capabilities() (string, *dbus.Error) {
	_, swayErr := exec.LookPath("swaymsg")
	_, rishErr := exec.LookPath("rish")
	hasSway := swayErr == nil && (os.Getenv("SWAYSOCK") != "" || os.Getenv("I3SOCK") != "")
	hasRish := rishErr == nil
	pl := types.PowerCapabilitiesPayload{
		CanLogout:   hasSway,
		CanSleep:    hasRish,
		CanReboot:   hasRish,
		CanShutdown: hasRish,
	}
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// Logout is exposed as org.termux.QsNative.Power.Logout.
func (s *Service) Logout() *dbus.Error {
	if home, err := os.UserHomeDir(); err == nil {
		quitScript := filepath.Join(home, ".config", "quickshell", "quit-wayland.sh")
		if info, err := os.Stat(quitScript); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			cmd := exec.Command("sh", "-c", "nohup \"$1\" >/dev/null 2>&1 &", "sh", quitScript)
			if err := cmd.Start(); err != nil {
				return dbus.MakeFailedError(err)
			}
			go func() { _ = cmd.Wait() }()
			return nil
		}
	}
	if err := exec.Command("swaymsg", "exit").Run(); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// Reboot is exposed as org.termux.QsNative.Power.Reboot.
func (s *Service) Reboot() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, "svc power reboot"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// Shutdown is exposed as org.termux.QsNative.Power.Shutdown.
func (s *Service) Shutdown() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, "svc power shutdown"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// Sleep is exposed as org.termux.QsNative.Power.Sleep.
func (s *Service) Sleep() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, "input keyevent KEYCODE_SLEEP"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}
