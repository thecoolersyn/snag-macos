package library

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"snag/internal/ffmpeg"
)

func TestOpenCorruptJSONPreservesOriginal(t *testing.T) {
	dir := t.TempDir()
	bad := []byte(`[{"id":"abc","path":"/tmp/old.mp4","title":"OLD",`)
	if err := os.WriteFile(filepath.Join(dir, "library.json"), bad, 0o644); err != nil {
		t.Fatal(err)
	}

	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	if len(l.List()) != 0 {
		t.Fatal("corrupt index should load as empty")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "library.json.corrupt-*"))
	if len(matches) != 1 {
		t.Fatalf("expected one quarantined copy of the corrupt index, got %q", matches)
	}
	got, err := os.ReadFile(matches[0])
	if err != nil || !bytes.Equal(got, bad) {
		t.Fatalf("quarantined copy = %q, %v; want original bytes", got, err)
	}

	l.Add(NewClip{Path: filepath.Join(dir, "new.mp4")})
	l.persist()
	live, err := os.ReadFile(filepath.Join(dir, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(live), "OLD") {
		t.Fatal("rewritten index contains data from the corrupt original")
	}
	got, err = os.ReadFile(matches[0])
	if err != nil || !bytes.Equal(got, bad) {
		t.Fatalf("corrupt copy was overwritten: %q, %v", got, err)
	}
}

func TestOpenSkipsInvalidEntries(t *testing.T) {
	dir := t.TempDir()
	data := `[null, {"id":"","path":"/tmp/empty.mp4"}, {"id":"good","path":"/tmp/good.mp4","title":"KEEP"}]`
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	list := l.List()
	if len(list) != 1 || list[0].ID != "good" {
		t.Fatalf("loaded %d clips, want only the one with a valid ID: %+v", len(list), list)
	}
}
