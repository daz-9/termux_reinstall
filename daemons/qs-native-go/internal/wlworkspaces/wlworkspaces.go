package wlworkspaces

import (
	"context"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

// Service implements org.termux.QsNative.Wayland on the singular D-Bus socket.
type Service struct {
	// TODO(exercise): Hold latest types.WorkspacesPayload and an activation channel
	// to send ext_workspace_handle_v1.activate + commit over the Wayland Unix socket.
}

// New returns a scaffolded Wayland workspaces service.
func New() *Service {
	return &Service{}
}

// Run connects to $XDG_RUNTIME_DIR/$WAYLAND_DISPLAY over net.Dial("unix", ...),
// binds ext_workspace_manager_v1, and emits WorkspacesUpdated(json string) signals.
//
// TODO(exercise): Port Wayland wire protocol loop from daemons/native/qs_native.c
// (wl-workspaces).
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	_ = ctx
	_ = emit
}

// Workspaces is exposed as org.termux.QsNative.Wayland.Workspaces.
func (s *Service) Workspaces() (string, *dbus.Error) {
	// TODO(exercise): Return cached types.WorkspacesPayload JSON.
	return "", bus.NotImplemented("Wayland.Workspaces")
}

// ActivateWorkspace is exposed as org.termux.QsNative.Wayland.ActivateWorkspace.
func (s *Service) ActivateWorkspace(id string) *dbus.Error {
	_ = id
	// TODO(exercise): Send ext_workspace_handle_v1.activate + ext_workspace_manager_v1.commit.
	return bus.NotImplemented("Wayland.ActivateWorkspace")
}
