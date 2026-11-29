//go:build windows

package recorder

import (
	"encoding/binary"
	"math"
	"testing"

	"snag/internal/wasapi"
)

func TestLoudInspectsEverySample(t *testing.T) {
	src := &source{cap: &wasapi.Capture{Format: wasapi.Format{SampleFmt: "f32le"}}}

	// Four f32 samples; only the second one is loud. The old stride of 16
	// bytes looked at just the first sample and missed this entirely.
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[0:], math.Float32bits(0))
	binary.LittleEndian.PutUint32(b[4:], math.Float32bits(0.5))
	if !loud(b, src) {
		t.Fatal("loud f32le missed a loud sample at offset 4")
	}
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(0))
	}
	if loud(b, src) {
		t.Fatal("loud f32le reported silence as loud")
	}

	// Same for s16le: a loud sample at offset 2 must be seen.
	b16 := make([]byte, 8)
	binary.LittleEndian.PutUint16(b16[2:], uint16(2000))
	src.cap.Format.SampleFmt = "s16le"
	if !loud(b16, src) {
		t.Fatal("loud s16le missed a loud sample at offset 2")
	}
}
