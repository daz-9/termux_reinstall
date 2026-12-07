package x11

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

type rectI struct {
	x, y, w, h int
}

func pointIn(px, py int, r rectI) bool {
	return r.w > 0 && r.h > 0 && px >= r.x && px < r.x+r.w && py >= r.y && py < r.y+r.h
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func matchesRect(a, r rectI, tol int) bool {
	return r.w > 0 && r.h > 0 &&
		absInt(a.x-r.x) <= tol && absInt(a.y-r.y) <= tol &&
		absInt(a.w-r.w) <= tol && absInt(a.h-r.h) <= tol
}

// Service implements org.termux.QsNative.X11 on the singular D-Bus socket.
type Service struct {
	mu          sync.Mutex
	emitFn      bus.EmitFunc
	hideCancel  context.CancelFunc
	watchCancel context.CancelFunc
}

// New returns an X11 service.
func New() *Service {
	return &Service{}
}

// SetEmitter configures the D-Bus signal emitter for X11 events (SubmenuClose).
func (s *Service) SetEmitter(emit bus.EmitFunc) {
	s.mu.Lock()
	s.emitFn = emit
	s.mu.Unlock()
}

// TermuxX11SocketPath resolves $TMPDIR/.X11-unix/X<num> from a DISPLAY string (e.g. ":0.0").
func TermuxX11SocketPath(display string) (string, bool) {
	if !strings.HasPrefix(display, ":") {
		return "", false
	}
	num, _, _ := strings.Cut(strings.TrimPrefix(display, ":"), ".")
	if num == "" {
		return "", false
	}
	if _, err := strconv.Atoi(num); err != nil {
		return "", false
	}
	tmp := os.Getenv("TMPDIR")
	if tmp == "" {
		tmp = "/data/data/com.termux/files/usr/tmp"
	}
	return filepath.Join(tmp, ".X11-unix", "X"+num), true
}

func resolveX11Socket() (string, error) {
	disp := os.Getenv("DISPLAY")
	if disp == "" {
		disp = ":0"
	}
	sock, ok := TermuxX11SocketPath(disp)
	if !ok {
		return "", fmt.Errorf("invalid DISPLAY %q", disp)
	}
	return sock, nil
}

// StartHideCursor is exposed as org.termux.QsNative.X11.StartHideCursor.
func (s *Service) StartHideCursor() *dbus.Error {
	sockPath, err := resolveX11Socket()
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	wc, err := dialX11(sockPath)
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	xfMajor, present, err := wc.queryExtension("XFIXES")
	if err != nil || !present {
		wc.close()
		return dbus.MakeFailedError(fmt.Errorf("XFIXES extension unavailable"))
	}
	if err := wc.xfixesQueryVersion(xfMajor); err != nil {
		wc.close()
		return dbus.MakeFailedError(err)
	}

	s.mu.Lock()
	if s.hideCancel != nil {
		s.hideCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.hideCancel = cancel
	s.mu.Unlock()

	go runHideCursor(ctx, wc, xfMajor)
	return nil
}

func runHideCursor(ctx context.Context, wc *wireConn, xfMajor byte) {
	defer wc.close()

	lastX, lastY, mask, err := wc.queryPointer(wc.root)
	if err != nil {
		return
	}
	wasPressed := (mask & 0x1F00) != 0
	hidden := true
	_ = wc.xfixesHideCursor(xfMajor, wc.root)
	var hideAt time.Time

	tick := time.NewTicker(80 * time.Millisecond)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			if hidden {
				_ = wc.xfixesShowCursor(xfMajor, wc.root)
			}
			return
		case <-tick.C:
			rx, ry, m, err := wc.queryPointer(wc.root)
			if err != nil {
				return
			}
			now := time.Now()
			moved := rx != lastX || ry != lastY
			pressed := (m & 0x1F00) != 0
			lastX, lastY = rx, ry

			if pressed {
				wasPressed = true
				hideAt = now.Add(500 * time.Millisecond)
			} else if wasPressed && !pressed {
				wasPressed = false
				hideAt = now.Add(150 * time.Millisecond)
				if !hidden {
					_ = wc.xfixesHideCursor(xfMajor, wc.root)
					hidden = true
				}
			} else if moved {
				if hidden {
					_ = wc.xfixesShowCursor(xfMajor, wc.root)
					hidden = false
				}
				hideAt = now.Add(600 * time.Millisecond)
			} else if !hidden && !hideAt.IsZero() && !now.Before(hideAt) {
				_ = wc.xfixesHideCursor(xfMajor, wc.root)
				hidden = true
			}
		}
	}
}

// StopHideCursor is exposed as org.termux.QsNative.X11.StopHideCursor.
func (s *Service) StopHideCursor() *dbus.Error {
	s.mu.Lock()
	if s.hideCancel != nil {
		s.hideCancel()
		s.hideCancel = nil
	}
	s.mu.Unlock()
	return nil
}

func hasForeignPopup(wc *wireConn, own []rectI) bool {
	children, err := wc.queryTree(wc.root)
	if err != nil {
		return false
	}
	for _, ch := range children {
		mapState, override, err := wc.getWindowAttrs(ch)
		if err != nil || mapState != 2 || !override {
			continue
		}
		geom, err := wc.getGeometry(ch)
		if err != nil || geom.w < 200 || geom.h < 150 {
			continue
		}
		mine := false
		for _, o := range own {
			if matchesRect(geom, o, 16) {
				mine = true
				break
			}
		}
		if !mine {
			return true
		}
	}
	return false
}

// StartSubmenuWatch is exposed as org.termux.QsNative.X11.StartSubmenuWatch.
func (s *Service) StartSubmenuWatch(args []string) *dbus.Error {
	dockW, dockH, subX, subY, subW, subH := 128, 1508, 140, 80, 844, 1508
	if len(args) >= 6 {
		if v, err := strconv.ParseFloat(args[0], 64); err == nil {
			dockW = int(v)
		}
		if v, err := strconv.ParseFloat(args[1], 64); err == nil {
			dockH = int(v)
		}
		if v, err := strconv.ParseFloat(args[2], 64); err == nil {
			subX = int(v)
		}
		if v, err := strconv.ParseFloat(args[3], 64); err == nil {
			subY = int(v)
		}
		if v, err := strconv.ParseFloat(args[4], 64); err == nil {
			subW = int(v)
		}
		if v, err := strconv.ParseFloat(args[5], 64); err == nil {
			subH = int(v)
		}
	}
	dockRect := rectI{0, 80, dockW, dockH}
	subRect := rectI{subX, subY, subW, subH}
	own := []rectI{dockRect, subRect}

	sockPath, err := resolveX11Socket()
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	wc, err := dialX11(sockPath)
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	if xiMajor, present, err := wc.queryExtension("XInputExtension"); err == nil && present {
		if wc.xiQueryVersion(xiMajor) == nil {
			_ = wc.xiSelectRawButtonPress(xiMajor, wc.root)
		}
	}

	s.mu.Lock()
	if s.watchCancel != nil {
		s.watchCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.watchCancel = cancel
	emit := s.emitFn
	s.mu.Unlock()

	go runSubmenuWatch(ctx, wc, dockRect, subRect, own, emit)
	return nil
}

func runSubmenuWatch(ctx context.Context, wc *wireConn, dockRect, subRect rectI, own []rectI, emit bus.EmitFunc) {
	defer wc.close()
	initialFocus, _ := wc.getInputFocus()
	startT := time.Now()

	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			clicked := wc.drainEvents()

			focusWin, err := wc.getInputFocus()
			if err == nil && ((focusWin != initialFocus && focusWin != 0 && focusWin != 1) || hasForeignPopup(wc, own)) {
				if emit != nil {
					_ = emit("SubmenuClose")
				}
				return
			}

			if clicked && time.Since(startT) >= 80*time.Millisecond {
				rx, ry, _, err := wc.queryPointer(wc.root)
				if err == nil {
					inSub := pointIn(rx, ry, subRect)
					inDock := pointIn(rx, ry, dockRect)
					onToggle := inDock && ((ry >= 80+int(float64(dockRect.h)*0.45) && ry <= 80+int(float64(dockRect.h)*0.70)) || (ry >= 80+dockRect.h-90))
					if !inSub && !onToggle {
						if emit != nil {
							_ = emit("SubmenuClose")
						}
						return
					}
				}
			}
		}
	}
}

// StopSubmenuWatch is exposed as org.termux.QsNative.X11.StopSubmenuWatch.
func (s *Service) StopSubmenuWatch() *dbus.Error {
	s.mu.Lock()
	if s.watchCancel != nil {
		s.watchCancel()
		s.watchCancel = nil
	}
	s.mu.Unlock()
	return nil
}
