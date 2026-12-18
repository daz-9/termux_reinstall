package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/cmdutil"
	"github.com/termux-reinstall/qs-native-go/internal/rish"
	"github.com/termux-reinstall/qs-native-go/internal/types"
)

var appNames = map[string]string{
	"com.termux":                              "Termux",
	"com.termux.x11":                          "Termux:X11",
	"com.android.systemui":                    "System UI",
	"com.google.android.gm":                   "Gmail",
	"com.google.android.apps.messaging":       "Messages",
	"com.google.android.googlequicksearchbox": "Google",
	"org.mozilla.firefox":                     "Firefox",
	"org.fdroid.fdroid":                       "F-Droid",
	"ch.protonmail.android":                   "Proton Mail",
	"com.spotify.music":                       "Spotify",
	"com.whatsapp":                            "WhatsApp",
	"com.discord":                             "Discord",
	"org.telegram.messenger":                  "Telegram",
	"com.samsung.android.forest":              "Digital Wellbeing",
	"com.osp.app.signin":                      "Samsung Account",
}

var (
	reNotifPkg = regexp.MustCompile(`pkg=(\S+)`)
	reNotifKey = regexp.MustCompile(`key=(\S+?)(?::|\s|$)`)
	reParenVal = regexp.MustCompile(`\((.*)\)$`)
)

// Service implements org.termux.QsNative.Notifications on the singular D-Bus socket.
type Service struct {
	rishPipe   *rish.Pipe
	emitFn     func(signal string, values ...any) error
	mu         sync.RWMutex
	lastJSON   string
	lastAt     time.Time
	refreshing bool
}

// New returns a Notifications service.
func New(pipe *rish.Pipe) *Service {
	return &Service{rishPipe: pipe}
}

func appLabel(pkg string) string {
	if lbl, ok := appNames[pkg]; ok {
		return lbl
	}
	if pkg == "" {
		return "Android"
	}
	var last string
	for _, p := range strings.Split(pkg, ".") {
		switch p {
		case "", "com", "org", "net", "io", "android", "apps", "app":
			continue
		default:
			last = p
		}
	}
	if last == "" {
		last = pkg
	}
	words := strings.Split(strings.ReplaceAll(last, "_", " "), " ")
	for i, w := range words {
		if w == "" {
			continue
		}
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

func fmtWhen(whenStr string) string {
	if whenStr == "" {
		return ""
	}
	if len(whenStr) >= 19 {
		if dt, err := time.ParseInLocation("2006-01-02 15:04:05", whenStr[:19], time.Local); err == nil {
			now := time.Now()
			if dt.Year() == now.Year() && dt.Month() == now.Month() && dt.Day() == now.Day() {
				return dt.Format("15:04")
			}
			return dt.Format("2 Jan 15:04")
		}
	}
	if len(whenStr) > 16 {
		return whenStr[:16]
	}
	return whenStr
}

func (s *Service) listViaTermuxAPI(ctx context.Context) ([]types.NotificationItem, bool) {
	bin, err := exec.LookPath("termux-notification-list")
	if err != nil {
		return nil, false
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	out, err := cmdutil.Output(cctx, bin)
	cancel()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return nil, false
	}
	var raw []struct {
		Key         string `json:"key"`
		PackageName string `json:"packageName"`
		Title       string `json:"title"`
		Content     string `json:"content"`
		When        string `json:"when"`
	}
	if json.Unmarshal(out, &raw) != nil {
		return nil, false
	}

	type sortableItem struct {
		item   types.NotificationItem
		sortTS string
	}
	type sigKey struct{ pkg, title, body string }
	seen := make(map[sigKey]struct{}, len(raw))
	items := make([]sortableItem, 0, len(raw))

	for _, it := range raw {
		pkg := strings.TrimSpace(it.PackageName)
		title := strings.TrimSpace(it.Title)
		body := strings.TrimSpace(it.Content)
		if title == "" && body == "" {
			continue
		}
		sig := sigKey{pkg, title, body}
		if _, dup := seen[sig]; dup {
			continue
		}
		seen[sig] = struct{}{}
		lbl := appLabel(pkg)
		if title == "" {
			title = lbl
		}
		whenRaw := strings.TrimSpace(it.When)
		items = append(items, sortableItem{
			item: types.NotificationItem{
				Key:   strings.TrimSpace(it.Key),
				Pkg:   pkg,
				App:   lbl,
				Title: title,
				Body:  body,
				Time:  fmtWhen(whenRaw),
			},
			sortTS: whenRaw,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].sortTS > items[j].sortTS
	})
	if len(items) > 25 {
		items = items[:25]
	}
	outItems := make([]types.NotificationItem, len(items))
	for i := range items {
		outItems[i] = items[i].item
	}
	return outItems, true
}

func fmtWhenMs(ms int64, now time.Time) string {
	if ms <= 0 {
		return ""
	}
	dt := time.UnixMilli(ms).In(now.Location())
	if dt.Year() == now.Year() && dt.Month() == now.Month() && dt.Day() == now.Day() {
		return dt.Format("15:04")
	}
	return dt.Format("2 Jan 15:04")
}

func parseDumpsysNotifications(out string, now time.Time) []types.NotificationItem {
	type sortableItem struct {
		item   types.NotificationItem
		whenMs int64
	}
	type sigKey struct{ pkg, title, body string }
	seen := make(map[sigKey]struct{})
	items := []sortableItem{}

	var curPkg, curKey, curTitle, curBody string
	var curWhenMs int64
	var curGroupSummary bool
	inRec := false
	flush := func() {
		if !inRec {
			return
		}
		inRec = false
		if curGroupSummary || (curTitle == "" && curBody == "") {
			return
		}
		sig := sigKey{curPkg, curTitle, curBody}
		if _, dup := seen[sig]; dup {
			return
		}
		seen[sig] = struct{}{}
		lbl := appLabel(curPkg)
		title := curTitle
		if title == "" {
			title = lbl
		}
		items = append(items, sortableItem{
			item: types.NotificationItem{
				Key:   curKey,
				Pkg:   curPkg,
				App:   lbl,
				Title: title,
				Body:  curBody,
				Time:  fmtWhenMs(curWhenMs, now),
			},
			whenMs: curWhenMs,
		})
	}

	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "NotificationRecord(") {
			flush()
			curPkg, curKey, curTitle, curBody = "", "", "", ""
			curWhenMs = 0
			curGroupSummary = strings.Contains(line, "GROUP_SUMMARY")
			if m := reNotifPkg.FindStringSubmatch(line); len(m) == 2 {
				curPkg = m[1]
			}
			if m := reNotifKey.FindStringSubmatch(line); len(m) == 2 {
				curKey = m[1]
			}
			inRec = true
			continue
		}
		if !inRec {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if curWhenMs == 0 && strings.HasPrefix(trimmed, "when=") {
			val := strings.TrimPrefix(trimmed, "when=")
			if slash := strings.IndexByte(val, '/'); slash >= 0 {
				val = val[:slash]
			}
			if ms, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil && ms > 0 {
				curWhenMs = ms
			}
		} else if curTitle == "" && strings.HasPrefix(trimmed, "android.title=") {
			if m := reParenVal.FindStringSubmatch(trimmed); len(m) == 2 && m[1] != "null" {
				curTitle = m[1]
			}
		} else if curBody == "" && strings.HasPrefix(trimmed, "android.text=") {
			if m := reParenVal.FindStringSubmatch(trimmed); len(m) == 2 && m[1] != "null" {
				curBody = m[1]
			}
		}
	}
	flush()

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].whenMs > items[j].whenMs
	})
	if len(items) > 25 {
		items = items[:25]
	}
	outItems := make([]types.NotificationItem, len(items))
	for i := range items {
		outItems[i] = items[i].item
	}
	return outItems
}

func (s *Service) listViaRish(ctx context.Context, bg bool) ([]types.NotificationItem, bool) {
	if s.rishPipe == nil {
		return nil, false
	}
	cmd := "/system/bin/dumpsys notification --noredact | grep -E 'NotificationRecord\\(|when=|android\\.title=|android\\.text='"
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	var (
		out string
		err error
	)
	if bg {
		out, err = s.rishPipe.ExecBg(cctx, cmd)
	} else {
		out, err = s.rishPipe.Exec(cctx, cmd)
	}
	cancel()
	if err != nil {
		return nil, false
	}
	return parseDumpsysNotifications(out, time.Now()), true
}

func (s *Service) queryList(ctx context.Context, bg bool) types.NotificationsPayload {
	if items, ok := s.listViaRish(ctx, bg); ok {
		return types.NotificationsPayload{
			OK:            true,
			Notifications: items,
			Source:        "rish",
		}
	}
	if items, ok := s.listViaTermuxAPI(ctx); ok {
		return types.NotificationsPayload{
			OK:            true,
			Notifications: items,
			Source:        "termux-api",
		}
	}
	return types.NotificationsPayload{
		OK:            true,
		Notifications: []types.NotificationItem{},
		Source:        "none",
	}
}

func (s *Service) refresh(ctx context.Context, bg bool) (string, error) {
	pl := s.queryList(ctx, bg)
	b, err := json.Marshal(pl)
	if err != nil {
		return "", err
	}
	js := string(b)
	s.mu.Lock()
	changed := js != s.lastJSON
	s.lastJSON = js
	s.lastAt = time.Now()
	emit := s.emitFn
	s.mu.Unlock()
	if changed && emit != nil {
		_ = emit("NotificationsUpdated", js)
	}
	return js, nil
}

func (s *Service) refreshAsync() {
	s.mu.Lock()
	if s.refreshing {
		s.mu.Unlock()
		return
	}
	s.refreshing = true
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			s.refreshing = false
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.refresh(ctx, true)
	}()
}

// Run polls notifications every 10s and emits NotificationsUpdated when changed.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.mu.Lock()
	s.emitFn = emit
	s.mu.Unlock()

	select {
	case <-ctx.Done():
		return
	case <-time.After(1500 * time.Millisecond):
		_, _ = s.refresh(ctx, true)
	}

	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			_, _ = s.refresh(ctx, true)
		}
	}
}

// List is exposed as org.termux.QsNative.Notifications.List.
func (s *Service) List() (string, *dbus.Error) {
	s.mu.RLock()
	cached := s.lastJSON
	age := time.Since(s.lastAt)
	s.mu.RUnlock()

	if cached != "" && age < 15*time.Second {
		if age > 5*time.Second {
			s.refreshAsync()
		}
		return cached, nil
	}

	js, err := s.refresh(context.Background(), false)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return js, nil
}

// Snooze is exposed as org.termux.QsNative.Notifications.Snooze.
func (s *Service) Snooze(key string) *dbus.Error {
	if strings.TrimSpace(key) == "" {
		return dbus.MakeFailedError(fmt.Errorf("empty notification key"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	escaped := "'" + strings.ReplaceAll(key, "'", "'\"'\"'") + "'"
	if _, err := s.rishPipe.Exec(ctx, "cmd notification snooze --for 3600000 "+escaped); err != nil {
		return dbus.MakeFailedError(err)
	}
	s.mu.Lock()
	s.lastAt = time.Time{}
	s.mu.Unlock()
	return nil
}

// Open is exposed as org.termux.QsNative.Notifications.Open.
func (s *Service) Open(pkg string) *dbus.Error {
	if strings.TrimSpace(pkg) == "" {
		return dbus.MakeFailedError(fmt.Errorf("empty package name"))
	}
	monkey, err := exec.LookPath("monkey")
	if err != nil {
		monkey = "/system/bin/monkey"
	}
	if cmd := exec.Command(monkey, "-p", pkg, "-c", "android.intent.category.LAUNCHER", "1"); cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	escaped := "'" + strings.ReplaceAll(pkg, "'", "'\"'\"'") + "'"
	if _, err := s.rishPipe.Exec(ctx, "monkey -p "+escaped+" -c android.intent.category.LAUNCHER 1"); err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

// DismissAll is exposed as org.termux.QsNative.Notifications.DismissAll.
func (s *Service) DismissAll() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = s.rishPipe.Exec(ctx, "service call notification 1")
	b, _ := json.Marshal(types.NotificationsPayload{OK: true, Notifications: []types.NotificationItem{}, Source: "rish"})
	js := string(b)
	s.mu.Lock()
	s.lastJSON = js
	s.lastAt = time.Time{}
	emit := s.emitFn
	s.mu.Unlock()
	if emit != nil {
		_ = emit("NotificationsUpdated", js)
	}
	return nil
}
