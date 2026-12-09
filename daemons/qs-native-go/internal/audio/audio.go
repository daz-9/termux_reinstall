package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

const (
	dumpsysAudioCmd = `/system/bin/dumpsys audio 2>/dev/null | awk '/^- STREAM_MUSIC:/{f=1;next} /^- STREAM_/{if(f)exit} f{print}'`
	defaultMaxIdx   = 15
	defaultUnmute   = 35
)

// Service implements org.termux.QsNative.Audio on the singular D-Bus socket,
// backed by Android's STREAM_MUSIC (media) volume via the shared rish pipe.
type Service struct {
	mu             sync.RWMutex
	rishPipe       *rish.Pipe
	latest         types.AudioPayload
	hasData        bool
	maxIdx         int
	hasFine        bool
	lastFine       int
	lastNonZeroPct int
	lastQueryAt    time.Time
	lastSetAt      time.Time
	emitFn         func(signal string, values ...any) error
}

// New returns an Android-backed Audio service.
func New(pipe *rish.Pipe) *Service {
	return &Service{
		rishPipe:       pipe,
		maxIdx:         defaultMaxIdx,
		lastFine:       -1,
		lastNonZeroPct: defaultUnmute,
	}
}

type parsedAudio struct {
	VolumePct int
	Muted     bool
	Sink      string
	MaxIdx    int
	HasFine   bool
	FineVal   int
}

var (
	reDeviceEntry = regexp.MustCompile(`([A-Za-z0-9_]+)\(([0-9a-fA-F]+)\)`)
	reCurrentItem = regexp.MustCompile(`([0-9a-fA-F]+)\s+\(([^)]+)\):\s*(\d+)(?:\\(\d+))?`)
	reFineOut     = regexp.MustCompile(`fine volume is\s+(\d+)`)
	reCoarseOut   = regexp.MustCompile(`volume is\s+(\d+)\s+in range\s+\[(\d+)\.\.(\d+)\]`)
)

// ParseDumpsysAudio parses the `- STREAM_MUSIC:` section of `dumpsys audio`.
func ParseDumpsysAudio(raw string) (parsedAudio, bool) {
	out := parsedAudio{
		MaxIdx:  defaultMaxIdx,
		Sink:    "android",
		FineVal: -1,
	}

	var (
		explicitMuted bool
		hasStreamVol  bool
		streamVol     int
		activeHex     string
		activeName    string
		currentLine   string
		sawField      bool
	)

	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "Muted:"):
			sawField = true
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "Muted:"))
			explicitMuted = strings.EqualFold(val, "true")
		case strings.HasPrefix(trimmed, "Max:"):
			sawField = true
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(trimmed, "Max:"))); err == nil && n > 0 {
				out.MaxIdx = n
			}
		case strings.HasPrefix(trimmed, "streamVolume:"):
			sawField = true
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(trimmed, "streamVolume:"))); err == nil && n >= 0 {
				streamVol = n
				hasStreamVol = true
			}
		case strings.HasPrefix(trimmed, "Devices:"):
			sawField = true
			devSpec := strings.TrimSpace(strings.TrimPrefix(trimmed, "Devices:"))
			if m := reDeviceEntry.FindStringSubmatch(devSpec); len(m) == 3 {
				activeName = m[1]
				activeHex = strings.ToLower(m[2])
				out.Sink = activeName
			} else if devSpec != "" {
				out.Sink = strings.Fields(devSpec)[0]
			}
		case strings.HasPrefix(trimmed, "Current:"):
			sawField = true
			currentLine = strings.TrimSpace(strings.TrimPrefix(trimmed, "Current:"))
		}
	}

	if !sawField {
		return parsedAudio{}, false
	}

	matchedCurrent := false
	if currentLine != "" {
		matches := reCurrentItem.FindAllStringSubmatch(currentLine, -1)
		for _, m := range matches {
			hexID := strings.ToLower(m[1])
			devName := m[2]
			if (activeHex != "" && hexID == activeHex) || (activeName != "" && devName == activeName) {
				coarse, _ := strconv.Atoi(m[3])
				if m[4] != "" {
					fine, _ := strconv.Atoi(m[4])
					fineMax := out.MaxIdx * 10
					out.HasFine = true
					out.FineVal = fine
					out.VolumePct = clampPct(int(math.Round(float64(fine) * 100.0 / float64(fineMax))))
				} else {
					out.VolumePct = clampPct(int(math.Round(float64(coarse) * 100.0 / float64(out.MaxIdx))))
				}
				matchedCurrent = true
				break
			}
		}
		// Even if active device wasn't listed, detect Samsung fine-volume capability from any entry.
		if !out.HasFine {
			for _, m := range matches {
				if m[4] != "" {
					out.HasFine = true
					break
				}
			}
		}
	}

	if !matchedCurrent && hasStreamVol {
		out.VolumePct = clampPct(int(math.Round(float64(streamVol) * 100.0 / float64(out.MaxIdx))))
	}

	out.Muted = explicitMuted || out.VolumePct == 0
	return out, true
}

func clampPct(pct int) int {
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func (s *Service) queryOnce(ctx context.Context) (types.AudioPayload, error) {
	if s.rishPipe == nil {
		return types.AudioPayload{}, fmt.Errorf("rish pipe unavailable")
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var parsed parsedAudio
	var ok bool

	if raw, err := s.rishPipe.Exec(cctx, dumpsysAudioCmd); err == nil {
		parsed, ok = ParseDumpsysAudio(raw)
	}

	// Fallback to `cmd media_session volume` if dumpsys audio didn't return STREAM_MUSIC.
	if !ok {
		if fineOut, err := s.rishPipe.Exec(cctx, "cmd media_session volume --stream 3 --getfine"); err == nil {
			if m := reFineOut.FindStringSubmatch(fineOut); len(m) == 2 {
				fine, _ := strconv.Atoi(m[1])
				parsed = parsedAudio{
					VolumePct: clampPct(int(math.Round(float64(fine) * 100.0 / float64(defaultMaxIdx*10)))),
					Muted:     fine == 0,
					Sink:      "android",
					MaxIdx:    defaultMaxIdx,
					HasFine:   true,
				}
				ok = true
			}
		}
	}
	if !ok {
		coarseOut, err := s.rishPipe.Exec(cctx, "cmd media_session volume --stream 3 --get")
		if err != nil {
			return types.AudioPayload{}, err
		}
		m := reCoarseOut.FindStringSubmatch(coarseOut)
		if len(m) != 4 {
			return types.AudioPayload{}, fmt.Errorf("unexpected media_session volume output")
		}
		cur, _ := strconv.Atoi(m[1])
		maxIdx, _ := strconv.Atoi(m[3])
		if maxIdx <= 0 {
			maxIdx = defaultMaxIdx
		}
		parsed = parsedAudio{
			VolumePct: clampPct(int(math.Round(float64(cur) * 100.0 / float64(maxIdx)))),
			Muted:     cur == 0,
			Sink:      "android",
			MaxIdx:    maxIdx,
			HasFine:   false,
		}
	}

	pl := types.AudioPayload{
		VolumePct: parsed.VolumePct,
		Muted:     parsed.Muted,
		Sink:      parsed.Sink,
	}

	s.mu.Lock()
	s.latest = pl
	s.hasData = true
	s.maxIdx = parsed.MaxIdx
	s.hasFine = parsed.HasFine
	if parsed.FineVal >= 0 {
		s.lastFine = parsed.FineVal
	}
	s.lastQueryAt = time.Now()
	if pl.VolumePct > 0 {
		s.lastNonZeroPct = pl.VolumePct
	}
	s.mu.Unlock()

	return pl, nil
}

func (s *Service) emitPayload(pl types.AudioPayload) {
	if s.emitFn == nil {
		return
	}
	if b, err := json.Marshal(pl); err == nil {
		_ = s.emitFn("AudioUpdated", string(b))
	}
}

func (s *Service) refreshAndEmit(ctx context.Context, forceEmit bool) {
	s.mu.RLock()
	prev := s.latest
	had := s.hasData
	s.mu.RUnlock()

	pl, err := s.queryOnce(ctx)
	if err != nil {
		return
	}
	if forceEmit || !had || pl != prev {
		s.emitPayload(pl)
	}
}

// Run polls Android's STREAM_MUSIC volume via the persistent rish pipe and
// emits AudioUpdated whenever volume, mute state, or output sink changes.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.emitFn = emit
	s.refreshAndEmit(ctx, true)

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			recentlySet := time.Since(s.lastSetAt) < 1500*time.Millisecond
			has := s.hasData
			hasFine := s.hasFine
			lastFine := s.lastFine
			s.mu.RUnlock()
			if recentlySet {
				continue
			}
			// Fast path: use ~51ms --getfine instead of ~92ms dumpsys audio when fine volume is unchanged.
			if has && hasFine && lastFine >= 0 && s.rishPipe != nil {
				qctx, cancel := context.WithTimeout(ctx, 4*time.Second)
				fineOut, err := s.rishPipe.ExecBg(qctx, "cmd media_session volume --stream 3 --getfine")
				cancel()
				if err == nil {
					if m := reFineOut.FindStringSubmatch(fineOut); len(m) == 2 {
						if curFine, perr := strconv.Atoi(m[1]); perr == nil && curFine == lastFine {
							continue
						}
					}
				}
			}
			s.refreshAndEmit(ctx, false)
		}
	}
}

// Status is exposed as org.termux.QsNative.Audio.Status.
func (s *Service) Status() (string, *dbus.Error) {
	s.mu.RLock()
	has := s.hasData
	pl := s.latest
	age := time.Since(s.lastQueryAt)
	s.mu.RUnlock()

	if !has || age > 2*time.Second {
		if fresh, err := s.queryOnce(context.Background()); err == nil {
			pl = fresh
		} else if !has {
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
	if s.rishPipe == nil {
		return dbus.MakeFailedError(fmt.Errorf("rish pipe unavailable"))
	}
	clamped := clampPct(int(pct))

	s.mu.RLock()
	has := s.hasData
	hasFine := s.hasFine
	maxIdx := s.maxIdx
	s.mu.RUnlock()

	if !has {
		_, _ = s.queryOnce(context.Background())
		s.mu.RLock()
		hasFine = s.hasFine
		maxIdx = s.maxIdx
		s.mu.RUnlock()
	}
	if maxIdx <= 0 {
		maxIdx = defaultMaxIdx
	}

	if clamped > 0 {
		s.mu.Lock()
		s.lastNonZeroPct = clamped
		s.mu.Unlock()
	}

	var cmd string
	newFine := -1
	if hasFine {
		fine := int(math.Round(float64(clamped) * float64(maxIdx*10) / 100.0))
		newFine = fine
		cmd = fmt.Sprintf("cmd media_session volume --stream 3 --setfine %d", fine)
	} else {
		idx := int(math.Round(float64(clamped) * float64(maxIdx) / 100.0))
		cmd = fmt.Sprintf("cmd media_session volume --stream 3 --set %d", idx)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := s.rishPipe.Exec(ctx, cmd); err != nil {
		return dbus.MakeFailedError(err)
	}

	s.mu.Lock()
	s.latest.VolumePct = clamped
	s.latest.Muted = clamped == 0
	if newFine >= 0 {
		s.lastFine = newFine
	}
	if s.latest.Sink == "" {
		s.latest.Sink = "android"
	}
	s.hasData = true
	s.lastQueryAt = time.Now()
	s.lastSetAt = time.Now()
	pl := s.latest
	s.mu.Unlock()

	s.emitPayload(pl)
	return nil
}

// AdjustVolume is exposed as org.termux.QsNative.Audio.AdjustVolume.
func (s *Service) AdjustVolume(delta int32) *dbus.Error {
	s.mu.RLock()
	has := s.hasData
	cur := s.latest
	age := time.Since(s.lastQueryAt)
	s.mu.RUnlock()

	if !has || age > 1500*time.Millisecond {
		if fresh, err := s.queryOnce(context.Background()); err == nil {
			cur = fresh
		}
	}

	target := clampPct(cur.VolumePct + int(delta))
	return s.SetVolume(int32(target))
}

// ToggleMute is exposed as org.termux.QsNative.Audio.ToggleMute.
func (s *Service) ToggleMute() *dbus.Error {
	cur, err := s.queryOnce(context.Background())
	if err != nil {
		s.mu.RLock()
		cur = s.latest
		s.mu.RUnlock()
	}

	if cur.Muted || cur.VolumePct == 0 {
		s.mu.RLock()
		restore := s.lastNonZeroPct
		s.mu.RUnlock()
		if restore <= 0 {
			restore = defaultUnmute
		}
		return s.SetVolume(int32(restore))
	}

	s.mu.Lock()
	s.lastNonZeroPct = cur.VolumePct
	s.mu.Unlock()
	return s.SetVolume(0)
}
