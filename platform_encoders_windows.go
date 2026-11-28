//go:build windows

package main

import "snag/internal/ffmpeg"

func platformEncoders() []ffmpeg.Encoder { return nil }
