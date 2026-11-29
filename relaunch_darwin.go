//go:build darwin

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// relaunchApp starts a fresh instance of the .app and lets the current one
// exit. macOS only applies a newly granted Screen Recording permission to a
// new process, so this removes the manual quit/reopen step.
func relaunchApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Clean(filepath.Dir(exe))
	for i := 0; i < 6 && filepath.Ext(dir) != ".app"; i++ {
		dir = filepath.Dir(dir)
	}
	if filepath.Ext(dir) != ".app" {
		return errors.New("not running from a .app bundle")
	}
	return startFreshInstance(dir, true)
}

// startFreshInstance asks Launch Services for a new process that skips the
// single-instance handoff. Run (not Start) is used so a failed launch is
// reported instead of quitting the old instance with nothing to replace it.
func startFreshInstance(app string, tray bool) error {
	args := []string{"-n", app, "--args", "--fresh-instance"}
	if tray {
		args = append(args, "--tray")
	}
	return exec.Command("open", args...).Run()
}
