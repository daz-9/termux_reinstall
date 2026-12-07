package audio

import (
	"context"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

// Service implements org.termux.QsNative.Audio on the singular D-Bus socket
// (covers AGENT_PERF_BACKLOG B2: event-driven PulseAudio watcher without extra pactl forks).
type Service struct {
	// TODO(exercise): Cache latest types.AudioPayload.
}

// New returns a scaffolded Audio service.
func New() *Service {
	return &Service{}
}

// Run watches PulseAudio sink events (via PulseAudio native protocol or a single
// persistent `pactl subscribe` reader) and emits AudioUpdated(json string) signals.
//
// TODO(exercise): Implement event-driven PulseAudio monitoring.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	_ = ctx
	_ = emit
}

// Status is exposed as org.termux.QsNative.Audio.Status.
func (s *Service) Status() (string, *dbus.Error) {
	// TODO(exercise): Return latest types.AudioPayload JSON.
	return "", bus.NotImplemented("Audio.Status")
}
