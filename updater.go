package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"snag/internal/winapi"
)

// set by the release workflow via -ldflags -X
var (
	appVersion = "0.1.0"
	updateRepo = ""
)

type UpdateState struct {
	Available bool   `json:"available"`
	Checking  bool   `json:"checking"`
	Latest    string `json:"latest"`
	Ready     bool   `json:"ready"`
	Error     string `json:"error"`
	CheckedAt int64  `json:"checkedAt"`
}

type WhatsNew struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

type updater struct {
	mu    sync.Mutex
	state UpdateState
	busy  bool
}

type ghAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Body       string    `json:"body"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Assets     []ghAsset `json:"assets"`
}

func newerVersion(tag, cur string) bool {
	parse := func(v string) ([3]int, string) {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		main, pre, _ := strings.Cut(v, "-")
		// Build metadata is ignored by semver precedence.
		main, _, _ = strings.Cut(main, "+")
		var n [3]int
		for i, p := range strings.SplitN(main, ".", 3) {
			n[i], _ = strconv.Atoi(p)
		}
		return n, pre
	}
	a, ap := parse(tag)
	b, bp := parse(cur)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	if ap == bp {
		return false
	}
	if ap == "" {
		return true // a release is newer than its pre-release
	}
	if bp == "" {
		return false
	}
	ai, bi := strings.Split(ap, "."), strings.Split(bp, ".")
	for i := 0; i < len(ai) && i < len(bi); i++ {
		an, aErr := strconv.Atoi(ai[i])
		bn, bErr := strconv.Atoi(bi[i])
		switch {
		case aErr == nil && bErr == nil:
			if an != bn {
				return an > bn
			}
		case aErr == nil:
			return false // numeric identifiers sort below non-numeric ones
		case bErr == nil:
			return true
		default:
			if ai[i] != bi[i] {
				return ai[i] > bi[i]
			}
		}
	}
	return len(ai) > len(bi)
}

func (c *Core) updateState() UpdateState {
	c.upd.mu.Lock()
	defer c.upd.mu.Unlock()
	s := c.upd.state
	s.Available = updateRepo != ""
	return s
}

func (c *Core) setUpdate(fn func(*UpdateState)) {
	c.upd.mu.Lock()
	fn(&c.upd.state)
	c.upd.mu.Unlock()
	c.emit("update", c.updateState())
}

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Snag`

// the installer only writes the version once, so installed apps would show it forever after a self update
func syncInstalledVersion() {
	loc, err := winapi.RegReadString(uninstallKey, "InstallLocation")
	if err != nil || loc == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Clean(filepath.Dir(exe)), filepath.Clean(loc)) {
		return
	}
	if v, _ := winapi.RegReadString(uninstallKey, "DisplayVersion"); v == appVersion {
		return
	}
	if err := winapi.RegWrite(uninstallKey, winapi.RegValue{Name: "DisplayVersion", Str: appVersion}); err != nil {
		slog.Warn("update installed version", "err", err)
	}
}

func cleanupOldExe() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".old")
		os.Remove(exe + ".new")
	}
}

func (c *Core) updateLoop() {
	select {
	case <-c.ctx.Done():
		return
	case <-time.After(20 * time.Second):
	}
	for {
		if c.store.Get().AutoUpdate {
			c.checkUpdate(false)
		}
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}

func (c *Core) checkUpdate(manual bool) error {
	if updateRepo == "" {
		return errors.New("updates come with release builds from GitHub")
	}
	c.upd.mu.Lock()
	if c.upd.busy || c.upd.state.Ready {
		c.upd.mu.Unlock()
		return nil
	}
	c.upd.busy = true
	c.upd.mu.Unlock()
	defer func() {
		c.upd.mu.Lock()
		c.upd.busy = false
		c.upd.mu.Unlock()
	}()
	c.setUpdate(func(s *UpdateState) { s.Checking, s.Error = true, "" })
	latest, err := c.fetchAndApply()
	c.setUpdate(func(s *UpdateState) {
		s.Checking, s.CheckedAt = false, time.Now().UnixMilli()
		if latest != "" {
			s.Latest = latest
		}
		if err != nil {
			s.Error = err.Error()
		}
	})
	if err != nil {
		slog.Warn("update", "err", err)
		if manual {
			return err
		}
	}
	return nil
}

// Releases now carry per-platform checksum files; the old shared name is kept
// as a fallback for releases published before the split.
func checksumAssetName(name string, mac bool) bool {
	n := strings.ToLower(name)
	if mac {
		return n == "checksums-macos.txt" || n == "checksums.txt"
	}
	return n == "checksums-windows.txt" || n == "checksums.txt"
}

func fetchSum(ctx context.Context, client *http.Client, url, name string) string {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "snag/"+appVersion)
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.EqualFold(strings.TrimPrefix(f[1], "*"), name) {
			return f[0]
		}
	}
	return ""
}

func (c *Core) whatsNew() *WhatsNew {
	s := c.store.Get()
	if s.LastVersion == appVersion {
		return nil
	}
	first := s.LastVersion == ""
	s.LastVersion = appVersion
	c.store.Set(s)
	if first {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(c.dataDir, "whatsnew.json"))
	if err != nil {
		return nil
	}
	var w WhatsNew
	if json.Unmarshal(b, &w) != nil || w.Version != strings.TrimPrefix(appVersion, "v") {
		return nil
	}
	return &w
}
