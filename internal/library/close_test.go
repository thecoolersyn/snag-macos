package library

import (
	"testing"

	"snag/internal/ffmpeg"
)

func TestCloseStopsWorkerAndIsIdempotent(t *testing.T) {
	l := Open(t.TempDir(), func() ffmpeg.Tools { return ffmpeg.Tools{} }, func() {})
	l.Close()
	l.Close()
	select {
	case <-l.workDone:
	default:
		t.Fatal("background worker did not stop on Close")
	}
	// Enqueue after Close must be a no-op, not a send on a closed channel.
	l.enqueue("gone")
}
