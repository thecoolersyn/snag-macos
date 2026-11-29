package tsbuf

import (
	"bytes"
	"io"
	"testing"
	"time"

	"snag/internal/tsmux"
)

func TestMalformedPSIPointerField(t *testing.T) {
	payload := make([]byte, 184)
	for i := range payload {
		payload[i] = 0xff
	}
	if got := parsePAT(payload); got != -1 {
		t.Fatalf("parsePAT with out-of-range pointer field = %d, want -1", got)
	}
	if pid, stream := parsePMT(payload); pid != -1 || stream != 0 {
		t.Fatalf("parsePMT with out-of-range pointer field = (%d, %d), want (-1, 0)", pid, stream)
	}

	packet := func(pidHigh byte, pidLow byte, body []byte) []byte {
		p := make([]byte, PacketSize)
		p[0], p[1], p[2], p[3] = 0x47, pidHigh, pidLow, 0x10
		copy(p[4:], body)
		return p
	}

	// A valid PAT establishes a PMT PID; the following malformed PMT used to panic Ring.Feed.
	pat := make([]byte, 184)
	pat[1], pat[2] = 0x00, 0xb0
	pat[8], pat[9], pat[10], pat[11] = 0x00, 0x01, 0xe1, 0x00
	badPMT := make([]byte, 184)
	for i := range badPMT {
		badPMT[i] = 0xff
	}
	var ts bytes.Buffer
	ts.Write(packet(0x40, 0x00, pat))
	ts.Write(packet(0x50, 0x00, badPMT))

	r := NewRing(8 * time.Second)
	if err := r.Feed(bytes.NewReader(ts.Bytes())); err != nil && err != io.EOF {
		t.Fatal(err)
	}
}

func TestFeedRecoversFromFalseSyncByte(t *testing.T) {
	m := tsmux.New(0x1001, 0x1b)
	header := m.Header()
	if len(header) != 2*PacketSize {
		t.Fatalf("header has %d bytes", len(header))
	}
	// A stray 0x47 immediately before a real PAT packet used to make Feed
	// discard the whole 188-byte window, losing the real packet.
	stream := append([]byte{0x47}, header...)
	r := NewRing(time.Second)
	if err := r.Feed(bytes.NewReader(stream)); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if len(r.pat) != PacketSize {
		t.Fatalf("PAT was lost after a false sync byte: pat=%d bytes", len(r.pat))
	}
}
