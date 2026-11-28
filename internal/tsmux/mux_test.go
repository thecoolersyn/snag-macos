package tsmux

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"snag/internal/helper"
	"snag/internal/tsbuf"
)

// helper.bin is 60 frames produced by `SnagCapture selftest`: hardware
// VideoToolbox H.264 in the framed wire format, parameter sets in-band.
func readHelperFrames(t *testing.T, cb func(helper.Frame) error) {
	t.Helper()
	b, err := os.ReadFile("testdata/helper.bin")
	if err != nil {
		t.Fatal(err)
	}
	if err := helper.ReadFrames(bytes.NewReader(b), cb); err != nil && err != io.EOF {
		t.Fatal(err)
	}
}

func TestHeaderTables(t *testing.T) {
	m := New(0x1001, 0x1b, 0x1002)
	header := m.Header()
	if len(header) != 2*PacketSize {
		t.Fatalf("header length = %d", len(header))
	}
	for i, p := range []byte{0x47, 0x40, 0x00, 0x30} {
		if header[i] != p {
			t.Fatalf("PAT byte %d = %02x", i, header[i])
		}
	}
	r := tsbuf.NewRing(time.Minute)
	if err := r.Feed(bytes.NewReader(header)); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	// PAT/PMT alone are not a video segment.
	if secs, _ := r.Buffered(); secs != 0 {
		t.Fatalf("buffered = %v without video", secs)
	}
}

func TestRingSnapshotRemux(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not on PATH")
	}
	ring := tsbuf.NewRing(8 * time.Second)
	pr, pw := io.Pipe()
	fed := make(chan error, 1)
	go func() { fed <- ring.Feed(pr) }()

	stream := NewStream(pw, 0x1001, 0x1b)
	if err := stream.Start(); err != nil {
		t.Fatal(err)
	}
	frames := 0
	readHelperFrames(t, func(f helper.Frame) error {
		if f.Kind != helper.Video {
			return nil
		}
		frames++
		return stream.Video(f.Data, f.PTS, f.Flags&helper.KeyframeFlag != 0)
	})
	pw.Close()
	if err := <-fed; err != nil && err != io.EOF {
		t.Fatalf("ring feed: %v", err)
	}
	if frames != 60 {
		t.Fatalf("read %d frames, want 60", frames)
	}
	secs, size := ring.Buffered()
	if size == 0 || secs <= 0 {
		t.Fatalf("empty ring: secs=%v bytes=%d", secs, size)
	}
	if age := ring.VideoAge(); age > 5*time.Second {
		t.Fatalf("video too old: %v", age)
	}

	var ts bytes.Buffer
	info, err := ring.Snapshot(&ts, 2, -1)
	if err != nil {
		t.Fatal(err)
	}
	if info.Seconds <= 0 || len(info.Marks) > 0 {
		t.Fatalf("snapshot info = %+v", info)
	}

	dir := t.TempDir()
	tsPath := filepath.Join(dir, "clip.ts")
	mp4 := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(tsPath, ts.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", tsPath, "-map", "0:v", "-c", "copy", "-avoid_negative_ts", "make_zero",
		"-movflags", "+faststart", mp4).CombinedOutput()
	if err != nil {
		t.Fatalf("remux: %v: %s", err, out)
	}
	probe, err := exec.Command("ffprobe", "-v", "error", "-show_entries",
		"format=duration", "-of", "default=nw=1:nk=1", mp4).Output()
	if err != nil {
		t.Fatal(err)
	}
	var duration float64
	if _, err := fmt.Sscanf(string(probe), "%f", &duration); err != nil || duration < 0.5 {
		t.Fatalf("duration %q: %v", probe, err)
	}
}

func TestAudioPESHasPUSI(t *testing.T) {
	m := New(0x1001, 0x1b, 0x1002)
	out := m.Audio(0x1002, bytes.Repeat([]byte{0xff, 0xf1, 0x50, 0x80, 0x00, 0x1c, 0xfc, 0x00}, 4), 90000)
	if len(out) == 0 || len(out)%PacketSize != 0 {
		t.Fatalf("bad audio TS length %d", len(out))
	}
	if out[0] != 0x47 || out[1]&0x40 == 0 {
		t.Fatal("first audio packet must carry PUSI")
	}
	// The first two packets are PAT/PMT; audio PES starts at packet 2.
	for i := 3 * PacketSize; i < len(out); i += PacketSize {
		if out[i+1]&0x40 != 0 {
			t.Fatalf("unexpected PUSI at packet %d", i/PacketSize)
		}
	}
}
