//go:build darwin

package recorder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/gamedetect"
	"snag/internal/helper"
	"snag/internal/platform"
	"snag/internal/tsbuf"
	"snag/internal/tsmux"
	"snag/internal/winapi"
)

type State string

const (
	Idle      State = "idle"
	Starting  State = "starting"
	Buffering State = "buffering"
	Failed    State = "error"
)

type Status struct {
	State        State    `json:"state"`
	Error        string   `json:"error"`
	Warning      string   `json:"warning"`
	Encoder      string   `json:"encoder"`
	EncoderLabel string   `json:"encoderLabel"`
	Pipeline     string   `json:"pipeline"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	FPS          int      `json:"fps"`
	Kbps         int      `json:"kbps"`
	BufferedSec  float64  `json:"bufferedSec"`
	BufferTarget int      `json:"bufferTarget"`
	BufferBytes  int      `json:"bufferBytes"`
	Tracks       []string `json:"tracks"`
	StartedAt    int64    `json:"startedAt"`
	Game         string   `json:"game"`
	SmartWaiting bool     `json:"smartWaiting"`
	Paused       bool     `json:"paused"`
	CPU          float64  `json:"cpu"`
	MemBytes     uint64   `json:"memBytes"`
	Saving       bool     `json:"saving"`
	CanSave      bool     `json:"canSave"`
}

type Deps struct {
	DataDir  string
	Settings func() config.Settings
	Tools    func() ffmpeg.Tools
	Encoders func() []ffmpeg.Encoder
	Features func() ffmpeg.Features
	OnChange func()
}

type Recorder struct {
	d    Deps
	ring *tsbuf.Ring

	mu        sync.Mutex
	state     State
	lastErr   string
	warning   string
	cancel    context.CancelFunc
	cmd       *exec.Cmd
	spec      captureSpec
	tracks    []string
	startedAt time.Time
	want      bool
	paused    bool
	bySmart   bool
	waiting   bool
	game      string
	saving    atomic.Bool
	micActive atomic.Int64
	session   int
	gen       uint64
	last      lastSave
	encoderID string
	hardware  bool

	statMu  sync.Mutex
	lastCPU uint64
	lastAt  time.Time
	cpu     float64
	mem     uint64
}

type captureSpec struct {
	Encoder  string
	Pipeline string
	Width    int
	Height   int
	FPS      int
	Kbps     int
	Tracks   []string
}

func New(d Deps) *Recorder {
	return &Recorder{d: d, ring: tsbuf.NewRing(time.Duration(d.Settings().BufferSeconds) * time.Second), state: Idle}
}

func (r *Recorder) notify() {
	if r.d.OnChange != nil {
		r.d.OnChange()
	}
}

func (r *Recorder) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

func (r *Recorder) Status() Status {
	secs, bytes := r.ring.Buffered()
	r.mu.Lock()
	defer r.mu.Unlock()
	st := Status{
		State: r.state, Error: r.lastErr, Warning: r.warning,
		Encoder: r.spec.Encoder, EncoderLabel: encoderLabel(r.spec.Encoder),
		Pipeline: r.spec.Pipeline, Width: r.spec.Width, Height: r.spec.Height,
		FPS: r.spec.FPS, Kbps: r.spec.Kbps, BufferedSec: secs, BufferBytes: bytes,
		BufferTarget: r.d.Settings().BufferSeconds, Tracks: append([]string(nil), r.tracks...),
		Game: r.game, SmartWaiting: r.waiting, Paused: r.paused,
		Saving: r.saving.Load(), CanSave: bytes > 0,
	}
	if r.encoderID != "" {
		if st.Warning != "" {
			st.Warning += ". "
		}
		st.Warning += "VideoToolbox: " + r.encoderID
	}
	if !r.startedAt.IsZero() && r.state == Buffering {
		st.StartedAt = r.startedAt.UnixMilli()
	}
	r.statMu.Lock()
	st.CPU, st.MemBytes = r.cpu, r.mem
	r.statMu.Unlock()
	return st
}

func encoderLabel(name string) string {
	switch name {
	case "h264_videotoolbox":
		return "VideoToolbox H.264 (Apple GPU)"
	case "hevc_videotoolbox":
		return "VideoToolbox HEVC (Apple GPU)"
	case "hevc10_videotoolbox":
		return "VideoToolbox HEVC 10-bit (Apple GPU)"
	}
	return name
}

func (r *Recorder) SampleUsage() {
	cpu, mem, err := winapi.ProcessUsage(os.Getpid())
	if err != nil {
		return
	}
	r.statMu.Lock()
	defer r.statMu.Unlock()
	now := time.Now()
	if !r.lastAt.IsZero() && cpu >= r.lastCPU {
		if d := now.Sub(r.lastAt).Seconds() * 1e7 * float64(runtime.NumCPU()); d > 0 {
			r.cpu = float64(cpu-r.lastCPU) / d * 100
		}
	}
	r.lastCPU, r.lastAt, r.mem = cpu, now, mem
}

func (r *Recorder) SetBufferSeconds(n int) {
	r.ring.SetMaxDuration(time.Duration(n) * time.Second)
}

func (r *Recorder) Start() {
	r.mu.Lock()
	r.paused = false
	r.bySmart = false
	r.mu.Unlock()
	r.start()
}

func (r *Recorder) start() {
	r.mu.Lock()
	if r.state == Starting || r.state == Buffering {
		r.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.gen++
	gen := r.gen
	r.cancel = cancel
	r.state, r.lastErr, r.warning, r.want = Starting, "", "", true
	r.mu.Unlock()
	r.notify()
	go r.loop(ctx, gen)
}

// Stop keeps the buffer so a late save still works.
func (r *Recorder) Stop() {
	r.mu.Lock()
	r.paused = true
	r.mu.Unlock()
	r.stop()
}

// Close releases the ring's disk writer. Call only at shutdown.
func (r *Recorder) Close() { r.Stop(); r.ring.Close() }

func (r *Recorder) stop() {
	r.mu.Lock()
	r.want = false
	r.gen++ // any in-flight loop must not write state for this generation
	if r.state != Failed {
		r.state = Idle
	}
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.mu.Unlock()
	r.notify()
}

func (r *Recorder) Restart() error {
	r.mu.Lock()
	running := r.state == Starting || r.state == Buffering
	r.mu.Unlock()
	if !running {
		return nil
	}
	r.stop()
	for i := 0; i < 50; i++ {
		r.mu.Lock()
		s := r.state
		r.mu.Unlock()
		if s != Starting && s != Buffering {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	r.mu.Lock()
	s := r.state
	r.mu.Unlock()
	if s == Starting || s == Buffering {
		return errors.New("recorder did not stop in time; restart skipped")
	}
	r.start()
	return nil
}

func (r *Recorder) Toggle() {
	r.mu.Lock()
	running := r.state == Starting || r.state == Buffering
	r.mu.Unlock()
	if running {
		r.Stop()
	} else {
		r.Start()
	}
}

func (r *Recorder) fail(msg string) {
	r.mu.Lock()
	r.state, r.lastErr = Failed, msg
	r.mu.Unlock()
	r.notify()
}

func (r *Recorder) loop(ctx context.Context, gen uint64) {
	restarts := 0
	for {
		err := r.run(ctx)
		if ctx.Err() != nil {
			r.mu.Lock()
			if r.gen == gen {
				r.state = Idle
			}
			r.mu.Unlock()
			r.notify()
			return
		}
		r.mu.Lock()
		stale := r.gen != gen
		r.mu.Unlock()
		if stale {
			return
		}
		r.mu.Lock()
		startedAt := r.startedAt
		r.mu.Unlock()
		if healthyLongEnough(startedAt, time.Now()) {
			restarts = 0
		}
		r.mu.Lock()
		r.startedAt = time.Time{} // only one failure can consume a healthy run
		r.mu.Unlock()
		restarts++
		if restarts > 3 {
			msg := "capture failed repeatedly"
			if err != nil {
				msg = err.Error()
			}
			r.fail(msg)
			return
		}
		slog.Warn("capture stopped, restarting", "err", err)
		r.mu.Lock()
		if r.gen != gen {
			r.mu.Unlock()
			return
		}
		r.state, r.warning = Starting, "Capture stopped, restarting it"
		r.mu.Unlock()
		r.notify()
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

// pickEncoder resolves the UI's encoder choice to a concrete VideoToolbox
// encoder. CPU encoders are never allowed on the live capture path.
func pickEncoder(s config.Settings, encs []platform.Encoder, probeErr error) (codec, name string, err error) {
	byName := map[string]platform.Encoder{}
	for _, e := range encs {
		if e.Available && e.Hardware {
			byName[e.Name] = e
		}
	}
	codecOf := func(n string) string {
		if strings.Contains(n, "hevc") {
			return "hevc"
		}
		return "h264"
	}
	if s.Encoder != "" && s.Encoder != "auto" {
		if e, ok := byName[s.Encoder]; ok {
			return codecOf(e.Name), e.Name, nil
		}
		return "", "", fmt.Errorf("encoder %q is not an available hardware encoder on macOS; live capture uses VideoToolbox only", s.Encoder)
	}
	// Auto: honour the format preference when it has a hardware encoder,
	// otherwise use the best available VideoToolbox encoder.
	want := s.Codec
	if want != "hevc" {
		want = "h264"
	}
	if s.Quality == "ultra" {
		if e, ok := byName["hevc10_videotoolbox"]; ok {
			return "hevc", e.Name, nil
		}
	}
	if e, ok := byName[want+"_videotoolbox"]; ok {
		return want, e.Name, nil
	}
	if probeErr == nil {
		for _, e := range encs {
			if e.Available && e.Hardware {
				return codecOf(e.Name), e.Name, nil
			}
		}
	}
	// No probe data (offline): the OS still has a hardware encoder; let the
	// helper report a precise error if it does not.
	if want == "hevc" {
		return "hevc", "hevc_videotoolbox", nil
	}
	return "h264", "h264_videotoolbox", nil
}

func (r *Recorder) run(ctx context.Context) error {
	bin := helper.Find()
	if bin == "" {
		return errors.New("SnagCapture helper is missing. Rebuild Snag.app")
	}
	perms, err := helper.Permissions(ctx)
	if err != nil {
		return err
	}
	if !perms.Screen {
		return fmt.Errorf(
			"Screen Recording blocked: app=%v helper=%v. Enable BOTH Snag and SnagCapture in System Settings > Privacy & Security > Screen Recording, then click Allow in Snag (it will restart itself)",
			platform.Current().Capture().Permissions().ScreenApp,
			platform.Current().Capture().Permissions().ScreenHelper)
	}
	s := r.d.Settings()
	m := winapi.MonitorAt(s.Monitor)
	w, h := s.OutputSize(m.Width, m.Height)
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
	}
	// Even on a GPU-only path the width/height are applied by SCK itself.
	w, h = w&^1, h&^1
	encs, probeErr := platform.Current().Capture().Probe()
	codec, encName, err := pickEncoder(s, encs, probeErr)
	if err != nil {
		return err
	}
	pipeline := "screencapturekit"
	if s.WindowID != 0 {
		pipeline = "screencapturekit-window"
	}
	spec := captureSpec{
		Encoder: encName, Pipeline: pipeline,
		Width: w, Height: h, FPS: s.FPS, Kbps: s.BitrateKbps(w, h),
	}
	if s.CaptureSystemAudio {
		spec.Tracks = append(spec.Tracks, "Game")
	}
	if s.CaptureMic {
		spec.Tracks = append(spec.Tracks, "Mic")
	}
	r.ring.SetMaxDuration(time.Duration(s.BufferSeconds) * time.Second)
	r.ring.SetMaxBytes(s.BufferMaxMB << 20)
	if s.BufferOnDisk {
		dir := filepath.Join(s.ClipsDir, ".snag-buffer")
		r.ring.SetDisk(dir)
	} else {
		r.ring.SetDisk("")
	}
	args := []string{
		"capture",
		"--outWidth", fmt.Sprint(w), "--outHeight", fmt.Sprint(h),
		"--fps", fmt.Sprint(s.FPS), "--kbps", fmt.Sprint(spec.Kbps),
		"--codec", codecArg(codec, encName), "--cursor", boolArg(s.DrawCursor),
		"--display", fmt.Sprint(s.Monitor),
		"--window", fmt.Sprint(s.WindowID),
		"--system-audio", boolArg(s.CaptureSystemAudio),
		"--mic", boolArg(s.CaptureMic),
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	stderr := ffmpeg.NewTail(4096)
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	pr, pw := io.Pipe()
	fed := make(chan error, 1)
	go func() { fed <- r.ring.Feed(pr) }()
	// Wait must not close the stdout pipe while the feed goroutine is still
	// reading it: that could truncate the last access unit of a clip.
	go func() { <-fed; exited <- cmd.Wait() }()

	var vp int
	if codec == "hevc" {
		vp = 0x24
	} else {
		vp = 0x1b
	}
	audioPIDs := []int{}
	if s.CaptureSystemAudio {
		audioPIDs = append(audioPIDs, 0x1002)
	}
	if s.CaptureMic {
		audioPIDs = append(audioPIDs, 0x1003)
	}
	stream := tsmux.NewStream(pw, 0x1001, byte(vp), audioPIDs...)
	if err := stream.Start(); err != nil {
		pw.Close()
		cmd.Process.Kill()
		return err
	}

	r.mu.Lock()
	r.session++
	session := r.session
	r.ring.Reset()
	r.spec, r.tracks = spec, append([]string(nil), spec.Tracks...)
	r.mu.Unlock()

	readErr := make(chan error, 1)
	go func() {
		var readErrLocal error
		err := helper.ReadFrames(stdout, func(f helper.Frame) error {
			switch f.Kind {
			case helper.Event:
				var ev helper.EventData
				if jsonErr := jsonUnmarshal(f.Data, &ev); jsonErr != nil {
					return nil
				}
				switch ev.Type {
				case "encoder":
					id := encoderIDFromEvent(ev)
					r.mu.Lock()
					r.encoderID, r.hardware = id, ev.Hardware
					r.mu.Unlock()
					slog.Info("VideoToolbox encoder", "id", id,
						"hardware", ev.Hardware, "codec", ev.Codec)
				case "appNap":
					slog.Info("App Nap", "disabled", ev.Disabled)
				case "error":
					slog.Warn("helper", "message", ev.Message)
				}
			case helper.Video:
				readErrLocal = stream.Video(f.Data, f.PTS, f.Flags&helper.KeyframeFlag != 0)
			case helper.Audio:
				readErrLocal = stream.Audio(0x1002, f.Data, f.PTS)
			case helper.MicAudio:
				if loudAAC(f.Data) {
					r.micActive.Store(time.Now().UnixNano())
				}
				readErrLocal = stream.Audio(0x1003, f.Data, f.PTS)
			}
			return readErrLocal
		})
		if err != nil && readErrLocal == nil {
			readErrLocal = err
		}
		readErr <- readErrLocal
		pw.Close()
	}()

	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
wait:
	for {
		select {
		case <-exited:
			return fmt.Errorf("capture failed: %s", ffmpeg.Tail(stderr.String(), 400))
		case <-ctx.Done():
			<-exited
			<-fed
			return nil
		case <-deadline.C:
			cmd.Process.Kill()
			<-exited
			return fmt.Errorf("capture produced no video: %s", ffmpeg.Tail(stderr.String(), 400))
		case <-tick.C:
			if _, b := r.ring.Buffered(); b > 0 {
				break wait
			}
		}
	}

	r.mu.Lock()
	r.state, r.startedAt, r.session = Buffering, time.Now(), session
	r.mu.Unlock()
	r.notify()

	watch := time.NewTicker(time.Second)
	defer watch.Stop()
	displayWatch := time.NewTicker(5 * time.Second)
	defer displayWatch.Stop()
	lastW, lastH, lastLabel := m.Width, m.Height, m.Label
	for {
		select {
		case <-ctx.Done():
			<-exited
			<-fed
			return nil
		case err := <-readErr:
			// ReadFrames can return while the helper is still alive. Kill and
			// reap it like every other exit path, otherwise loop() spawns a
			// second capture while the first still holds the mic and SCK stream.
			stopHelper(cmd, exited, fed)
			return fmt.Errorf("helper stopped: %v: %s", err, ffmpeg.Tail(stderr.String(), 400))
		case <-exited:
			return fmt.Errorf("helper exited: %s", ffmpeg.Tail(stderr.String(), 400))
		case <-displayWatch.C:
			// Displays can be replugged or change resolution while a game is
			// running. Restart instead of leaving a stale buffer/stream.
			now := winapi.MonitorAt(s.Monitor)
			if displayChanged(winapi.Monitor{Width: lastW, Height: lastH, Label: lastLabel}, now) {
				cmd.Process.Kill()
				<-exited
				return fmt.Errorf("display %q (%dx%d) changed to %q (%dx%d)",
					lastLabel, lastW, lastH, now.Label, now.Width, now.Height)
			}
		case <-watch.C:
			if age := r.ring.VideoAge(); age > 8*time.Second {
				cmd.Process.Kill()
				<-exited
				return fmt.Errorf("video stalled for %s", age.Round(time.Second))
			}
		}
	}
}

// displayChanged detects both resolution changes and a different physical
// display taking over the same index after an unplug/replug.
func displayChanged(before, after winapi.Monitor) bool {
	return before.Label != "" && after.Label != "" && before.Label != after.Label ||
		before.Width != after.Width || before.Height != after.Height
}

// stopHelper kills a still-running helper and waits for both the process and
// the TS feed goroutine to finish before returning.
func stopHelper(cmd *exec.Cmd, exited, fed <-chan error) {
	_ = cmd.Process.Kill()
	<-exited
	<-fed
}

// encoderIDFromEvent accepts both the current helper payload and the older
// one that only set "name". Regression: the app once logged an empty ID.
func encoderIDFromEvent(ev helper.EventData) string {
	if ev.EncoderID != "" {
		return ev.EncoderID
	}
	return ev.Name
}

func jsonUnmarshal(b []byte, v any) error {
	return json.Unmarshal(b, v)
}

// ADTS AAC frames are compressed, so a cheap proxy for "the mic was loud"
// is enough for the drop-silent-mic setting. A silent frame is mostly 0x00.
func loudAAC(data []byte) bool {
	if len(data) < 8 {
		return false
	}
	nonzero := 0
	for _, b := range data[7:] {
		if b != 0 {
			nonzero++
		}
	}
	return nonzero > len(data)/8
}

func codecArg(codec, encoder string) string {
	if strings.Contains(encoder, "hevc10") {
		return "hevc10"
	}
	return codec
}

func boolArg(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func (r *Recorder) AddMark() bool { return r.ring.AddMark() }

func (r *Recorder) Save(seconds int) (SaveResult, error) {
	r.mu.Lock()
	tracks := append([]string(nil), r.tracks...)
	codec := r.spec.Encoder
	session := r.session
	last := r.last
	r.mu.Unlock()
	res, next, err := SaveClip(SaveParams{
		Ring: r.ring, Seconds: seconds, Settings: r.d.Settings(),
		Tools: r.d.Tools(), Codec: codec, Tracks: tracks,
		MicActive: r.micActive.Load(), Last: last, Session: session,
		Saving: &r.saving,
	})
	if err == nil {
		r.mu.Lock()
		r.last = next
		r.mu.Unlock()
	}
	r.notify()
	return res, err
}

// SmartMode is off on macOS: there is no game-detection API that works
// without Accessibility permission. The state is still reported so the UI
// remains identical.
func (r *Recorder) SmartLoop(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		r.mu.Lock()
		if !r.d.Settings().SmartMode || !r.waiting {
			r.mu.Unlock()
			continue
		}
		r.mu.Unlock()
		info := gamedetect.Current()
		r.mu.Lock()
		r.game = info.Name
		r.mu.Unlock()
	}
}
