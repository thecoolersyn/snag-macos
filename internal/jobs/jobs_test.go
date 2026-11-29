package jobs

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"snag/internal/ffmpeg"
)

func waitJobDone(t *testing.T, m *Manager, id string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, j := range m.List() {
			if j.ID == id && (j.Status == "done" || j.Status == "failed" || j.Status == "canceled") {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish", id)
}

func TestSubmitSnapshotsRaceFree(t *testing.T) {
	release := make(chan struct{})
	m := New(Deps{Tools: func() ffmpeg.Tools { return ffmpeg.Tools{} }})

	j := m.SubmitTask("test", "clip", "test", func(context.Context, func(float64)) (string, error) {
		<-release
		return "", nil
	})
	if j.cancel != nil {
		t.Fatal("SubmitTask returned a job holding a live cancel function")
	}
	close(release)
	waitJobDone(t, m, j.ID)

	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tj := m.SubmitTask("test", "clip", "test", func(_ context.Context, progress func(float64)) (string, error) {
				progress(0.5)
				return "", nil
			})
			if tj.cancel != nil {
				t.Errorf("SubmitTask returned a live cancel function")
			}
		}()
	}
	wg.Wait()
	deadline := time.Now().Add(5 * time.Second)
	for m.Busy() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if m.Busy() {
		t.Fatal("tasks were still running after all submissions returned")
	}
}

func TestSubmitTaskBoundedConcurrency(t *testing.T) {
	m := New(Deps{Tools: func() ffmpeg.Tools { return ffmpeg.Tools{} }})
	var current, peak atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		m.SubmitTask("test", "clip", "test", func(context.Context, func(float64)) (string, error) {
			defer wg.Done()
			n := current.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			current.Add(-1)
			return "", nil
		})
	}
	wg.Wait()
	if got := peak.Load(); got > 8 {
		t.Fatalf("peak concurrent tasks = %d, want <= 8", got)
	}
}

func TestTrimKeepsRunningJobs(t *testing.T) {
	m := &Manager{}
	for i := 0; i < 50; i++ {
		m.jobs = append(m.jobs, &Job{Status: "running"})
	}
	m.trimLocked()
	if len(m.jobs) != 50 {
		t.Fatalf("trim kept %d running jobs, want all 50", len(m.jobs))
	}
}

func TestPurgePreviews(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "preview-old.mp4")
	fresh := filepath.Join(dir, "preview-fresh.mp4")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fresh, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	purgePreviews(dir)
	if _, err := os.Stat(old); err == nil {
		t.Fatal("stale preview was not removed")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("recent preview was removed")
	}
}

func TestCancelQueuedJobEmitsChange(t *testing.T) {
	m := New(Deps{})
	changes := make(chan []Job, 4)
	m.d.OnChange = func(list []Job) { changes <- list }
	m.mu.Lock()
	m.jobs = append(m.jobs, &Job{ID: "queued-job", Status: "queued"})
	m.mu.Unlock()

	m.Cancel("queued-job")
	select {
	case list := <-changes:
		found := false
		for _, j := range list {
			if j.ID == "queued-job" && j.Status == "canceled" {
				found = true
			}
		}
		if !found {
			t.Fatal("change event did not report the canceled job")
		}
	case <-time.After(time.Second):
		t.Fatal("Cancel did not emit a state change")
	}
}
