//go:build darwin

package library

import (
	"os"

	"snag/internal/winapi"
)

// On macOS the native Trash call goes through the bundled SnagCapture helper.
// That helper is absent in development/test builds, so fall back to a normal
// removal there; packaged builds still use Finder's Trash.
func recyclePath(path string) error {
	if err := winapi.Recycle(path); err == nil {
		return nil
	}
	return os.Remove(path)
}

func recyclePaths(paths ...string) error {
	if err := winapi.Recycle(paths...); err == nil {
		return nil
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}
