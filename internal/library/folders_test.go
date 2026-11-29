package library

import (
	"os"
	"path/filepath"
	"testing"

	"snag/internal/ffmpeg"
)

func TestPruneKeepsFolderClips(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	f, _ := l.CreateFolder("keep")
	var ids []string
	for _, name := range []string{"a.mp4", "b.mp4"} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, make([]byte, 1024), 0o644)
		ids = append(ids, l.Add(NewClip{Path: p}).ID)
	}
	l.UpdateMany(ids[:1], Patch{Folder: &f.ID})

	if n := l.Prune(1, true); n != 1 {
		t.Fatalf("pruned %d, want only the clip outside the folder", n)
	}
	if _, ok := l.Get(ids[0]); !ok {
		t.Fatal("folder clip was pruned")
	}
	if n := l.Prune(1, false); n != 1 {
		t.Fatalf("pruned %d with the setting off, want 1", n)
	}
}

func TestFolders(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	a := l.Add(NewClip{Path: dir + `\a.mp4`, Game: "Roblox"})
	b := l.Add(NewClip{Path: dir + `\b.mp4`, Game: "Roblox"})

	f, err := l.CreateFolder("  best   of  ")
	if err != nil || f.Name != "best of" {
		t.Fatalf("create: %+v %v", f, err)
	}
	if _, err := l.CreateFolder("Best Of"); err == nil {
		t.Fatal("duplicate name should fail")
	}
	if _, err := l.CreateFolder("   "); err == nil {
		t.Fatal("empty name should fail")
	}
	other, _ := l.CreateFolder("another")
	if _, err := l.RenameFolder(other.ID, "BEST OF"); err == nil {
		t.Fatal("rename onto a taken name should fail")
	}
	if _, err := l.RenameFolder(f.ID, "Best of"); err != nil {
		t.Fatalf("renaming to a new case of the same name: %v", err)
	}

	id := f.ID
	if err := l.UpdateMany([]string{a.ID, b.ID}, Patch{Folder: &id}); err != nil {
		t.Fatal(err)
	}
	gone := "nope"
	if err := l.UpdateMany([]string{a.ID}, Patch{Folder: &gone}); err == nil {
		t.Fatal("moving into a missing folder should fail")
	}
	if c, _ := l.Get(a.ID); c.Folder != id {
		t.Fatalf("clip a folder = %q", c.Folder)
	}

	reopened := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	if got := reopened.Folders(); len(got) != 2 || got[0].Name != "another" || got[1].Name != "Best of" {
		t.Fatalf("folders after reopen: %+v", got)
	}

	if err := l.DeleteFolder(id); err != nil {
		t.Fatal(err)
	}
	if c, _ := l.Get(b.ID); c.Folder != "" {
		t.Fatalf("clip b still in deleted folder %q", c.Folder)
	}
	if len(l.Folders()) != 1 {
		t.Fatalf("folders after delete: %+v", l.Folders())
	}
}

func TestDeleteFolderSaveFailureKeepsAssignments(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	f, err := l.CreateFolder("keep")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "clip.mp4")
	os.WriteFile(p, make([]byte, 1024), 0o644)
	id := l.Add(NewClip{Path: p}).ID
	fid := f.ID
	l.UpdateMany([]string{id}, Patch{Folder: &fid})

	// Fail the save portably: a file cannot be written when its path is an
	// existing directory. chmod-based permission failures are a no-op on
	// Windows, so this exercises the same rollback path on every platform.
	blocked := filepath.Join(dir, "blocked")
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	l.foldersPath = blocked

	if err := l.DeleteFolder(fid); err == nil {
		t.Fatal("DeleteFolder succeeded even though folders.json could not be saved")
	}
	if len(l.Folders()) != 1 || l.Folders()[0].ID != fid {
		t.Fatalf("folder was removed in memory despite the failed save: %+v", l.Folders())
	}
	if c, _ := l.Get(id); c.Folder != fid {
		t.Fatalf("clip assignment was cleared despite the failed save: %q", c.Folder)
	}
}

func TestPruneSkippedWhileBusy(t *testing.T) {
	dir := t.TempDir()
	l := Open(dir, func() ffmpeg.Tools { return ffmpeg.Tools{} }, nil)
	p := filepath.Join(dir, "clip.mp4")
	os.WriteFile(p, make([]byte, 1<<20), 0o644)
	id := l.Add(NewClip{Path: p}).ID
	l.SetBusy(func() bool { return true })
	if n := l.Prune(1, false); n != 0 {
		t.Fatalf("pruned %d clips while busy", n)
	}
	if _, ok := l.Get(id); !ok {
		t.Fatal("clip was deleted while jobs were in flight")
	}
}
