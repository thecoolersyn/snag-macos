//go:build darwin

package recorder

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/gamedetect"
	"snag/internal/helper"
	"snag/internal/tsbuf"
	"snag/internal/tsmux"
)

func TestSaveNamesClipAfterFrontmostApp(t *testing.T) {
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
	logFile := filepath.Join(dir, "helper.log")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$1\" >> " + logFile + "\n" +
		"if [ \"$1\" = frontmost ]; then printf '%s' '{\"name\":\"Game\",\"bundle\":\"com.game\",\"exe\":\"Game\"}'; fi\n"
	stubPath := filepath.Join(dir, "SnagCapture")
	if err := os.WriteFile(stubPath, []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SNAG_HELPER", stubPath)
	t.Cleanup(gamedetect.Forget)
	fakeFFmpeg := filepath.Join(dir, "ffmpeg")
	if err := os.WriteFile(fakeFFmpeg, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Defaults()
	cfg.ClipsDir = filepath.Join(dir, "clips")
	r := &Recorder{
		d: Deps{
			Settings: func() config.Settings { return cfg },
			Tools:    func() ffmpeg.Tools { return ffmpeg.Tools{FFmpeg: fakeFFmpeg} },
		},
		ring: ring,
	}
	res, err := r.Save(2)
	if err != nil {
		t.Fatal(err)
	}
	if res.Game != "Game" {
		t.Fatalf("saved clip game = %q, want Game", res.Game)
	}
	log, err := os.ReadFile(logFile)
	if err != nil || !bytes.Contains(log, []byte("frontmost")) {
		t.Fatalf("helper was not asked for the frontmost app: %q, %v", log, err)
	}
}
