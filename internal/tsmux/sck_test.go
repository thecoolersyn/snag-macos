package tsmux

import (
	"bytes"
	"io"
	"os"
	"testing"
	"time"

	"snag/internal/helper"
	"snag/internal/tsbuf"
)

// sck-pts.bin is a short real ScreenCaptureKit capture (system audio on).
// Its timestamps used to be absolute host times, which broke keyframe
// segmentation. Keep this as a regression test for normalised PTS.
func TestRealSCKFramesFeedRing(t *testing.T) {
	b, err := os.ReadFile("testdata/sck-pts.bin")
	if err != nil {
		t.Fatal(err)
	}
	ring := tsbuf.NewRing(8 * time.Second)
	pr, pw := io.Pipe()
	fed := make(chan error, 1)
	go func() { fed <- ring.Feed(pr) }()
	st := NewStream(pw, 0x1001, 0x1b, 0x1002)
	if err := st.Start(); err != nil {
		t.Fatal(err)
	}
	frames := 0
	err = helper.ReadFrames(bytes.NewReader(b), func(f helper.Frame) error {
		switch f.Kind {
		case helper.Video:
			frames++
			return st.Video(f.Data, f.PTS, f.Flags&helper.KeyframeFlag != 0)
		case helper.Audio:
			return st.Audio(0x1002, f.Data, f.PTS)
		}
		return nil
	})
	if err != nil && err != io.EOF {
		t.Fatal(err)
	}
	_ = pw.Close()
	if err := <-fed; err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if frames == 0 {
		t.Fatal("no video frames")
	}
	secs, size := ring.Buffered()
	if size == 0 || secs <= 0 || secs > 8 {
		t.Fatalf("buffered=%v bytes=%d", secs, size)
	}
	var out bytes.Buffer
	if _, err := ring.Snapshot(&out, 2, -1); err != nil {
		t.Fatal(err)
	}
}
