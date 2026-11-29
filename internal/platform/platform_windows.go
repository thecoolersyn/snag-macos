//go:build windows

package platform

import (
	"runtime"

	"snag/internal/winapi"
)

const osID = Windows

type runtimeImpl struct{}

var current Runtime = runtimeImpl{}

func (runtimeImpl) ID() ID { return osID }
func (runtimeImpl) Info() Info {
	return Info{OS: osID, Version: winapi.WindowsVersion(), Chip: "", Arch: runtime.GOARCH}
}
func (runtimeImpl) Capture() CaptureEngine { return captureImpl{} }
func (runtimeImpl) Audio() Audio           { return audioImpl{} }
func (runtimeImpl) Hotkeys() Hotkeys       { return hotkeysImpl{} }
func (runtimeImpl) Tray() Tray             { return trayImpl{} }
func (runtimeImpl) Popup() Popup           { return popupImpl{} }
func (runtimeImpl) Secrets() Secrets       { return secretsImpl{} }
func (runtimeImpl) Trash() Trash           { return trashImpl{} }
func (runtimeImpl) Clipboard() Clipboard   { return clipboardImpl{} }

type captureImpl struct{}

func (captureImpl) Available() bool { return true }
func (captureImpl) Probe() ([]Encoder, error) {
	// The Windows encoder list comes from ffmpeg.ProbeEncoders in core.go; this
	// method exists so callers can ask the platform without importing ffmpeg.
	return nil, nil
}
func (captureImpl) Permissions() Permissions {
	return Permissions{ScreenRecording: Granted, Microphone: Granted,
		ScreenApp: true, ScreenHelper: true}
}
func (captureImpl) RequestPermission(string) error { return nil }

type audioImpl struct{}

func (audioImpl) Available() bool                { return true }
func (audioImpl) SystemAudioSeparateTrack() bool { return true } // Win11 per-process loopback
func (audioImpl) Permission() PermissionState    { return Granted }

type hotkeysImpl struct{}

func (hotkeysImpl) Remappable() bool { return true }
func (hotkeysImpl) ModifierNames() map[string]string {
	return map[string]string{"ctrl": "Ctrl", "alt": "Alt", "shift": "Shift", "cmd": "Win", "option": "Alt"}
}

type trayImpl struct{}

func (trayImpl) Available() bool     { return true }
func (trayImpl) HidesFromDock() bool { return false }

type popupImpl struct{}

func (popupImpl) ExcludedFromCapture() bool { return winapi.DisplayAffinityApplied() }
func (popupImpl) ActivatesApp() bool        { return false }

type secretsImpl struct{}

func (secretsImpl) Protect(s string) (string, error)   { return winapi.Protect(s) }
func (secretsImpl) Unprotect(s string) (string, error) { return winapi.Unprotect(s) }

type trashImpl struct{}

func (trashImpl) Move(paths ...string) error { return winapi.Recycle(paths...) }

type clipboardImpl struct{}

func (clipboardImpl) CopyText(s string) error { return winapi.CopyText(s) }
func (clipboardImpl) CopyFiles(paths ...string) error {
	return winapi.CopyFiles(paths...)
}
