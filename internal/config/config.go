package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"snag/internal/platform"
)

type Hotkeys struct {
	SaveClip     string `json:"saveClip"`
	SaveShort    string `json:"saveShort"`
	Screenshot   string `json:"screenshot"`
	Bookmark     string `json:"bookmark"`
	ToggleBuffer string `json:"toggleBuffer"`
}

type Settings struct {
	ClipsDir       string `json:"clipsDir"`
	ExportsDir     string `json:"exportsDir"`
	OrganizeByGame bool   `json:"organizeByGame"`
	FileTemplate   string `json:"fileTemplate"`
	FFmpegPath     string `json:"ffmpegPath"`
	FFmpegDir      string `json:"ffmpegDir"`

	Encoder    string `json:"encoder"`
	Codec      string `json:"codec"`
	FPS        int    `json:"fps"`
	Resolution string `json:"resolution"`
	Quality    string `json:"quality"`
	Monitor    int    `json:"monitor"`
	WindowID   uint64 `json:"windowId"` // macOS: 0 = whole display, else CGWindowID
	DrawCursor bool   `json:"drawCursor"`

	BufferSeconds int  `json:"bufferSeconds"`
	ShortSeconds  int  `json:"shortSeconds"`
	BufferMaxMB   int  `json:"bufferMaxMb"` // 0 = no byte cap
	BufferOnDisk  bool `json:"bufferOnDisk"`
	MergeOverlaps bool `json:"mergeOverlaps"`

	CaptureSystemAudio bool   `json:"captureSystemAudio"`
	CaptureMic         bool   `json:"captureMic"`
	SeparateVoice      bool   `json:"separateVoice"`
	DropSilentMic      bool   `json:"dropSilentMic"`
	SystemDeviceID     string `json:"systemDeviceId"`
	MicDeviceID        string `json:"micDeviceId"`

	Hotkeys Hotkeys `json:"hotkeys"`

	SmartMode       bool   `json:"smartMode"`
	AutoStartBuffer bool   `json:"autoStartBuffer"`
	SaveSound       bool   `json:"saveSound"`
	SaveSoundName   string `json:"saveSoundName"`
	SoundVolume     int    `json:"soundVolume"`
	CustomSound     string `json:"customSound"`

	ShowOverlay   bool   `json:"showOverlay"`
	OverlayCorner string `json:"overlayCorner"`
	CopyExports   bool   `json:"copyExports"`

	StorageBudgetEnabled bool   `json:"storageBudgetEnabled"`
	StorageBudgetGB      int    `json:"storageBudgetGB"`
	KeepFolderClips      bool   `json:"keepFolderClips"`
	AutoShrinkDays       int    `json:"autoShrinkDays"`
	ShrinkCodec          string `json:"shrinkCodec"` // auto | av1 | hevc
	CopyScreenshots      bool   `json:"copyScreenshots"`

	CatboxAutoUpload  bool   `json:"catboxAutoUpload"`
	CatboxDeleteAfter bool   `json:"catboxDeleteAfter"`
	CatboxUserhash    string `json:"catboxUserhash"`
	// Bound to the UI as a flag only; the hash itself is never sent to the UI.
	CatboxUserhashSet bool   `json:"catboxUserhashSet"`
	Uploader          string `json:"uploader"`

	AIProvider   string `json:"aiProvider"`
	AIKey        string `json:"aiKey"`
	AIModel      string `json:"aiModel"`
	AIAutoTitle  bool   `json:"aiAutoTitle"`
	AITranscribe bool   `json:"aiTranscribe"`

	VoiceTrigger bool   `json:"voiceTrigger"`
	VoicePhrase  string `json:"voicePhrase"`
	VoiceDir     string `json:"voiceDir"`
	// 0..100, how readily the keyword spotter fires
	VoiceSensitivity int `json:"voiceSensitivity"`

	LaunchOnStartup bool `json:"launchOnStartup"`
	StartMinimized  bool `json:"startMinimized"`
	CloseToTray     bool `json:"closeToTray"`

	AutoUpdate  bool   `json:"autoUpdate"`
	Onboarded   bool   `json:"onboarded"`
	LastVersion string `json:"lastVersion"`
}

func Defaults() Settings {
	d := platformDefaults()
	return Settings{
		ClipsDir:             d.ClipsDir,
		FileTemplate:         DefaultTemplate,
		ShortSeconds:         15,
		MergeOverlaps:        true,
		DropSilentMic:        true,
		CopyScreenshots:      true,
		AutoUpdate:           true,
		SaveSoundName:        "pop",
		SoundVolume:          70,
		ShowOverlay:          true,
		OverlayCorner:        "top-right",
		CopyExports:          true,
		Encoder:              d.Encoder,
		Codec:                d.Codec,
		FPS:                  60,
		Resolution:           "native",
		Quality:              "medium",
		DrawCursor:           true,
		VoicePhrase:          DefaultVoicePhrase,
		VoiceSensitivity:     50,
		BufferSeconds:        60,
		BufferMaxMB:          1024, // bounds ultra/300s buffers; 0 keeps "no limit" explicit
		CaptureSystemAudio:   true,
		CaptureMic:           false,
		Hotkeys:              d.Hotkeys,
		SmartMode:            false,
		AutoStartBuffer:      true,
		SaveSound:            true,
		StorageBudgetEnabled: false,
		StorageBudgetGB:      20,
		CloseToTray:          true,
	}
}

func (s Settings) CaptureKey() string {
	b, _ := json.Marshal([]any{s.FFmpegPath, s.Encoder, s.Codec, s.FPS, s.Resolution, s.Quality, s.Monitor, s.WindowID, s.DrawCursor,
		s.CaptureSystemAudio, s.CaptureMic, s.SystemDeviceID, s.MicDeviceID, s.SeparateVoice, s.BufferOnDisk})
	return string(b)
}

func (s *Settings) Normalize() {
	d := Defaults()
	if s.ClipsDir == "" {
		s.ClipsDir = d.ClipsDir
	}
	if s.Encoder == "" {
		s.Encoder = "auto"
	}
	if strings.TrimSpace(s.FileTemplate) == "" {
		s.FileTemplate = DefaultTemplate
	}
	switch s.OverlayCorner {
	case "top-left", "top-right", "bottom-left", "bottom-right":
	default:
		s.OverlayCorner = "top-right"
	}
	switch s.SaveSoundName {
	case "snap", "chime", "pop", "shutter", "custom":
	default:
		s.SaveSoundName = "pop"
	}
	if s.SoundVolume < 0 || s.SoundVolume > 100 {
		s.SoundVolume = 70
	}
	switch s.AIProvider {
	case "", "openai", "groq", "gemini", "anthropic":
	default:
		s.AIProvider = ""
	}
	if s.VoiceSensitivity < 0 || s.VoiceSensitivity > 100 {
		s.VoiceSensitivity = 50
	}
	s.VoicePhrase = strings.TrimSpace(s.VoicePhrase)
	if s.VoicePhrase == "" {
		s.VoicePhrase = DefaultVoicePhrase
	}
	switch s.AutoShrinkDays {
	case 0, 3, 7, 14, 30:
	default:
		s.AutoShrinkDays = 0
	}
	if s.ShortSeconds < 5 {
		s.ShortSeconds = 5
	}
	if s.Codec != "h264" && s.Codec != "hevc" {
		s.Codec = "h264"
	}
	switch s.FPS {
	case 30, 60, 120, 144:
	default:
		s.FPS = 60
	}
	switch s.Resolution {
	case "native", "1440", "1080", "720":
	default:
		s.Resolution = "native"
	}
	switch s.Quality {
	case "low", "medium", "high", "ultra":
	default:
		s.Quality = "medium"
	}
	if s.BufferSeconds < 10 {
		s.BufferSeconds = 10
	}
	if s.BufferSeconds > 300 {
		s.BufferSeconds = 300
	}
	if s.BufferMaxMB < 0 || s.BufferMaxMB > 4096 {
		s.BufferMaxMB = 0
	}
	if s.ShortSeconds > s.BufferSeconds {
		s.ShortSeconds = s.BufferSeconds
	}
	if s.StorageBudgetGB < 1 {
		s.StorageBudgetGB = 1
	}
	if s.Monitor < 0 {
		s.Monitor = 0
	}
}

func (s Settings) OutputSize(srcW, srcH int) (int, int) {
	target := 0
	switch s.Resolution {
	case "1440":
		target = 1440
	case "1080":
		target = 1080
	case "720":
		target = 720
	}
	if target == 0 || srcW <= 0 || srcH <= 0 {
		return srcW, srcH
	}
	// Honour the preset even when the display is smaller (upscale on the
	// GPU) — otherwise 1080p/1440p silently do nothing on a 900p screen.
	w := int(math.Round(float64(srcW)*float64(target)/float64(srcH)/2)) * 2
	h := target
	if w > 3840 {
		w = 3840
		h = int(math.Round(float64(w)*float64(srcH)/float64(srcW)/2)) * 2
	}
	if h > 2160 {
		h = 2160
		w = int(math.Round(float64(h)*float64(srcW)/float64(srcH)/2)) * 2
	}
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	return w, h
}

// bits per pixel drop as resolution goes up
func (s Settings) BitrateKbps(w, h int) int {
	base := map[string]float64{"low": 6000, "medium": 10000, "high": 16000, "ultra": 24000}[s.Quality]
	if base == 0 {
		base = 10000
	}
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
	}
	px := float64(w*h) / (1920 * 1080)
	fps := float64(s.FPS) / 60
	br := base * math.Pow(px, 0.75) * math.Pow(fps, 0.6)
	if s.Codec == "hevc" {
		br *= 0.7
	}
	if platform.Current().Features().HardwareQualityBoost && s.Quality == "ultra" {
		// Hardware VT encoding is cheap; spend the budget on image quality.
		br *= 1.4
	}
	return int(math.Round(br/100) * 100)
}

type Store struct {
	mu      sync.Mutex
	path    string
	cur     Settings
	blocked bool
	raw     map[string]json.RawMessage
}

func Open(dataDir string) (*Store, error) {
	st := &Store{path: filepath.Join(dataDir, "settings.json"), cur: Defaults()}
	b, err := os.ReadFile(st.path)
	if err == nil {
		s := Defaults()
		if uerr := json.Unmarshal(b, &s); uerr == nil {
			st.cur = s
			// Keep keys written by newer builds so a save from this version does
			// not silently discard settings we do not understand yet.
			_ = json.Unmarshal(b, &st.raw)
		} else {
			q := fmt.Sprintf("%s.corrupt-%d", st.path, time.Now().Unix())
			if rerr := os.Rename(st.path, q); rerr != nil {
				// Never overwrite a file we could not parse and could not move.
				st.blocked = true
				slog.Error("settings: corrupt file could not be quarantined; changes will not be saved", "path", st.path, "parse_error", uerr, "rename_error", rerr)
			} else {
				slog.Warn("settings: quarantined corrupt file", "from", st.path, "to", q, "parse_error", uerr)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	st.cur.Normalize()
	return st, nil
}

func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cur
}

func (st *Store) Set(s Settings) (Settings, error) {
	s.Normalize()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.blocked {
		return st.cur, errors.New("settings file is corrupt and could not be quarantined")
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return st.cur, err
	}
	if len(st.raw) > 0 {
		var merged map[string]json.RawMessage
		if err := json.Unmarshal(b, &merged); err != nil {
			return st.cur, err
		}
		for k, v := range st.raw {
			if _, ok := merged[k]; !ok {
				merged[k] = v
			}
		}
		b, err = json.MarshalIndent(merged, "", "  ")
		if err != nil {
			return st.cur, err
		}
	}
	if err := WriteFileAtomic(st.path, b); err != nil {
		return st.cur, err
	}
	st.cur = s
	return s, nil
}

// atomicWriteMu serializes atomic writes: a rename that lands after a newer
// write must not replace it with stale data.
var atomicWriteMu sync.Mutex

var writeSync = func(f *os.File) error { return f.Sync() }

// dirSync delegates to the platform: on Windows it opens the directory with
// FILE_FLAG_BACKUP_SEMANTICS and calls FlushFileBuffers; elsewhere it syncs
// the os.File handle directly.
var dirSync = func(dir string) error { return platform.Current().SyncDir(dir) }

func WriteFileAtomic(path string, data []byte) error {
	atomicWriteMu.Lock()
	defer atomicWriteMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := writeSync(f); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if err := dirSync(filepath.Dir(path)); err != nil {
		return err
	}
	return nil
}

const DefaultTemplate = "{game} {date} {time}"

const DefaultVoicePhrase = "clip that"

// empty means clips\Exports
func (s Settings) ExportsPath() string {
	if strings.TrimSpace(s.ExportsDir) != "" {
		return s.ExportsDir
	}
	return filepath.Join(s.ClipsDir, "Exports")
}

func SafeName(v string) string {
	v = strings.Map(func(c rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, c) || c < 32 {
			return -1
		}
		return c
	}, v)
	v = strings.Trim(strings.TrimSpace(v), ".")
	if v == "" {
		return "Clip"
	}
	base := strings.ToUpper(strings.SplitN(v, ".", 2)[0])
	switch base {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		v = "_" + v
	}
	return v
}

func RenderName(template, game string, seconds int, when time.Time) string {
	if game == "" {
		game = "Desktop"
	}
	r := strings.NewReplacer(
		"{game}", game,
		"{date}", when.Format("2006-01-02"),
		"{time}", when.Format("15-04-05"),
		"{length}", strconv.Itoa(seconds)+"s",
		"{year}", when.Format("2006"),
		"{month}", when.Format("01"),
		"{day}", when.Format("02"),
	)
	return SafeName(r.Replace(template))
}

func (s Settings) ClipPath(game string, seconds int, when time.Time) string {
	dir := s.ClipsDir
	if s.OrganizeByGame {
		g := game
		if g == "" {
			g = "Desktop"
		}
		dir = filepath.Join(dir, SafeName(g))
	}
	return filepath.Join(dir, RenderName(s.FileTemplate, game, seconds, when))
}

func (s Settings) FFmpegInstallDir(dataDir string) string {
	if strings.TrimSpace(s.FFmpegDir) != "" {
		return s.FFmpegDir
	}
	return filepath.Join(dataDir, "bin")
}

func (s Settings) VoiceInstallDir(dataDir string) string {
	if strings.TrimSpace(s.VoiceDir) != "" {
		return strings.TrimSpace(s.VoiceDir)
	}
	return filepath.Join(dataDir, "kws")
}
