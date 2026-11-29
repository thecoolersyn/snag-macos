//go:build darwin

package recorder

import (
	"os/exec"
	"testing"
	"time"
)

func TestStopHelperKillsAndReaps(t *testing.T) {
	cmd := exec.Command("sh", "-c", "sleep 30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	fed := make(chan error, 1)
	close(fed) // the feed goroutine has already finished

	done := make(chan struct{})
	go func() { stopHelper(cmd, exited, fed); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		t.Fatal("stopHelper did not reap the helper")
	}
	if cmd.ProcessState == nil {
		t.Fatal("helper process was not reaped by stopHelper")
	}
}
