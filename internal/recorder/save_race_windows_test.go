//go:build windows

package recorder

import (
	"sync"
	"testing"
	"time"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/tsbuf"
)

// Compile-checked on macOS; the race detector must run this on Windows:
// GOOS=windows go test -race ./internal/recorder -run TestSaveMetadataNoRaceWindows
func TestSaveMetadataNoRaceWindows(t *testing.T) {
	cfg := config.Defaults()
	cfg.ClipsDir = t.TempDir()
	r := &Recorder{
		d: Deps{
			Settings: func() config.Settings { return cfg },
			Tools:    func() ffmpeg.Tools { return ffmpeg.Tools{} },
		},
		ring: tsbuf.NewRing(time.Second),
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			r.mu.Lock()
			r.tracks = []string{"Game", "Mic"}
			r.spec.Encoder = "h264_nvenc"
			r.mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			r.Save(1)
		}
	}()
	wg.Wait()
}
