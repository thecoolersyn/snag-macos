package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathWithinRoots(t *testing.T) {
	base := t.TempDir()
	clips := filepath.Join(base, "clips")
	other := filepath.Join(base, "other")
	if err := os.MkdirAll(clips, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	roots := []string{clips, ""}
	if !pathWithinRoots(filepath.Join(clips, "a.mp4"), roots) {
		t.Fatal("file inside the clips root was rejected")
	}
	if !pathWithinRoots(clips, roots) {
		t.Fatal("the root itself was rejected")
	}
	if pathWithinRoots(filepath.Join(other, "secret.txt"), roots) {
		t.Fatal("file outside the roots was accepted")
	}
	if pathWithinRoots(base, roots) {
		t.Fatal("parent of the root was accepted")
	}
}
