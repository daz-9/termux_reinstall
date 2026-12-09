package rish

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

type pipeWaiter struct {
	ch   chan struct{}
	high bool
}

// Pipe represents the single persistent Shizuku `rish` (/system/bin/app_process)
// child process shared across the entire daemon.
type Pipe struct {
	mu      sync.Mutex
	busy    bool
	highQ   []*pipeWaiter
	lowQ    []*pipeWaiter
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	lines   chan string
	closed  chan struct{}
	seq     atomic.Uint64
	binPath string
}

// Service implements org.termux.QsNative.Rish on the singular D-Bus socket.
type Service struct {
	pipe        *Pipe
	mu          sync.Mutex
	lastMedia   string
	lastTag     string
	isPlaying   bool
	artTrackKey string
	artPath     string
	emitFn      bus.EmitFunc
}

// New returns a Rish service.
func New() *Service {
	return &Service{pipe: &Pipe{}}
}

// Pipe returns the shared persistent rish pipe for other services.
func (s *Service) Pipe() *Pipe {
	return s.pipe
}

func resolveRishBin() (string, error) {
	if p, err := exec.LookPath("rish"); err == nil {
		return p, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		cand := filepath.Join(home, ".local", "bin", "rish")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand, nil
		}
	}
	return "", fmt.Errorf("rish binary not found")
}

func ensureDexReadOnly() {
	prefix := os.Getenv("PREFIX")
	if prefix == "" {
		prefix = "/data/data/com.termux/files/usr"
	}
	dexPath := filepath.Join(prefix, "share", "rish-shizuku.dex")
	if info, err := os.Stat(dexPath); err == nil && info.Mode().Perm()&0o222 != 0 {
		_ = os.Chmod(dexPath, 0o400)
	}
}

func sanitizedRishEnv() []string {
	env := make([]string, 0, len(os.Environ())+2)
	pathVal := "/system/bin:/system/xbin:/vendor/bin"
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "LD_LIBRARY_PATH=") ||
			strings.HasPrefix(kv, "LD_PRELOAD=") ||
			strings.HasPrefix(kv, "RISH_APPLICATION_ID=") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			if orig := strings.TrimPrefix(kv, "PATH="); orig != "" {
				pathVal += ":" + orig
			}
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+pathVal, "RISH_APPLICATION_ID=com.termux")
	return env
}

func (p *Pipe) resetLocked() {
	if p.stdin != nil {
		_ = p.stdin.Close()
		p.stdin = nil
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	}
	p.cmd = nil
	p.lines = nil
	p.closed = nil
}

func (p *Pipe) ensureStartedLocked() error {
	if p.cmd != nil && p.stdin != nil {
		select {
		case <-p.closed:
			p.resetLocked()
		default:
			return nil
		}
	}
	if p.binPath == "" {
		bin, err := resolveRishBin()
		if err != nil {
			return err
		}
		p.binPath = bin
	}
	ensureDexReadOnly()

	cmd := exec.Command(p.binPath)
	cmd.Env = sanitizedRishEnv()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = pr.Close()
		_ = pw.Close()
		return err
	}
	_ = pw.Close()

	lines := make(chan string, 256)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		defer func() { _ = pr.Close() }()
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()

	p.cmd = cmd
	p.stdin = stdin
	p.lines = lines
	p.closed = closed
	return nil
}

func (p *Pipe) acquire(ctx context.Context, high bool) error {
	p.mu.Lock()
	if !p.busy {
		p.busy = true
		p.mu.Unlock()
		return nil
	}
	w := &pipeWaiter{ch: make(chan struct{}), high: high}
	if high {
		p.highQ = append(p.highQ, w)
	} else {
		p.lowQ = append(p.lowQ, w)
	}
	p.mu.Unlock()

	select {
	case <-w.ch:
		return nil
	case <-ctx.Done():
		p.mu.Lock()
		select {
		case <-w.ch:
			// Ownership was transferred to us while racing with cancellation.
			p.releaseLocked()
			p.mu.Unlock()
			return ctx.Err()
		default:
		}
		if high {
			p.highQ = removeWaiter(p.highQ, w)
		} else {
			p.lowQ = removeWaiter(p.lowQ, w)
		}
		p.mu.Unlock()
		return ctx.Err()
	}
}

func (p *Pipe) release() {
	p.mu.Lock()
	p.releaseLocked()
	p.mu.Unlock()
}

func (p *Pipe) releaseLocked() {
	if len(p.highQ) > 0 {
		w := p.highQ[0]
		p.highQ = p.highQ[1:]
		close(w.ch)
		return
	}
	if len(p.lowQ) > 0 {
		w := p.lowQ[0]
		p.lowQ = p.lowQ[1:]
		close(w.ch)
		return
	}
	p.busy = false
}

func removeWaiter(q []*pipeWaiter, target *pipeWaiter) []*pipeWaiter {
	for i, w := range q {
		if w == target {
			return append(q[:i], q[i+1:]...)
		}
	}
	return q
}

// Close terminates the underlying persistent rish child process.
func (p *Pipe) Close() {
	_ = p.acquire(context.Background(), true)
	p.resetLocked()
	p.release()
}

// Exec runs a high-priority (interactive) shell command through the persistent
// rish pipe, preempting queued background polls.
func (p *Pipe) Exec(ctx context.Context, cmdStr string) (string, error) {
	return p.execWithPriority(ctx, cmdStr, true)
}

// ExecBg runs a low-priority (background polling) shell command through the
// persistent rish pipe so interactive user actions are never starved.
func (p *Pipe) ExecBg(ctx context.Context, cmdStr string) (string, error) {
	return p.execWithPriority(ctx, cmdStr, false)
}

func (p *Pipe) execWithPriority(ctx context.Context, cmdStr string, high bool) (string, error) {
	if err := p.acquire(ctx, high); err != nil {
		return "", err
	}
	defer p.release()

	if err := p.ensureStartedLocked(); err != nil {
		return "", err
	}

	id := p.seq.Add(1)
	beg := fmt.Sprintf("__QS_BEG_%d__", id)
	end := fmt.Sprintf("__QS_END_%d__", id)
	script := fmt.Sprintf("printf '%s\\n'; { %s; } </dev/null; printf '\\n%s\\n'\n", beg, cmdStr, end)
	if _, err := io.WriteString(p.stdin, script); err != nil {
		p.resetLocked()
		return "", err
	}

	var out strings.Builder
	started := false
	for {
		select {
		case <-ctx.Done():
			p.resetLocked()
			return "", ctx.Err()
		case <-p.closed:
			p.resetLocked()
			return "", fmt.Errorf("rish pipe closed")
		case line := <-p.lines:
			trimmed := strings.TrimSpace(line)
			if !started {
				if trimmed == beg {
					started = true
				}
				continue
			}
			if trimmed == end {
				return out.String(), nil
			}
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
}

func (s *Service) execQuick(cmdStr string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return s.pipe.Exec(ctx, cmdStr)
}

func (s *Service) execQuickBg(cmdStr string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return s.pipe.ExecBg(ctx, cmdStr)
}

type mediaSession struct {
	tag       string
	pkg       string
	active    bool
	stateName string
	stateCode int
	posMs     int64
	speed     float64
	updatedMs int64
	title     string
	artist    string
	album     string
}

func appLabelFor(pkg string) string {
	switch pkg {
	case "com.spotify.music":
		return "Spotify"
	case "com.spotify.lite":
		return "Spotify Lite"
	case "com.google.android.apps.youtube.music", "app.morphe.android.apps.youtube.music":
		return "YT Music"
	case "com.google.android.youtube", "app.revanced.android.youtube":
		return "YouTube"
	case "org.videolan.vlc":
		return "VLC"
	case "com.apple.android.music":
		return "Apple Music"
	}
	var last string
	for _, tok := range strings.Split(pkg, ".") {
		switch tok {
		case "", "com", "org", "app", "android", "apps", "music":
			continue
		default:
			last = tok
		}
	}
	if last != "" {
		r := []rune(last)
		r[0] = unicode.ToUpper(r[0])
		return string(r)
	}
	if pkg != "" {
		return pkg
	}
	return "Media"
}

func fmtTime(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	m := sec / 60
	s := sec % 60
	h := m / 60
	m = m % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func parseDescription(desc string) (title, artist, album string) {
	if desc == "" || desc == "null" {
		return "", "", ""
	}
	idx2 := strings.LastIndex(desc, ", ")
	if idx2 < 0 {
		return desc, "", ""
	}
	idx1 := strings.LastIndex(desc[:idx2], ", ")
	if idx1 < 0 {
		t := desc[:idx2]
		a := desc[idx2+2:]
		if t == "null" {
			t = ""
		}
		if a == "null" {
			a = ""
		}
		return t, a, ""
	}
	t := desc[:idx1]
	a := desc[idx1+2 : idx2]
	al := desc[idx2+2:]
	if t == "null" {
		t = ""
	}
	if a == "null" {
		a = ""
	}
	if al == "null" {
		al = ""
	}
	return t, a, al
}

func parseMediaDumpsys(raw string) types.MediaPayload {
	if strings.TrimSpace(raw) == "" {
		return types.MediaPayload{
			Kind:      "media",
			Available: true,
			State:     "IDLE",
			App:       "Media Control",
			Title:     "Nothing Playing",
			Artist:    "Open Spotify or a media app",
			PosText:   "0:00",
		}
	}

	var uptimeMs int64
	var btnPkg, btnTag string
	if idx := strings.Index(raw, "Media button session is "); idx >= 0 {
		rest := raw[idx+len("Media button session is "):]
		if eol := strings.IndexAny(rest, "\r\n"); eol >= 0 {
			rest = rest[:eol]
		}
		if parts := strings.SplitN(rest, "/", 3); len(parts) >= 2 {
			btnPkg = parts[0]
			btnTag = parts[1]
		}
	}

	var sessions []mediaSession
	var cur *mediaSession
	inStack := false

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r ")
		if strings.HasPrefix(line, "UPTIME:") && uptimeMs == 0 {
			fields := strings.Fields(strings.TrimPrefix(line, "UPTIME:"))
			if len(fields) > 0 {
				if f, err := strconv.ParseFloat(fields[0], 64); err == nil {
					uptimeMs = int64(f * 1000.0)
				}
			}
			continue
		}
		if strings.Contains(line, "Sessions Stack - have") {
			inStack = true
			continue
		}
		if !inStack || line == "" {
			continue
		}

		indent := 0
		for indent < len(line) && line[indent] == ' ' {
			indent++
		}
		s := line[indent:]
		if indent <= 2 {
			inStack = false
			cur = nil
			continue
		}
		if indent == 4 {
			if len(sessions) >= 16 {
				cur = nil
				continue
			}
			ms := mediaSession{stateName: "NONE"}
			if uidIdx := strings.Index(s, " (userId="); uidIdx >= 0 {
				prefix := s[:uidIdx]
				if s2 := strings.LastIndexByte(prefix, '/'); s2 > 0 {
					if s1 := strings.LastIndexByte(prefix[:s2], '/'); s1 >= 0 {
						ms.tag = prefix[s1+1 : s2]
						pStart := strings.LastIndexByte(prefix[:s1], ' ')
						ms.pkg = prefix[pStart+1 : s1]
					}
				}
			}
			sessions = append(sessions, ms)
			cur = &sessions[len(sessions)-1]
			continue
		}
		if cur != nil && indent >= 6 {
			switch {
			case strings.HasPrefix(s, "package="):
				cur.pkg = strings.TrimPrefix(s, "package=")
			case strings.HasPrefix(s, "active="):
				cur.active = strings.EqualFold(strings.TrimPrefix(s, "active="), "true")
			case strings.HasPrefix(s, "state=PlaybackState"):
				if sp := strings.Index(s, "state="); sp >= 0 {
					if sp2 := strings.Index(s[sp+6:], "state="); sp2 >= 0 {
						val := s[sp+6+sp2+6:]
						if op := strings.IndexByte(val, '('); op > 0 {
							cur.stateName = val[:op]
							if cl := strings.IndexByte(val[op+1:], ')'); cl > 0 {
								cur.stateCode, _ = strconv.Atoi(val[op+1 : op+1+cl])
							}
						}
					}
				}
				if pp := strings.Index(s, "position="); pp >= 0 {
					numStr := strings.FieldsFunc(s[pp+9:], func(r rune) bool { return r == ',' || r == ' ' })
					if len(numStr) > 0 {
						cur.posMs, _ = strconv.ParseInt(numStr[0], 10, 64)
					}
				}
				if vp := strings.Index(s, "speed="); vp >= 0 {
					numStr := strings.FieldsFunc(s[vp+6:], func(r rune) bool { return r == ',' || r == ' ' })
					if len(numStr) > 0 {
						cur.speed, _ = strconv.ParseFloat(numStr[0], 64)
					}
				}
				if up := strings.Index(s, "updated="); up >= 0 {
					numStr := strings.FieldsFunc(s[up+8:], func(r rune) bool { return r == ',' || r == ' ' || r == '}' })
					if len(numStr) > 0 {
						cur.updatedMs, _ = strconv.ParseInt(numStr[0], 10, 64)
					}
				}
			case strings.HasPrefix(s, "metadata:"):
				if dp := strings.Index(s, "description="); dp >= 0 {
					cur.title, cur.artist, cur.album = parseDescription(s[dp+12:])
				}
			}
		}
	}

	bestIdx, bestScore := -1, -1
	for i := range sessions {
		ms := &sessions[i]
		usable := ms.title != "" || ms.stateCode == 2 || ms.stateCode == 3 || ms.stateCode == 6
		if !usable {
			continue
		}
		sc := 0
		if ms.stateCode == 3 {
			sc += 1000
		}
		if strings.Contains(ms.pkg, "spotify") {
			sc += 100
		}
		if ms.pkg == btnPkg && ms.tag == btnTag && btnPkg != "" {
			sc += 10
		}
		if ms.active {
			sc++
		}
		if sc > bestScore {
			bestScore = sc
			bestIdx = i
		}
	}

	if bestIdx < 0 {
		return types.MediaPayload{
			Kind:      "media",
			Available: true,
			State:     "IDLE",
			App:       "Media Control",
			Title:     "Nothing Playing",
			Artist:    "Open Spotify or a media app",
			PosText:   "0:00",
		}
	}

	ch := &sessions[bestIdx]
	playing := ch.stateCode == 3 || ch.stateCode == 6
	posMs := ch.posMs
	if ch.stateCode == 3 && ch.updatedMs > 0 && ch.speed > 0 && uptimeMs >= ch.updatedMs {
		posMs += int64(float64(uptimeMs-ch.updatedMs) * ch.speed)
		if posMs < 0 {
			posMs = 0
		}
	}
	posSec := posMs / 1000
	app := appLabelFor(ch.pkg)
	title := ch.title
	if title == "" {
		title = app
	}

	return types.MediaPayload{
		Kind:      "media",
		Available: true,
		Playing:   playing,
		State:     ch.stateName,
		Package:   ch.pkg,
		App:       app,
		Tag:       ch.tag,
		Title:     title,
		Artist:    ch.artist,
		Album:     ch.album,
		PosSec:    posSec,
		PosText:   fmtTime(posSec),
	}
}

func shizukuOffMediaPayload() types.MediaPayload {
	return types.MediaPayload{
		Kind:      "media",
		Available: false,
		Playing:   false,
		State:     "SHIZUKU OFF",
		App:       "Media Control",
		Title:     "Shizuku inactive",
		Artist:    "Start Shizuku to control media",
		PosText:   "--:--",
	}
}

func (s *Service) queryMediaPayload(bg bool) types.MediaPayload {
	var (
		raw string
		err error
	)
	if bg {
		raw, err = s.execQuickBg("echo UPTIME:$(cat /proc/uptime 2>/dev/null); dumpsys media_session 2>/dev/null")
	} else {
		raw, err = s.execQuick("echo UPTIME:$(cat /proc/uptime 2>/dev/null); dumpsys media_session 2>/dev/null")
	}
	if err != nil {
		return shizukuOffMediaPayload()
	}
	pl := parseMediaDumpsys(raw)

	var needArt bool
	var trackKey string
	if pl.Available && (pl.Title != "" || pl.Artist != "") {
		trackKey = pl.Package + "\x00" + pl.Title + "\x00" + pl.Artist
		s.mu.Lock()
		if trackKey == s.artTrackKey {
			pl.ArtPath = s.artPath
		} else {
			needArt = true
		}
		s.mu.Unlock()
	}

	if needArt {
		art := fetchMediaArt(s.pipe, pl.Package, pl.Title, pl.Artist)
		s.mu.Lock()
		s.artTrackKey = trackKey
		s.artPath = art
		s.mu.Unlock()
		pl.ArtPath = art
	}

	s.mu.Lock()
	s.lastTag = pl.Tag
	s.isPlaying = pl.Playing
	s.mu.Unlock()
	return pl
}

// Run supervises the persistent `rish` child process and emits MediaUpdated on changes.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.mu.Lock()
	s.emitFn = emit
	s.mu.Unlock()

	warmCtx, warmCancel := context.WithTimeout(ctx, 5*time.Second)
	_, _ = s.pipe.Exec(warmCtx, ":")
	warmCancel()

	// Adaptive polling: 3s while actively playing, 6s while paused/idle.
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			s.pipe.Close()
			return
		case <-timer.C:
			pl := s.queryMediaPayload(true)
			b, err := json.Marshal(pl)
			if err == nil {
				js := string(b)
				s.mu.Lock()
				changed := js != s.lastMedia
				if changed {
					s.lastMedia = js
				}
				s.mu.Unlock()
				if changed {
					_ = emit("MediaUpdated", js)
				}
			}
			if pl.Playing {
				timer.Reset(3 * time.Second)
			} else {
				timer.Reset(6 * time.Second)
			}
		}
	}
}

// MediaStatus is exposed as org.termux.QsNative.Rish.MediaStatus.
func (s *Service) MediaStatus() (string, *dbus.Error) {
	pl := s.queryMediaPayload(false)
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
}

func validMediaTag(tag string) bool {
	if tag == "" {
		return false
	}
	for _, r := range tag {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '_' && r != '-' && r != ' ' {
			return false
		}
	}
	return true
}

// MediaAction is exposed as org.termux.QsNative.Rish.MediaAction (play|pause|play-pause|next|prev|previous|stop).
func (s *Service) MediaAction(action string) *dbus.Error {
	act := action
	switch action {
	case "toggle":
		act = "play-pause"
	case "prev":
		act = "previous"
	case "play", "pause", "play-pause", "next", "previous", "stop":
	default:
		return dbus.MakeFailedError(fmt.Errorf("unknown media action %q", action))
	}

	s.mu.Lock()
	tag := s.lastTag
	wasPlaying := s.isPlaying
	emit := s.emitFn
	s.mu.Unlock()

	var cmd string
	if validMediaTag(tag) {
		monCmd := act
		if act == "play-pause" {
			if wasPlaying {
				monCmd = "pause"
			} else {
				monCmd = "play"
			}
		}
		if monCmd == "play" || monCmd == "pause" || monCmd == "next" || monCmd == "previous" {
			cmd = fmt.Sprintf(
				"printf '%s\\nq\\n' | cmd media_session monitor '%s' >/dev/null 2>&1 || cmd media_session dispatch %s >/dev/null 2>&1",
				monCmd, tag, act,
			)
		} else {
			cmd = fmt.Sprintf("cmd media_session dispatch %s >/dev/null 2>&1", act)
		}
	} else {
		cmd = fmt.Sprintf("cmd media_session dispatch %s >/dev/null 2>&1", act)
	}

	if _, err := s.execQuick(cmd); err != nil {
		return dbus.MakeFailedError(err)
	}

	time.Sleep(180 * time.Millisecond)
	pl := s.queryMediaPayload(false)
	if b, err := json.Marshal(pl); err == nil {
		js := string(b)
		s.mu.Lock()
		s.lastMedia = js
		s.mu.Unlock()
		if emit != nil {
			_ = emit("MediaUpdated", js)
		}
	}
	return nil
}

// MediaSeek is exposed as org.termux.QsNative.Rish.MediaSeek.
func (s *Service) MediaSeek(posSec int64) *dbus.Error {
	_ = posSec
	return nil
}

func zenLabelFor(zen int) string {
	switch zen {
	case 1:
		return "Priority Only"
	case 2:
		return "Total Silence"
	case 3:
		return "Alarms Only"
	default:
		return "Off"
	}
}

func parseFocusRaw(raw string) types.FocusPayload {
	zen, notifs := 0, 0
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ZEN:") {
			zen, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "ZEN:")))
		} else if strings.HasPrefix(line, "NOTIFS:") {
			notifs, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "NOTIFS:")))
		}
	}
	return types.FocusPayload{
		Kind:       "focus",
		Available:  true,
		Zen:        zen,
		DND:        zen > 0,
		NotifCount: notifs,
		Label:      zenLabelFor(zen),
	}
}

// FocusStatus is exposed as org.termux.QsNative.Rish.FocusStatus.
func (s *Service) FocusStatus() (string, *dbus.Error) {
	raw, err := s.execQuick("echo ZEN:$(settings get global zen_mode 2>/dev/null); echo NOTIFS:$(cmd notification list 2>/dev/null | grep -c '|')")
	if err != nil {
		b, _ := json.Marshal(types.FocusPayload{Kind: "focus", Available: false, Label: "Shizuku Off"})
		return string(b), nil
	}
	b, _ := json.Marshal(parseFocusRaw(raw))
	return string(b), nil
}

// FocusToggle is exposed as org.termux.QsNative.Rish.FocusToggle.
func (s *Service) FocusToggle() (string, *dbus.Error) {
	raw, err := s.execQuick("settings get global zen_mode 2>/dev/null")
	if err != nil {
		b, _ := json.Marshal(types.FocusPayload{Kind: "focus", Available: false, Label: "Shizuku Off"})
		return string(b), nil
	}
	zen, _ := strconv.Atoi(strings.TrimSpace(raw))
	nextCmd := "cmd notification set_dnd priority >/dev/null 2>&1"
	if zen > 0 {
		nextCmd = "cmd notification set_dnd off >/dev/null 2>&1"
	}
	if _, err := s.execQuick(nextCmd); err != nil {
		return "", dbus.MakeFailedError(err)
	}
	time.Sleep(120 * time.Millisecond)
	return s.FocusStatus()
}

// Calendar is exposed as org.termux.QsNative.Rish.Calendar.
func (s *Service) Calendar(days int32) (string, *dbus.Error) {
	if days <= 0 {
		days = 7
	}
	now := time.Now()
	startMs := now.Add(-14 * 24 * time.Hour).UnixMilli()
	endMs := now.Add(time.Duration(days) * 24 * time.Hour).UnixMilli()
	return s.CalendarRange(startMs, endMs)
}

// CalendarRange is exposed as org.termux.QsNative.Rish.CalendarRange.
func (s *Service) CalendarRange(startMs, endMs int64) (string, *dbus.Error) {
	if startMs <= 0 || endMs <= startMs {
		now := time.Now()
		startMs = now.Add(-14 * 24 * time.Hour).UnixMilli()
		endMs = now.Add(90 * 24 * time.Hour).UnixMilli()
	}

	cmd := fmt.Sprintf(
		`content query --uri "content://com.android.calendar/instances/when/%d/%d" --projection title:begin:end:allDay:calendar_id --sort "begin ASC" 2>/dev/null`,
		startMs, endMs,
	)
	raw, err := s.execQuick(cmd)
	pl := types.CalendarPayload{
		Kind:    "calendar",
		OK:      err == nil,
		StartMs: startMs,
		EndMs:   endMs,
		Events:  []types.CalendarEvent{},
	}
	if err == nil {
		for _, line := range strings.Split(raw, "\n") {
			if len(pl.Events) >= 96 {
				break
			}
			line = strings.TrimRight(line, "\r ")
			tp := strings.Index(line, "title=")
			if tp < 0 {
				continue
			}
			cp := strings.LastIndex(line, ", calendar_id=")
			if cp <= tp {
				continue
			}
			ap := strings.LastIndex(line[:cp], ", allDay=")
			if ap <= tp {
				continue
			}
			ep := strings.LastIndex(line[:ap], ", end=")
			if ep <= tp {
				continue
			}
			bp := strings.LastIndex(line[:ep], ", begin=")
			if bp <= tp {
				continue
			}

			title := line[tp+6 : bp]
			if title == "" {
				continue
			}
			beginMs, _ := strconv.ParseInt(line[bp+8:ep], 10, 64)
			var evEndMs int64
			endVal := line[ep+6 : ap]
			if !strings.HasPrefix(endVal, "NULL") {
				evEndMs, _ = strconv.ParseInt(endVal, 10, 64)
			}
			allDay, _ := strconv.Atoi(line[ap+9 : cp])
			calID, _ := strconv.Atoi(line[cp+14:])

			pl.Events = append(pl.Events, types.CalendarEvent{
				Title:   title,
				BeginMs: beginMs,
				EndMs:   evEndMs,
				AllDay:  allDay != 0,
				CalID:   calID,
			})
		}
	}
	b, _ := json.Marshal(pl)
	return string(b), nil
}
