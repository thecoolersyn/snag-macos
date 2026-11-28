//go:build darwin

package config

import (
	"os"
	"path/filepath"
	"runtime"
)

func platformDefaults() Settings {
	home, _ := os.UserHomeDir()
	codec := "h264"
	// Apple Silicon has a very capable HEVC encoder; Intel Macs generally
	// encode H.264 more efficiently. Both are still user-changeable.
	if runtime.GOARCH == "arm64" {
		codec = "hevc"
	}
	return Settings{
		ClipsDir: filepath.Join(home, "Movies", "Snag"),
		Codec:    codec,
		Encoder:  "auto",
		// No hardware AV1 encoder on Apple Silicon: prefer VideoToolbox HEVC.
		ShrinkCodec: "hevc",
		Hotkeys: Hotkeys{
			SaveClip:     "F8",
			SaveShort:    "Shift+F8",
			Screenshot:   "Cmd+F8",
			Bookmark:     "Option+F8",
			ToggleBuffer: "Cmd+Option+F8",
		},
	}
}
