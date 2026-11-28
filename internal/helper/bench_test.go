package helper

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func BenchmarkReadFrames(b *testing.B) {
	data, err := os.ReadFile("../tsmux/testdata/helper.bin")
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := ReadFrames(bytes.NewReader(data), func(f Frame) error {
			// Simulate the recorder: read the payload, never retain it.
			_ = f.Data[0]
			return nil
		}); err != nil && err != io.EOF {
			b.Fatal(err)
		}
	}
}
