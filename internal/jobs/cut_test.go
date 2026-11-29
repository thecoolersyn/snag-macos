package jobs

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"snag/internal/ffmpeg"
)

func TestEncodeArgsAppliesSingleSegmentCuts(t *testing.T) {
	src := Source{Path: "in.mp4", Duration: 10, FPS: 30, Height: 720}
	cases := []struct {
		name   string
		cuts   [][2]float64
		want   []string
		absent []string
	}{
		{"leading", [][2]float64{{0, 3}}, []string{"trim=start=3.000:end=10.000"}, nil},
		{"trailing", [][2]float64{{7, 10}}, []string{"trim=start=0.000:end=7.000"}, nil},
		{"middle", [][2]float64{{3, 6}}, []string{"trim=start=0.000:end=3.000", "trim=start=6.000:end=10.000", "concat=n=2"}, nil},
		{"overlapping", [][2]float64{{2, 5}, {4, 8}}, []string{"trim=start=0.000:end=2.000", "trim=start=8.000:end=10.000"}, nil},
		{"full", nil, nil, []string{"trim=", "concat="}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := ExportOptions{Start: 0, End: 10, Format: "mp4", Speed: 1, Cuts: tc.cuts}
			args := strings.Join(encodeArgs(src, o, "libx264", 0, "out.mp4"), " ")
			for _, want := range tc.want {
				if !strings.Contains(args, want) {
					t.Errorf("args missing %q:\n%s", want, args)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(args, absent) {
					t.Errorf("unexpected %q in args:\n%s", absent, args)
				}
			}
		})
	}
}

func TestTrailingCutProducesShorterFile(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on path")
	}
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not on path")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.mp4")
	cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi",
		"-i", "testsrc2=size=320x240:rate=30", "-t", "10", "-c:v", "libx264",
		"-preset", "ultrafast", "-g", "60", "-keyint_min", "60", "-sc_threshold", "0", srcPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make source: %v\n%s", err, out)
	}

	out := filepath.Join(dir, "cut.mp4")
	o := ExportOptions{Start: 0, End: 10, Format: "mp4", Speed: 1, Cuts: [][2]float64{{7, 10}}}
	src := Source{Path: srcPath, Duration: 10, FPS: 30, Width: 320, Height: 240}
	args := encodeArgs(src, o, "libx264", 0, out)
	if err := ffmpeg.Run(context.Background(), ff, args...); err != nil {
		t.Fatalf("encode: %v\n%s", err, strings.Join(args, " "))
	}
	probeCmd := exec.Command(probe, "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", out)
	var buf bytes.Buffer
	probeCmd.Stdout = &buf
	if err := probeCmd.Run(); err != nil {
		t.Fatal(err)
	}
	dur, err := strconv.ParseFloat(strings.TrimSpace(buf.String()), 64)
	if err != nil {
		t.Fatalf("parse duration %q: %v", buf.String(), err)
	}
	if dur < 6.5 || dur > 7.5 {
		t.Fatalf("trailing cut produced %.3fs, want about 7s", dur)
	}
}

func TestSafeJobName(t *testing.T) {
	got := safeJobName(`  ../evil\path:name?  `)
	if strings.ContainsAny(got, `/\<>:"?*`) || strings.Contains(got, ".."+string(filepath.Separator)) {
		t.Fatalf("unsafe merge name: %q", got)
	}
}
