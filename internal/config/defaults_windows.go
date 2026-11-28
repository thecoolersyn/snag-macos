//go:build windows

package config

import (
	"os"
	"path/filepath"
)

func platformDefaults() Settings {
	home, _ := os.UserHomeDir()
	return Settings{
		ClipsDir:    filepath.Join(home, "Videos", "Snag"),
		Codec:       "h264",
		Encoder:     "auto",
		ShrinkCodec: "auto",
		Hotkeys: Hotkeys{
			SaveClip:     "F8",
			SaveShort:    "Shift+F8",
			Screenshot:   "Ctrl+F8",
			Bookmark:     "Alt+F8",
			ToggleBuffer: "Ctrl+Alt+F8",
		},
	}
}
