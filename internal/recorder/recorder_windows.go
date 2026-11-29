package recorder

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"snag/internal/config"
	"snag/internal/ffmpeg"
	"snag/internal/gamedetect"
	"snag/internal/tsbuf"
	"snag/internal/wasapi"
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
	spec      captureSpec
	tracks    []string
	startedAt time.Time
	ffPID     int
	want      bool
	paused    bool
	bySmart   bool
	waiting   bool
	game      string
	saving    atomic.Bool
	micActive atomic.Int64
	session   int
	last      lastSave
	attemptN  int

	statMu   sync.Mutex
	lastCPU  uint64
	lastTick time.Time
	cpu      float64
	mem      uint64

	saveMu sync.Mutex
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
		Encoder: r.spec.Encoder, Pipeline: string(r.spec.Pipeline),
		Width: r.spec.OutW, Height: r.spec.OutH, FPS: r.spec.FPS, Kbps: r.spec.Kbps,
		BufferedSec: secs, BufferBytes: bytes, BufferTarget: r.d.Settings().BufferSeconds,
		Tracks: r.tracks, Game: r.game, SmartWaiting: r.waiting, Paused: r.paused,
		Saving: r.saving.Load(), CanSave: bytes > 0,
	}
	for _, e := range ffmpeg.Candidates {
		if e.Name == st.Encoder {
			st.EncoderLabel = e.Label
		}
	}
	if !r.startedAt.IsZero() && r.state == Buffering {
		st.StartedAt = r.startedAt.UnixMilli()
	}
	r.statMu.Lock()
	st.CPU, st.MemBytes = r.cpu, r.mem
	r.statMu.Unlock()
	return st
}

func (r *Recorder) SampleUsage() {
	pids := []int{os.Getpid()}
	r.mu.Lock()
	if r.ffPID != 0 {
		pids = append(pids, r.ffPID)
	}
	r.mu.Unlock()
	var cpu, mem uint64
	for _, p := range pids {
		c, m, err := winapi.ProcessUsage(p)
		if err == nil {
			cpu += c
			mem += m
		}
	}
	r.statMu.Lock()
	defer r.statMu.Unlock()
	now := time.Now()
	if !r.lastTick.IsZero() && cpu >= r.lastCPU {
		el := now.Sub(r.lastTick).Seconds() * 1e7 * float64(runtime.NumCPU())
		if el > 0 {
			r.cpu = float64(cpu-r.lastCPU) / el * 100
		}
	}
	r.lastCPU, r.lastTick, r.mem = cpu, now, mem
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
	r.cancel = cancel
	r.state, r.lastErr, r.warning, r.want = Starting, "", "", true
	r.mu.Unlock()
	r.notify()
	go r.loop(ctx)
}

// keep the buffer so a late save still works
func (r *Recorder) Stop() {
	r.mu.Lock()
	r.paused = true
	r.mu.Unlock()
	r.stop()
}

// Close releases the ring's disk writer. Call only at shutdown; Stop is used
// for ordinary pause/restart and must keep the buffer usable.
func (r *Recorder) Close() { r.Stop(); r.ring.Close() }

func (r *Recorder) stop() {
	r.mu.Lock()
	r.want = false
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.mu.Unlock()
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
		// start() would silently no-op here; report the failure so the caller
		// can retry on the next watchdog cycle instead of assuming recovery.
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
	r.state, r.lastErr, r.ffPID = Failed, msg, 0
	r.mu.Unlock()
	r.notify()
}

func (r *Recorder) loop(ctx context.Context) {
	restarts := 0
	var lastHealthy time.Time
	for {
		started, err := r.run(ctx)
		if ctx.Err() != nil {
			r.mu.Lock()
			r.state, r.ffPID = Idle, 0
			r.mu.Unlock()
			r.notify()
			return
		}
		// A single buffered frame must not reset the counter: a pipeline that
		// starts and immediately dies every time would loop forever.
		if started && healthyLongEnough(lastHealthy, time.Now()) {
			restarts = 0
		}
		if started {
			lastHealthy = time.Now()
		}
		if err != nil {
			slog.Warn("capture stopped", "err", err)
		}
		restarts++
		if restarts > 3 {
			msg := "capture failed repeatedly"
			if err != nil {
				msg = err.Error()
			}
			r.fail(msg)
			return
		}
		r.mu.Lock()
		r.state, r.warning = Starting, "Capture stopped, restarting it"
		r.mu.Unlock()
		r.notify()
		select {
		case <-ctx.Done():
			continue
		case <-time.After(2 * time.Second):
		}
	}
}

// MonitorAt falls back to monitor 0 when a saved index is stale; ddagrab must
// be given that effective index, not the invalid saved one.
func effectiveMonitor(saved, count int) int {
	if count == 0 || (saved >= 0 && saved < count) {
		return saved
	}
	return 0
}

// gpu capture support varies by driver
func (r *Recorder) run(ctx context.Context) (bool, error) {
	s := r.d.Settings()
	tools := r.d.Tools()
	if tools.FFmpeg == "" {
		return false, errors.New("FFmpeg is not installed. Open Settings to download it")
	}
	enc := chooseEncoder(s.Encoder, s.Codec, r.d.Encoders())

	monitor := effectiveMonitor(s.Monitor, len(winapi.Monitors()))
	m := winapi.MonitorAt(monitor)
	srcW, srcH, left, top := m.Width, m.Height, m.Left, m.Top
	outW, outH := s.OutputSize(srcW, srcH)
	spec := captureSpec{
		Encoder: enc, Monitor: monitor, MonLeft: left, MonTop: top, MonHandle: m.Handle,
		SrcW: srcW, SrcH: srcH, OutW: outW, OutH: outH,
		FPS: s.FPS, Kbps: s.BitrateKbps(outW, outH), Cursor: s.DrawCursor,
	}
	r.ring.SetMaxDuration(time.Duration(s.BufferSeconds) * time.Second)
	r.ring.SetMaxBytes(s.BufferMaxMB << 20)
	if s.BufferOnDisk {
		dir := filepath.Join(s.ClipsDir, ".snag-buffer")
		r.ring.SetDisk(dir)
		hideFile(dir)
	} else {
		r.ring.SetDisk("")
	}

	var lastErr error
	for _, p := range pipelines(r.d.Features(), enc, outW != srcW || outH != srcH, wgcUsable(winapi.WindowsBuild(), s.FPS)) {
		spec.Pipeline = p
		started, err := r.attempt(ctx, spec, s)
		if started || ctx.Err() != nil {
			return started, err
		}
		// otherwise a silent fallback leaves bug reports with no reason
		slog.Warn("capture method failed, trying the next", "pipeline", p, "encoder", enc, "err", err)
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no capture method worked")
	}
	return false, lastErr
}

type source struct {
	title string
	cap   *wasapi.Capture
	pipe  *winapi.Pipe
	ch    chan []byte
}

func (r *Recorder) attempt(parent context.Context, spec captureSpec, s config.Settings) (bool, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	r.mu.Lock()
	r.attemptN++
	n := r.attemptN
	r.mu.Unlock()

	var sources []*source
	var warnings []string
	add := func(title string, opener func(out func([]byte)) (*wasapi.Capture, error)) error {
		src := &source{title: title, ch: make(chan []byte, 400)}
		// Create the pipe first: opening WASAPI starts a dedicated capture thread,
		// and a later pipe failure would otherwise leave that thread running
		// until the whole attempt context is cancelled.
		p, err := winapi.NewPipe(fmt.Sprintf("snag-%d-%d-%s", os.Getpid(), n, strings.ToLower(title)))
		if err != nil {
			return fmt.Errorf("%s audio pipe failed: %w", title, err)
		}
		c, err := opener(func(b []byte) {
			if title == "Mic" && loud(b, src) {
				r.micActive.Store(time.Now().UnixNano())
			}
			select {
			case src.ch <- b:
			default:
			}
		})
		if err != nil {
			p.Close()
			return err
		}
		src.cap, src.pipe = c, p
		sources = append(sources, src)
		return nil
	}
	device := func(title, dev string, loopback bool) {
		err := add(title, func(out func([]byte)) (*wasapi.Capture, error) { return wasapi.Open(ctx, dev, loopback, out) })
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s audio unavailable: %v", title, err))
		}
	}
	if s.CaptureSystemAudio {
		split := false
		if s.SeparateVoice {
			if pid := winapi.RootProcess("Discord.exe", "DiscordCanary.exe", "DiscordPTB.exe"); pid > 0 {
				errGame := add("Game", func(out func([]byte)) (*wasapi.Capture, error) { return wasapi.OpenProcess(ctx, pid, false, out) })
				if errGame == nil {
					split = true
					if err := add("Voice", func(out func([]byte)) (*wasapi.Capture, error) { return wasapi.OpenProcess(ctx, pid, true, out) }); err != nil {
						warnings = append(warnings, "Discord track unavailable")
					}
				} else {
					warnings = append(warnings, errGame.Error())
				}
			}
		}
		if !split {
			device("Game", s.SystemDeviceID, true)
		}
	}
	if s.CaptureMic {
		device("Mic", s.MicDeviceID, false)
	}
	var acceptWG sync.WaitGroup
	defer func() {
		// Close unblocks Accept, then give the writers a moment to finish so we
		// do not tear down the pipe under a goroutine that is still starting.
		finished := make(chan struct{})
		go func() { acceptWG.Wait(); close(finished) }()
		for _, src := range sources {
			src.pipe.Close()
		}
		select {
		case <-finished:
		case <-time.After(500 * time.Millisecond):
		}
	}()

	spec.Audio = nil
	tracks := []string{}
	for _, src := range sources {
		f := src.cap.Format
		spec.Audio = append(spec.Audio, audioInput{Title: src.title, PipeName: src.pipe.Name, SampleFmt: f.SampleFmt, SampleRate: f.SampleRate, Channels: f.Channels, Mono: src.title == "Mic"})
		tracks = append(tracks, src.title)
	}

	cmd := ffmpeg.Command(ctx, r.d.Tools().FFmpeg, false, buildArgs(spec)...)
	stderr := ffmpeg.NewTail(4096)
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err
	}
	if err := cmd.Start(); err != nil {
		return false, err
	}

	for _, src := range sources {
		acceptWG.Add(1)
		go func(src *source) {
			defer acceptWG.Done()
			if src.pipe.Accept() != nil || ctx.Err() != nil {
				return
			}
			src.cap.Start()
			for {
				select {
				case <-ctx.Done():
					return
				case b := <-src.ch:
					if _, err := src.pipe.Write(b); err != nil {
						return
					}
				}
			}
		}(src)
	}

	r.ring.Reset()
	r.mu.Lock()
	r.session++
	r.mu.Unlock()
	fed := make(chan error, 1)
	go func() { fed <- r.ring.Feed(stdout) }()
	exited := make(chan error, 1)
	go func() {
		<-fed
		exited <- cmd.Wait()
	}()

	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
wait:
	for {
		select {
		case <-exited:
			return false, fmt.Errorf("%s capture failed: %s", spec.Pipeline, ffmpeg.Tail(stderr.String(), 400))
		case <-deadline.C:
			cancel()
			<-exited
			return false, fmt.Errorf("%s capture produced no video: %s", spec.Pipeline, ffmpeg.Tail(stderr.String(), 400))
		case <-tick.C:
			if _, b := r.ring.Buffered(); b > 0 {
				break wait
			}
		case <-ctx.Done():
			<-exited
			return false, ctx.Err()
		}
	}

	r.mu.Lock()
	r.state, r.spec, r.tracks, r.startedAt = Buffering, spec, tracks, time.Now()
	r.warning = strings.Join(warnings, ". ")
	if cmd.Process != nil {
		r.ffPID = cmd.Process.Pid
	}
	r.mu.Unlock()
	r.notify()

	// ffmpeg can stay up with the video stuck, then only audio fills the buffer
	watch := time.NewTicker(time.Second)
	defer watch.Stop()
	for {
		select {
		case <-exited:
			if ctx.Err() != nil {
				return true, ctx.Err()
			}
			return true, fmt.Errorf("capture exited: %s", ffmpeg.Tail(stderr.String(), 400))
		case <-watch.C:
			if age := r.ring.VideoAge(); age > 8*time.Second {
				slog.Warn("video stalled, restarting capture", "pipeline", spec.Pipeline, "encoder", spec.Encoder, "for", age.Round(time.Second))
				cancel()
				<-exited
				return true, fmt.Errorf("%s capture stopped sending video: %s", spec.Pipeline, ffmpeg.Tail(stderr.String(), 400))
			}
		}
	}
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

// grace period for alt-tabbing to discord
func (r *Recorder) SmartLoop(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	var lastGame time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s := r.d.Settings()
		info := gamedetect.Current()
		r.mu.Lock()
		if info.IsGame {
			r.game = info.Name
		}
		state, paused, bySmart := r.state, r.paused, r.bySmart
		if !s.SmartMode {
			changed := r.waiting
			r.waiting = false
			r.mu.Unlock()
			if changed {
				r.notify()
			}
			continue
		}
		r.mu.Unlock()

		if info.IsGame {
			lastGame = time.Now()
		}
		running := state == Starting || state == Buffering
		switch {
		case info.IsGame && !running && !paused && r.d.Tools().FFmpeg != "":
			r.mu.Lock()
			r.bySmart, r.waiting = true, false
			r.mu.Unlock()
			r.start()
		case !info.IsGame && running && bySmart && time.Since(lastGame) > 45*time.Second:
			r.stop()
			r.mu.Lock()
			r.waiting = true
			r.mu.Unlock()
			r.notify()
		case !running && !info.IsGame:
			r.mu.Lock()
			changed := !r.waiting
			r.waiting = true
			r.mu.Unlock()
			if changed {
				r.notify()
			}
		}
	}
}

// ~-30 dBFS
func loud(b []byte, src *source) bool {
	if src.cap == nil {
		return false
	}
	switch src.cap.Format.SampleFmt {
	case "f32le":
		// Each f32 sample is 4 bytes; inspect every sample, not every fourth.
		for i := 0; i+3 < len(b); i += 4 {
			v := math.Float32frombits(binary.LittleEndian.Uint32(b[i:]))
			if v > 0.03 || v < -0.03 {
				return true
			}
		}
	case "s16le":
		// Each s16 sample is 2 bytes.
		for i := 0; i+1 < len(b); i += 2 {
			v := int16(binary.LittleEndian.Uint16(b[i:]))
			if v > 1000 || v < -1000 {
				return true
			}
		}
	}
	return false
}

func hideFile(path string) {
	if p, err := syscall.UTF16PtrFromString(path); err == nil {
		syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_HIDDEN)
	}
}
