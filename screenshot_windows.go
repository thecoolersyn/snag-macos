//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/winapi"
)

func captureScreenshot(ctx context.Context, t ffmpeg.Tools, s config.Settings, out string) error {
	if t.FFmpeg == "" {
		return errors.New("FFmpeg is not installed")
	}
	err := ffmpeg.Run(ctx, t.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-f", "lavfi", "-i", fmt.Sprintf("ddagrab=output_idx=%d:framerate=30", s.Monitor),
		"-frames:v", "1", "-vf", "hwdownload,format=bgra", out)
	if err != nil {
		m := winapi.MonitorAt(s.Monitor)
		err = ffmpeg.Run(ctx, t.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
			"-f", "gdigrab", "-offset_x", fmt.Sprint(m.Left), "-offset_y", fmt.Sprint(m.Top),
			"-video_size", fmt.Sprintf("%dx%d", m.Width, m.Height), "-i", "desktop", "-frames:v", "1", out)
	}
	return err
}
