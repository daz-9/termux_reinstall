package brightness

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

// Service implements org.termux.QsNative.Brightness on the singular D-Bus socket.
type Service struct {
	rishPipe *rish.Pipe
	emitFn   func(signal string, values ...any) error
}

// New returns a Brightness service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

func (s *Service) query() types.BrightnessPayload {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	rawOut, err := s.rishPipe.Exec(ctx, "settings get system screen_brightness")
	if err != nil {
		return types.BrightnessPayload{OK: false, Max: 255}
	}
	rawVal, err := strconv.Atoi(strings.TrimSpace(rawOut))
	if err != nil {
		return types.BrightnessPayload{OK: false, Max: 255}
	}

	modeOut, _ := s.rishPipe.Exec(ctx, "settings get system screen_brightness_mode")
	autoMode := strings.TrimSpace(modeOut) == "1"

	pct := int(math.Round(float64(rawVal) * 100.0 / 255.0))
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	return types.BrightnessPayload{
		OK:   true,
		Pct:  pct,
		Raw:  rawVal,
		Max:  255,
		Auto: autoMode,
	}
}

func (s *Service) emitNow() {
	if s.emitFn == nil {
		return
	}
	pl := s.query()
	if b, err := json.Marshal(pl); err == nil {
		_ = s.emitFn("BrightnessUpdated", string(b))
	}
}

// Run emits initial brightness if available and waits for context cancellation.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.emitFn = emit
	<-ctx.Done()
}

// Status is exposed as org.termux.QsNative.Brightness.Status.
func (s *Service) Status() (string, *dbus.Error) {
	pl := s.query()
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// Set is exposed as org.termux.QsNative.Brightness.Set.
func (s *Service) Set(pct int32) *dbus.Error {
	if pct < 1 {
		pct = 1
	} else if pct > 100 {
		pct = 100
	}
	raw := int(math.Round(float64(pct) * 255.0 / 100.0))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, fmt.Sprintf("settings put system screen_brightness %d", raw)); err != nil {
		return dbus.MakeFailedError(err)
	}
	s.emitNow()
	return nil
}

// Adjust is exposed as org.termux.QsNative.Brightness.Adjust.
func (s *Service) Adjust(delta int32) *dbus.Error {
	cur := s.query()
	if !cur.OK {
		return dbus.MakeFailedError(fmt.Errorf("brightness unavailable"))
	}
	return s.Set(int32(cur.Pct) + delta)
}

// SetAuto is exposed as org.termux.QsNative.Brightness.SetAuto.
func (s *Service) SetAuto(enabled bool) *dbus.Error {
	mode := 0
	if enabled {
		mode = 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, fmt.Sprintf("settings put system screen_brightness_mode %d", mode)); err != nil {
		return dbus.MakeFailedError(err)
	}
	s.emitNow()
	return nil
}
