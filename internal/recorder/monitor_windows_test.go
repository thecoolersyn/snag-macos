//go:build windows

package recorder

import "testing"

func TestEffectiveMonitor(t *testing.T) {
	for _, tc := range []struct{ saved, count, want int }{
		{1, 2, 1}, {5, 2, 0}, {-1, 2, 0}, {0, 0, 0},
	} {
		if got := effectiveMonitor(tc.saved, tc.count); got != tc.want {
			t.Errorf("effectiveMonitor(%d, %d) = %d, want %d", tc.saved, tc.count, got, tc.want)
		}
	}
}
