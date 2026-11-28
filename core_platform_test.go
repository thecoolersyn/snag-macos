package main

import (
	"testing"

	"snag/internal/platform"
)

func TestShouldRelaunch(t *testing.T) {
	denied := platform.Permissions{ScreenRecording: platform.Denied, Microphone: platform.Denied}
	granted := platform.Permissions{ScreenRecording: platform.Granted, Microphone: platform.Granted}
	if !shouldRelaunch("screen", denied, granted) {
		t.Fatal("screen grant should relaunch")
	}
	if !shouldRelaunch("mic", denied, granted) {
		t.Fatal("mic grant should relaunch")
	}
	if shouldRelaunch("screen", granted, granted) {
		t.Fatal("already granted must not relaunch")
	}
	if shouldRelaunch("screen", denied, denied) {
		t.Fatal("denied must not relaunch")
	}
}

func TestNeedsRelaunch(t *testing.T) {
	appOnly := platform.Permissions{ScreenRecording: platform.Denied,
		ScreenApp: true, ScreenHelper: false}
	if !needsRelaunch("screen", appOnly, appOnly) {
		t.Fatal("app granted but helper blocked must relaunch")
	}
	both := platform.Permissions{ScreenRecording: platform.Granted,
		ScreenApp: true, ScreenHelper: true}
	if needsRelaunch("screen", both, both) {
		t.Fatal("both granted must not relaunch")
	}
}

func TestInitialCodec(t *testing.T) {
	if got := initialCodec("h264", nil); got != "h264" {
		t.Fatal(got)
	}
	if got := initialCodec("hevc", nil); got != "h264" {
		t.Fatal("no encoder should fall back to h264, got " + got)
	}
	encs := []platform.Encoder{{Name: "hevc_videotoolbox", Available: true, Hardware: true}}
	if got := initialCodec("hevc", encs); got != "hevc" {
		t.Fatal("hardware HEVC should be kept, got " + got)
	}
	encs[0].Hardware = false
	if got := initialCodec("hevc", encs); got != "h264" {
		t.Fatal("software-only encoder should fall back, got " + got)
	}
}
