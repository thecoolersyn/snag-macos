//go:build darwin

package main

import (
	"context"
	"fmt"
	"os/exec"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/winapi"
)

// captureScreenshot uses macOS' native screencapture: the bundled FFmpeg has
// neither ddagrab nor gdigrab, so the Windows lavfi inputs can never work here.
func captureScreenshot(ctx context.Context, _ ffmpeg.Tools, s config.Settings, out string) error {
	args := []string{"-x"}
	m := winapi.MonitorAt(s.Monitor)
	if m.Width > 0 && m.Height > 0 {
		args = append(args, "-R", fmt.Sprintf("%d,%d,%d,%d", m.Left, m.Top, m.Width, m.Height))
	}
	args = append(args, out)
	if err := exec.CommandContext(ctx, "screencapture", args...).Run(); err != nil {
		return fmt.Errorf("screencapture: %w", err)
	}
	return nil
}
