package recorder

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/helper"
	"snag/internal/tsbuf"
	"snag/internal/tsmux"
)

// Feeds the synthetic hardware-encoded helper frames through the real ring
// and saves with the same shared function both platforms use.

// addAudio generates real AAC ADTS frames with ffmpeg so the shared save
// function maps a genuine audio track, not a fabricated PES header.
func addAudio(t *testing.T, ffmpegPath string, st *tsmux.Stream, pid int, freq int, channels int) {
	t.Helper()
	data, err := exec.Command(ffmpegPath, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=%d:sample_rate=48000", freq), "-t", "3",
		"-ac", fmt.Sprint(channels), "-c:a", "aac", "-b:a", "160k", "-f", "adts", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	pts := int64(0)
	for i := 0; i+6 <= len(data); {
		if data[i] != 0xff || data[i+1]&0xf0 != 0xf0 {
			i++
			continue
		}
		n := int(data[i+3]&0x03)<<11 | int(data[i+4])<<3 | int(data[i+5]>>5)
		if n < 7 || i+n > len(data) {
			break
		}
		if err := st.Audio(pid, data[i:i+n], pts); err != nil {
			t.Fatal(err)
		}
		pts += 1024 * 90000 / 48000
		i += n
	}
}

func TestSaveClipEndToEnd(t *testing.T) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not on PATH")
	}
	b, err := os.ReadFile("../tsmux/testdata/helper.bin")
	if err != nil {
		t.Fatal(err)
	}
	ring := tsbuf.NewRing(8 * time.Second)
	pr, pw := io.Pipe()
	fed := make(chan error, 1)
	go func() { fed <- ring.Feed(pr) }()
	st := tsmux.NewStream(pw, 0x1001, 0x1b, 0x1002)
	if err := st.Start(); err != nil {
		t.Fatal(err)
	}
	if err := helper.ReadFrames(bytes.NewReader(b), func(f helper.Frame) error {
		if f.Kind != helper.Video {
			return nil
		}
		return st.Video(f.Data, f.PTS, f.Flags&helper.KeyframeFlag != 0)
	}); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	addAudio(t, ffmpegPath, st, 0x1002, 440, 2)
	addAudio(t, ffmpegPath, st, 0x1003, 220, 1)
	_ = pw.Close()
	if err := <-fed; err != nil && err != io.EOF {
		t.Fatal(err)
	}

	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.ClipsDir = filepath.Join(dir, "Clips")
	cfg.FileTemplate = "test-{length}"
	cfg.MergeOverlaps = false
	cfg.DropSilentMic = false
	saving := &atomic.Bool{}
	res, _, err := SaveClip(SaveParams{
		Ring: ring, Seconds: 2, Settings: cfg,
		Tools: ffmpeg.Tools{FFmpeg: ffmpegPath, FFprobe: ffprobe},
		Codec: "h264_videotoolbox", Tracks: []string{"Game", "Mic"},
		Saving: saving,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(res.Path, ".mp4") {
		t.Fatalf("output = %q", res.Path)
	}
	if len(res.Tracks) != 2 || res.Tracks[0] != "Game" || res.Tracks[1] != "Mic" || res.Encoder != "h264_videotoolbox" {
		t.Fatalf("result = %+v", res)
	}
	probe, err := exec.Command(ffprobe, "-v", "error", "-show_entries",
		"format=duration:format_tags=title:stream=codec_type:stream_tags=name:stream_tags=title", "-of",
		"default=nw=1", res.Path).Output()
	if err != nil {
		t.Fatal(err)
	}
	out := string(probe)
	if !strings.Contains(out, "title=Desktop") || !strings.Contains(out, "Game") || !strings.Contains(out, "Mic") {
		t.Fatalf("track metadata missing from %q", out)
	}
	if n := strings.Count(out, "codec_type=audio"); n != 2 {
		t.Fatalf("got %d audio tracks, want 2: %q", n, out)
	}
	if !strings.Contains(out, "duration=") {
		t.Fatalf("duration missing from %q", out)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(res.Path), ".snag-*.ts"))
	if len(left) != 0 {
		t.Fatalf("staging files left behind: %v", left)
	}
}

func TestUniquePath(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "clip.mp4")
	if got := uniquePath(p); got != p {
		t.Fatal(got)
	}
	os.WriteFile(p, nil, 0o644)
	if got := uniquePath(p); got != filepath.Join(dir, "clip (2).mp4") {
		t.Fatal(got)
	}
}
