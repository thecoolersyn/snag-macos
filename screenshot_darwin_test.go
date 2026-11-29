//go:build darwin

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"snag/internal/config"
	"snag/internal/ffmpeg"
)

func TestScreenshotUsesNativeCapture(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + logFile + "\n" +
		"eval \"last=\\${$#}\"\n: > \"$last\"\n"
	if err := os.WriteFile(filepath.Join(dir, "screencapture"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := filepath.Join(dir, "shot.png")
	if err := captureScreenshot(context.Background(), ffmpeg.Tools{}, config.Settings{Monitor: 0}, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("screenshot file was not created: %v", err)
	}
	b, err := os.ReadFile(logFile)
	if err != nil || !strings.Contains(string(b), "-x") {
		t.Fatalf("screencapture args = %q, %v; want -x", b, err)
	}
}
