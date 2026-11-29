package ffmpeg

import (
	"os"
	"path/filepath"
	"testing"
)

// A file that exists but is not a working ffmpeg must not be cached as a
// valid tool (WIN-032).
func TestLocateSkipsNonRunnableCandidate(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, exeName("ffmpeg"))
	if err := os.WriteFile(fake, []byte("this is not an ffmpeg binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, _ := Locate(dir, filepath.Join(dir, "install"))
	if got.FFmpeg == fake {
		t.Fatalf("Locate accepted a non-runnable candidate: %+v", got)
	}
}
