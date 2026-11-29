//go:build windows

package winapi

import "testing"

func TestSyncDirectoryOnWindows(t *testing.T) {
	dir := t.TempDir()
	if err := SyncDirectory(dir); err != nil {
		t.Fatalf("SyncDirectory(%q): %v", dir, err)
	}
}
