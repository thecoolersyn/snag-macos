// Package helper speaks the small binary protocol of mac/SnagCapture.swift.
// It is only built on darwin; Windows keeps its own capture path.
package helper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const Magic = "SNAG1\n"

type Frame struct {
	Kind  byte
	Flags byte
	PTS   int64 // 90 kHz
	Data  []byte
}

const (
	Video        byte = 1
	Audio        byte = 2
	MicAudio     byte = 3
	Event        byte = 4
	KeyframeFlag byte = 1
)

// ReadFrames consumes the helper's stdout. It reuses one payload buffer across
// frames: at 1080p60 that avoids a Go allocation per encoded frame.
func ReadFrames(r io.Reader, cb func(Frame) error) error {
	br := bufio.NewReaderSize(r, 1<<20)
	magic := make([]byte, len(Magic))
	if _, err := io.ReadFull(br, magic); err != nil {
		return fmt.Errorf("helper handshake: %w", err)
	}
	if !bytes.Equal(magic, []byte(Magic)) {
		return errors.New("helper handshake: bad magic")
	}
	var header [16]byte
	payload := make([]byte, 0, 1<<20)
	for {
		if _, err := io.ReadFull(br, header[:]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(header[12:16])
		if n > 64<<20 {
			return fmt.Errorf("helper frame too large: %d", n)
		}
		if cap(payload) < int(n) {
			payload = make([]byte, 0, int(n))
		}
		payload = payload[:n]
		if _, err := io.ReadFull(br, payload); err != nil {
			return err
		}
		// payload is reused across frames: callbacks must treat Data as
		// borrowed and consume it synchronously (tsmux does). This avoids a
		// Go allocation for every encoded frame in the 1080p60 hot path.
		f := Frame{
			Kind: header[0], Flags: header[1],
			PTS:  int64(binary.BigEndian.Uint64(header[4:12])),
			Data: payload,
		}
		if err := cb(f); err != nil {
			return err
		}
	}
}

// EventData is the JSON payload of a kind-4 frame.
type EventData struct {
	Type      string `json:"type"`
	Name      string `json:"name"`
	Codec     string `json:"codec"`
	Hardware  bool   `json:"hardware"`
	EncoderID string `json:"encoderID"`
	Message   string `json:"message"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	FPS       int    `json:"fps"`
	Available bool   `json:"available"`
	Disabled  bool   `json:"disabled"`
}

type ProbeResult struct {
	Encoders    []EventData `json:"encoders"`
	Permissions struct {
		Screen bool   `json:"screen"`
		Mic    string `json:"mic"`
	} `json:"permissions"`
}

type Perms struct {
	Screen bool   `json:"screen"`
	Mic    string `json:"mic"`
}

// Find returns the helper bundled next to the running executable. The build
// script always places it there; PATH is a convenience for development.
func Find() string {
	if p := os.Getenv("SNAG_HELPER"); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	exe, err := os.Executable()
	if err == nil {
		for _, dir := range []string{
			filepath.Dir(exe),
			filepath.Join(filepath.Dir(exe), "Resources"),
			filepath.Join(filepath.Dir(filepath.Dir(exe)), "MacOS"),
		} {
			p := filepath.Join(dir, "SnagCapture")
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	if p, err := exec.LookPath("SnagCapture"); err == nil {
		return p
	}
	return ""
}

func run(ctx context.Context, args ...string) ([]byte, error) {
	bin := Find()
	if bin == "" {
		return nil, errors.New("SnagCapture helper is missing from the app bundle")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("helper %s: %w: %s", args[0], err, stderr.String())
	}
	return out, nil
}

func runInput(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	bin := Find()
	if bin == "" {
		return nil, errors.New("SnagCapture helper is missing from the app bundle")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("helper %s: %w: %s", args[0], err, stderr.String())
	}
	return out, nil
}

// SetSecret writes a secret to the macOS Keychain through the helper's stdin,
// so it never appears in any process's argv.
func SetSecret(secret string) error {
	_, err := runInput(context.Background(), []byte(secret), "setkey")
	return err
}

// Secret reads the stored secret back from the helper.
func Secret() (string, error) {
	b, err := run(context.Background(), "getkey")
	return string(b), err
}

func Probe(ctx context.Context) (ProbeResult, error) {
	b, err := run(ctx, "probe")
	var p ProbeResult
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(b, &p)
	return p, err
}

func Permissions(ctx context.Context) (Perms, error) {
	b, err := run(ctx, "permissions")
	var raw struct {
		Screen bool   `json:"screen"`
		Mic    string `json:"mic"`
	}
	if err != nil {
		return Perms{}, err
	}
	err = json.Unmarshal(b, &raw)
	return Perms{Screen: raw.Screen, Mic: raw.Mic}, err
}

type Display struct {
	Index   int    `json:"index"`
	Left    int    `json:"left"`
	Top     int    `json:"top"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Primary bool   `json:"primary"`
	Label   string `json:"label"`
}

func Displays() ([]Display, error) {
	b, err := run(context.Background(), "displays")
	var out []Display
	if err != nil {
		return nil, err
	}
	return out, json.Unmarshal(b, &out)
}

type Window struct {
	WindowID uint64 `json:"windowID"`
	Title    string `json:"title"`
	Owner    string `json:"owner"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

func ListWindows() []Window {
	b, err := run(context.Background(), "windows")
	var out []Window
	if err != nil {
		return []Window{}
	}
	if json.Unmarshal(b, &out) != nil {
		return []Window{}
	}
	return out
}

type Frontmost struct {
	Name   string `json:"name"`
	Bundle string `json:"bundle"`
	Exe    string `json:"exe"`
}

func FrontmostApp() (Frontmost, error) {
	b, err := run(context.Background(), "frontmost")
	var out Frontmost
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

// Popup shows the native save-feedback NSPanel. It is fire-and-forget: the
// helper owns the panel for its short lifetime and exits afterwards.
func Popup(title, sub string, progress float64, seconds float64) error {
	bin := Find()
	if bin == "" {
		return errors.New("SnagCapture helper is missing from the app bundle")
	}
	args := []string{"popup", "--title", title, "--sub", sub, "--seconds", fmt.Sprint(seconds)}
	if progress > 0 {
		args = append(args, "--progress", fmt.Sprint(progress))
	}
	cmd := exec.Command(bin, args...)
	cmd.Stderr = io.Discard
	return StartDetached(cmd)
}

// StartDetached starts a process that outlives the current call and reaps it
// in a goroutine, so short-lived helpers do not accumulate as zombies.
func StartDetached(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func Request(ctx context.Context, what string) error {
	switch what {
	case "screen":
		_, err := run(ctx, "request-screen")
		return err
	case "mic":
		_, err := run(ctx, "request-mic")
		return err
	}
	return fmt.Errorf("unknown permission %q", what)
}

func Trash(paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := run(context.Background(), append([]string{"trash"}, paths...)...)
	return err
}

func CopyFiles(paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := run(context.Background(), append([]string{"copyfiles"}, paths...)...)
	return err
}

func CopyText(text string) error {
	_, err := run(context.Background(), "copytext", text)
	return err
}

// EncoderInfo is the interesting part of a VideoToolbox probe.
type EncoderInfo struct {
	Name      string
	EncoderID string
	Hardware  bool
	Available bool
}

func HardwareEncoders(ctx context.Context) ([]EncoderInfo, error) {
	p, err := Probe(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]EncoderInfo, 0, len(p.Encoders))
	for _, e := range p.Encoders {
		out = append(out, EncoderInfo{Name: e.Name, EncoderID: e.EncoderID,
			Hardware: e.Hardware, Available: e.Available})
	}
	return out, nil
}
