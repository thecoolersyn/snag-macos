package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"snag/internal/platform"
	"snag/internal/winapi"
)

// redactPath keeps local usernames out of diagnostics that get pasted publicly.
func redactPath(path string) string {
	if path == "" {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(os.PathSeparator)) {
		return "~/" + filepath.ToSlash(strings.TrimPrefix(path, home+string(os.PathSeparator)))
	}
	return filepath.Base(path)
}

var (
	// Log lines are free-form slog text, so scrub the common ways an absolute
	// path or a credential can be embedded in them.
	windowsAbsPath = regexp.MustCompile(`[A-Za-z]:\\{1}[^\s"'\r\n]+`)
	unixHomePath   = regexp.MustCompile(`/(?:Users|home)/[^\s"'\r\n]+`)
	secretKV       = regexp.MustCompile(`(?i)\b(api[_-]?key|token|secret|password|authorization|userhash)\s*[=:]\s*\S+`)
)

func redactLogLine(line string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		line = strings.ReplaceAll(line, home, "~")
	}
	line = windowsAbsPath.ReplaceAllString(line, "<path>")
	line = unixHomePath.ReplaceAllString(line, "<path>")
	return secretKV.ReplaceAllString(line, "$1=<redacted>")
}

// never include keys here, this gets pasted into public issues
func (c *Core) diagnostics() string {
	s := c.store.Get()
	st := c.Status()
	var b strings.Builder
	line := func(k string, v any) { fmt.Fprintf(&b, "%-14s %v\n", k+":", v) }
	b.WriteString("Snag diagnostics\n\n")
	line("snag", appVersion)
	p := platform.Current()
	line("platform", string(p.ID()))
	line("os", p.Info().Version)
	line("chip", orNone(p.Info().Chip))
	line("arch", p.Info().Arch)
	line("bundle", orNone(redactPath(p.Info().BundlePath)))
	line("signer", orNone(p.Info().Signer))
	line("go", runtime.Version())
	line("ffmpeg", orNone(st.FFmpeg.Version))
	for _, g := range winapi.GPUs() {
		line("gpu", g.Name+", driver "+g.Driver)
	}
	for _, m := range winapi.Monitors() {
		line("display", fmt.Sprintf("%dx%d%s", m.Width, m.Height, map[bool]string{true: " (main)"}[m.Primary]))
	}
	perms := p.Capture().Permissions()
	line("screen recording", perms.ScreenRecording)
	line("  app", perms.ScreenApp)
	line("  helper", perms.ScreenHelper)
	line("microphone", perms.Microphone)
	if encs, err := p.Capture().Probe(); err == nil {
		for _, e := range encs {
			line("videotoolbox", fmt.Sprintf("%s hardware=%v %s", e.Name, e.Hardware, orNone(e.Detail)))
		}
	}
	b.WriteString("\nencoders\n")
	for _, e := range c.Encoders() {
		state := "ok"
		if !e.Available {
			state = orNone(e.Error)
		}
		fmt.Fprintf(&b, "  %-12s %s\n", e.Name, state)
	}
	r := st.Recorder
	b.WriteString("\ncapture\n")
	line("  state", r.State)
	line("  pipeline", orNone(r.Pipeline))
	line("  encoder", orNone(r.Encoder))
	line("  output", fmt.Sprintf("%dx%d at %d fps, %d kbps", r.Width, r.Height, r.FPS, r.Kbps))
	line("  tracks", strings.Join(r.Tracks, ", "))
	if r.Error != "" {
		line("  error", r.Error)
	}
	if r.Warning != "" {
		line("  warning", r.Warning)
	}
	b.WriteString("\nsettings\n")
	line("  video", fmt.Sprintf("%s %s, %s, %d fps, %s quality", s.Encoder, s.Codec, s.Resolution, s.FPS, s.Quality))
	line("  clips", fmt.Sprintf("%ds buffer, on disk %v, merge %v", s.BufferSeconds, s.BufferOnDisk, s.MergeOverlaps))
	line("  audio", fmt.Sprintf("system %v, mic %v, discord split %v", s.CaptureSystemAudio, s.CaptureMic, s.SeparateVoice))
	line("  smart mode", s.SmartMode)
	line("  ai", orNone(s.AIProvider))
	if len(st.HotkeyErrors) > 0 {
		line("  hotkeys", strings.Join(st.HotkeyErrors, "; "))
	}
	b.WriteString("\nrecent log\n")
	for _, l := range logTail.tail(40) {
		b.WriteString("  " + redactLogLine(l) + "\n")
	}
	return b.String()
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
