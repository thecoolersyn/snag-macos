package recorder

import (
	"testing"
	"time"
)

func TestDropSilentMic(t *testing.T) {
	if dropSilentMic(false, 0, 5) {
		t.Fatal("disabled option must keep the mic track")
	}
	if !dropSilentMic(true, 0, 5) {
		t.Fatal("a mic that was never loud must be dropped")
	}
	if dropSilentMic(true, time.Now().UnixNano(), 5) {
		t.Fatal("a recently loud mic must be kept")
	}
	old := time.Now().Add(-10 * time.Second).UnixNano()
	if !dropSilentMic(true, old, 5) {
		t.Fatal("a long-quiet mic must be dropped")
	}
}
