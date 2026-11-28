//go:build windows

package main

import (
	"os"
	"path/filepath"
)

func platformDataDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserCacheDir()
	}
	return filepath.Join(base, "Snag")
}

func platformLogDir(_ string) string { return "" }
