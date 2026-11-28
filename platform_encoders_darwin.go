//go:build darwin

package main

import (
	"strings"

	"snag/internal/ffmpeg"
	"snag/internal/platform"
)

// platformEncoders replaces the FFmpeg encoder list on macOS: the live path
// only ever uses VideoToolbox, so showing NVENC/x264 choices would be a lie.
func platformEncoders() []ffmpeg.Encoder {
	list, err := platform.Current().Capture().Probe()
	if err != nil || len(list) == 0 {
		return nil
	}
	out := make([]ffmpeg.Encoder, 0, len(list))
	for _, e := range list {
		codec := "h264"
		if strings.Contains(e.Name, "hevc") {
			codec = "hevc"
		}
		out = append(out, ffmpeg.Encoder{
			Name: e.Name, Label: e.Label, Codec: codec, Vendor: "apple",
			Hardware: e.Hardware, Available: e.Available, Detail: e.Detail,
		})
	}
	return out
}
