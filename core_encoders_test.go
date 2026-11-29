package main

import (
	"testing"

	"snag/internal/ffmpeg"
)

func TestEncoderListForProbe(t *testing.T) {
	generic := []ffmpeg.Encoder{{Name: "h264_nvenc"}}
	if got := encoderListForProbe("darwin", generic, nil); len(got) != 0 {
		t.Fatalf("macOS with a failed VT probe offered %+v", got)
	}
	mac := []ffmpeg.Encoder{{Name: "hevc_videotoolbox"}}
	got := encoderListForProbe("darwin", generic, mac)
	if len(got) != 1 || got[0].Name != "hevc_videotoolbox" {
		t.Fatalf("macOS VT encoders = %+v", got)
	}
	if got := encoderListForProbe("windows", generic, mac); len(got) != 1 || got[0].Name != "hevc_videotoolbox" {
		t.Fatalf("Windows should keep the platform list: %+v", got)
	}
	if got := encoderListForProbe("windows", generic, nil); len(got) != 1 || got[0].Name != "h264_nvenc" {
		t.Fatalf("Windows fallback = %+v", got)
	}
}
