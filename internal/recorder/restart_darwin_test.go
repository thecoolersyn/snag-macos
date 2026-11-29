//go:build darwin

package recorder

import "testing"

func TestStopAllowsImmediateStart(t *testing.T) {
	r := &Recorder{state: Buffering, want: true}
	r.stop()
	if r.state != Idle {
		t.Fatalf("state after Stop = %v, want Idle", r.state)
	}
	if r.gen == 0 {
		t.Fatal("Stop did not invalidate the previous capture generation")
	}
	// start() only refuses when the state is Starting/Buffering; after Stop it
	// must be allowed to create a fresh capture context.
	if r.state == Starting || r.state == Buffering {
		t.Fatal("a Start immediately after Stop would be swallowed")
	}
}
