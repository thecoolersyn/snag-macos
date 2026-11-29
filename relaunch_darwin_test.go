//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartFreshInstanceSkipsSingleInstanceHandoff(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(dir, "open"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Run, not just Start: the log must exist before the helper returns.
	if err := startFreshInstance("/tmp/Fake.app", true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("launch was not awaited: %v", err)
	}
	got := string(b)
	for _, want := range []string{"-n", "/tmp/Fake.app", "--args", "--fresh-instance", "--tray"} {
		if !strings.Contains(got, want+"\n") {
			t.Errorf("open args missing %q:\n%s", want, got)
		}
	}
}
