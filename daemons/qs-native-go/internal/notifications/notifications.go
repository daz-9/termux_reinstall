package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/godbus/dbus/v5"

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
	rishPipe *rish.Pipe
	emitFn   func(signal string, values ...any) error
	lastJSON string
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
	out, err := exec.CommandContext(cctx, bin).Output()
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

func (s *Service) listViaRish(ctx context.Context) []types.NotificationItem {
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	out, err := s.rishPipe.Exec(cctx, "dumpsys notification --noredact")
	cancel()
	if err != nil {
		return []types.NotificationItem{}
	}

	type sigKey struct{ pkg, title, body string }
	seen := make(map[sigKey]struct{})
	items := []types.NotificationItem{}

	var curPkg, curKey, curTitle, curBody string
	inRec := false
	flush := func() {
		if !inRec {
			return
		}
		inRec = false
		if curTitle == "" && curBody == "" {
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
		items = append(items, types.NotificationItem{
			Key:   curKey,
			Pkg:   curPkg,
			App:   lbl,
			Title: title,
			Body:  curBody,
		})
	}

	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "NotificationRecord(") {
			flush()
			curPkg, curKey, curTitle, curBody = "", "", "", ""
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
		if strings.HasPrefix(trimmed, "android.title=") {
			if m := reParenVal.FindStringSubmatch(trimmed); len(m) == 2 && m[1] != "null" {
				curTitle = m[1]
			}
		} else if strings.HasPrefix(trimmed, "android.text=") {
			if m := reParenVal.FindStringSubmatch(trimmed); len(m) == 2 && m[1] != "null" {
				curBody = m[1]
			}
		}
	}
	flush()
	if len(items) > 25 {
		items = items[:25]
	}
	return items
}

func (s *Service) queryList(ctx context.Context) types.NotificationsPayload {
	if items, ok := s.listViaTermuxAPI(ctx); ok {
		return types.NotificationsPayload{
			OK:            true,
			Notifications: items,
			Source:        "termux-api",
		}
	}
	return types.NotificationsPayload{
		OK:            true,
		Notifications: s.listViaRish(ctx),
		Source:        "rish",
	}
}

// Run polls notifications every 10s and emits NotificationsUpdated when changed.
func (s *Service) Run(ctx context.Context, emit func(signal string, values ...any) error) {
	s.emitFn = emit
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			pl := s.queryList(ctx)
			b, err := json.Marshal(pl)
			if err != nil {
				continue
			}
			js := string(b)
			if js != s.lastJSON {
				s.lastJSON = js
				_ = emit("NotificationsUpdated", js)
			}
		}
	}
}

// List is exposed as org.termux.QsNative.Notifications.List.
func (s *Service) List() (string, *dbus.Error) {
	pl := s.queryList(context.Background())
	b, err := json.Marshal(pl)
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return string(b), nil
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
	if s.emitFn != nil {
		b, _ := json.Marshal(types.NotificationsPayload{OK: true, Notifications: []types.NotificationItem{}, Source: "rish"})
		_ = s.emitFn("NotificationsUpdated", string(b))
	}
	return nil
}
