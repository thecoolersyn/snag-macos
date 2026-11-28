//go:build darwin

package ffmpeg

import (
	"os"
	"path/filepath"
)

// bundleDir is Contents/MacOS inside Snag.app. build.sh copies ffmpeg and
// ffprobe there so the live path stays FFmpeg-free and export needs no PATH.
func bundleDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}
