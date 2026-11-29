package main

import "testing"

// SaveSettings persists and enqueues while holding applyMu, so the sequence
// numbers assigned here are the ordering contract for the settings worker.
func TestEnqueueApplyPreservesOrder(t *testing.T) {
	c := &Core{applyQ: make(chan applyRequest, 8)}
	for i := 0; i < 4; i++ {
		c.applyMu.Lock()
		err := c.enqueueApplyLocked(applyRequest{})
		c.applyMu.Unlock()
		if err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	for want := uint64(1); want <= 4; want++ {
		got := <-c.applyQ
		if got.seq != want {
			t.Fatalf("dequeued seq %d, want %d", got.seq, want)
		}
	}
	if c.applySeq != 4 {
		t.Fatalf("applySeq = %d, want 4", c.applySeq)
	}
}

func TestEnqueueApplyRejectsClosedWorker(t *testing.T) {
	c := &Core{applyQ: make(chan applyRequest, 1), applyClosed: true}
	c.applyMu.Lock()
	err := c.enqueueApplyLocked(applyRequest{})
	c.applyMu.Unlock()
	if err == nil {
		t.Fatal("enqueue succeeded on a closed worker")
	}
}

func TestEnqueueApplyRejectsFullQueue(t *testing.T) {
	c := &Core{applyQ: make(chan applyRequest, 1)}
	c.applyMu.Lock()
	first := c.enqueueApplyLocked(applyRequest{})
	second := c.enqueueApplyLocked(applyRequest{})
	c.applyMu.Unlock()
	if first != nil || second == nil {
		t.Fatalf("full queue: first=%v second=%v", first, second)
	}
}
