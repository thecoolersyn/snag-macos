# Snag macOS

> A native macOS port of [Snag](https://github.com/focatdev/snag) by
> [@focatdev](https://github.com/focatdev), released under the MIT license.
> This repository keeps the original Windows build intact and adds an
> Apple Silicon / Intel build using ScreenCaptureKit and VideoToolbox.

<p align="center">
  <img src="docs/banner.jpg" alt="Snag" width="100%">
</p>

<p align="center">
  <a href="../../releases/latest"><b>Download</b></a>
  &nbsp;&nbsp;/&nbsp;&nbsp;
  <a href="#build-it-yourself">Build</a>
  &nbsp;&nbsp;/&nbsp;&nbsp;
  <a href="../../issues/new?template=bug_report.yml">Report a bug</a>
  &nbsp;&nbsp;/&nbsp;&nbsp;
  <a href="https://discord.gg/N9wpJSZUnz">Discord</a>
</p>

<br>

Snag keeps the last minute of your game ready and saves it when you press **F8**. It's made for machines where Medal or ShadowPlay feel heavy: the GPU does the encoding, the buffer sits in RAM, and nothing touches your disk until you actually save something.

Windows uses NVENC/AMF/Quick Sync. The macOS port uses **ScreenCaptureKit + VideoToolbox** with the same RAM ring buffer and the same `ffmpeg -c copy` save path.

| | |
|---|---|
| **Hardware-accelerated encoding** | NVENC/AMF/Quick Sync (Windows) or VideoToolbox (macOS) does the video encode; on macOS a 1440×900@60 HEVC capture measured ~12% of one core across the app and capture helper before recent sampling/mux optimizations (see `docs/MACOS_MANUAL_TEST.md`) |
| **0 MB written** | while you play, until you press save |
| **Local** | no account, no cloud, no telemetry |

<br>

<img src="docs/editor.jpg" alt="Clip editor" width="100%">

## What it does

**Capture.** Fullscreen games included, through Desktop Duplication straight into the GPU encoder. Game audio, mic and Discord can each get their own track, so you can mute your friends later and keep the game sound. Snag can also wait until a game is open before it starts.

**Edit.** Trim, cut out the boring middle, merge clips, speed up, crop to 9:16 for Shorts, add motion blur, or squeeze a clip under Discord's free 20 MB limit. Plain trims don't re-encode, so they take about a second.

**Share.** Every save can land on your clipboard as a file, ready for Ctrl+V in Discord. Uploads go to catbox.moe or any ShareX custom uploader (`.sxcu`), and the link is copied for you.

**Stay small.** Old clips can be re-encoded to AV1, which usually halves them. Saving twice in a row extends one clip instead of making two that overlap. A mic track that stayed silent is dropped, and a storage limit clears the oldest clips first, never favourites.

<p align="center">
  <img src="docs/popup.png" alt="Save popup" width="92%">
</p>

The popup is a plain native window, not something injected into the game, and it's hidden from capture so it never ends up in a clip.

<img src="docs/library.jpg" alt="Library" width="100%">

## Hotkeys

| | |
|---|---|
| <kbd>F8</kbd> | save the last minute |
| <kbd>Shift</kbd> <kbd>F8</kbd> | save the last 15 seconds |
| <kbd>Ctrl</kbd> <kbd>F8</kbd> | screenshot |
| <kbd>Alt</kbd> <kbd>F8</kbd> | bookmark the moment |
| <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>F8</kbd> | start or stop capturing |

All of them can be changed. Press <kbd>?</kbd> in the app for the editor keys.

## What goes online

Only these, and each one can be turned off or just left unused:

- **FFmpeg**, from [BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds), when you click Download
- **Updates**, a check against this repo's releases a few times a day
- **Uploads**, when you upload a clip or turn on uploading new ones
- **AI titles and voice search**, sent straight to the provider whose key you added
- **Voice trigger models (Windows only)**, downloaded from [sherpa-onnx releases](https://github.com/k2-fsa/sherpa-onnx/releases) when you enable "Start capturing when I say the phrase"


## macOS

Requires **macOS 13 (Ventura) or newer**, Apple Silicon or Intel. Universal2 `.app` builds are published as `Snag-<version>-universal.dmg` with a `checksums.txt`.

Install by opening the DMG and dragging Snag to Applications. Local builds are **ad-hoc signed**, so Gatekeeper will say the app cannot be verified: right-click the app and choose **Open**, then **Open** again in the dialog. Notarized Developer ID builds are a packaging step away; see `build/darwin/`.

### Permission keeps getting reset on every rebuild

Ad-hoc signing gives each build a different code identity, so macOS treats it
as a new app and asks for Screen Recording again. Sign with a **stable**
identity instead. Create a self-signed Code Signing certificate once in
Keychain Access (Certificate Assistant → Create a Certificate → name it
`Snag Dev`, type `Code Signing`, trust `Always Trust`), or run
`./scripts/make-signing-cert.sh` to create and import one locally (review the
keychain trust change first), then build with:

```
SIGN_IDENTITY="Snag Dev" ./build.sh
```

Every later build signed with that same certificate keeps the permission you
already granted. For distribution, use a Developer ID certificate and run
`xcrun notarytool submit` on the dmg before stapling it.

After you click **Allow Screen Recording**, Snag watches the TCC state and
restarts itself automatically — no manual quit/reopen needed.

On first launch:

1. Grant **Screen Recording** when asked (System Settings → Privacy & Security → Screen Recording), then relaunch Snag. SCK audio capture needs this too.
2. Grant **Microphone** only if you enable the mic track.
3. H.264 is the default on Intel; HEVC on Apple Silicon. Both use hardware VideoToolbox encoders only — Snag never uses libx264/libx265 for live capture.

On macOS you can pick **Capture target → Whole display** or a specific app window in Settings → Video; SCK composites the window on the GPU. Save feedback uses a borderless, non-activating `NSPanel` with `sharingType = .none`, so it never covers a game or appears in the clip.

macOS defaults: clips in `~/Movies/Snag`, settings in `~/Library/Application Support/Snag`, logs in `~/Library/Logs/Snag`. Hotkeys are <kbd>F8</kbd>, <kbd>Shift</kbd><kbd>F8</kbd>, <kbd>⌘</kbd><kbd>F8</kbd> (screenshot), <kbd>⌥</kbd><kbd>F8</kbd> (bookmark) and <kbd>⌘</kbd><kbd>⌥</kbd><kbd>F8</kbd> (start/stop); all remappable. Global hotkeys use Carbon `RegisterEventHotKey`, so no Input Monitoring permission is required.

The replay buffer is bounded by both clip length and an optional RAM cap (Settings → Clips → Memory cap), and the capture helper holds a latency-critical `NSProcessInfo` activity so App Nap cannot throttle a hidden recording. Shrinking uses HEVC via VideoToolbox by default on macOS (Settings → Storage → Shrink format) and never runs while capture is active.

Differences from Windows: one system-audio track (no separate Discord track), no smart game-detection auto-start, no Windows installer UI. FFmpeg is bundled in the app for editing/export; the live capture path needs no FFmpeg process. Voice trigger is disabled until a pinned macOS sherpa-onnx build is available.

## Installing

Get `SnagSetup.exe` from the [latest release](../../releases/latest). It installs for your user only, no admin prompt. The first launch sets up FFmpeg, tests your GPU and shows the hotkeys.

> [!NOTE]
> The builds aren't code signed yet, so SmartScreen will say it protected your PC. Click **More info**, then **Run anyway**. Some antivirus apps are also wary of new unsigned programs that use global hotkeys and screen capture.

Updates install themselves. Snag compares the newest release tag here with its own version, downloads the new `Snag.exe`, checks it against the SHA-256 GitHub publishes for it, and swaps it in on the next launch.

## Build it yourself

You need **Go 1.26+** and **Node.js 22+** (npm). On macOS you also need the Xcode Command Line Tools (`xcode-select --install`) and a Swift compiler.

Windows (cmd or PowerShell):

```
build.bat             bin\Snag.exe + bin\SnagSetup.exe   (release)
build.bat debug       bin\Snag-debug.exe                 (console + devtools)
```

macOS (zsh):

```
./build.sh            bin/macos/Snag-<version>-universal.dmg
./build.sh --arm64    Apple Silicon only, faster local build
./build.sh --skip-frontend   reuse an already-built frontend
./build.sh --no-ffmpeg       small dev build using a system FFmpeg
```

Both scripts build the frontend automatically, so `npm run build` in `frontend/` is optional beforehand. `./build.sh` bundles pinned, SHA-256-verified **static** `ffmpeg`/`ffprobe` (eugeneware/ffmpeg-static b6.1.1, universal2; they link only system frameworks) plus their license into the app. Use `FFMPEG_BIN`/`FFPROBE_BIN` to supply your own static builds. The live capture path does not need FFmpeg at all. macOS builds are ad-hoc signed unless `SIGN_IDENTITY` names a real certificate.

### Automatic builds

[`.github/workflows/auto-build.yml`](.github/workflows/auto-build.yml) runs on every push to `main`, every pull request and on demand (**Actions → auto-build → Run workflow**). The Windows job uploads `snag-windows-exe` (`Snag.exe`, `SnagSetup.exe`, `checksums-windows.txt`); the macOS job uploads `snag-macos-dmg` (the universal `.dmg` and `checksums-macos.txt`). Download them from the **Artifacts** section of the workflow run. These are CI artifacts, not releases.

Local builds don't update themselves. `npm run dev` inside `frontend` opens the UI in a browser with fake data (`?mock`). Tests: `go test ./...` and `npm run build` in `frontend/`.

<details>
<summary><b>Releasing</b></summary>

<br>

Push a tag and `release.yml` / `macos.yml` build the Windows exes and macOS dmg, write checksums and publish the release:

```
git tag v0.2.0
git push origin v0.2.0
```

The release notes are what people see in What's new after updating.

</details>

<details>
<summary><b>How capture works</b></summary>

<br>

1. FFmpeg grabs the screen with `ddagrab`, so frames stay on the GPU, and encodes them with NVENC, AMF or Quick Sync.
2. Game audio, mic and Discord are captured through WASAPI in Go and piped into FFmpeg, one track each. Silence is padded so audio stays in sync when nothing is playing.
3. FFmpeg writes MPEG-TS with a keyframe every second. Snag splits it at keyframes and keeps the last N seconds in a ring buffer.
4. Saving copies that buffer into an MP4 without re-encoding.

If the GPU path won't start, Snag falls back to copying frames through system memory, then to GDI. Closing the window destroys the webview, so the tray process idles on very little RAM.

Recording below your screen's resolution scales on the GPU through Windows Graphics Capture on Windows 11. On Windows 10, NVIDIA cards scale with CUDA, which still copies each frame once. Other cards scale on the CPU there.

</details>

<details>
<summary><b>Project layout</b></summary>

<br>

```
main.go, core.go, service.go   app setup, tray, hotkeys, everything the UI calls
updater.go, diagnostics.go     self update from GitHub releases, bug report text
internal/recorder              capture pipeline, fallbacks, saving
internal/tsbuf                 MPEG-TS parser and keyframe ring buffer
internal/wasapi                WASAPI capture through raw COM calls
internal/winapi                Win32: pipes, clipboard, popup, recycle bin, DPAPI
internal/platform              OS abstraction (interfaces + build tags)
internal/helper                SnagCapture helper protocol and utilities
internal/tsmux                 MPEG-TS muxer for VideoToolbox/AAC samples
mac/SnagCapture.swift          SCK capture + VT encode + AAC (macOS)
internal/ffmpeg                find, download and test FFmpeg
internal/jobs                  exports, cuts, merges, shrinking
internal/library               clip index, thumbnails, waveforms, storage limit
internal/mediaserver           local server so the player can seek
internal/upload                catbox and ShareX custom uploaders
internal/ai                    titles and transcripts
installer/                     SnagSetup.exe
frontend/                      React, Tailwind, Radix, Phosphor icons
```

</details>

<details>
<summary><b>Known limits</b></summary>

<br>

- Windows 10/11 and macOS 13+ are supported; Linux is not.
- Snag records a whole display. Proper window capture needs Windows Graphics Capture, which isn't in yet.
- Discord on its own track needs Windows 11. On macOS system audio is a single SCK track.
- The editor plays the first audio track. Track mutes apply to exports.
- Motion blur blends frames, so it's much stronger on 120 or 144 fps recordings.
- Trims without re-encoding snap to the nearest keyframe, about a second.

</details>

## Credits

- **focatdev** — original Snag (Windows), MIT licensed: https://github.com/focatdev/snag
- The macOS port adds ScreenCaptureKit, VideoToolbox, an MPEG-TS bridge, native popup/permission handling and universal2 packaging while preserving the original ring-buffer and `ffmpeg -c copy` save design.

## Bugs

Settings, About, **Copy diagnostics** gives you versions, GPU and driver, encoder results and the last log lines, never your keys. Paste that into a [bug report](../../issues/new?template=bug_report.yml). The full log is in `%LOCALAPPDATA%\Snag\snag.log` (Windows) or `~/Library/Logs/Snag/snag.log` (macOS). Diagnostics also report the chip, VideoToolbox encoder ID/hardware flag and TCC permission states.

<br>

<sub>MIT licensed. FFmpeg is downloaded separately under its own license (and bundled in macOS builds). UI fonts are Instrument Sans and Mona Sans (both SIL OFL, license texts shipped with the app). The game footage in the screenshots is from SuperTuxKart, Red Eclipse, osu!, Luanti and OpenArena, all free and open source.</sub>

<sub>This repository includes code and docs written with AI help, alongside code written by hand. All of it gets reviewed before it ships.</sub>
