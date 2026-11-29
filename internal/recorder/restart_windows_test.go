//go:build windows

package recorder

import (
	"testing"
	"time"
)

func TestHealthyLongEnough(t *testing.T) {
	now := time.Now()
	if healthyLongEnough(time.Time{}, now) {
		t.Fatal("a start with no previous healthy run must not reset the counter")
	}
	if healthyLongEnough(now.Add(-time.Second), now) {
		t.Fatal("a one-second run must not reset the counter")
	}
	if !healthyLongEnough(now.Add(-time.Minute), now) {
		t.Fatal("a long healthy run should reset the counter")
	}
}
