package jobs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"snag/internal/ffmpeg"
)

func TestNextKbps(t *testing.T) {
	limit := int64(20 * 1024 * 1024)
	if got := nextKbps(150, limit, int64(25*1024*1024)); got >= 150 || got < 1 {
		t.Fatalf("nextKbps(150, 20MB, 25MB) = %d, want strictly smaller positive value", got)
	}
	if got := nextKbps(150, 1, 1<<30); got != 1 {
		t.Fatalf("nextKbps with a tiny target = %d, want 1", got)
	}
	if got := nextKbps(0, limit, limit); got != 0 {
		t.Fatalf("nextKbps(0) = %d, want 0", got)
	}
}

func TestFitTargetRechecksSize(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on path")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mp4")
	cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-t", "10", "-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make source: %v\n%s", err, out)
	}

	m := New(Deps{
		Tools:    func() ffmpeg.Tools { return ffmpeg.Tools{FFmpeg: ff} },
		OutDir:   func() string { return dir },
		Encoders: func() []ffmpeg.Encoder { return nil },
	})
	job, err := m.Submit(Source{Path: src, Title: "src", Duration: 10, FPS: 30, Width: 320, Height: 240, Tracks: 1},
		ExportOptions{Start: 0, End: 10, Format: "mp4", Speed: 1, TargetMB: 0.2, Name: "fit"})
	if err != nil {
		t.Fatal(err)
	}
	waitJobDone(t, m, job.ID)
	j := m.List()[0]
	limit := int64(209715)
	if j.Status == "done" {
		st, err := os.Stat(j.Output)
		if err != nil {
			t.Fatal(err)
		}
		if st.Size() > limit {
			t.Fatalf("job reported success with an oversized file: %d > %d bytes", st.Size(), limit)
		}
	} else if j.Status != "failed" {
		t.Fatalf("unexpected job status %q: %s", j.Status, j.Error)
	}
}
