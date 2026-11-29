package jobs

import (
	"context"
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
