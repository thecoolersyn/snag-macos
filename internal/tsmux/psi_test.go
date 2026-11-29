package tsmux

import (
	"testing"
)

func packetPIDs(b []byte) (pat, pmt, videoPUSI int, firstVideoPUSI []byte) {
	for off := 0; off+PacketSize <= len(b); off += PacketSize {
		p := b[off : off+PacketSize]
		if p[0] != 0x47 {
			panic("bad sync byte")
		}
		pid := int(p[1]&0x1f)<<8 | int(p[2])
		pusi := p[1]&0x40 != 0
		switch {
		case pid == 0 && pusi:
			pat++
		case pid == 0x1000 && pusi:
			pmt++
		case pid == 0x1001 && pusi:
			videoPUSI++
			if firstVideoPUSI == nil {
				off := 4
				if (p[3]>>4)&2 != 0 {
					off = 5 + int(p[4])
				}
				firstVideoPUSI = append([]byte(nil), p[off:off+4]...)
			}
		}
	}
	return
}

func TestVideoPSICadence(t *testing.T) {
	m := New(0x1001, 0x1b)
	payload := []byte{0, 0, 0, 1, 0x65, 0x88}
	for frame := 1; frame <= 61; frame++ {
		b := m.Video(payload, int64(frame)*3000, frame%30 == 1)
		pat, pmt, pusi, first := packetPIDs(b)
		wantPSI := 0
		if frame == 1 || frame == 61 {
			wantPSI = 1
		}
		if pat != wantPSI || pmt != wantPSI {
			t.Errorf("frame %d: PAT=%d PMT=%d, want %d each", frame, pat, pmt, wantPSI)
		}
		if pusi != 1 {
			t.Errorf("frame %d: %d video PUSI packets, want 1", frame, pusi)
		}
		if len(first) != 4 || first[0] != 0 || first[1] != 0 || first[2] != 1 || first[3] != 0xe0 {
			t.Errorf("frame %d: video PES starts % x, want 00 00 01 e0", frame, first)
		}
	}
}
