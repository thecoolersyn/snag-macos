package library

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

func TestPersistWriteFailureRetries(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	l.Add(NewClip{Path: filepath.Join(dir, "clip.mp4"), Game: "KEEP"})
	l.mu.Lock()
	if l.saveT != nil {
		l.saveT.Stop()
	}
	l.mu.Unlock()

	var attempts atomic.Int32
	original := l.writeFn
	l.mu.Lock()
	l.writeFn = func(string, []byte) error {
		attempts.Add(1)
		return errors.New("disk full")
	}
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.writeFn = original
		l.mu.Unlock()
	}()

	l.persist()
	time.Sleep(1200 * time.Millisecond)
	if got := attempts.Load(); got < 2 {
		t.Fatalf("write failed once but was retried %d times total, want >= 2", got)
	}

	l.mu.Lock()
	l.writeFn = original
	l.mu.Unlock()
	l.persist()
	data, err := os.ReadFile(filepath.Join(dir, "library.json"))
	if err != nil || !strings.Contains(string(data), "KEEP") {
		t.Fatalf("index after recovery = %q, %v; want persisted clip", data, err)
	}
}

func TestCloseFlushesPendingDebounce(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	l.Add(NewClip{Path: filepath.Join(dir, "clip.mp4"), Game: "FLUSH"})

	closer, ok := any(l).(interface{ Close() })
	if !ok {
		t.Fatal("Library.Close is missing: the debounced index cannot be flushed on shutdown")
	}
	closer.Close()

	data, err := os.ReadFile(filepath.Join(dir, "library.json"))
	if err != nil || !strings.Contains(string(data), "FLUSH") {
		t.Fatalf("index after Close = %q, %v; want the pending clip persisted", data, err)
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

func TestScanKeepsClipsOnUnavailableVolume(t *testing.T) {
	dir := t.TempDir()
	clips := filepath.Join(dir, "clips")
	if err := os.MkdirAll(clips, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(clips, "game.mp4")
	if err := os.WriteFile(p, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	id := l.Add(NewClip{Path: p, Game: "Game"}).ID

	// Simulate the volume going away.
	if err := os.Rename(clips, clips+"-unmounted"); err != nil {
		t.Fatal(err)
	}
	l.Scan(clips, filepath.Join(dir, "exports"))
	if c, ok := l.Get(id); !ok || c.Game != "Game" {
		t.Fatalf("clip metadata was lost while the volume was unavailable: %+v, ok=%v", c, ok)
	}
}

func TestOutputProducedRequiresFile(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "thumb.jpg")
	if outputProduced(nil, missing) {
		t.Fatal("exit code 0 with no output file was reported as generated")
	}
	if err := os.WriteFile(missing, []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !outputProduced(nil, missing) {
		t.Fatal("a non-empty output file was not recognized")
	}
	if outputProduced(errors.New("ffmpeg failed"), missing) {
		t.Fatal("a failed command was reported as generated")
	}
}

func TestDropFilesRemovesAllWaveformCaches(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	os.MkdirAll(l.ThumbDir(), 0o755)
	high := l.wavePath("clip", 7)
	if err := os.WriteFile(high, []byte("wave"), 0o644); err != nil {
		t.Fatal(err)
	}
	l.dropFiles("clip")
	if _, err := os.Stat(high); err == nil {
		t.Fatal("waveform cache for track 7 survived dropFiles")
	}
}
