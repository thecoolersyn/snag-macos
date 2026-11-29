//go:build darwin

package helper

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestStartDetachedReapsChild(t *testing.T) {
	cmd := exec.Command("sh", "-c", "exit 0")
	if err := StartDetached(cmd); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var ws syscall.WaitStatus
		_, err := syscall.Wait4(pid, &ws, syscall.WNOHANG, nil)
		if errors.Is(err, syscall.ECHILD) {
			return // already reaped by StartDetached
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("detached child was not reaped")
}
