package wlworkspaces

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/types"
)

const (
	swayMagic        = "i3-ipc"
	ipcRunCommand    = uint32(0)
	ipcGetWorkspaces = uint32(1)
	ipcSubscribe     = uint32(2)
	ipcGetTree       = uint32(4)
	evWorkspace      = uint32(0x80000000)
	evWindow         = uint32(0x80000003)
)

// Service implements org.termux.QsNative.Wayland on the singular D-Bus socket.
type Service struct {
	mu        sync.RWMutex
	sock      string
	hyprSock  string
	hyprSock2 string
	ws        types.WorkspacesPayload
	wins      types.WindowsPayload
	hasWS     bool
	hasWins   bool
}

// New returns a Wayland (Sway/SwayFX or Hyprland) workspaces & windows service.
func New() *Service {
	sock := os.Getenv("SWAYSOCK")
	if sock == "" {
		sock = os.Getenv("I3SOCK")
	}
	var hyprSock, hyprSock2 string
	if sig := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE"); sig != "" {
		rt := os.Getenv("XDG_RUNTIME_DIR")
		if rt == "" {
			prefix := os.Getenv("PREFIX")
			if prefix == "" {
				prefix = "/data/data/com.termux/files/usr"
			}
			rt = filepath.Join(prefix, "tmp", "h")
		}
		hyprSock = filepath.Join(rt, "hypr", sig, ".socket.sock")
		hyprSock2 = filepath.Join(rt, "hypr", sig, ".socket2.sock")
	}
	return &Service{
		sock:      sock,
		hyprSock:  hyprSock,
		hyprSock2: hyprSock2,
		ws:        types.WorkspacesPayload{Workspaces: []types.WorkspaceItem{}},
		wins:      types.WindowsPayload{Windows: []types.WindowItem{}},
	}
}

func hyprCall(sock, cmd string) ([]byte, error) {
	conn, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte(cmd)); err != nil {
		return nil, err
	}
	return io.ReadAll(conn)
}

func (s *Service) refreshHyprWorkspaces(emit func(string, ...any) error) {
	if s.hyprSock == "" {
		return
	}
	body, err := hyprCall(s.hyprSock, "j/workspaces")
	if err != nil {
		return
	}
	var raw []struct {
		ID      int    `json:"id"`
		Name    string `json:"name"`
		Monitor string `json:"monitor"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return
	}
	activeID := -1
	if ab, err := hyprCall(s.hyprSock, "j/activeworkspace"); err == nil {
		var act struct {
			ID int `json:"id"`
		}
		if json.Unmarshal(ab, &act) == nil {
			activeID = act.ID
		}
	}
	items := make([]types.WorkspaceItem, 0, len(raw))
	for _, r := range raw {
		if r.ID <= 0 {
			continue
		}
		idStr := strconv.Itoa(r.ID)
		name := r.Name
		if name == "" {
			name = idStr
		}
		items = append(items, types.WorkspaceItem{
			ID:      idStr,
			Name:    name,
			Active:  r.ID == activeID,
			Outputs: r.Monitor,
		})
	}
	pl := types.WorkspacesPayload{Workspaces: items}
	s.mu.Lock()
	s.ws = pl
	s.hasWS = true
	s.mu.Unlock()
	if emit != nil {
		if b, err := json.Marshal(pl); err == nil {
			_ = emit("WorkspacesUpdated", string(b))
		}
	}
}

func (s *Service) refreshHyprWindows(emit func(string, ...any) error) {
	if s.hyprSock == "" {
		return
	}
	body, err := hyprCall(s.hyprSock, "j/clients")
	if err != nil {
		return
	}
	var raw []struct {
		Address   string `json:"address"`
		Class     string `json:"class"`
		Title     string `json:"title"`
		Workspace struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"workspace"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return
	}
	focusedAddr := ""
	if ab, err := hyprCall(s.hyprSock, "j/activewindow"); err == nil {
		var act struct {
			Address string `json:"address"`
		}
		if json.Unmarshal(ab, &act) == nil {
			focusedAddr = act.Address
		}
	}
	pl := types.WindowsPayload{
		FocusedID: focusedAddr,
		Windows:   make([]types.WindowItem, 0, len(raw)),
	}
	for _, c := range raw {
		if c.Address == "" {
			continue
		}
		wsName := c.Workspace.Name
		if wsName == "" && c.Workspace.ID > 0 {
			wsName = strconv.Itoa(c.Workspace.ID)
		}
		pl.Windows = append(pl.Windows, types.WindowItem{
			ID:        c.Address,
			AppID:     c.Class,
			Title:     c.Title,
			Workspace: wsName,
			Focused:   focusedAddr != "" && c.Address == focusedAddr,
		})
	}
	s.mu.Lock()
	s.wins = pl
	s.hasWins = true
	s.mu.Unlock()
	if emit != nil {
		if b, err := json.Marshal(pl); err == nil {
			_ = emit("WindowsUpdated", string(b))
		}
	}
}

func swayCall(sock string, msgType uint32, payload []byte) (uint32, []byte, error) {
	conn, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	frame := make([]byte, 14+len(payload))
	copy(frame[:6], swayMagic)
	binary.LittleEndian.PutUint32(frame[6:10], uint32(len(payload)))
	binary.LittleEndian.PutUint32(frame[10:14], msgType)
	copy(frame[14:], payload)

	if _, err := conn.Write(frame); err != nil {
		return 0, nil, err
	}
	return readSwayFrame(conn)
}

func readSwayFrame(r io.Reader) (uint32, []byte, error) {
	hdr := make([]byte, 14)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return 0, nil, err
	}
	if string(hdr[:6]) != swayMagic {
		return 0, nil, fmt.Errorf("bad sway-ipc magic")
	}
	plen := binary.LittleEndian.Uint32(hdr[6:10])
	mtype := binary.LittleEndian.Uint32(hdr[10:14])
	if plen > 16*1024*1024 {
		return 0, nil, fmt.Errorf("payload too large: %d", plen)
	}
	body := make([]byte, plen)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return mtype, body, nil
}

func (s *Service) refreshWorkspaces(emit func(string, ...any) error) {
	if s.sock == "" {
		return
	}
	_, body, err := swayCall(s.sock, ipcGetWorkspaces, nil)
	if err != nil {
		return
	}
	var raw []struct {
		Name    string `json:"name"`
		Focused bool   `json:"focused"`
		Visible bool   `json:"visible"`
		Urgent  bool   `json:"urgent"`
		Output  string `json:"output"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return
	}
	items := make([]types.WorkspaceItem, 0, len(raw))
	for _, r := range raw {
		items = append(items, types.WorkspaceItem{
			ID:      r.Name,
			Name:    r.Name,
			Active:  r.Focused || r.Visible,
			Urgent:  r.Urgent,
			Outputs: r.Output,
		})
	}
	pl := types.WorkspacesPayload{Workspaces: items}
	s.mu.Lock()
	s.ws = pl
	s.hasWS = true
	s.mu.Unlock()
	if emit != nil {
		if b, err := json.Marshal(pl); err == nil {
			_ = emit("WorkspacesUpdated", string(b))
		}
	}
}

type swayTreeNode struct {
	ID       int64  `json:"id"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	AppID    string `json:"app_id"`
	Focused  bool   `json:"focused"`
	Urgent   bool   `json:"urgent"`
	PID      *int   `json:"pid"`
	WinProps *struct {
		Class string `json:"class"`
	} `json:"window_properties"`
	Nodes         []swayTreeNode `json:"nodes"`
	FloatingNodes []swayTreeNode `json:"floating_nodes"`
}

func walkTree(n *swayTreeNode, wsName string, out *types.WindowsPayload) {
	if n.Type == "workspace" && n.Name != "" {
		wsName = n.Name
	}
	if (n.Type == "con" || n.Type == "floating_con") && n.PID != nil && n.ID > 0 {
		aid := n.AppID
		if aid == "" && n.WinProps != nil {
			aid = n.WinProps.Class
		}
		idStr := fmt.Sprintf("%d", n.ID)
		if n.Focused {
			out.FocusedID = idStr
		}
		out.Windows = append(out.Windows, types.WindowItem{
			ID:        idStr,
			AppID:     aid,
			Title:     n.Name,
			Workspace: wsName,
			Focused:   n.Focused,
			Urgent:    n.Urgent,
		})
	}
	for i := range n.Nodes {
		walkTree(&n.Nodes[i], wsName, out)
	}
	for i := range n.FloatingNodes {
		walkTree(&n.FloatingNodes[i], wsName, out)
	}
}

func (s *Service) refreshWindows(emit func(string, ...any) error) {
	if s.sock == "" {
		return
	}
	_, body, err := swayCall(s.sock, ipcGetTree, nil)
	if err != nil {
		return
	}
	var root swayTreeNode
	if json.Unmarshal(body, &root) != nil {
		return
	}
	pl := types.WindowsPayload{Windows: []types.WindowItem{}}
	walkTree(&root, "", &pl)
	s.mu.Lock()
	s.wins = pl
	s.hasWins = true
	s.mu.Unlock()
	if emit != nil {
		if b, err := json.Marshal(pl); err == nil {
			_ = emit("WindowsUpdated", string(b))
		}
	}
}

// Run subscribes to Sway or Hyprland IPC workspace + window events and emits D-Bus signals.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	if s.sock == "" && s.hyprSock != "" {
		s.runHyprland(ctx, emit)
		return
	}
	if s.sock == "" {
		<-ctx.Done()
		return
	}
	s.refreshWorkspaces(emit)
	s.refreshWindows(emit)

	conn, err := net.DialTimeout("unix", s.sock, 2*time.Second)
	if err != nil {
		<-ctx.Done()
		return
	}
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	sub := []byte(`["workspace","window"]`)
	frame := make([]byte, 14+len(sub))
	copy(frame[:6], swayMagic)
	binary.LittleEndian.PutUint32(frame[6:10], uint32(len(sub)))
	binary.LittleEndian.PutUint32(frame[10:14], ipcSubscribe)
	copy(frame[14:], sub)
	if _, err := conn.Write(frame); err != nil {
		return
	}
	if _, _, err := readSwayFrame(conn); err != nil {
		return
	}

	for {
		mtype, _, err := readSwayFrame(conn)
		if err != nil {
			return
		}
		switch mtype {
		case evWorkspace:
			s.refreshWorkspaces(emit)
			s.refreshWindows(emit)
		case evWindow:
			s.refreshWindows(emit)
		}
	}
}

func (s *Service) runHyprland(ctx context.Context, emit func(signal string, values ...any) error) {
	s.refreshHyprWorkspaces(emit)
	s.refreshHyprWindows(emit)

	conn, err := net.DialTimeout("unix", s.hyprSock2, 2*time.Second)
	if err != nil {
		<-ctx.Done()
		return
	}
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64*1024), 512*1024)
	for sc.Scan() {
		line := sc.Text()
		ev, _, _ := strings.Cut(line, ">>")
		switch ev {
		case "workspace", "workspacev2", "createworkspace", "createworkspacev2",
			"destroyworkspace", "destroyworkspacev2", "moveworkspace", "moveworkspacev2",
			"focusedmon", "focusedmonv2", "urgent":
			s.refreshHyprWorkspaces(emit)
			s.refreshHyprWindows(emit)
		case "openwindow", "closewindow", "movewindow", "movewindowv2",
			"activewindow", "activewindowv2", "windowtitle", "windowtitlev2":
			s.refreshHyprWorkspaces(emit)
			s.refreshHyprWindows(emit)
		}
	}
}

// Workspaces is exposed as org.termux.QsNative.Wayland.Workspaces.
func (s *Service) Workspaces() (string, *dbus.Error) {
	s.mu.RLock()
	has := s.hasWS
	pl := s.ws
	s.mu.RUnlock()
	if !has {
		if s.sock != "" {
			s.refreshWorkspaces(nil)
		} else if s.hyprSock != "" {
			s.refreshHyprWorkspaces(nil)
		}
		s.mu.RLock()
		pl = s.ws
		s.mu.RUnlock()
	}
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// ActivateWorkspace is exposed as org.termux.QsNative.Wayland.ActivateWorkspace.
func (s *Service) ActivateWorkspace(id string) *dbus.Error {
	if s.sock != "" {
		cmd := fmt.Sprintf("workspace %q", strings.TrimSpace(id))
		if _, _, err := swayCall(s.sock, ipcRunCommand, []byte(cmd)); err != nil {
			return dbus.MakeFailedError(err)
		}
		return nil
	}
	if s.hyprSock != "" {
		if _, err := hyprCall(s.hyprSock, "dispatch workspace "+strings.TrimSpace(id)); err != nil {
			return dbus.MakeFailedError(err)
		}
		return nil
	}
	return dbus.MakeFailedError(fmt.Errorf("SWAYSOCK and HYPRLAND_INSTANCE_SIGNATURE not set"))
}

// Windows is exposed as org.termux.QsNative.Wayland.Windows.
func (s *Service) Windows() (string, *dbus.Error) {
	s.mu.RLock()
	has := s.hasWins
	pl := s.wins
	s.mu.RUnlock()
	if !has {
		if s.sock != "" {
			s.refreshWindows(nil)
		} else if s.hyprSock != "" {
			s.refreshHyprWindows(nil)
		}
		s.mu.RLock()
		pl = s.wins
		s.mu.RUnlock()
	}
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

// FocusWindow is exposed as org.termux.QsNative.Wayland.FocusWindow.
func (s *Service) FocusWindow(id string) *dbus.Error {
	if s.sock != "" {
		cmd := fmt.Sprintf("[con_id=%s] focus", strings.TrimSpace(id))
		if _, _, err := swayCall(s.sock, ipcRunCommand, []byte(cmd)); err != nil {
			return dbus.MakeFailedError(err)
		}
		return nil
	}
	if s.hyprSock != "" {
		if _, err := hyprCall(s.hyprSock, "dispatch focuswindow address:"+strings.TrimSpace(id)); err != nil {
			return dbus.MakeFailedError(err)
		}
		return nil
	}
	return dbus.MakeFailedError(fmt.Errorf("SWAYSOCK and HYPRLAND_INSTANCE_SIGNATURE not set"))
}

// CloseWindow is exposed as org.termux.QsNative.Wayland.CloseWindow.
func (s *Service) CloseWindow(id string) *dbus.Error {
	if s.sock != "" {
		cmd := fmt.Sprintf("[con_id=%s] kill", strings.TrimSpace(id))
		if _, _, err := swayCall(s.sock, ipcRunCommand, []byte(cmd)); err != nil {
			return dbus.MakeFailedError(err)
		}
		return nil
	}
	if s.hyprSock != "" {
		if _, err := hyprCall(s.hyprSock, "dispatch closewindow address:"+strings.TrimSpace(id)); err != nil {
			return dbus.MakeFailedError(err)
		}
		return nil
	}
	return dbus.MakeFailedError(fmt.Errorf("SWAYSOCK and HYPRLAND_INSTANCE_SIGNATURE not set"))
}
