package rish

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxArtCacheFiles = 50

func artCacheDir() string {
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "quickshell", "art")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "quickshell", "art")
}

func artDexPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "qs-media-art.dex")
}

func artCachePath(pkg, title, artist string) string {
	sum := sha256.Sum256([]byte(pkg + "\x00" + title + "\x00" + artist))
	return filepath.Join(artCacheDir(), hex.EncodeToString(sum[:8])+".png")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func pruneArtCache(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= maxArtCacheFiles {
		return
	}
	type fileAge struct {
		path string
		mod  time.Time
	}
	files := make([]fileAge, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		if info, err := ent.Info(); err == nil {
			files = append(files, fileAge{
				path: filepath.Join(dir, ent.Name()),
				mod:  info.ModTime(),
			})
		}
	}
	if len(files) <= maxArtCacheFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].mod.Before(files[j].mod)
	})
	for i := 0; i < len(files)-maxArtCacheFiles; i++ {
		_ = os.Remove(files[i].path)
	}
}

func downloadArtURI(rawURL, outPath string) bool {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil || len(data) < 64 {
		return false
	}
	tmp := outPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return false
	}
	if err := os.Rename(tmp, outPath); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	return true
}

func fetchMediaArt(pipe *Pipe, pkg, title, artist string) string {
	if title == "" && artist == "" {
		return ""
	}
	outPath := artCachePath(pkg, title, artist)
	if info, err := os.Stat(outPath); err == nil && info.Size() > 0 {
		return outPath
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}

	dex := artDexPath()
	dexInfo, err := os.Stat(dex)
	if err != nil || dexInfo.IsDir() {
		return ""
	}
	if dexInfo.Mode().Perm()&0o222 != 0 {
		_ = os.Chmod(dex, 0o400)
	}

	cmd := fmt.Sprintf(
		"/system/bin/app_process -Djava.class.path=%s /system/bin MediaArtHelper %s %s 2>/dev/null; [ -f %s ] && chmod 0644 %s 2>/dev/null || true",
		shellQuote(dex), shellQuote(outPath), shellQuote(pkg), shellQuote(outPath), shellQuote(outPath),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	raw, execErr := pipe.Exec(ctx, cmd)
	cancel()
	if execErr != nil {
		return ""
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "OK:") {
			if info, err := os.Stat(outPath); err == nil && info.Size() > 0 {
				pruneArtCache(dir)
				return outPath
			}
		} else if strings.HasPrefix(line, "URI:") {
			uri := strings.TrimSpace(strings.TrimPrefix(line, "URI:"))
			if downloadArtURI(uri, outPath) {
				pruneArtCache(dir)
				return outPath
			}
		}
	}
	return ""
}
