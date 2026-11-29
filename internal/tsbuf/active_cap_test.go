package tsbuf

import (
	"bytes"
	"io"
	"testing"
	"time"

	"snag/internal/tsmux"
)

func TestActiveSegmentHonorsByteCap(t *testing.T) {
	const capBytes = 2 << 20
	var ts bytes.Buffer
	st := tsmux.NewStream(&ts, 0x1001, 0x1b)
	if err := st.Start(); err != nil {
		t.Fatal(err)
	}
	// One keyframe at the start, then a very long GOP: the active segment must
	// still be capped and trimmed without waiting for another keyframe.
	payload := append([]byte{0, 0, 1, 0xe0, 0x61, 0x38}, bytes.Repeat([]byte{0x55}, 8192)...)
	for i := 0; i < 800; i++ {
		key := i == 15 // one keyframe after the warm-up window
		data := payload
		if key {
			data = append([]byte{0, 0, 1, 0x65, 0x88}, bytes.Repeat([]byte{0x55}, 8192)...)
		}
		if err := st.Video(data, int64(i)*3000, key); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRing(time.Hour)
	r.SetMaxBytes(capBytes)
	if err := r.Feed(bytes.NewReader(ts.Bytes())); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if int64(r.bytes) > int64(capBytes+PacketSize) {
		t.Fatalf("buffered %d bytes with a %d byte cap", r.bytes, capBytes)
	}
	if secs, buffered := r.Buffered(); secs <= 0 || buffered == 0 {
		t.Fatalf("cap left no buffered video: secs=%v bytes=%d", secs, buffered)
	}
}
