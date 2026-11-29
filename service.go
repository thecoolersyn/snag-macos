package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"snag/internal/ai"
	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/helper"
	"snag/internal/jobs"
	"snag/internal/library"
	"snag/internal/platform"
	"snag/internal/wasapi"
	"snag/internal/winapi"
)

type SnagService struct {
	c *Core
}

func (s *SnagService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.c.start()
	return nil
}

type MediaInfo struct {
	Base  string `json:"base"`
	Token string `json:"token"`
}

type Bootstrap struct {
	Version     string               `json:"version"`
	DataDir     string               `json:"dataDir"`
	Settings    config.Settings      `json:"settings"`
	Status      AppStatus            `json:"status"`
	Media       MediaInfo            `json:"media"`
	Monitors    []winapi.Monitor     `json:"monitors"`
	Encoders    []ffmpeg.Encoder     `json:"encoders"`
	GPUs        []winapi.GPU         `json:"gpus"`
	Update      UpdateState          `json:"update"`
	WhatsNew    *WhatsNew            `json:"whatsNew"`
	Features    ffmpeg.Features      `json:"features"`
	Clips       []library.Clip       `json:"clips"`
	Folders     []library.Folder     `json:"folders"`
	Jobs        []jobs.Job           `json:"jobs"`
	Platform    platform.Info        `json:"platform"`
	Permissions platform.Permissions `json:"permissions"`
}

func (s *SnagService) GetBootstrap() Bootstrap {
	c := s.c
	return Bootstrap{
		Version:     appVersion,
		DataDir:     c.dataDir,
		Settings:    masked(c.store.Get()),
		Status:      c.Status(),
		Media:       MediaInfo{Base: c.media.Base, Token: c.media.Token()},
		Monitors:    winapi.Monitors(),
		Encoders:    c.Encoders(),
		GPUs:        winapi.GPUs(),
		Update:      c.updateState(),
		WhatsNew:    c.whatsNew(),
		Features:    c.Features(),
		Clips:       c.lib.List(),
		Folders:     c.lib.Folders(),
		Jobs:        c.jobs.List(),
		Platform:    platform.Current().Info(),
		Permissions: platform.Current().Capture().Permissions(),
	}
}

func (s *SnagService) GetStatus() AppStatus { return s.c.Status() }

func (s *SnagService) GetSettings() config.Settings { return masked(s.c.store.Get()) }

// Secrets never go to the UI: the AI key is replaced by a marker and the
// Catbox userhash by a boolean "configured" flag.
func masked(cfg config.Settings) config.Settings {
	if cfg.AIKey != "" {
		cfg.AIKey = "saved"
	}
	cfg.CatboxUserhashSet = cfg.CatboxUserhash != ""
	cfg.CatboxUserhash = ""
	return cfg
}

func (s *SnagService) SaveSettings(next config.Settings) (config.Settings, error) {
	// Hold applyMu across the persist + enqueue so concurrent saves are
	// numbered in the same order in which they are written to disk. The single
	// settings worker then applies them in that exact order (WIN-012).
	s.c.applyMu.Lock()
	prev := s.c.store.Get()
	// The UI only ever sees masked values, so preserve both stored credentials.
	next.AIKey = prev.AIKey
	next.CatboxUserhash = prev.CatboxUserhash
	next.CatboxUserhashSet = prev.CatboxUserhash != ""
	// don't send a groq key to gemini
	if next.AIProvider != prev.AIProvider {
		next.AIKey = ""
	}
	saved, err := s.c.store.Set(next)
	if err != nil {
		s.c.applyMu.Unlock()
		return masked(prev), err
	}
	queueErr := s.c.enqueueApplyLocked(applyRequest{prev: prev, next: saved})
	s.c.applyMu.Unlock()
	if queueErr != nil {
		// The settings were persisted; tell the UI that applying them failed
		// rather than silently leaving stale runtime state.
		return masked(saved), queueErr
	}
	return masked(saved), nil
}

type Estimate struct {
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Kbps     int     `json:"kbps"`
	MBPerMin float64 `json:"mbPerMin"`
	BufferMB float64 `json:"bufferMB"`
}

func (s *SnagService) EstimateBitrate(cfg config.Settings) Estimate {
	cfg.Normalize()
	m := winapi.MonitorAt(cfg.Monitor)
	w, h := m.Width, m.Height
	ow, oh := cfg.OutputSize(w, h)
	kbps := cfg.BitrateKbps(ow, oh)
	total := float64(kbps)
	if cfg.CaptureSystemAudio {
		total += 160
	}
	if cfg.CaptureMic {
		total += 160
	}
	mbMin := total * 60 / 8 / 1024
	return Estimate{Width: ow, Height: oh, Kbps: kbps, MBPerMin: mbMin, BufferMB: mbMin * float64(cfg.BufferSeconds) / 60}
}

func (s *SnagService) StartBuffer()   { s.c.rec.Start() }
func (s *SnagService) StopBuffer()    { s.c.rec.Stop() }
func (s *SnagService) SaveClip()      { go s.c.saveFull() }
func (s *SnagService) SaveShortClip() { go s.c.saveShort() }
func (s *SnagService) AddBookmark()   { s.c.addMark() }

func (s *SnagService) DownloadFFmpeg() error { return s.c.download() }

func (s *SnagService) DownloadVoice() error { return s.c.downloadVoice() }

func (s *SnagService) ReprobeEncoders() []ffmpeg.Encoder {
	s.c.probeTools(true)
	return s.c.Encoders()
}

type AudioDevices struct {
	Outputs []wasapi.Device `json:"outputs"`
	Inputs  []wasapi.Device `json:"inputs"`
}

func (s *SnagService) ListAudioDevices() AudioDevices {
	out, _ := wasapi.List(false)
	in, _ := wasapi.List(true)
	if out == nil {
		out = []wasapi.Device{}
	}
	if in == nil {
		in = []wasapi.Device{}
	}
	return AudioDevices{Outputs: out, Inputs: in}
}

func (s *SnagService) ListMonitors() []winapi.Monitor { return winapi.Monitors() }

// ListWindows is used by the macOS capture-target picker. On Windows it is empty.
func (s *SnagService) ListWindows() []helper.Window {
	if runtime.GOOS != "darwin" {
		return []helper.Window{}
	}
	return helper.ListWindows()
}

func (s *SnagService) ListClips() []library.Clip { return s.c.lib.List() }

func (s *SnagService) UpdateClip(id string, p library.Patch) (library.Clip, error) {
	return s.c.lib.Update(id, p)
}

func (s *SnagService) UpdateClips(ids []string, p library.Patch) error {
	return s.c.lib.UpdateMany(ids, p)
}

func (s *SnagService) DeleteClips(ids []string) error { return s.c.lib.Delete(ids) }

func (s *SnagService) ListFolders() []library.Folder { return s.c.lib.Folders() }

func (s *SnagService) CreateFolder(name string) (library.Folder, error) {
	f, err := s.c.lib.CreateFolder(name)
	s.c.emit("folders:changed", s.c.lib.Folders())
	return f, err
}

func (s *SnagService) RenameFolder(id, name string) (library.Folder, error) {
	f, err := s.c.lib.RenameFolder(id, name)
	s.c.emit("folders:changed", s.c.lib.Folders())
	return f, err
}

func (s *SnagService) DeleteFolder(id string) error {
	err := s.c.lib.DeleteFolder(id)
	s.c.emit("folders:changed", s.c.lib.Folders())
	return err
}

func (s *SnagService) Rescan() {
	cfg := s.c.store.Get()
	s.c.lib.Scan(cfg.ClipsDir, cfg.ExportsPath())
}

func (s *SnagService) CopyClip(id string) error {
	c, ok := s.c.lib.Get(id)
	if !ok {
		return errors.New("clip not found")
	}
	return platform.Current().Clipboard().CopyFiles(c.Path)
}

// pathWithinRoots accepts a path only when it lives under one of Snag's own
// folders. Paths arrive from the webview, so an unrestricted OpenPath/CopyPath
// would let a compromised renderer inspect or launch arbitrary files.
func pathWithinRoots(path string, roots []string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		ra, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(ra, abs)
		if err != nil || filepath.IsAbs(rel) || rel == ".." ||
			strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			continue
		}
		return true
	}
	return false
}

func (s *SnagService) checkedPath(path string) (string, error) {
	cfg := s.c.store.Get()
	roots := []string{
		cfg.ClipsDir,
		cfg.ExportsPath(),
		cfg.VoiceDir,
		cfg.FFmpegInstallDir(s.c.dataDir),
		s.c.dataDir,
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if !pathWithinRoots(abs, roots) {
		return "", errors.New("path is outside Snag's folders")
	}
	return abs, nil
}

func (s *SnagService) CopyPath(path string) error {
	checked, err := s.checkedPath(path)
	if err != nil {
		return err
	}
	return platform.Current().Clipboard().CopyFiles(checked)
}

func (s *SnagService) PreviewFileName(cfg config.Settings) string {
	cfg.Normalize()
	full := cfg.ClipPath("Roblox", cfg.BufferSeconds, time.Now()) + ".mp4"
	if rel, err := filepath.Rel(cfg.ClipsDir, full); err == nil {
		return rel
	}
	return filepath.Base(full)
}

func (s *SnagService) PreviewSound(cfg config.Settings) {
	cfg.Normalize()
	cfg.SaveSound = true
	playCue(cfg, "save")
}

func (s *SnagService) PickSoundFile() (string, error) {
	return s.c.app.Dialog.OpenFile().CanChooseFiles(true).AddFilter("WAV audio", "*.wav").SetTitle("Choose a save sound").PromptForSingleSelection()
}

// bypass the focus check, snag is focused when you click test
func (s *SnagService) TestOverlay() {
	cfg := s.c.store.Get()
	winapi.ShowToast(winapi.ToastSuccess, "Clip saved", "Roblox, 60 seconds", cfg.OverlayCorner, winapi.MonitorAt(cfg.Monitor))
}

func (s *SnagService) GetWaveform(id string, track int, buckets int) ([]float32, error) {
	return s.c.lib.Waveform(id, track, buckets)
}

func (s *SnagService) RevealClip(id string) error {
	c, ok := s.c.lib.Get(id)
	if !ok {
		return errors.New("clip not found")
	}
	return s.c.app.Env.OpenFileManager(c.Path, true)
}

func (s *SnagService) RevealPath(path string) error {
	checked, err := s.checkedPath(path)
	if err != nil {
		return err
	}
	return s.c.app.Env.OpenFileManager(checked, true)
}

func (s *SnagService) OpenClipsFolder() error {
	dir := s.c.store.Get().ClipsDir
	os.MkdirAll(dir, 0o755)
	return s.c.app.Env.OpenFileManager(dir, false)
}

func (s *SnagService) OpenPath(path string) error {
	checked, err := s.checkedPath(path)
	if err != nil {
		return err
	}
	return s.c.app.Env.OpenFileManager(checked, false)
}

func (s *SnagService) Export(o jobs.ExportOptions) (jobs.Job, error) {
	c, ok := s.c.lib.Get(o.ClipID)
	if !ok {
		return jobs.Job{}, errors.New("clip not found")
	}
	src := jobs.Source{ID: c.ID, Path: c.Path, Title: c.Title, Size: c.Size, Duration: c.Duration, Width: c.Width, Height: c.Height, FPS: c.FPS, Tracks: len(c.Tracks)}
	return s.c.jobs.Submit(src, o)
}

func (s *SnagService) ListJobs() []jobs.Job { return s.c.jobs.List() }
func (s *SnagService) CancelJob(id string)  { s.c.jobs.Cancel(id) }
func (s *SnagService) ClearJobs()           { s.c.jobs.ClearFinished() }

func (s *SnagService) PickFolder(start string) (string, error) {
	d := s.c.app.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).SetTitle("Choose folder")
	if start != "" {
		d = d.SetDirectory(start)
	}
	return d.PromptForSingleSelection()
}

func (s *SnagService) PickFFmpeg() (string, error) {
	return s.c.app.Dialog.OpenFile().CanChooseFiles(true).AddFilter("ffmpeg.exe", "ffmpeg.exe").SetTitle("Locate ffmpeg.exe").PromptForSingleSelection()
}

func (s *SnagService) Quit() { s.c.app.Quit() }

func (s *SnagService) ShrinkClips(ids []string) int {
	if !s.c.canShrink() {
		s.c.toast("info", "Shrinking waits until capturing stops")
		return 0
	}
	n := 0
	for _, id := range ids {
		if src, ok := s.c.shrinkSource(id); ok {
			s.c.jobs.SubmitShrink(src)
			n++
		}
	}
	return n
}

func (s *SnagService) MergeClips(ids []string, name string) (jobs.Job, error) {
	var srcs []jobs.Source
	for _, id := range ids {
		if src, ok := s.c.shrinkSource(id); ok {
			srcs = append(srcs, src)
		}
	}
	return s.c.jobs.SubmitMerge(srcs, name)
}

func (s *SnagService) TakeScreenshot() { go s.c.screenshot() }

func (s *SnagService) DescribeClip(id string) (library.Clip, error) { return s.c.describeClip(id) }

func (s *SnagService) TranscribeClip(id string) (library.Clip, error) { return s.c.transcribeClip(id) }

func (s *SnagService) AIProviders() []ai.Provider { return ai.Providers }

func (s *SnagService) SetAIKey(key string) error {
	in, err := loadSecrets(s.c.store.Get(), platform.Current().Secrets())
	if err != nil {
		return err
	}
	in.AIKey = strings.TrimSpace(key)
	return saveSecrets(s.c.store, platform.Current().Secrets(), in)
}

// SetCatboxUserHash stores the hash through the OS secret backend. The UI
// receives only a boolean flag, never the hash itself.
func (s *SnagService) SetCatboxUserHash(hash string) error {
	in, err := loadSecrets(s.c.store.Get(), platform.Current().Secrets())
	if err != nil {
		return err
	}
	in.CatboxUserhash = strings.TrimSpace(hash)
	return saveSecrets(s.c.store, platform.Current().Secrets(), in)
}

func (s *SnagService) UploadClip(id string) (jobs.Job, error) { return s.c.uploadClip(id, "") }

func (s *SnagService) CopyText(text string) error {
	return platform.Current().Clipboard().CopyText(text)
}

func (s *SnagService) RepairClip(id string) (library.Clip, error) { return s.c.repairClip(id) }

func (s *SnagService) ListUploaders() []UploaderInfo { return s.c.listUploaders() }

func (s *SnagService) ImportUploader() (*UploaderInfo, error) {
	p, err := s.c.app.Dialog.OpenFile().CanChooseFiles(true).AddFilter("ShareX custom uploader", "*.sxcu;*.json").SetTitle("Import a custom uploader").PromptForSingleSelection()
	if err != nil || p == "" {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	u, err := s.c.importUploader(b)
	return &u, err
}

func (s *SnagService) ImportUploaderText(text string) (UploaderInfo, error) {
	return s.c.importUploader([]byte(text))
}

func (s *SnagService) DeleteUploader(id string) error { return s.c.deleteUploader(id) }

func (s *SnagService) CheckUpdate() (UpdateState, error) {
	err := s.c.checkUpdate(true)
	return s.c.updateState(), err
}

func (s *SnagService) RestartToUpdate() error { return s.c.restartForUpdate() }

func (s *SnagService) Diagnostics() string { return s.c.diagnostics() }

func (s *SnagService) OpenLogFolder() error {
	return s.c.app.Env.OpenFileManager(logPath(s.c.dataDir), true)
}

func (s *SnagService) GetEncoders() []ffmpeg.Encoder { return s.c.Encoders() }

// RequestPermission asks the OS for Screen Recording or Microphone access.
// It is exposed so the first-run screen can request rather than only explain.
// needsRelaunch also covers the common case where the app was already
// granted but the helper was not: a fresh process is required before SCK
// sees the change.
func needsRelaunch(kind string, before, after platform.Permissions) bool {
	if shouldRelaunch(kind, before, after) {
		return true
	}
	if kind == "screen-helper" {
		return !before.ScreenHelper && after.ScreenHelper
	}
	return kind == "screen" && after.ScreenApp && !after.ScreenHelper
}

// shouldRelaunch is true only when a permission changed from not-granted to
// granted. macOS needs a new process for that change to affect capture.
func shouldRelaunch(kind string, before, after platform.Permissions) bool {
	if kind == "mic" {
		return before.Microphone != platform.Granted && after.Microphone == platform.Granted
	}
	return before.ScreenRecording != platform.Granted && after.ScreenRecording == platform.Granted
}

func (s *SnagService) RequestPermission(kind string) error {
	before := platform.Current().Capture().Permissions()
	if err := platform.Current().Capture().RequestPermission(kind); err != nil {
		return err
	}
	// A newly granted permission only takes effect in a fresh process.
	// Wait briefly for the TCC change, then relaunch automatically so the
	// user does not have to quit and reopen the app by hand.
	go func() {
		for i := 0; i < 12; i++ {
			time.Sleep(500 * time.Millisecond)
			after := platform.Current().Capture().Permissions()
			if needsRelaunch(kind, before, after) {
				s.c.toast("info", "Permission granted — restarting Snag")
				time.Sleep(900 * time.Millisecond)
				if err := relaunchApp(); err == nil {
					// The new process must have time to claim its resources before
					// the old one releases them; --fresh-instance prevents the
					// single-instance handoff from cancelling the new launch.
					time.Sleep(900 * time.Millisecond)
					s.c.app.Quit()
				} else {
					slog.Warn("relaunch", "err", err)
				}
				return
			}
		}
	}()
	return nil
}
