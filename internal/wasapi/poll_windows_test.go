//go:build windows

package wasapi

import (
	"os"
	"testing"
	"time"
)

func TestCapturePollIntervalIsBounded(t *testing.T) {
	if err := os.Unsetenv("SNAG_WASAPI_POLL_MS"); err != nil {
		t.Fatal(err)
	}
	if got := capturePollInterval(); got != defaultPollInterval {
		t.Fatalf("default poll interval = %v, want %v", got, defaultPollInterval)
	}

	for _, tc := range []struct {
		set  string
		want time.Duration
	}{
		{"0", minPollInterval},
		{"1", minPollInterval},
		{"1000", maxPollInterval},
		{"25", 25 * time.Millisecond},
		{"garbage", defaultPollInterval},
	} {
		t.Setenv("SNAG_WASAPI_POLL_MS", tc.set)
		if got := capturePollInterval(); got != tc.want {
			t.Errorf("SNAG_WASAPI_POLL_MS=%q: got %v, want %v", tc.set, got, tc.want)
		}
	}
}
