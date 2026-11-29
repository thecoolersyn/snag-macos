//go:build darwin

package platform

import (
	"context"
	"os"
	"runtime"
	"strings"

	"os/exec"
	"path/filepath"

	"snag/internal/helper"
	"snag/internal/winapi"
)

const osID = Darwin

type runtimeImpl struct{}

var current Runtime = runtimeImpl{}

func (runtimeImpl) ID() ID { return osID }
func (runtimeImpl) Features() Features {
	return Features{PreferPlatformEncoders: true, HardwareQualityBoost: true, OnboardCodecProbe: true}
}
func (runtimeImpl) SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func (runtimeImpl) Info() Info {
	chip := "Apple Silicon"
	if gpus := winapi.GPUs(); len(gpus) > 0 && gpus[0].Name != "" {
		chip = gpus[0].Name
	}
	bundle, signer := bundleIdentity()
	return Info{OS: osID, Version: winapi.WindowsVersion(), Chip: chip,
		Arch: runtime.GOARCH, BundlePath: bundle, Signer: signer}
}
func (runtimeImpl) Capture() CaptureEngine { return captureImpl{} }
func (runtimeImpl) Audio() Audio           { return audioImpl{} }
func (runtimeImpl) Hotkeys() Hotkeys       { return hotkeysImpl{} }
func (runtimeImpl) Tray() Tray             { return trayImpl{} }
func (runtimeImpl) Popup() Popup           { return popupImpl{} }
func (runtimeImpl) Secrets() Secrets       { return secretsImpl{} }
func (runtimeImpl) Trash() Trash           { return trashImpl{} }
func (runtimeImpl) Clipboard() Clipboard   { return clipboardImpl{} }
func (runtimeImpl) CloseOverlay()          {} // macOS overlays are owned by Wails

// bundleIdentity reports which on-disk Snag.app this process came from and
// how it is signed, so users can pick the right entry among old TCC rows.
func bundleIdentity() (string, string) {
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	dir := filepath.Clean(filepath.Dir(exe))
	for i := 0; i < 6 && filepath.Ext(dir) != ".app"; i++ {
		dir = filepath.Dir(dir)
	}
	if filepath.Ext(dir) != ".app" {
		return "", ""
	}
	out, err := exec.Command("codesign", "-dv", "--verbose=2", dir).CombinedOutput()
	signer := ""
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Authority=") {
			signer = strings.TrimPrefix(line, "Authority=")
			break
		}
		if strings.HasPrefix(line, "Signature=adhoc") {
			signer = "ad-hoc (changes every build)"
			break
		}
	}
	return dir, signer
}

type captureImpl struct{}

func (captureImpl) Available() bool { return helper.Find() != "" }
func (captureImpl) Probe() ([]Encoder, error) {
	list, err := helper.HardwareEncoders(context.Background())
	if err != nil {
		return nil, err
	}
	out := make([]Encoder, 0, len(list))
	for _, e := range list {
		label := strings.ReplaceAll(e.Name, "_", " ")
		if e.Name == "hevc10_videotoolbox" {
			label = "VideoToolbox HEVC 10-bit (Apple GPU)"
		} else if e.Name == "hevc_videotoolbox" {
			label = "VideoToolbox HEVC (Apple GPU)"
		} else if e.Name == "h264_videotoolbox" {
			label = "VideoToolbox H.264 (Apple GPU)"
		}
		out = append(out, Encoder{
			Name: e.Name, Label: label,
			Available: e.Available, Hardware: e.Hardware, Detail: e.EncoderID,
		})
	}
	return out, nil
}
func (captureImpl) Permissions() Permissions {
	p, err := helper.Permissions(context.Background())
	if err != nil {
		return Permissions{ScreenRecording: NotDetermined, Microphone: NotDetermined}
	}
	// Both processes need Screen Recording. Checking either one alone gives
	// a false "ready" while the helper is still blocked.
	appOK := appScreenGranted()
	helperOK := p.Screen
	screen := Denied
	if appOK && helperOK {
		screen = Granted
	}
	mic := Denied
	switch p.Mic {
	case "authorized":
		mic = Granted
	case "notDetermined":
		mic = NotDetermined
	}
	return Permissions{ScreenRecording: screen, Microphone: mic,
		ScreenApp: appOK, ScreenHelper: helperOK}
}
func (captureImpl) RequestPermission(what string) error {
	if what == "screen-helper" {
		return helper.Request(context.Background(), "screen")
	}
	if what == "screen" {
		// Ask from both code identities; either can be the TCC subject that
		// ScreenCaptureKit blames.
		appRequestScreen()
		_ = helper.Request(context.Background(), "screen")
		return nil
	}
	return helper.Request(context.Background(), what)
}

type audioImpl struct{}

func (audioImpl) Available() bool                { return true }
func (audioImpl) SystemAudioSeparateTrack() bool { return false } // SCK exposes one system track
func (audioImpl) Permission() PermissionState    { return captureImpl{}.Permissions().Microphone }

type hotkeysImpl struct{}

func (hotkeysImpl) Remappable() bool { return true }
func (hotkeysImpl) ModifierNames() map[string]string {
	return map[string]string{"cmd": "⌘", "option": "⌥", "ctrl": "⌃", "shift": "⇧"}
}

type trayImpl struct{}

func (trayImpl) Available() bool     { return true }
func (trayImpl) HidesFromDock() bool { return true } // LSUIElement

type popupImpl struct{}

func (popupImpl) ExcludedFromCapture() bool { return true }  // NSWindowSharingNone
func (popupImpl) ActivatesApp() bool        { return false } // non-activating NSPanel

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
