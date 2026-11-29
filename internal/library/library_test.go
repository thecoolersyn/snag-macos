package library

import (
	"os"
	"path/filepath"
	"testing"

	"snag/internal/ffmpeg"
)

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
