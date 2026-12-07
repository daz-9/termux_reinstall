package rish

import (
	"context"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

// Pipe represents the single persistent Shizuku `rish` (/system/bin/app_process)
// child process shared across the entire daemon (resolves AGENT_PERF_BACKLOG B1).
type Pipe struct {
	// TODO(exercise): Hold exec.Cmd, stdin pipe, stdout scanner, and a request channel
	// so concurrent D-Bus callers serialize cleanly without spawning per-call JVMs.
}

// Service implements org.termux.QsNative.Rish on the singular D-Bus socket.
type Service struct {
	pipe *Pipe
}

// New returns a scaffolded Rish service.
func New() *Service {
	return &Service{pipe: &Pipe{}}
}

// Pipe returns the shared persistent rish pipe for other services.
func (s *Service) Pipe() *Pipe {
	return s.pipe
}

// Run supervises the persistent `rish` child process, polls/streams media & focus
// state, and emits MediaUpdated(json string) signals on changes.
//
// TODO(exercise): Port persistent RishPipe from daemons/native/qs_native.c and
// parsing helpers from daemons/qs-native-rs/src/rish.rs.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	_ = ctx
	_ = emit
}

// Exec runs a shell command through the persistent rish pipe with a timeout.
// Other packages (androidstatus, wifi, notifications) can call this to avoid
// one-shot `rish` JVM startup (~750-900ms -> <5ms).
//
// TODO(exercise): Send command + sentinel over s.pipe and return stdout.
func (p *Pipe) Exec(ctx context.Context, cmd string) (string, error) {
	_ = ctx
	_ = cmd
	return "", bus.NotImplemented("rish.Pipe.Exec")
}

// MediaStatus is exposed as org.termux.QsNative.Rish.MediaStatus.
func (s *Service) MediaStatus() (string, *dbus.Error) {
	// TODO(exercise): Query dumpsys media_session via s.pipe and return types.MediaPayload JSON.
	return "", bus.NotImplemented("Rish.MediaStatus")
}

// MediaAction is exposed as org.termux.QsNative.Rish.MediaAction (play-pause, next, prev).
func (s *Service) MediaAction(action string) *dbus.Error {
	_ = action
	// TODO(exercise): Dispatch media keyevent via s.pipe.
	return bus.NotImplemented("Rish.MediaAction")
}

// FocusStatus is exposed as org.termux.QsNative.Rish.FocusStatus.
func (s *Service) FocusStatus() (string, *dbus.Error) {
	// TODO(exercise): Query zen_mode / DND state via s.pipe and return types.FocusPayload JSON.
	return "", bus.NotImplemented("Rish.FocusStatus")
}

// FocusToggle is exposed as org.termux.QsNative.Rish.FocusToggle.
func (s *Service) FocusToggle() (string, *dbus.Error) {
	// TODO(exercise): Toggle DND via s.pipe and return updated types.FocusPayload JSON.
	return "", bus.NotImplemented("Rish.FocusToggle")
}

// Calendar is exposed as org.termux.QsNative.Rish.Calendar.
func (s *Service) Calendar(days int32) (string, *dbus.Error) {
	_ = days
	// TODO(exercise): Query content://com.android.calendar/instances/when/... via s.pipe
	// and return types.CalendarPayload JSON.
	return "", bus.NotImplemented("Rish.Calendar")
}
