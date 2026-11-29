package tsmux

import "testing"

func TestAudioPSICadence(t *testing.T) {
	m := New(0x1001, 0x1b, 0x1003)
	payload := []byte{0xff, 0xf1, 0x50, 0x80, 0, 0, 0}
	for frame := 1; frame <= 61; frame++ {
		b := m.Audio(0x1003, payload, int64(frame)*4000)
		pat, pmt, _, _ := packetPIDs(b)
		want := 0
		if frame == 1 || frame == 31 || frame == 61 {
			want = 1
		}
		if pat != want || pmt != want {
			t.Fatalf("audio frame %d: PAT=%d PMT=%d, want %d each", frame, pat, pmt, want)
		}
	}
}
