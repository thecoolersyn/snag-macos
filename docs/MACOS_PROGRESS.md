# macOS port — milestone report

## What works (verified here)

| Milestone | Evidence |
| --- | --- |
| Step 0 audit + architecture | `docs/MACOS_PORT_AUDIT.md` |
| Platform abstraction with build tags; Windows still builds | `internal/platform/*`, `*_darwin.go` / `*_windows.go`; `GOOS=windows GOARCH=amd64 go build ./...` exits 0 |
| ScreenCaptureKit → VideoToolbox (hardware required) | `mac/SnagCapture.swift`; `SnagCapture probe` reports `hardware=true` for both H.264 (`com.apple.videotoolbox.videoencoder.ave.avc`) and HEVC (`…ave.hevc`); the helper probe from the running app logs `codec=hevc_videotoolbox hardware=true` |
| Live capture in the packaged app | `Snag.app` run with `--tray` produced an encoder event and no capture restarts; helper emitted 227 video frames in 10 s from SCK |
| TS mux → existing keyframe ring → `ffmpeg -c copy` MP4 | `go test ./internal/tsmux -run TestRingSnapshotRemux` and `go test ./internal/recorder -run TestSaveClipEndToEnd` (real 440 Hz stereo "Game" + 220 Hz mono "Mic" AAC tracks, ffprobe confirms two audio streams and their titles) |
| Hot-path allocations | `helper.ReadFrames` reuses one payload buffer (callbacks borrow `Data`); `BenchmarkReadFrames` dropped from **68 allocs/op to 6 allocs/op** |
| First-launch codec probe | `initialCodec` keeps HEVC only when a hardware `hevc_videotoolbox` is found (`TestInitialCodec`); fresh settings produced `codec=hevc`, app logged `codec=hevc_videotoolbox hardware=true` |
| Display changes | macOS recorder re-checks display geometry every 5 s and restarts the helper instead of keeping a stale stream/buffer |
| Permission UX | Screen TCC is now checked/requested from the app process via CoreGraphics (not the helper); `RequestPermission` watches the TCC transition and auto-relaunches (`shouldRelaunch` test); `build.sh` supports `SIGN_IDENTITY` for a stable signer so permission survives rebuilds |
| Stable TCC identity | Created local `Snag Dev` signing identity (user-approved); all app/helper/ffmpeg binaries signed with it; TCC reset once; future builds keep one grant. `build.sh` signs nested tools first to avoid `errSecInternalComponent`. |
| Network / disk guarantees | `TestRAMBufferDoesNotWriteFiles`, `TestDiskModeStaleFilesRemoved`, `Defaults().BufferOnDisk == false`; all network call sites are documented categories (updater/upload/AI/opt-in downloads/local mediaserver) |
| Tests for pure-Go parts | `go test ./...` passes on darwin (config, tsmux, tsbuf, recorder save, helper protocol, upstream ffmpeg/library/upload/voice tests) |
| Universal2 .app + dmg + checksums | `./build.sh` → `lipo -info` reports `x86_64 arm64` for both binaries; `Snag-0.1.0-universal.dmg` ~110 MB (includes static FFmpeg; `--no-ffmpeg` yields ~8 MB), ad-hoc signed with entitlements |
| Frontend platform flag | `Bootstrap.platform` / `.permissions`, `frontend/src/lib/platform.ts`; `npm run build` passes |
| SCK audio pitch fixed | SCK audio is planar float32 (verified `flags=41, noninterleaved=true, ch=2`); helper now interleaves via `AudioBufferList` before AAC. Verified with a 440 Hz tone: saved clip measures 880 zero-crossings/s = 440 Hz (would have been ~880 Hz before). Regression fixture `testdata/sck-pts.bin` + `TestRealSCKFramesFeedRing`. |
| App Nap prevented | Swift helper holds `NSProcessInfo.beginActivity([.userInitiated, .latencyCritical])` for the stream lifetime and ends it in `stop()`; app log shows `msg="App Nap" disabled=true` |
| Bounded buffer cap | `tsbuf.Ring.SetMaxBytes` + `Settings.bufferMaxMb` (UI slider in Clips); `TestMaxBytesCap` passes; both recorders apply it |
| Shrink setting / capture guard | `Settings.shrinkCodec` (HEVC default on macOS), `jobs.shrinkTries` tests, `Core.canShrink()` blocks automatic and manual shrink while `Starting`/`Buffering` |
| Per-window capture | `SnagCapture windows` listed 25 real windows; `capture --window 30553` produced 132 VT-encoded frames and a ready event with `windowID:30553` |
| Native save popup | `SnagCapture popup` creates a borderless non-activating NSPanel with `sharingType = .none`; exits cleanly after the configured duration; Go `ShowToast` calls it fire-and-forget |
| Static FFmpeg bundle | `build.sh` downloads pinned b6.1.1 arm64/x64 gz, verifies SHA-256 against GitHub's published `digest`, lipo-merges → universal static ffmpeg/ffprobe; `otool -L` shows only system frameworks |
| Encoder ID fix | app log now shows `id=com.apple.videotoolbox.videoencoder.ave.hevc hardware=true`; regression test `TestEncoderIDFromEvent` |
| macOS updater | `updater_darwin.go` verifies SHA-256 of a universal dmg before swapping the `.app` bundle; no BtbN download on macOS (`core.download` guard) |

## Stubbed / deferred

- Discord-on-own-track on macOS: unsupported (SCK exposes one system track); UI setting hidden via platform flag.
- Smart game auto-start on macOS: `SmartLoop` reports state but does not auto-start (no game detection without Accessibility).
- Voice trigger on macOS: existing `errors.ErrUnsupported` stub stays (no pinned macOS sherpa-onnx artifact).
- Notarization: ad-hoc signing only; Developer ID + `notarytool` steps documented in README.

## Measured footprint

See `docs/MACOS_MANUAL_TEST.md` §4. Steady-state 1440×900@60 HEVC + system audio:
Go tray process ~79 MB / 0.8% of one core; helper ~39 MB / 1.7%; combined ~118 MB / ~2.5%.
The <1% target is met by the Go process alone, not by the combined total here.

## Network / disk guarantees

- `go test ./internal/tsbuf -run 'TestRAMBufferDoesNotWriteFiles|TestDiskModeStaleFilesRemoved'` passes: RAM mode creates no `seg-*.ts` files; `config.Defaults().BufferOnDisk == false` is asserted in `internal/config/config_test.go`.
- Network call sites are only the documented ones: `updater*.go` (GitHub releases), `internal/upload` (catbox / user-supplied SXCU), `internal/ai` (user-configured provider), `internal/ffmpeg/download.go` (Windows only; `core.download` rejects it on macOS), `internal/voice/download.go` (opt-in). The Swift helper contains no networking, and `internal/mediaserver` binds `127.0.0.1` only.

## Still needs the user

A real fullscreen/windowed game + <kbd>F8</kbd> + mic permission is the only
remaining acceptance check that cannot be automated here: the development
machine has microphone access denied and no game to launch. The manual steps
and the exact ffprobe command are in `docs/MACOS_MANUAL_TEST.md`.

## Decisions to review

1. Direct VideoToolbox + a small Go MPEG-TS muxer, rather than ffmpeg `h264_videotoolbox`, keeps the live path FFmpeg-free and reuses the Windows ring/save code unchanged. Cost: ~400 lines of muxer with tests.
2. Minimum macOS 13 (SCK audio), HEVC default on Apple Silicon / H.264 on Intel.
3. The Windows implementation is untouched behind `_windows.go` files; parity `_darwin.go` files keep shared call sites stable, and `internal/platform` exposes explicit interfaces for new code.
4. macOS self-update swaps the whole `.app` from a checksum-verified universal dmg; no Sparkle dependency.
