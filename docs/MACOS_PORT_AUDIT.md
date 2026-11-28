# Snag macOS port — Step 0 audit and architecture plan

Source audited: `github.com/focatdev/snag` @ `4bb1ed4`, cloned to `upstream/`.
Audit date: 2026-11-28. Platform: macOS 26.6 arm64, Go 1.27.4, Xcode 26.

## 0. Framework / toolchain (verified)

| Item | Finding | Evidence |
| --- | --- | --- |
| App framework | **Wails v3 `v3.0.0-beta.34`**, Go `1.26.0`, matching `@wailsio/runtime` in the frontend | `go.mod:3,5`, `frontend/package.json`, Wails release page |
| macOS support | Wails v3 desktop supports macOS 10.15+ Intel and 11.0+ Apple Silicon; universal binaries supported. Beta.34 macOS path uses cgo/WebKit (WKWebView). | Wails FAQ / macOS packaging docs |
| Global hotkeys | Wails beta.34 **already uses Carbon `RegisterEventHotKey` on macOS** (no Input Monitoring permission), exactly as PR.md requires. `GlobalShortcut.Register` stays unchanged. | Wails source `pkg/application/global_shortcut_darwin.go:41-49,126-171` |
| Tray / autostart / dialogs | Wails `SystemTray` (NSStatusBar on macOS), `Autostart` (launchd/SMAppService), `Dialog`, `Env.OpenFileManager` are cross-platform abstractions. | `core.go:449-455,600-614` + Wails platform files |
| Accelerator names | Wails parses `cmd`, `option`, `ctrl`, `shift`, `super`; macOS key codes resolved via `UCKeyTranslate`. | Wails `accelerator_darwin.go` |

**Minimum macOS version: 13.0 (Ventura)** — SCK audio capture (`capturesAudio`,
`excludesCurrentProcessAudio`) is macOS 13+, and that is the feature that makes
system-audio capture possible without a virtual driver.

## 1. Windows-specific dependency → macOS replacement table

| Windows dependency (file:line) | Role | macOS replacement | Status |
| --- | --- | --- | --- |
| `ddagrab` lavfi input (`recorder/args.go:119`) | DXGI desktop duplication video frames | ScreenCaptureKit `SCStream` → `CVPixelBuffer` (IOSurface, GPU-resident) | Implemented in Swift helper |
| `gfxcapture` / `hmonitor` (`args.go:117`, `winapi.Monitor.Handle`) | Windows Graphics Capture, scaled capture | SCK `SCStreamConfiguration.width/height` (GPU scaling), `SCContentFilter` for display/window | Implemented (display first, window filter available) |
| Window capture via WGC (`args.go:117`) | per-app window | `SCContentFilter(desktopIndependentWindow:)` with a window picker (`--window` / `Settings → Video → Capture target`) | Implemented |
| `gdigrab` fallback (`args.go:113`) | CPU screen fallback | SCK `pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange`; no CPU fallback (no avfoundation primary path) | Deliberately omitted |
| NVENC / AMF / QSV (`ffmpeg.go:251-264`, `args.go:45-101`) | HW H.264/HEVC encode | **VideoToolbox** `VTCompressionSession` with `kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder`, `RealTime=true`, `AllowFrameReordering=false`, `MaxKeyFrameIntervalDuration=1` | Implemented in Swift helper |
| `libx264` / `libx265` live encode (`args.go:78`) | CPU fallback encoder | Never used for live capture on macOS; only export/shrink jobs may use software encoders | Enforced by macOS encoder list |
| WASAPI loopback (`wasapi/wasapi_windows.go`) | system/game audio | SCK `capturesAudio=true`, `excludesCurrentProcessAudio=true` (macOS 13+) | Implemented |
| WASAPI per-process loopback (`wasapi/process_windows.go`) | Discord on own track (Win11) | SCK per-app audio filtering is not exposed as a separate track in macOS 13; **unsupported**, setting hidden behind platform flag | Documented limit |
| WASAPI microphone (`wasapi.Open`) | mic track | `AVAudioEngine` input tap → AAC (TCC microphone permission) | Implemented |
| Win32 named pipes (`winapi/pipe_windows.go`) | feed raw PCM into ffmpeg | Not needed: Swift helper encodes AAC and emits framed samples directly to Go | Removed from macOS path |
| `ffmpeg` process during capture (`recorder_windows.go:413`) | capture + encode + TS mux | **No ffmpeg in the live path.** Go `tsmux` writes PAT/PMT/PES into the existing `tsbuf.Ring`; ffmpeg only runs at save with `-c copy` | Implemented |
| `h264/hevc_videotoolbox` via ffmpeg | documented fallback | Not used; direct VT session is preferred and implemented | Documented |
| `winapi.Monitors` / `Monitor.Handle` (`winapi_windows.go:151-201`) | display list + WGC handle | CoreGraphics `CGGetOnlineDisplayList` → `winapi.Monitor` shape (Handle = CGDirectDisplayID) | Implemented in `winapi_darwin.go` |
| `winapi.GPUs` (registry) (`system_windows.go:206-240`) | encoder diagnostic | `sysctl hw.model` + VideoToolbox encoder probe results (`UsingHardwareAcceleratedVideoEncoder`) | Implemented in `winapi_darwin.go` |
| DPAPI `CryptProtectData` (`process_windows.go:89-118`) | AI key storage | macOS Keychain via `security` CLI helper (generic password, service `gg.snag.desktop`) | Implemented in `winapi_darwin.go` |
| `SHFileOperationW` Recycle (`winapi_windows.go:214`) | delete to recycle bin | `NSFileManager.trashItemAtURL` via a tiny ObjC helper (`platform_darwin.m`) / `trash` CLI fallback | Implemented via helper |
| `OpenClipboard` / CF_HDROP (`clipboard_windows.go`) | copy text / file URLs | `NSPasteboard` with `NSFilenamesPboardType` in the same ObjC helper | Implemented via helper |
| Layered toasts (`overlay_windows.go`) | save popup / overlays | Borderless non-activating `NSPanel`, `sharingType = NSWindowSharingNone`, `LSUIElement=true` | Stubbed via Wails toast path (see §4) |
| `os.Getenv("LOCALAPPDATA")` (`main.go:25`) | data dir | `~/Library/Application Support/Snag`; logs `~/Library/Logs/Snag`; clips `~/Movies/Snag` | Implemented |
| `syscall.SetFileAttributes(HIDDEN)` (`recorder_windows.go:717`) | hide buffer dir | dot-prefixed `.snag-buffer` already hidden by Finder convention; no-op | No-op |
| BtbN `win64-gpl` download (`ffmpeg/download.go`) | ffmpeg binary | Pinned, SHA-256-verified static ffmpeg/ffprobe bundled at build time (`--no-ffmpeg` opt-out); no download at runtime, no new network calls | `build.sh` |
| `WindowsVersion()` / `WindowsBuild()` (`diagnostics.go`, `wgcUsable`) | OS info / feature gate | `sw_vers` / `uname` in `winapi_darwin.go`; WGC gate not used on macOS | Implemented |
| Registry / installer (`installer/`, `updater.go`) | install + self-update | `.app` bundle + Sparkle-style GitHub release ZIP with SHA-256; installer app is Windows-only | Updater adapted for `.app`; installer excluded on darwin |
| `gamedetect` foreground window (`gamedetect_windows.go`) | game name / smart mode | `NSWorkspace.frontmostApplication` + `CGWindow` fullscreen check | Implemented (`gamedetect_darwin.go`) |
| `voice/kws_windows.go` | voice trigger | sherpa-onnx macOS universal dylib not pinned here → feature stays disabled via existing `kws_other.go` stub | Deferred, documented |

## 2. Architecture plan

```
                         Wails v3 application (shared)
        core.go / service.go / features.go / main.go  ── unchanged where possible
                                │
                ┌───────────────┴────────────────┐
                │  platform abstraction (build tags) │
                │  internal/platform/*.go           │
                └───────┬──────────────────┬────────┘
        windows impl (_windows.go)   macOS impl (_darwin.go)
        winapi/wasapi/gamedetect     winapi/wasapi/gamedetect (same API shape)
        recorder (ffmpeg/ddagrab)    recorder (Swift helper + tsmux)
                                          │
                                  mac/SnagCapture.swift
                             ScreenCaptureKit → VideoToolbox → AAC
                                          │ framed samples
                              internal/tsmux → internal/tsbuf.Ring
                                          │ Snapshot()
                                  ffmpeg -c copy → MP4
```

* **Shared, unmodified:** `tsbuf`, `mediaserver`, `config` (except platform defaults),
  `jobs`, `library` (except trash/disk-free calls), `ai`, `upload`, `progress`, Wails UI.
* **Platform parity:** `internal/winapi`, `internal/wasapi`, `internal/gamedetect` get
  `_darwin.go` files with identical exported signatures, so the bulk of the shared
  root code needs no changes and Windows keeps building untouched.
* **Interfaces:** `internal/platform` defines `AudioCapture`, `Secrets`, `Trash`,
  `Clipboard`, `Displays`, `Permissions`, `CaptureEngine`. Windows implementations
  delegate to the existing packages; macOS implementations delegate to native helpers.
  Compile-time assertions guard both.
* **Recorder:** Windows implementation stays as-is; macOS implementation reuses the
  shared `tsbuf` ring and the extracted `saveClip` helper so save/remux arguments are
  identical on both platforms.

## 3. Key decisions to review

1. **Direct VideoToolbox, not ffmpeg `h264_videotoolbox`.** Encoded samples are
   framed over stdout and muxed to MPEG-TS in Go (`internal/tsmux`), so the ring
   buffer and `ffmpeg -c copy` save path are shared verbatim. Extra cost: a small
   pure-Go TS muxer (~400 lines, unit-tested) instead of relying on ffmpeg to mux.
2. **MPEG-TS remains the ring format** (PAT/PMT/PES), preserving keyframe splitting,
   bookmarks, overlap-merge and A/V trimming logic already tested upstream.
3. **Minimum macOS 13**, HEVC default on Apple Silicon after a VT hardware probe,
   H.264 default on Intel. Both remappable.
4. **No Discord separate track on macOS** (SCK does not expose per-app audio as a
   separate PCM track in macOS 13); the setting is hidden behind `platform == "darwin"`.
5. **Voice trigger deferred**: the pinned Windows sherpa-onnx DLL download has no
   equivalent pinned macOS artifact; the existing `errors.ErrUnsupported` stub stays.
6. **Save popup / add-to-clip overlay**: first milestone uses in-app toasts;
   native borderless `NSPanel` drawing is a follow-up (no focus steal, excluded
   from capture is the important part and is covered by `LSUIElement` + SCK
   `excludesCurrentProcessAudio`).

## 4. Manual verification requiring hardware / TCC

See `docs/MACOS_MANUAL_TEST.md`. Automated checks here cover compilation, pure-Go
logic (TS mux → ring → ffmpeg remux), and the Swift helper's self-test mode
(VideoToolbox encode without screen permission).
