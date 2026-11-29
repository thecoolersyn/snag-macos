package tsmux

import (
	"bytes"
	"testing"
)

func BenchmarkMuxVideoFrame(b *testing.B) {
	m := New(0x1001, 0x1b)
	frame := bytes.Repeat([]byte{0x55}, 20833)
	b.SetBytes(int64(len(frame)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.Video(frame, int64(i)*3000, i%30 == 0)
	}
}
