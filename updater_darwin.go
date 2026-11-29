//go:build darwin

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// appBundlePath walks up from Contents/MacOS/Snag to the .app directory.
func appBundlePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	dir := filepath.Clean(filepath.Dir(exe))
	for i := 0; i < 6; i++ {
		if filepath.Ext(dir) == ".app" {
			return dir, nil
		}
		dir = filepath.Dir(dir)
	}
	return "", errors.New("not running from a .app bundle")
}

func (c *Core) fetchAndApply() (string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Minute)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "snag/"+appVersion+" (macOS)")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("couldn't reach GitHub: %w", err)
	}
	var rel ghRelease
	err = json.NewDecoder(resp.Body).Decode(&rel)
	resp.Body.Close()
	if resp.StatusCode == 404 {
		return "", errors.New("no releases published yet")
	}
	if err != nil || resp.StatusCode != 200 {
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	if !newerVersion(rel.Tag, appVersion) {
		return rel.Tag, nil
	}

	var asset, sums *ghAsset
	for i, a := range rel.Assets {
		name := strings.ToLower(a.Name)
		switch {
		case checksumAssetName(a.Name, true):
			sums = &rel.Assets[i]
		case strings.HasSuffix(name, ".dmg") && strings.Contains(name, "universal"):
			asset = &rel.Assets[i]
		}
	}
	if asset == nil {
		return rel.Tag, errors.New("the release has no universal macOS dmg")
	}
	want := strings.TrimPrefix(asset.Digest, "sha256:")
	if want == "" && sums != nil {
		want = fetchSum(ctx, client, sums.URL, asset.Name)
	}
	if want == "" {
		return rel.Tag, errors.New("the release has no checksum, not installing it")
	}

	app, err := appBundlePath()
	if err != nil {
		return rel.Tag, err
	}
	tmpDir := filepath.Join(c.dataDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return rel.Tag, err
	}
	f, err := os.CreateTemp(tmpDir, "Snag-update-*.dmg")
	if err != nil {
		return rel.Tag, err
	}
	dmg := f.Name()
	req, err = http.NewRequestWithContext(ctx, "GET", asset.URL, nil)
	if err != nil {
		return rel.Tag, err
	}
	req.Header.Set("User-Agent", "snag/"+appVersion+" (macOS)")
	resp, err = client.Do(req)
	if err != nil {
		return rel.Tag, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return rel.Tag, fmt.Errorf("download answered %s", resp.Status)
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	f.Close()
	if err != nil {
		os.Remove(dmg)
		return rel.Tag, err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		os.Remove(dmg)
		return rel.Tag, errors.New("the download didn't match its checksum, skipped it")
	}

	mount, err := os.MkdirTemp(tmpDir, "mount-")
	if err != nil {
		os.Remove(dmg)
		return rel.Tag, err
	}
	defer os.RemoveAll(mount)
	if out, err := exec.CommandContext(ctx, "hdiutil", "attach", "-nobrowse", "-mountpoint", mount, dmg).CombinedOutput(); err != nil {
		os.Remove(dmg)
		return rel.Tag, fmt.Errorf("mount update: %w: %s", err, out)
	}
	defer func() {
		exec.Command("hdiutil", "detach", mount, "-quiet").Run()
		os.Remove(dmg)
	}()
	staged := fmt.Sprintf("%s.new-%d", app, time.Now().UnixNano())
	os.RemoveAll(staged)
	if out, err := exec.Command("cp", "-R", filepath.Join(mount, "Snag.app"), staged).CombinedOutput(); err != nil {
		return rel.Tag, fmt.Errorf("stage update: %w: %s", err, out)
	}
	backup := app + ".old"
	os.RemoveAll(backup)
	if err := os.Rename(app, backup); err != nil {
		os.RemoveAll(staged)
		return rel.Tag, err
	}
	if err := os.Rename(staged, app); err != nil {
		os.Rename(backup, app)
		return rel.Tag, err
	}
	b, _ := json.Marshal(WhatsNew{Version: strings.TrimPrefix(rel.Tag, "v"), Notes: rel.Body})
	os.WriteFile(filepath.Join(c.dataDir, "whatsnew.json"), b, 0o644)
	slog.Info("update ready", "from", appVersion, "to", rel.Tag, "bundle", app)
	c.setUpdate(func(s *UpdateState) { s.Ready = true })
	c.toast("info", "Snag "+strings.TrimPrefix(rel.Tag, "v")+" is ready, restart to finish")
	return rel.Tag, nil
}

func (c *Core) restartForUpdate() error {
	app, err := appBundlePath()
	if err != nil {
		return err
	}
	if err := startFreshInstance(app, true); err != nil {
		return err
	}
	go c.app.Quit()
	return nil
}
