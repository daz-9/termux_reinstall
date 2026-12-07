package clipboard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/types"
)

// Service implements org.termux.QsNative.Clipboard on the singular D-Bus socket.
type Service struct {
	cliphistBin string
	emitFn      func(signal string, values ...any) error
}

// New returns a Clipboard service.
func New() *Service {
	p, _ := exec.LookPath("cliphist")
	return &Service{cliphistBin: p}
}

// Run keeps the service lifecycle bound to ctx.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.emitFn = emit
	<-ctx.Done()
}

// List is exposed as org.termux.QsNative.Clipboard.List.
func (s *Service) List(limit int32) (string, *dbus.Error) {
	pl := types.ClipboardPayload{OK: false, Entries: []types.ClipboardEntry{}}
	if s.cliphistBin == "" {
		b, _ := json.Marshal(pl)
		return string(b), nil
	}
	if limit <= 0 {
		limit = 50
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	out, err := exec.CommandContext(ctx, s.cliphistBin, "list").Output()
	cancel()
	if err != nil {
		b, _ := json.Marshal(pl)
		return string(b), nil
	}

	pl.OK = true
	for _, line := range strings.Split(string(out), "\n") {
		if int32(len(pl.Entries)) >= limit {
			break
		}
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		isImg := strings.HasPrefix(parts[1], "[[ binary data")
		mime := "text/plain"
		if isImg {
			mime = "image/*"
		}
		pl.Entries = append(pl.Entries, types.ClipboardEntry{
			ID:      parts[0],
			Preview: parts[1],
			MIME:    mime,
			IsImage: isImg,
		})
	}
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// Select is exposed as org.termux.QsNative.Clipboard.Select.
func (s *Service) Select(id string) *dbus.Error {
	if s.cliphistBin == "" {
		return dbus.MakeFailedError(fmt.Errorf("cliphist not found"))
	}
	wlCopy, err := exec.LookPath("wl-copy")
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	data, err := exec.Command(s.cliphistBin, "decode", id).Output()
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	cmd := exec.Command(wlCopy)
	cmd.Stdin = bytes.NewReader(data)
	if err := cmd.Run(); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// Delete is exposed as org.termux.QsNative.Clipboard.Delete.
func (s *Service) Delete(id string) *dbus.Error {
	if s.cliphistBin == "" {
		return dbus.MakeFailedError(fmt.Errorf("cliphist not found"))
	}
	cmd := exec.Command(s.cliphistBin, "delete")
	cmd.Stdin = strings.NewReader(id + "\t\n")
	if err := cmd.Run(); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// Clear is exposed as org.termux.QsNative.Clipboard.Clear.
func (s *Service) Clear() *dbus.Error {
	if s.cliphistBin == "" {
		return dbus.MakeFailedError(fmt.Errorf("cliphist not found"))
	}
	if err := exec.Command(s.cliphistBin, "wipe").Run(); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}
