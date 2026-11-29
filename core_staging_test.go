package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSweepStaging(t *testing.T) {
	dir := t.TempDir()
	gameDir := filepath.Join(dir, "Game")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(dir, ".snag-1.ts"),
		filepath.Join(gameDir, ".snag-2.ts"),
		filepath.Join(dir, "clip.mp4"),
	} {
		if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if n := sweepStaging(dir); n != 2 {
		t.Fatalf("removed %d staging files, want 2", n)
	}
	for _, p := range []string{filepath.Join(dir, ".snag-1.ts"), filepath.Join(gameDir, ".snag-2.ts")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("staging file %s survived", p)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "clip.mp4")); err != nil {
		t.Fatalf("finished clip was removed: %v", err)
	}
}
