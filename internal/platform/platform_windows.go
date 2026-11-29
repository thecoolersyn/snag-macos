//go:build windows

package platform

import (
	"context"
	"errors"
	"runtime"

	"snag/internal/ffmpeg"
	"snag/internal/winapi"
)

const osID = Windows

type runtimeImpl struct{}

var current Runtime = runtimeImpl{}

func (runtimeImpl) ID() ID { return osID }
func (runtimeImpl) Info() Info {
	return Info{OS: osID, Version: winapi.WindowsVersion(), Chip: "", Arch: runtime.GOARCH}
}
func (runtimeImpl) Features() Features {
	return Features{SmartMode: true, RuntimeToolsDownload: true}
}
func (runtimeImpl) SyncDir(dir string) error { return winapi.SyncDirectory(dir) }
func (runtimeImpl) Capture() CaptureEngine { return captureImpl{} }
func (runtimeImpl) Audio() Audio           { return audioImpl{} }
func (runtimeImpl) Hotkeys() Hotkeys       { return hotkeysImpl{} }
func (runtimeImpl) Tray() Tray             { return trayImpl{} }
func (runtimeImpl) Popup() Popup           { return popupImpl{} }
func (runtimeImpl) Secrets() Secrets       { return secretsImpl{} }
func (runtimeImpl) Trash() Trash           { return trashImpl{} }
func (runtimeImpl) Clipboard() Clipboard   { return clipboardImpl{} }
func (runtimeImpl) CloseOverlay()          { winapi.StopOverlay() }

type captureImpl struct{}

func (captureImpl) Available() bool { return true }
func (captureImpl) Probe() ([]Encoder, error) {
	// Report the same list core.go uses, so callers that trust the platform
	// abstraction do not see an empty encoder list on a capable Windows host.
	tools, err := ffmpeg.Locate("", "")
	if err != nil {
		return nil, err
	}
	if tools.FFmpeg == "" {
		return nil, errors.New("ffmpeg binary not found")
	}
	list := ffmpeg.ProbeEncoders(context.Background(), tools.FFmpeg)
	out := make([]Encoder, 0, len(list))
	for _, e := range list {
		out = append(out, Encoder{Name: e.Name, Label: e.Label, Available: e.Available,
			Hardware: e.Hardware, Detail: e.Detail})
	}
	return out, nil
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
