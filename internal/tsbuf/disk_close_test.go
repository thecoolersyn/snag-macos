package tsbuf

import (
	"testing"
	"time"
)

func TestRingCloseIsIdempotent(t *testing.T) {
	r := NewRing(time.Minute)
	r.Close()
	r.Close()
}

func TestRingQueueDiskWriteAfterClose(t *testing.T) {
	r := NewRing(time.Minute)
	r.Close()
	if r.queueDiskWrite(diskWrite{name: "never-written.ts", data: []byte("x")}) {
		t.Fatal("disk write was accepted after the writer was closed")
	}
}
