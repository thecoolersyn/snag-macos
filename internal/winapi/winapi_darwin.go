//go:build darwin

// Package winapi's macOS implementation mirrors the Windows API surface so
// the shared root code (core.go, service.go, features.go) does not need forks.
// Native work is delegated to the small SnagCapture helper.
package winapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"snag/internal/helper"
)

const CreateNoWindow = 0
const BelowNormalPriority = 0

func HideConsole(_ *exec.Cmd, _ bool) {}

func DiskFree(path string) (uint64, uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	bs := uint64(st.Bsize)
	return uint64(st.Bavail) * bs, uint64(st.Blocks) * bs, nil
}

// ProcessUsage returns CPU time in 100 ns ticks and resident bytes, matching
// the Windows implementation so the shared recorder math is unchanged.
// The status ticker asks about this process once a second; getrusage avoids a
// fork on every tick. Other PIDs still use ps for API parity with Windows.
func ProcessUsage(pid int) (uint64, uint64, error) {
	if pid == os.Getpid() {
		var ru syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
			return 0, 0, err
		}
		cpu := uint64(ru.Utime.Sec+ru.Stime.Sec)*1e7 + uint64(ru.Utime.Usec+ru.Stime.Usec)*10
		return cpu, uint64(ru.Maxrss), nil
	}
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "time=,rss=").Output()
	if err != nil {
		return 0, 0, err
	}
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return 0, 0, errors.New("unexpected ps output")
	}
	rss, _ := strconv.ParseUint(f[1], 10, 64)
	rss *= 1024
	var seconds float64
	for _, p := range strings.Split(f[0], ":") {
		v, _ := strconv.ParseFloat(p, 64)
		seconds = seconds*60 + v
	}
	return uint64(seconds * 1e7), rss, nil
}

type Rect struct{ Left, Top, Right, Bottom int32 }

func (r Rect) W() int { return int(r.Right - r.Left) }
func (r Rect) H() int { return int(r.Bottom - r.Top) }

type ForegroundInfo struct {
	PID        int
	Exe        string
	Title      string
	Class      string
	Fullscreen bool
}

func Foreground() (ForegroundInfo, error) {
	app, err := helper.FrontmostApp()
	if err != nil {
		return ForegroundInfo{}, err
	}
	return ForegroundInfo{Exe: app.Exe, Title: app.Name, Class: app.Bundle}, nil
}

type Monitor struct {
	Index   int     `json:"index"`
	Left    int     `json:"left"`
	Top     int     `json:"top"`
	Width   int     `json:"width"`
	Height  int     `json:"height"`
	Primary bool    `json:"primary"`
	Label   string  `json:"label"`
	Handle  uintptr `json:"-"` // CGDirectDisplayID
}

func Monitors() []Monitor {
	list, err := helper.Displays()
	if err != nil || len(list) == 0 {
		return []Monitor{{Index: 0, Width: 1920, Height: 1080, Primary: true, Label: "Display 1"}}
	}
	// Primary first, to match the Windows ordering.
	out := make([]Monitor, 0, len(list))
	for _, d := range list {
		if d.Primary {
			out = append(out, monitorFrom(d))
		}
	}
	for _, d := range list {
		if !d.Primary {
			out = append(out, monitorFrom(d))
		}
	}
	for i := range out {
		out[i].Handle = uintptr(i)
	}
	return out
}

func MonitorAt(i int) Monitor {
	list := Monitors()
	if i < 0 || i >= len(list) {
		return list[0]
	}
	return list[i]
}

func monitorFrom(d helper.Display) Monitor {
	return Monitor{Index: d.Index, Left: d.Left, Top: d.Top, Width: d.Width,
		Height: d.Height, Primary: d.Primary, Label: d.Label}
}

type GPU struct {
	Name   string `json:"name"`
	Vendor string `json:"vendor"`
	Driver string `json:"driver"`
}

func GPUs() []GPU {
	chip := ""
	if b, err := exec.Command("sysctl", "-n", "hw.model").Output(); err == nil {
		chip = strings.TrimSpace(string(b))
	}
	if chip == "" {
		chip = "Apple GPU"
	}
	ver, _, _ := platformVersion()
	encs, err := helper.HardwareEncoders(context.Background())
	if err == nil {
		for _, e := range encs {
			if e.Available && e.Hardware {
				return []GPU{{Name: chip + " (" + e.EncoderID + ")", Vendor: "apple", Driver: ver}}
			}
		}
	}
	return []GPU{{Name: chip, Vendor: "apple", Driver: ver}}
}

func platformVersion() (string, int, error) {
	b, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return "", 0, err
	}
	v := strings.TrimSpace(string(b))
	n := 0
	for _, p := range strings.Split(v, ".") {
		x, _ := strconv.Atoi(p)
		n = n*1000 + x
	}
	return v, n, nil
}

func WindowsVersion() string {
	v, _, err := platformVersion()
	if err != nil {
		return "macOS (unknown)"
	}
	return "macOS " + v
}

func WindowsBuild() int {
	_, n, _ := platformVersion()
	return n
}

func Recycle(paths ...string) error { return helper.Trash(paths...) }
func CopyText(text string) error    { return helper.CopyText(text) }
func CopyFiles(paths ...string) error {
	return helper.CopyFiles(paths...)
}

// Protect/Unprotect keep the same prefix scheme as DPAPI but store the secret
// in the macOS Keychain via the native helper (never in a child's argv).

func Protect(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	// The secret goes to the helper on stdin: passing it as `security -w` puts
	// the plaintext in every process list for the lifetime of that child.
	if err := helper.SetSecret(plain); err != nil {
		return "", fmt.Errorf("keychain: %w", err)
	}
	return "keychain:ai-key", nil
}

func Unprotect(stored string) (string, error) {
	if !strings.HasPrefix(stored, "keychain:") {
		return stored, nil // pre-macOS settings values
	}
	out, err := helper.Secret()
	if err != nil {
		return "", fmt.Errorf("keychain: %w", err)
	}
	return strings.TrimRight(out, "\r\n"), nil
}

func PlayWav(wav []byte) {
	if len(wav) == 0 {
		return
	}
	go func() {
		f, err := os.CreateTemp("", "snag-sound-*.wav")
		if err != nil {
			return
		}
		name := f.Name()
		if _, err := f.Write(wav); err != nil {
			f.Close()
			os.Remove(name)
			return
		}
		f.Close()
		cmd := exec.Command("afplay", name)
		_ = cmd.Run()
		os.Remove(name)
	}()
}

// Native save popup: borderless, non-activating NSPanel with
// sharingType = NSWindowSharingNone, so it never appears in a clip and never
// takes focus away from a game. The helper draws it and exits after ~2.6 s.
func ShowToast(_ ToastKind, title, sub, _ string, _ Monitor) {
	if err := helper.Popup(title, sub, 0, 2.6); err != nil {
		slog.Warn("popup", "err", err)
	}
}

func ShowToastProgress(title, sub string, p float64, _ string, _ Monitor) {
	if err := helper.Popup(title, sub, p, 1.2); err != nil {
		slog.Warn("popup progress", "err", err)
	}
}

// Registry-shaped settings used by the updater are stored locally in JSON,
// so updater.go stays shared between platforms.
type RegValue struct {
	Name  string
	Str   string
	Num   uint32
	IsNum bool
}

func regPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "Snag", "registry.json")
}

func readRegistry() map[string]string {
	out := map[string]string{}
	if b, err := os.ReadFile(regPath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func writeRegistry(m map[string]string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(regPath()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(regPath(), b, 0o644)
}

func RegWrite(_ string, values ...RegValue) error {
	m := readRegistry()
	for _, v := range values {
		if v.IsNum {
			m[v.Name] = strconv.FormatUint(uint64(v.Num), 10)
		} else {
			m[v.Name] = v.Str
		}
	}
	return writeRegistry(m)
}

func RegReadString(_, name string) (string, error) {
	m := readRegistry()
	v, ok := m[name]
	if !ok {
		return "", errors.New("setting not found")
	}
	return v, nil
}

func RegDeleteValue(_, name string) {
	m := readRegistry()
	delete(m, name)
	_ = writeRegistry(m)
}

func RegDeleteTree(_ string) error {
	return writeRegistry(map[string]string{})
}

type Drive struct {
	Root, Label       string
	Free, Total       uint64
	System, Removable bool
}

func Drives() []Drive {
	return []Drive{{Root: "/", Label: "Macintosh HD"}}
}

func CloseProcess(image string) {
	_ = exec.Command("pkill", "-f", image).Run()
}

func CreateShortcut(_, _, _, _ string) error { return errors.New("not supported on macOS") }

func RunAfterExit(a AfterExitAction) error {
	// The macOS build never schedules Windows cleanup, but keep the typed API
	// and avoid passing a caller-supplied command to a shell.
	if a.Path == "" {
		return errors.New("after-exit path is empty")
	}
	var argv []string
	switch a.Kind {
	case AfterExitLaunch:
		argv = []string{a.Path}
	case AfterExitRemoveDir:
		argv = []string{"rm", "-rf", "--", a.Path}
	case AfterExitRemoveFile:
		argv = []string{"rm", "-f", "--", a.Path}
	default:
		return errors.New("unknown after-exit action")
	}
	script := fmt.Sprintf("while kill -0 %d 2>/dev/null; do sleep 0.1; done", os.Getpid())
	args := append([]string{"-c", script + ` "$@"`, "sh"}, argv...)
	return helper.StartDetached(exec.Command("sh", args...))
}
