//go:build windows

package winapi

import (
	"os"
	"strings"
	"testing"
)

func TestFullscreenStyle(t *testing.T) {
	const wsCaption = 0x00C00000
	const wsThickFrame = 0x00040000
	if !fullscreenStyle(wsThickFrame) {
		t.Fatal("borderless window should count as fullscreen")
	}
	if fullscreenStyle(wsCaption | wsThickFrame) {
		t.Fatal("maximized window with a caption must not count as fullscreen")
	}
}

func TestToastScaleUsesMonitorDPI(t *testing.T) {
	orig := ovScale
	ovScale = 1.25
	defer func() { ovScale = orig }()
	if got := toastScale(Monitor{DPI: 192}); got != 2 {
		t.Fatalf("toastScale(192 dpi) = %v, want 2", got)
	}
	if got := toastScale(Monitor{}); got != 1.25 {
		t.Fatalf("toastScale with no DPI = %v, want system scale", got)
	}
}

func TestRunAfterExitBatchPreservesQuoting(t *testing.T) {
	path, err := writeAfterExitBat(AfterExitAction{Kind: AfterExitRemoveFile, Path: `C:\Program Files\Snag\old.exe`})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `del /F /Q "C:\Program Files\Snag\old.exe"`) {
		t.Fatalf("batch mangled the command: %q", b)
	}
}
