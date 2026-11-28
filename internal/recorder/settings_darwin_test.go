//go:build darwin

package recorder

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"snag/internal/config"
	"snag/internal/helper"
	"snag/internal/platform"
)

func TestCodecArg(t *testing.T) {
	if got := codecArg("hevc", "hevc10_videotoolbox"); got != "hevc10" {
		t.Fatal(got)
	}
	if got := codecArg("hevc", "hevc_videotoolbox"); got != "hevc" {
		t.Fatal(got)
	}
}

func TestPickEncoder(t *testing.T) {
	encs := []platform.Encoder{
		{Name: "h264_videotoolbox", Available: true, Hardware: true},
		{Name: "hevc_videotoolbox", Available: true, Hardware: true},
		{Name: "hevc10_videotoolbox", Available: true, Hardware: true},
	}
	s := config.Defaults()
	codec, name, err := pickEncoder(s, encs, nil)
	if err != nil || name != s.Codec+"_videotoolbox" || codec != s.Codec {
		t.Fatalf("auto: codec=%q name=%q err=%v", codec, name, err)
	}
	s.Quality = "ultra"
	if codec, name, err = pickEncoder(s, encs, nil); err != nil || name != "hevc10_videotoolbox" || codec != "hevc" {
		t.Fatalf("ultra auto: codec=%q name=%q err=%v", codec, name, err)
	}
	s.Quality = "medium"
	s.Encoder = "h264_videotoolbox"
	if codec, name, err = pickEncoder(s, encs, nil); err != nil || codec != "h264" || name != "h264_videotoolbox" {
		t.Fatalf("explicit: codec=%q name=%q err=%v", codec, name, err)
	}
	s.Encoder = "libx264"
	if _, _, err = pickEncoder(s, encs, nil); err == nil {
		t.Fatal("CPU encoder must be rejected on the live path")
	}
	// Auto with only H.264 hardware must fall back even if HEVC was requested.
	s = config.Defaults()
	s.Codec, s.Encoder = "hevc", "auto"
	if codec, name, err = pickEncoder(s, encs[:1], nil); err != nil || codec != "h264" {
		t.Fatalf("fallback: codec=%q name=%q err=%v", codec, name, err)
	}
}

var errReady = errors.New("ready")

// Verifies that resolution and FPS settings reach the helper and are applied
// to SCStreamConfiguration / the VideoToolbox session.
func TestCaptureUsesResolutionAndFPS(t *testing.T) {
	bin := os.Getenv("SNAG_HELPER")
	if bin == "" {
		t.Skip("set SNAG_HELPER to the built SnagCapture binary")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "capture",
		"--outWidth", "640", "--outHeight", "360", "--fps", "30",
		"--kbps", "1500", "--codec", "h264", "--cursor", "0",
		"--display", "0", "--window", "0", "--system-audio", "0", "--mic", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()

	found := false
	err = helper.ReadFrames(stdout, func(f helper.Frame) error {
		if f.Kind != helper.Event {
			return nil
		}
		var ev helper.EventData
		if err := jsonUnmarshal(f.Data, &ev); err != nil || ev.Type != "ready" {
			return nil
		}
		found = true
		if ev.Width != 640 || ev.Height != 360 || ev.FPS != 30 {
			t.Errorf("ready = %dx%d @ %d fps, want 640x360 @ 30", ev.Width, ev.Height, ev.FPS)
		}
		return errReady
	})
	if !found {
		t.Fatalf("no ready event: %v", err)
	}
}
