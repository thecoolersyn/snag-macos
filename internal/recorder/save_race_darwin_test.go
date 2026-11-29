//go:build darwin

package recorder

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/helper"
	"snag/internal/tsbuf"
	"snag/internal/tsmux"
)

func TestSaveLastNoRace(t *testing.T) {
	b, err := os.ReadFile("../tsmux/testdata/helper.bin")
	if err != nil {
		t.Fatal(err)
	}
	var ts bytes.Buffer
	st := tsmux.NewStream(&ts, 0x1001, 0x1b)
	if err := st.Start(); err != nil {
		t.Fatal(err)
	}
	if err := helper.ReadFrames(bytes.NewReader(b), func(f helper.Frame) error {
		if f.Kind == helper.Video {
			return st.Video(f.Data, f.PTS, f.Flags&helper.KeyframeFlag != 0)
		}
		return nil
	}); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	ring := tsbuf.NewRing(8 * time.Second)
	if err := ring.Feed(bytes.NewReader(ts.Bytes())); err != nil && err != io.EOF {
		t.Fatal(err)
	}

	dir := t.TempDir()
	fake := filepath.Join(dir, "ffmpeg")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nsleep 0.02\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.ClipsDir = filepath.Join(dir, "clips")
	r := &Recorder{
		d: Deps{
			Settings: func() config.Settings { return cfg },
			Tools:    func() ffmpeg.Tools { return ffmpeg.Tools{FFmpeg: fake} },
		},
		ring: ring,
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 8; j++ {
				if _, err := r.Save(2); err != nil && !strings.Contains(err.Error(), "already being saved") {
					t.Errorf("save: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
