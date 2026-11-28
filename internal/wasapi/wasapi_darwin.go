//go:build darwin

// macOS system audio comes from ScreenCaptureKit and mic audio from
// AVAudioEngine, both inside SnagCapture.swift. Those paths emit AAC samples
// directly to the recorder, so no WASAPI-style pipe capture is needed here.
// The stubs keep service.go and voice.go source-compatible on both platforms.
package wasapi

import (
	"context"
	"errors"
)

var ErrNoProcessLoopback = errors.New("per-app audio needs Windows 11")

type Device struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}

func List(bool) ([]Device, error) { return []Device{}, nil }

type Format struct {
	SampleFmt  string
	SampleRate int
	Channels   int
	BlockAlign int
}

type Capture struct {
	Format Format
}

func (*Capture) Start() {}

func Open(context.Context, string, bool, func([]byte)) (*Capture, error) {
	return nil, errors.New("use ScreenCaptureKit audio on macOS")
}

func OpenProcess(context.Context, int, bool, func([]byte)) (*Capture, error) {
	return nil, ErrNoProcessLoopback
}
