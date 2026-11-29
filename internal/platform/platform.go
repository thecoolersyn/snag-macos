// Package platform is the abstraction layer between the shared application
// code and the OS. Each OS implements the interfaces in a build-tagged file;
// callers never branch on GOOS directly.
package platform

// ID is the runtime platform reported to the frontend.
type ID string

const (
	Windows ID = "windows"
	Darwin  ID = "darwin"
)

// Info is included in Bootstrap and in diagnostics.
type Info struct {
	OS         ID     `json:"os"`
	Version    string `json:"version"`
	Chip       string `json:"chip"`
	Arch       string `json:"arch"`
	BundlePath string `json:"bundlePath"` // macOS: which TCC entry this build is
	Signer     string `json:"signer"`     // ad-hoc or the stable signing identity
}

// PermissionState is the TCC/privilege state for a capability.
type PermissionState string

const (
	Granted       PermissionState = "granted"
	Denied        PermissionState = "denied"
	NotDetermined PermissionState = "notDetermined"
	Unsupported   PermissionState = "unsupported"
)

type Permissions struct {
	ScreenRecording PermissionState `json:"screenRecording"`
	Microphone      PermissionState `json:"microphone"`
	// The helper is a separate TCC subject. Both must be granted before
	// ScreenCaptureKit can actually deliver frames.
	ScreenApp    bool `json:"screenApp"`
	ScreenHelper bool `json:"screenHelper"`
}

// CaptureEngine is the GPU capture/encode boundary. The Windows implementation
// drives ffmpeg (ddagrab/WGC); macOS drives the SnagCapture helper (SCK + VT).
type CaptureEngine interface {
	Available() bool
	Probe() ([]Encoder, error)
	Permissions() Permissions
	RequestPermission(string) error
}

// Encoder describes one hardware encoder discovered at runtime.
type Encoder struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
	Hardware  bool   `json:"hardware"`
	Detail    string `json:"detail,omitempty"`
}

// Audio is the system/mic input boundary.
type Audio interface {
	Available() bool
	SystemAudioSeparateTrack() bool
	Permission() PermissionState
}

// Hotkeys is the global-shortcut boundary. Wails uses Carbon on macOS and
// RegisterHotKey on Windows, so both implementations are thin.
type Hotkeys interface {
	Remappable() bool
	ModifierNames() map[string]string
}

// Tray is the menu-bar / system-tray boundary.
type Tray interface {
	Available() bool
	HidesFromDock() bool
}

// Popup is the hidden save-feedback window boundary.
type Popup interface {
	ExcludedFromCapture() bool
	ActivatesApp() bool
}

// Secrets stores the AI key. DPAPI on Windows, Keychain on macOS.
type Secrets interface {
	Protect(string) (string, error)
	Unprotect(string) (string, error)
}

// Trash moves deleted clips to the OS recycle bin / Trash.
type Trash interface {
	Move(...string) error
}

// Clipboard copies text and file URLs.
type Clipboard interface {
	CopyText(string) error
	CopyFiles(...string) error
}

// Features describes optional platform behavior. Shared code consults these
// flags instead of branching on runtime.GOOS directly.
type Features struct {
	SmartMode              bool // Windows-only adaptive capture mode
	RuntimeToolsDownload   bool // ffmpeg can be downloaded at runtime
	PreferPlatformEncoders bool // use the platform's hardware encoder list
	HardwareQualityBoost   bool // hardware encoding is cheap enough to raise bitrate
	OnboardCodecProbe      bool // first-launch codec probe against platform capture
}

// Runtime collects the capabilities the shared app needs.
type Runtime interface {
	ID() ID
	Info() Info
	Features() Features
	SyncDir(string) error
	Capture() CaptureEngine
	Audio() Audio
	Hotkeys() Hotkeys
	Tray() Tray
	Popup() Popup
	Secrets() Secrets
	Trash() Trash
	Clipboard() Clipboard
	// CloseOverlay releases platform UI resources created on their own threads.
	CloseOverlay()
}

// Current returns the build's platform implementation.
func Current() Runtime { return current }

var (
	_ CaptureEngine = (*captureImpl)(nil)
	_ Audio         = (*audioImpl)(nil)
	_ Hotkeys       = (*hotkeysImpl)(nil)
	_ Tray          = (*trayImpl)(nil)
	_ Popup         = (*popupImpl)(nil)
	_ Secrets       = (*secretsImpl)(nil)
	_ Trash         = (*trashImpl)(nil)
	_ Clipboard     = (*clipboardImpl)(nil)
)
