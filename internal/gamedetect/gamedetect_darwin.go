//go:build darwin

package gamedetect

import (
	"sync"
	"time"

	"snag/internal/helper"
)

type Info struct {
	Exe        string `json:"exe"`
	Name       string `json:"name"`
	IsGame     bool   `json:"isGame"`
	Fullscreen bool   `json:"fullscreen"`
}

var (
	mu     sync.Mutex
	recent Info
	seenAt time.Time
)

// Current reports the frontmost app. Smart auto-start is deliberately off on
// macOS (there is no reliable game detection without Accessibility access),
// but the app name is used for clip naming just like on Windows.
func Current() Info {
	app, err := helper.FrontmostApp()
	if err != nil {
		return Info{}
	}
	name := app.Name
	if name == "" {
		name = app.Exe
	}
	info := Info{Exe: app.Bundle, Name: name}
	mu.Lock()
	if name != "" {
		recent, seenAt = info, time.Now()
	}
	mu.Unlock()
	return info
}

// Forget clears the cached foreground app (used by tests to isolate cases).
func Forget() {
	mu.Lock()
	recent, seenAt = Info{}, time.Time{}
	mu.Unlock()
}

// Recent keeps the last foreground app for a short grace period, so saving
// after alt-tabbing still names the clip after the game.
func Recent(window time.Duration) Info {
	mu.Lock()
	defer mu.Unlock()
	if time.Since(seenAt) > window {
		return Info{}
	}
	return recent
}
