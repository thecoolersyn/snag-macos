//go:build windows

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
	"path/filepath"
	"strings"
	"time"

	"snag/internal/winapi"
)

func (c *Core) fetchAndApply() (string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Minute)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "snag/"+appVersion)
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

	var exeAsset, sums *ghAsset
	for i, a := range rel.Assets {
		switch {
		case strings.EqualFold(a.Name, "snag.exe"):
			exeAsset = &rel.Assets[i]
		case checksumAssetName(a.Name, false):
			sums = &rel.Assets[i]
		}
	}
	if exeAsset == nil {
		return rel.Tag, errors.New("the release has no Snag.exe")
	}
	// asset digests only exist on newer releases
	want := strings.TrimPrefix(exeAsset.Digest, "sha256:")
	if want == "" && sums != nil {
		want = fetchSum(ctx, client, sums.URL, exeAsset.Name)
	}
	if want == "" {
		return rel.Tag, errors.New("the release has no checksum, not installing it")
	}

	exe, err := os.Executable()
	if err != nil {
		return rel.Tag, err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	f, err := os.CreateTemp(filepath.Dir(exe), ".snag-update-*.new")
	if err != nil {
		return rel.Tag, fmt.Errorf("can't write next to Snag.exe: %w", err)
	}
	tmp := f.Name()
	req, err = http.NewRequestWithContext(ctx, "GET", exeAsset.URL, nil)
	if err != nil {
		return rel.Tag, err
	}
	req.Header.Set("User-Agent", "snag/"+appVersion)
	const maxUpdateSize = 256 << 20
	resp, err = client.Do(req)
	if err != nil {
		return rel.Tag, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return rel.Tag, fmt.Errorf("download answered %s", resp.Status)
	}
	if resp.ContentLength > maxUpdateSize {
		return rel.Tag, fmt.Errorf("update is larger than %d bytes", maxUpdateSize)
	}
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxUpdateSize+1))
	if err == nil && written > maxUpdateSize {
		err = fmt.Errorf("update is larger than %d bytes", maxUpdateSize)
	}
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return rel.Tag, err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		os.Remove(tmp)
		return rel.Tag, errors.New("the download didn't match its checksum, skipped it")
	}

	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(tmp)
		return rel.Tag, err
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(old, exe)
		return rel.Tag, err
	}
	b, _ := json.Marshal(WhatsNew{Version: strings.TrimPrefix(rel.Tag, "v"), Notes: rel.Body})
	os.WriteFile(filepath.Join(c.dataDir, "whatsnew.json"), b, 0o644)
	slog.Info("update ready", "from", appVersion, "to", rel.Tag)
	c.setUpdate(func(s *UpdateState) { s.Ready = true })
	c.toast("info", "Snag "+strings.TrimPrefix(rel.Tag, "v")+" is ready, restart to finish")
	return rel.Tag, nil
}

func (c *Core) restartForUpdate() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := winapi.RunAfterExit(winapi.AfterExitAction{Kind: winapi.AfterExitLaunch, Path: exe}); err != nil {
		return err
	}
	go c.app.Quit()
	return nil
}
