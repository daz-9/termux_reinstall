package sysdiag

import (
	"context"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/procstats"
)

// Service implements org.termux.QsNative.System on the singular D-Bus socket.
type Service struct {
	// TODO(exercise): Store latest types.SysDiagPayload protected by sync.RWMutex
	// so CpuSnapshot and SysDiagSnapshot return immediately without spawning.
}

// New returns a scaffolded System service.
func New() *Service {
	return &Service{}
}

// Run starts the background 2s CPU/RAM + 12s battery/wifi polling loop and emits
// SysDiagUpdated(json string) signals over D-Bus.
//
// TODO(exercise): Port from daemons/native/qs_native.c (sys-diag) and
// daemons/qs-native-rs/src/sys_diag.rs.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	_ = ctx
	_ = emit
}

// CpuSnapshot is exposed as org.termux.QsNative.System.CpuSnapshot.
func (s *Service) CpuSnapshot() (string, *dbus.Error) {
	return procstats.CpuSnapshot()
}

// SysDiagSnapshot is exposed as org.termux.QsNative.System.SysDiagSnapshot.
func (s *Service) SysDiagSnapshot() (string, *dbus.Error) {
	// TODO(exercise): Marshal latest types.SysDiagPayload to JSON.
	return "", bus.NotImplemented("System.SysDiagSnapshot")
}
