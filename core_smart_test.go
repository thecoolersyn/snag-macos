package main

import (
	"runtime"
	"testing"

	"snag/internal/config"
)

func TestSmartModeOnlyActiveOnWindows(t *testing.T) {
	s := config.Defaults()
	s.SmartMode = true
	want := runtime.GOOS == "windows"
	if got := smartModeActive(s); got != want {
		t.Fatalf("smartModeActive = %v on %s, want %v", got, runtime.GOOS, want)
	}
}
