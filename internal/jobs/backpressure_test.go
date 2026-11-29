package jobs

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitStatus(t *testing.T, m *Manager, id, want string) Job {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		for _, j := range m.jobs {
			if j.ID == id && j.Status == want {
				res := snapshot(j)
				m.mu.Unlock()
				return res
			}
		}
		m.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s never reached status %q", id, want)
	return Job{}
}

// A saturated task queue must not block the caller of SubmitTask (WIN-022).
func TestSubmitTaskDoesNotBlockWhenSaturated(t *testing.T) {
	m := &Manager{taskQ: make(chan taskRequest, 1)}
	m.taskQ <- taskRequest{} // occupy the only slot
	returned := make(chan Job, 1)
	go func() {
		returned <- m.SubmitTask("test", "clip", "Test", func(context.Context, func(float64)) (string, error) {
			t.Error("task should not have run")
			return "", nil
		})
	}()
	var submitted Job
	select {
	case submitted = <-returned:
		if submitted.Status != "queued" {
			t.Fatalf("SubmitTask returned status %q, want queued", submitted.Status)
		}
	case <-time.After(time.Second):
		t.Fatal("SubmitTask blocked on a saturated task queue")
	}
	got := waitStatus(t, m, submitted.ID, "failed")
	if got.Error == "" {
		t.Fatal("rejected task has no explanatory error")
	}
}

// A busy pool must not stop later tasks from eventually running; back-pressure
// is owned by the dispatcher, not by the bound API call.
func TestSubmitTaskQueuesWhileBusy(t *testing.T) {
	m := New(Deps{})
	var ran atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		m.SubmitTask("test", "clip", "test", func(context.Context, func(float64)) (string, error) {
			defer wg.Done()
			ran.Add(1)
			return "", nil
		})
	}
	wg.Wait()
	if got := ran.Load(); got != 20 {
		t.Fatalf("ran %d of 20 queued tasks", got)
	}
}

// A saturated export queue must not block enqueue.
func TestEnqueueDoesNotBlockWhenQueueFull(t *testing.T) {
	m := &Manager{queue: make(chan *Job, 1)}
	m.queue <- &Job{ID: "occupant"}
	j := &Job{ID: "new", Status: "queued", CreatedAt: time.Now().UnixMilli()}
	got := m.enqueue(j)
	if got.Status != "failed" || got.Error == "" {
		t.Fatalf("enqueue on full queue: %+v", got)
	}
}
