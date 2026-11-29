package recorder

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/gamedetect"
	"snag/internal/tsbuf"
)

type SaveResult struct {
	Path     string
	Game     string
	Marks    []float64
	Tracks   []string
	Encoder  string
	Replaced string
}

type lastSave struct {
	path     string
	startPTS int64
	at       time.Time
	session  int
}

// SaveParams carries everything the shared save path needs. It is deliberately
// independent of the capture engine so Windows and macOS produce byte-for-byte
// identical ffmpeg arguments and metadata.
type SaveParams struct {
	Ring      *tsbuf.Ring
	Seconds   int
	Settings  config.Settings
	Tools     ffmpeg.Tools
	Codec     string
	Tracks    []string
	MicActive int64 // Unix nanos of the last loud mic sample
	Last      lastSave
	Session   int
	Saving    *atomic.Bool
}

// SaveClip writes a keyframe-aligned TS snapshot next to the output and remuxes
// it to MP4 with -c copy. No re-encode, on either platform.
func SaveClip(p SaveParams) (SaveResult, lastSave, error) {
	if !p.Saving.CompareAndSwap(false, true) {
		return SaveResult{}, p.Last, errors.New("a clip is already being saved")
	}
	defer p.Saving.Store(false)

	// Recent() is only populated after a Current() sample. On macOS the only
	// periodic Current() callers are gated behind unrelated features, so sample
	// here to name clips after the foreground app instead of always "Desktop".
	gamedetect.Current()
	game := gamedetect.Recent(2 * time.Minute).Name
	if game == "" {
		game = "Desktop"
	}
	now := time.Now()
	length := p.Seconds
	if held, _ := p.Ring.Buffered(); held > 0 && int(held+0.5) < length {
		length = int(held + 0.5)
	}
	cfg := p.Settings
	since := int64(-1)
	merging := false
	if cfg.MergeOverlaps && p.Last.path != "" && p.Last.session == p.Session &&
		time.Since(p.Last.at) < time.Duration(cfg.BufferSeconds)*time.Second &&
		p.Ring.Contains(p.Last.startPTS) {
		if _, err := os.Stat(p.Last.path); err == nil {
			since, merging = p.Last.startPTS, true
		}
	}
	base := cfg.ClipPath(game, length, now)
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		return SaveResult{}, p.Last, err
	}
	// Stage next to the output, never in the system temp directory.
	tmp := filepath.Join(filepath.Dir(base), ".snag-"+now.Format("20060102-150405.000")+".ts")
	f, err := os.Create(tmp)
	if err != nil {
		return SaveResult{}, p.Last, err
	}
	info, err := p.Ring.Snapshot(f, float64(p.Seconds), since)
	f.Close()
	defer os.Remove(tmp)
	if err != nil {
		return SaveResult{}, p.Last, err
	}

	if merging {
		base = cfg.ClipPath(game, int(info.Seconds+0.5), now)
	}
	out := uniquePath(base + ".mp4")
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-i", tmp, "-map", "0:v"}
	silentMic := dropSilentMic(cfg.DropSilentMic, p.MicActive, info.Seconds)
	kept := []string{}
	for i, t := range p.Tracks {
		if t == "Mic" && silentMic {
			continue
		}
		args = append(args, "-map", fmt.Sprintf("0:a:%d", i))
		kept = append(kept, t)
	}
	args = append(args, "-c", "copy", "-avoid_negative_ts", "make_zero", "-movflags", "+faststart")
	if strings.HasPrefix(p.Codec, "hevc") || p.Codec == "libx265" {
		args = append(args, "-tag:v", "hvc1")
	}
	for i, t := range kept {
		args = append(args, fmt.Sprintf("-metadata:s:a:%d", i), "title="+t)
	}
	args = append(args, "-metadata", "title="+game, out)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := ffmpeg.Run(ctx, p.Tools.FFmpeg, args...); err != nil {
		os.Remove(out)
		return SaveResult{}, p.Last, err
	}
	res := SaveResult{Path: out, Game: game, Marks: info.Marks, Tracks: kept, Encoder: p.Codec}
	if merging {
		os.Remove(p.Last.path)
		res.Replaced = p.Last.path
	}
	next := lastSave{path: out, startPTS: info.StartPTS, at: now, session: p.Session}
	return res, next, nil
}

// dropSilentMic also drops a mic that has never produced a loud sample (0),
// not just one that went quiet recently.
func dropSilentMic(enabled bool, micActive int64, seconds float64) bool {
	if !enabled {
		return false
	}
	if micActive <= 0 {
		return true
	}
	return time.Since(time.Unix(0, micActive)) > time.Duration(seconds+1)*time.Second
}

func uniquePath(p string) string {
	if _, err := os.Stat(p); err != nil {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Stat(c); err != nil {
			return c
		}
	}
}
