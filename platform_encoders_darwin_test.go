//go:build darwin

package main

import "testing"

func TestPlatformEncoders(t *testing.T) {
	encs := platformEncoders()
	if len(encs) == 0 {
		t.Skip("set SNAG_HELPER to the built SnagCapture binary")
	}
	seen := map[string]bool{}
	for _, e := range encs {
		seen[e.Name] = true
		if !e.Hardware || !e.Available {
			t.Errorf("encoder %q is not usable hardware: %+v", e.Name, e)
		}
		if e.Name == "libx264" || e.Name == "libx265" {
			t.Error("CPU encoder leaked into live capture list")
		}
	}
	if !seen["h264_videotoolbox"] || !seen["hevc_videotoolbox"] || !seen["hevc10_videotoolbox"] {
		t.Fatalf("encoder list = %v", seen)
	}
}
