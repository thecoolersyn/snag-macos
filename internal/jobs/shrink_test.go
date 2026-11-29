package jobs

import (
	"strings"
	"testing"
)

func TestShrinkTries(t *testing.T) {
	av1 := shrinkTries("av1")
	if len(av1) == 0 {
		t.Fatal("no AV1 encoders")
	}
	for _, tr := range av1 {
		if !strings.Contains(tr.enc, "av1") {
			t.Fatalf("AV1 preference selected %q", tr.enc)
		}
	}
	hevc := shrinkTries("hevc")
	if len(hevc) == 0 {
		t.Fatal("no HEVC encoders")
	}
	for _, tr := range hevc {
		if !strings.Contains(tr.enc, "hevc") && tr.enc != "libx265" {
			t.Fatalf("HEVC preference selected %q", tr.enc)
		}
	}
	auto := shrinkTries("auto")
	if len(auto) != len(allShrinkEncoders) {
		t.Fatalf("auto = %d encoders, want %d", len(auto), len(allShrinkEncoders))
	}
	// Software AV1 must always be the last resort.
	if auto[len(auto)-1].enc != "libsvtav1" {
		t.Fatalf("last auto encoder = %q", auto[len(auto)-1].enc)
	}
}

func TestShrinkCodecNormalized(t *testing.T) {
	// The default itself is platform-specific; it must always be selectable.
	for _, pref := range []string{"auto", "av1", "hevc"} {
		if len(shrinkTries(pref)) == 0 {
			t.Fatalf("%s has no encoders", pref)
		}
	}
}

func TestVideoToolboxShrinkReachable(t *testing.T) {
	found := false
	for _, tr := range shrinkTries("hevc") {
		if tr.enc == "hevc_videotoolbox" {
			found = true
		}
	}
	if !found {
		t.Fatal("hevc_videotoolbox missing from hevc shrink tries")
	}
	if !shrinkAllowed("hevc_videotoolbox", map[string]bool{}, "darwin") {
		t.Fatal("VT shrink try is hidden when the probe returns no encoders")
	}
	if shrinkAllowed("hevc_videotoolbox", map[string]bool{"libx265": true}, "windows") {
		t.Fatal("unavailable encoder should still be skipped on Windows")
	}
}
