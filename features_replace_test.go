package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceOriginalStagesBeforeTrashing(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "clip.mp4")
	export := filepath.Join(dir, "export.mp4")
	dest := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(orig, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(export, []byte("trimmed"), 0o644); err != nil {
		t.Fatal(err)
	}
	trashed := false
	err := replaceOriginal(orig, export, dest, func(p string) error {
		st, err := os.Stat(dest + ".snag-new")
		if err != nil || st.Size() == 0 {
			return errors.New("trash called before the replacement was written")
		}
		trashed = true
		return os.Remove(p)
	})
	if err != nil || !trashed {
		t.Fatalf("replaceOriginal: %v, trashed=%v", err, trashed)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "trimmed" {
		t.Fatalf("replacement = %q, %v", got, err)
	}
}

func TestReplaceOriginalFailureKeepsSource(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "clip.mp4")
	export := filepath.Join(dir, "export.mp4")
	if err := os.WriteFile(orig, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(export, []byte("trimmed"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := replaceOriginal(orig, export, filepath.Join(dir, "clip.mp4"), func(string) error {
		return errors.New("trash unavailable")
	})
	if err == nil {
		t.Fatal("expected the trash failure to be reported")
	}
	if _, err := os.Stat(orig); err != nil {
		t.Fatalf("source was removed despite a failed replace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "clip.mp4.snag-new")); err == nil {
		t.Fatal("staging copy was left behind")
	}
}

func TestShrinkWorthKeeping(t *testing.T) {
	if shrinkWorthKeeping(1000, 950) {
		t.Fatal("a 5% reduction should be discarded")
	}
	if !shrinkWorthKeeping(1000, 900) {
		t.Fatal("a 10% reduction should be kept")
	}
	if shrinkWorthKeeping(1000, 0) {
		t.Fatal("a zero-byte output is not a successful shrink")
	}
}
