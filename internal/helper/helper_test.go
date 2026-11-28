package helper

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
)

func TestReadFrames(t *testing.T) {
	b, err := os.ReadFile("../tsmux/testdata/helper.bin")
	if err != nil {
		t.Fatal(err)
	}
	video, events := 0, 0
	err = ReadFrames(bytes.NewReader(b), func(f Frame) error {
		switch f.Kind {
		case Video:
			video++
			if video == 1 && f.Flags&KeyframeFlag == 0 {
				t.Fatal("first frame must be a keyframe")
			}
			if len(f.Data) == 0 {
				t.Fatal("empty video frame")
			}
		case Event:
			events++
		default:
			t.Fatalf("unexpected frame kind %d", f.Kind)
		}
		return nil
	})
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if video != 60 || events != 2 {
		t.Fatalf("got %d video frames, %d events", video, events)
	}
}

func TestReadFramesBadMagic(t *testing.T) {
	err := ReadFrames(bytes.NewReader([]byte("NOPE\n")), func(Frame) error { return nil })
	if err == nil {
		t.Fatal("expected handshake failure")
	}
}
