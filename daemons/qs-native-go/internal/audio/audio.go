package audio

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/types"
)

// Service implements org.termux.QsNative.Audio on the singular D-Bus socket.
type Service struct {
	mu       sync.RWMutex
	latest   types.AudioPayload
	hasData  bool
	pactlBin string
	emitFn   func(signal string, values ...any) error
}

// New returns an Audio service.
func New() *Service {
	p, _ := exec.LookPath("pactl")
	return &Service{pactlBin: p}
}

var rePct = regexp.MustCompile(`(\d+)%`)

func (s *Service) queryOnce(ctx context.Context) (types.AudioPayload, error) {
	if s.pactlBin == "" {
		return types.AudioPayload{}, fmt.Errorf("pactl not found")
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	vOut, err := exec.CommandContext(cctx, s.pactlBin, "get-sink-volume", "@DEFAULT_SINK@").Output()
	if err != nil {
		return types.AudioPayload{}, err
	}
	mOut, err := exec.CommandContext(cctx, s.pactlBin, "get-sink-mute", "@DEFAULT_SINK@").Output()
	if err != nil {
		return types.AudioPayload{}, err
	}

	vol := 0
	if m := rePct.FindSubmatch(vOut); len(m) == 2 {
		vol, _ = strconv.Atoi(string(m[1]))
	}
	muted := strings.Contains(string(mOut), "yes")
	pl := types.AudioPayload{
		VolumePct: vol,
		Muted:     muted,
		Sink:      "@DEFAULT_SINK@",
	}

	s.mu.Lock()
	s.latest = pl
	s.hasData = true
	s.mu.Unlock()
	return pl, nil
}

func (s *Service) refreshAndEmit(ctx context.Context) {
	pl, err := s.queryOnce(ctx)
	if err != nil || s.emitFn == nil {
		return
	}
	if b, err := json.Marshal(pl); err == nil {
		_ = s.emitFn("AudioUpdated", string(b))
	}
}

// Run watches PulseAudio sink events via a single persistent `pactl subscribe` reader.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.emitFn = emit
	if s.pactlBin == "" {
		return
	}
	s.refreshAndEmit(ctx)

	cmd := exec.CommandContext(ctx, s.pactlBin, "subscribe")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return
	}
	defer func() { _ = cmd.Wait() }()

	lines := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()

	var debounce *time.Timer
	var debounceCh <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			if debounce != nil {
				debounce.Stop()
			}
			return
		case line, ok := <-lines:
			if !ok {
				return
			}
			if strings.Contains(line, "sink") {
				if debounce == nil {
					debounce = time.NewTimer(80 * time.Millisecond)
					debounceCh = debounce.C
				} else {
					debounce.Reset(80 * time.Millisecond)
				}
			}
		case <-debounceCh:
			debounceCh = nil
			debounce = nil
			s.refreshAndEmit(ctx)
		}
	}
}

// Status is exposed as org.termux.QsNative.Audio.Status.
func (s *Service) Status() (string, *dbus.Error) {
	s.mu.RLock()
	has := s.hasData
	pl := s.latest
	s.mu.RUnlock()

	if !has {
		var err error
		pl, err = s.queryOnce(context.Background())
		if err != nil {
			return "", dbus.MakeFailedError(err)
		}
	}
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// SetVolume is exposed as org.termux.QsNative.Audio.SetVolume.
func (s *Service) SetVolume(pct int32) *dbus.Error {
	if s.pactlBin == "" {
		return dbus.MakeFailedError(fmt.Errorf("pactl not found"))
	}
	if pct < 0 {
		pct = 0
	} else if pct > 150 {
		pct = 150
	}
	if err := exec.Command(s.pactlBin, "set-sink-volume", "@DEFAULT_SINK@", fmt.Sprintf("%d%%", pct)).Run(); err != nil {
		return dbus.MakeFailedError(err)
	}
	s.refreshAndEmit(context.Background())
	return nil
}

// AdjustVolume is exposed as org.termux.QsNative.Audio.AdjustVolume.
func (s *Service) AdjustVolume(delta int32) *dbus.Error {
	if s.pactlBin == "" {
		return dbus.MakeFailedError(fmt.Errorf("pactl not found"))
	}
	if err := exec.Command(s.pactlBin, "set-sink-volume", "@DEFAULT_SINK@", fmt.Sprintf("%+d%%", delta)).Run(); err != nil {
		return dbus.MakeFailedError(err)
	}
	s.refreshAndEmit(context.Background())
	return nil
}

// ToggleMute is exposed as org.termux.QsNative.Audio.ToggleMute.
func (s *Service) ToggleMute() *dbus.Error {
	if s.pactlBin == "" {
		return dbus.MakeFailedError(fmt.Errorf("pactl not found"))
	}
	if err := exec.Command(s.pactlBin, "set-sink-mute", "@DEFAULT_SINK@", "toggle").Run(); err != nil {
		return dbus.MakeFailedError(err)
	}
	s.refreshAndEmit(context.Background())
	return nil
}
