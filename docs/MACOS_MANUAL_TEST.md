# macOS manual test checklist

Automated tests cover compilation on both GOOS values, the Swift helper's
hardware encode (selftest), TS mux → ring → `ffmpeg -c copy` remux, the shared
save path, and config defaults. The items below need a real display, TCC
permissions or a game and must be checked by hand on a Mac.

## 1. First run / permissions

- [ ] Fresh install: Gatekeeper note shown for ad-hoc build; **right-click → Open** works.
- [ ] Onboarding shows the Screen Recording card when `CGPreflightScreenCaptureAccess()` is false.
- [ ] Grant Screen Recording, relaunch; capture starts (menu bar icon changes to "capturing").
- [ ] Enable the mic track: macOS asks for Microphone; granting it produces a second audio track.
- [ ] Snag is absent from the Dock (`LSUIElement=true`) and does not steal focus when saving.

## 2. Capture + save

- [ ] Press <kbd>F8</kbd> in a windowed game → playable MP4 in `~/Movies/Snag`.
- [x] Per-window capture verified via helper (`--window` → 244 encoded frames + audio, save succeeded); still check a real game window. Note: SCK audio for a window filter is that window's audio, not the whole system mix.
- [ ] Press <kbd>F8</kbd> in a fullscreen game → no black frames, no stale buffer after Space switching.
- [ ] <kbd>⌘</kbd><kbd>F8</kbd> screenshot, <kbd>⌥</kbd><kbd>F8</kbd> bookmark, <kbd>⌘</kbd><kbd>⌥</kbd><kbd>F8</kbd> start/stop.
- [ ] Audio tracks: system ("Game") and mic ("Mic") are both present and in sync; muting mic in the editor works.
- [ ] Second save within the buffer window extends the previous clip (Merge overlaps).
- [ ] No `.ts` staging files left next to the MP4; no files written while buffering.
- [ ] Save again with `HEVC` codec → MP4 carries `hvc1` tag and plays in QuickTime.
- [ ] Sleep/wake: capture restarts after wake; no crash, no hours-long clip.

## 3. Evidence to capture for a bug report

`Settings → About → Copy diagnostics` now includes:

```
platform: darwin
os: 26.6.2
chip: Apple M4 …
arch: arm64
screen recording: granted
microphone: authorized
videotoolbox: h264_videotoolbox hardware=true com.apple.videotoolbox.videoencoder.ave.avc
```

## 4. Measured footprint (development machine, 2026-11-28)

Measured with the release arm64 `.app`, `--tray` (no webview open), capturing the
main 1440×900 display at 60 fps, HEVC hardware encode, system audio on, mic off:

| Process | RSS | CPU over a 10 s steady-state window |
| --- | --- | --- |
| `Snag` (Go + Wails tray) | ~79 MB | 0.08 s (~0.8% of one core) |
| `SnagCapture` (SCK + VT + AAC) | ~39 MB | 0.17 s (~1.7% of one core) |
| **Total** | **~118 MB** | **~2.5% of one core** |

The <1% target is met by the Go process alone but not by the combined total on
this machine. The remaining cost is SCK's frame delivery and the VideoToolbox
session. Ideas to close the gap: lower `queueDepth` to 3, skip duplicate frames
(SCK already throttles to the display's native rate), and avoid AAC encoding when
`captureSystemAudio` is off. Re-measure on the target hardware before shipping.

There is no Windows measurement on this machine, so the "smaller than Windows"
comparison is **not yet evidenced**; it needs the same `ps`-style sample on a
Windows build under comparable load.
