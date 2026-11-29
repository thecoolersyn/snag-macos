package main

import (
	"testing"

	"snag/internal/ffmpeg"
	"snag/internal/platform"
)

func TestEncoderListForProbe(t *testing.T) {
	generic := []ffmpeg.Encoder{{Name: "h264_nvenc"}}
	macFeatures := platform.Features{PreferPlatformEncoders: true}
	windowsFeatures := platform.Features{}
	if got := encoderListForProbe(macFeatures, generic, nil); len(got) != 0 {
		t.Fatalf("macOS with a failed VT probe offered %+v", got)
	}
	mac := []ffmpeg.Encoder{{Name: "hevc_videotoolbox"}}
	got := encoderListForProbe(macFeatures, generic, mac)
	if len(got) != 1 || got[0].Name != "hevc_videotoolbox" {
		t.Fatalf("macOS VT encoders = %+v", got)
	}
	if got := encoderListForProbe(windowsFeatures, generic, mac); len(got) != 1 || got[0].Name != "hevc_videotoolbox" {
		t.Fatalf("Windows should keep the platform list: %+v", got)
	}
	if got := encoderListForProbe(windowsFeatures, generic, nil); len(got) != 1 || got[0].Name != "h264_nvenc" {
		t.Fatalf("Windows fallback = %+v", got)
	}
}
