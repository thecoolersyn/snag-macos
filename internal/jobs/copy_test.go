package jobs

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"snag/internal/ffmpeg"
)

func TestCopyArgsUsesDuration(t *testing.T) {
	o := ExportOptions{Start: 5.3, End: 8.7, Format: "mp4", Speed: 1}
	args := strings.Join(copyArgs(Source{Path: "in.mp4"}, o, "out.mp4"), " ")
	if !strings.Contains(args, "-y -i in.mp4 -ss 5.300 -to 8.700") || !strings.Contains(args, "-copyinkf -c copy") {
		t.Fatalf("copy args should trim with output-side -ss/-to and -copyinkf, got:\n%s", args)
	}
}

func TestStreamCopyTrimDuration(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on path")
	}
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not on path")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mp4")
	cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi",
		"-i", "testsrc2=size=320x240:rate=30", "-t", "10", "-c:v", "libx264",
		"-preset", "ultrafast", "-g", "60", "-keyint_min", "60", "-sc_threshold", "0", src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make source: %v\n%s", err, out)
	}

	for _, tc := range []struct {
		start, end, want float64
	}{
		{5.3, 8.7, 3.4},
		{1.0, 2.0, 1.0},
		{3.0, 4.0, 1.0},
	} {
		o := ExportOptions{Start: tc.start, End: tc.end, Format: "mp4", Speed: 1, Fast: true, Name: "copy"}
		m := New(Deps{
			Tools:  func() ffmpeg.Tools { return ffmpeg.Tools{FFmpeg: ff, FFprobe: probe} },
			OutDir: func() string { return dir },
		})
		job, err := m.Submit(Source{Path: src, Title: "src", Duration: 10, FPS: 30, Width: 320, Height: 240}, o)
		if err != nil {
			t.Fatal(err)
		}
		waitJobDone(t, m, job.ID)
		job = m.List()[0]
		if job.Status != "done" {
			t.Fatalf("export %.1f-%.1f failed: %s", tc.start, tc.end, job.Error)
		}
		out := job.Output
		cmd := exec.Command(probe, "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", out)
		var buf bytes.Buffer
		cmd.Stdout = &buf
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		got, err := strconv.ParseFloat(strings.TrimSpace(buf.String()), 64)
		if err != nil {
			t.Fatal(err)
		}
		// One frame of tolerance at 30 fps, plus muxer rounding.
		if got < tc.want-0.08 || got > tc.want+0.08 {
			t.Errorf("copy %.1f-%.1f produced %.3fs, want %.3fs +/- one frame", tc.start, tc.end, got, tc.want)
		}
	}
}
