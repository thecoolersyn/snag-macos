package config

import (
	"path/filepath"
	"runtime"
	"strings"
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
