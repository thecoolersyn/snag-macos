package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestDefaultsArePlatformSpecific(t *testing.T) {
	d := Defaults()
	if d.BufferOnDisk {
		t.Fatal("default buffer must stay in RAM")
	}
	switch runtime.GOOS {
	case "darwin":
		if !strings.HasSuffix(d.ClipsDir, filepath.Join("Movies", "Snag")) {
			t.Fatalf("macOS clips dir = %q", d.ClipsDir)
		}
		if d.Hotkeys.Screenshot != "Cmd+F8" || d.Hotkeys.Bookmark != "Option+F8" {
			t.Fatalf("macOS hotkeys = %+v", d.Hotkeys)
		}
		want := "h264"
		if runtime.GOARCH == "arm64" {
			want = "hevc"
		}
		if d.Codec != want {
			t.Fatalf("codec = %q, want %q", d.Codec, want)
		}
	case "windows":
		if !strings.HasSuffix(d.ClipsDir, filepath.Join("Videos", "Snag")) {
			t.Fatalf("Windows clips dir = %q", d.ClipsDir)
		}
		if d.Hotkeys.Screenshot != "Ctrl+F8" || d.Hotkeys.Bookmark != "Alt+F8" {
			t.Fatalf("Windows hotkeys = %+v", d.Hotkeys)
		}
	}
}

func TestNormalizeAndBitrate(t *testing.T) {
	s := Defaults()
	s.BufferSeconds = 1
	s.FPS = 999
	s.Codec = "av1"
	s.Normalize()
	if s.BufferSeconds != 10 || s.FPS != 60 || s.Codec != "h264" {
		t.Fatalf("normalize failed: %+v", s)
	}
	h264 := s.BitrateKbps(1920, 1080)
	s.Codec = "hevc"
	hevc := s.BitrateKbps(1920, 1080)
	if h264 <= 0 || hevc >= h264 {
		t.Fatalf("bitrate h264=%d hevc=%d", h264, hevc)
	}
	s.Resolution = "1080"
	w, h := s.OutputSize(3840, 2160)
	if w != 1920 || h != 1080 {
		t.Fatalf("OutputSize = %dx%d", w, h)
	}
	s.Resolution = "1440"
	w, h = s.OutputSize(1440, 900)
	if w != 2304 || h != 1440 {
		t.Fatalf("upscale 1440p = %dx%d", w, h)
	}
	s.Resolution = "720"
	w, h = s.OutputSize(1440, 900)
	if w != 1152 || h != 720 {
		t.Fatalf("downscale 720p = %dx%d", w, h)
	}
	s.Resolution = "native"
	w, h = s.OutputSize(1440, 900)
	if w != 1440 || h != 900 {
		t.Fatalf("native = %dx%d", w, h)
	}
}

func TestSafeName(t *testing.T) {
	if got := SafeName(`a/b:c*d`); got != "abcd" {
		t.Fatalf("SafeName = %q", got)
	}
	if got := SafeName("..."); got != "Clip" {
		t.Fatalf("SafeName empty = %q", got)
	}
}

func TestWriteFileAtomicIgnoresStaleTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.Mkdir(path+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("a stale .tmp file blocked the write: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(b)) != `{"ok":true}` {
		t.Fatalf("settings.json = %q, %v", b, err)
	}
}

func TestWriteFileAtomicConcurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "library.json")
	payloads := [][]byte{
		[]byte(`[{"id":"aaaa"}]`),
		[]byte(`[{"id":"bbbb"}]`),
		[]byte(`[{"id":"cccc"}]`),
	}
	var wg sync.WaitGroup
	for _, p := range payloads {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if err := WriteFileAtomic(path, p); err != nil {
					t.Errorf("write: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	valid := false
	for _, p := range payloads {
		if string(b) == string(p) {
			valid = true
		}
	}
	if !valid {
		t.Fatalf("final file is a mix of concurrent writes: %q", b)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if len(files) != 0 {
		t.Fatalf("temporary files left behind: %q", files)
	}
}

func TestWriteFileAtomicSyncsFileAndDir(t *testing.T) {
	var calls []string
	origFile, origDir := writeSync, dirSync
	writeSync = func(*os.File) error { calls = append(calls, "file"); return nil }
	dirSync = func(string) error { calls = append(calls, "dir"); return nil }
	defer func() { writeSync, dirSync = origFile, origDir }()

	path := filepath.Join(t.TempDir(), "library.json")
	if err := WriteFileAtomic(path, []byte("[]")); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0] != "file" || calls[1] != "dir" {
		t.Fatalf("sync calls = %v, want file then dir", calls)
	}
}

func TestOpenQuarantinesCorruptSettings(t *testing.T) {
	dir := t.TempDir()
	bad := []byte(`{"codec":"hevc",`)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), bad, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Get().Codec != Defaults().Codec {
		t.Fatal("corrupt settings did not fall back to defaults")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "settings.json.corrupt-*"))
	if len(matches) != 1 {
		t.Fatalf("expected one quarantined settings file, got %q", matches)
	}
	got, err := os.ReadFile(matches[0])
	if err != nil || !bytes.Equal(got, bad) {
		t.Fatalf("quarantined copy = %q, %v; want original bytes", got, err)
	}
	if _, err := st.Set(st.Get()); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(matches[0])
	if err != nil || !bytes.Equal(got, bad) {
		t.Fatalf("quarantined copy was overwritten: %q, %v", got, err)
	}
}

func TestSetPreservesUnknownSettings(t *testing.T) {
	dir := t.TempDir()
	initial := []byte(`{"codec":"hevc","futureOption":42,"nested":{"x":true}}`)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), initial, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Set(st.Get()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if string(got["futureOption"]) != "42" || len(got["nested"]) == 0 {
		t.Fatal("unknown settings were dropped")
	}
}

func TestSafeNameReservedWindowsDevices(t *testing.T) {
	for _, name := range []string{"CON", "nul", "Com1", "LPT9.txt", "aux"} {
		got := SafeName(name)
		if !strings.HasPrefix(got, "_") {
			t.Errorf("SafeName(%q) = %q, want a reserved-name prefix", name, got)
		}
	}
	if got := SafeName("Game 2026-01-01"); got != "Game 2026-01-01" {
		t.Fatalf("ordinary name changed: %q", got)
	}
}

func TestDefaultBufferHasByteCap(t *testing.T) {
	if Defaults().BufferMaxMB <= 0 {
		t.Fatal("default replay buffer is unbounded")
	}
}
