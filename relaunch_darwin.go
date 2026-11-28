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
	cmd := exec.Command("open", "-n", dir, "--args", "--tray")
	if err := cmd.Start(); err != nil {
		return err
	}
	return nil
}
