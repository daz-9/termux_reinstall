package ui

import (
	"fmt"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

var allowedActions = map[string]struct{}{
	"toggle-quicksettings": {},
	"toggle-widgets":       {},
	"toggle-notifications": {},
	"close-all":            {},
}

// Service implements org.termux.QsNative.Ui on the singular D-Bus socket.
type Service struct {
	mu     sync.Mutex
	emitFn bus.EmitFunc
}

// New returns a Ui action relay service.
func New() *Service {
	return &Service{}
}

// SetEmitter configures the D-Bus signal emitter used by Trigger.
func (s *Service) SetEmitter(emit bus.EmitFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitFn = emit
}

// Trigger is exposed as org.termux.QsNative.Ui.Trigger and broadcasts UiAction(action).
func (s *Service) Trigger(action string) *dbus.Error {
	act := strings.ToLower(strings.TrimSpace(action))
	if _, ok := allowedActions[act]; !ok {
		return dbus.MakeFailedError(fmt.Errorf("unknown ui action %q", action))
	}
	s.mu.Lock()
	emit := s.emitFn
	s.mu.Unlock()
	if emit != nil {
		if err := emit("UiAction", act); err != nil {
			return dbus.MakeFailedError(err)
		}
	}
	return nil
}
