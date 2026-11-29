package tsbuf

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func addSegment(r *Ring, pts int64) {
	r.startSegment(pts)
	r.cur.data = bytes.Repeat([]byte{0x47}, 188*4)
	r.cur.size = len(r.cur.data)
	r.bytes += len(r.cur.data)
}

// The default buffer must live only in RAM: no segment file is created until
// someone explicitly opts into BufferOnDisk with SetDisk(dir).
func TestRAMBufferDoesNotWriteFiles(t *testing.T) {
	dir := t.TempDir()
	r := NewRing(time.Minute)
	r.pat = make([]byte, 188)
	r.pmt = make([]byte, 188)
	addSegment(r, 0)
	addSegment(r, clock)

	// Disk mode writes segments.
	r.SetDisk(dir)
	addSegment(r, 2*clock)
	r.FlushDisk()
	if n := countSegments(dir); n == 0 {
		t.Fatal("disk mode did not write a segment")
	}

	// RAM mode writes none, even as the ring rolls over.
	r.SetDisk("")
	before := countSegments(dir)
	for i := 3; i < 8; i++ {
		addSegment(r, int64(i)*clock)
	}
	if after := countSegments(dir); after != before {
		t.Fatalf("RAM mode wrote %d new segment files", after-before)
	}
	var out bytes.Buffer
	if _, err := r.Snapshot(&out, 2, -1); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		t.Fatal("snapshot produced no TS data")
	}
}

func countSegments(dir string) int {
	files, _ := filepath.Glob(filepath.Join(dir, "seg-*.ts"))
	return len(files)
}

func TestDiskModeStaleFilesRemoved(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "seg-old.ts"), []byte{1}, 0o644)
	r := NewRing(time.Minute)
	r.SetDisk(dir)
	if n := countSegments(dir); n != 0 {
		t.Fatal("stale segment was not removed")
	}
}
