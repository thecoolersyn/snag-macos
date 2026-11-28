//go:build darwin

package main

import (
	"os"
	"path/filepath"
)

func platformDataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "Snag")
}

// Logs live in ~/Library/Logs/Snag so Application Support stays small and
// backups of settings/library data do not include megabytes of log text.
func platformLogDir(_ string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Logs", "Snag")
}
