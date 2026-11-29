package tsbuf

import (
	"bytes"
	"testing"
	"time"
)

func TestMaxBytesCap(t *testing.T) {
	r := NewRing(time.Hour) // duration cap disabled for this test
	const perSegment = 188 * 10
	for i := 0; i < 10; i++ {
		r.startSegment(int64(i) * clock)
		r.cur.data = bytes.Repeat([]byte{0x47}, perSegment)
		r.cur.size = perSegment
		r.bytes += perSegment
	}
	if r.bytes != 10*perSegment {
		t.Fatalf("bytes = %d", r.bytes)
	}
	// startSegment only assigns PTS to segments; the live feed normally sets
	// lastPTS. Set it explicitly so Buffered() uses deterministic PTS deltas
	// instead of wall-clock time (which made this test flaky on slow clocks).
	r.lastPTS = 9 * clock
	r.SetMaxBytes(3 * perSegment)
	if r.bytes > 3*perSegment {
		t.Fatalf("cap not applied: bytes=%d want<=%d", r.bytes, 3*perSegment)
	}
	if len(r.segs) == 0 || r.cur == nil {
		t.Fatal("cap trimmed the whole buffer")
	}
	if secs, _ := r.Buffered(); secs <= 0 {
		t.Fatal("no buffered video after cap")
	}
	// Raising the cap must not resurrect dropped segments.
	r.SetMaxBytes(0)
	if r.bytes > 3*perSegment {
		t.Fatalf("bytes grew after raising cap: %d", r.bytes)
	}
}
