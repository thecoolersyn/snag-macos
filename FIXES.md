# Fix ledger

Progress ledger for the `reports.md` bug hunt. One finding = one commit = one push.

| ID | Severity | Status | Commit | Notes |
|---|---|---|---|---|
| LIB-02 | CRITICAL | FIXED | 9e3bb3f | Skip nil/empty-ID entries in `Library.Open`; warn and log the count. Regression: `TestOpenSkipsInvalidEntries` (panicked before fix). |
| B-NET-02 | HIGH | FIXED | b4fffbe | Regex group index now requires n>=0; hostile .sxcu templates cannot panic. Test: TestRegexGroupNegativeIndex. |
| B-FFMPEG-01 | HIGH | FIXED | 16d67dd | Output-side -ss/-to plus -copyinkf in copyArgs; real ffprobe duration test. |
| B-FFMPEG-02 | HIGH | FIXED | 9dd942c | Always trim single non-full kept segments; table-driven args tests + ffprobe duration test. |
| B-MAC-01 | HIGH | FIXED-UNVERIFIED | f67e600 | Async VT status != noErr now emits an error event. Human: force an encoder reset/GPU switch during live capture and confirm the error toast instead of an 8s stall. |
| EDGE-03 | HIGH | FIXED | 1dd32eb | SaveClip samples gamedetect.Current() before Recent(). Test: TestSaveNamesClipAfterFrontmostApp (stub helper). |
| FFMPEG-01 | HIGH | FIXED | 2263849 | Bounded size-fit loop re-stats after each pass and fails clearly if over; lower audio bitrate for tiny targets. Tests: TestNextKbps, TestFitTargetRechecksSize. |
| LIB-01 | HIGH | FIXED | 1d2cb75 | Quarantine unparsable index as library.json.corrupt-<unix>; block writes if quarantine fails. Test: TestOpenCorruptJSONPreservesOriginal. |
| LIB-03 | HIGH | FIXED | 72ae101 | Log and retry failed index writes; dirty flag retained until a successful save. Test: TestPersistWriteFailureRetries. |
| MAC-01 | HIGH | FIXED-UNVERIFIED | 50554c3 | Video frames stamped from SCK/VT sample PTS on a shared monotonic clock; selftest PTS deltas 2999-3001. Human: verify live capture A/V sync with ScreenCaptureKit. |
| MAC-02 | HIGH | FIXED-UNVERIFIED | b298192 | Window target missing now throws instead of full-display fallback. Human: select a window, move it to another Space/minimise it, save a clip and confirm an error rather than a desktop capture. |
| REC-01 | HIGH | FIXED | b6a237d | Header() appended verbatim in Video(); PSI cadence test over frames 1-61. |
| REC-03 | HIGH | FIXED | 5877f05 | Guard 1+ptr in parsePAT/parsePMT; malformed PSI packets are dropped. Test: TestMalformedPSIPointerField. |
| CONC-01 | HIGH | FIXED | c4ece4a | Read r.last under r.mu in both Save implementations. Test: TestSaveLastNoRace (-race, darwin). |
| CONC-04 | HIGH | FIXED-UNVERIFIED | 4a3df70 | AACEncoder uses recursive lock; lastSound guarded. Human: run live capture with mic + system audio for several minutes under TSan and check for audio glitches/crashes. |
| WIN-01 | HIGH | FIXED-UNVERIFIED | 3629992 | Windows Save() metadata reads moved under r.mu; Windows-tagged race test compiles here. Human: run go test -race ./internal/recorder -run TestSaveMetadataNoRaceWindows on Windows and press F8 during capture startup/restart. |
| B-MAC-02 | HIGH | FIXED | 231bbf7 | readErr path kills and reaps the helper via stopHelper. Test: TestStopHelperKillsAndReaps. |
| EDGE-01 | HIGH | FIXED-UNVERIFIED | d2ca2f0 | Platform screenshot boundary; macOS uses screencapture. Human: press Cmd+F8 with Screen Recording granted and confirm a PNG in Movies/Snag/Screenshots. |
| MAC-04 | HIGH | FIXED-UNVERIFIED | f296ac7 | Fresh-instance relaunch flag + awaited 'open -n' shared helper. Human: stage an update and click Restart to update on macOS; confirm one instance remains. |
| B-PERF-01 | HIGH | FIXED-UNVERIFIED | 04604c5 | README CPU claim corrected; hot spots fixed with recorded before/after benches. Human: re-measure instantaneous CPU of app+helper during a 1440x900@60 HEVC capture with webview open/closed and update docs table. |
| B-EDGE-02 | HIGH | FIXED-UNVERIFIED | bc7ffd1 | Permission relaunch uses fresh-instance helper and waits before quitting old instance. Human: deny Screen Recording, grant it in System Settings, click Allow Screen Recording, confirm the menu-bar icon stays. |
| EDGE-02 | HIGH | FIXED | f449bbf | Smart Mode is Windows-only in backend and UI; previously saved macOS value no longer blocks auto-start. Test: TestSmartModeOnlyActiveOnWindows. |
| BUILD-01 | HIGH | BLOCKED | 86d32d3 | See ledger note: licensing decision, recommended LGPL-only build. |
| B-NET-08 | MEDIUM | FIXED | 33aa6cb | CheckRedirect rejects cross-origin redirects so custom auth headers cannot leak. Test: TestUploadRefusesCrossOriginRedirect. |
| FE-01 | MEDIUM | FIXED | 7feca28 | DEV-gated ?mock in app and installer; mock timer starts lazily. Verified: built production JS no longer contains the mock switch. |
| NET-03 | MEDIUM | FIXED | e363add | FFmpeg download fails closed on missing/invalid checksum. Test: TestDownloadRequiresChecksum (local httptest). |
| NET-04 | MEDIUM | FIXED-UNVERIFIED | 8bff7f5 | AI key now sent to keychain helper on stdin, not argv. Human: save an AI key on macOS, watch ps during the write, then restart Snag and confirm the saved key still works. |
| NET-05 | MEDIUM | FIXED | 9bc2d06 | Imported .sxcu URLs require https and public hosts; loopback/private/link-local rejected. Test: TestParseSXCURejectsUnsafeRequestURL. |
| B-EDGE-11 | MEDIUM | FIXED | d5d51da | Scan skips pruning when clips directory is unreadable. Test: TestScanKeepsClipsOnUnavailableVolume. |
| B-EDGE-12 | MEDIUM | FIXED-UNVERIFIED | 562d2d5 | Trash fallback now exits non-zero with a clear 'permanently deleted' message. Human: delete a clip on a volume where Finder Trash is unavailable and confirm the warning. |
| B-EDGE-13 | MEDIUM | FIXED | 2965c0b | Sweep stale .snag-*.ts at startup; shutdown waits up to 3s for saves. Test: TestSweepStaging. |
| B-FE-09 | MEDIUM | FIXED-UNVERIFIED | 5624a92 | Optimistic settings change is rolled back on backend error. Human: make settings file unwritable, toggle a setting, confirm UI reverts after the error toast. |
| B-FE-10 | MEDIUM | FIXED-UNVERIFIED | 18b5fb8 | Viewer mix reconciled from clip.tracks; setTrack upserts by index. Human: open a clip whose tracks arrive via a late refresh and toggle mute/volume, checking ExportOptions. |
| B-LIB-06 | MEDIUM | FIXED | 18e00ff | Sync temp file before rename and parent dir after (Windows skips dir sync). Test: TestWriteFileAtomicSyncsFileAndDir. |
| BUILD-03 | MEDIUM | FIXED-UNVERIFIED | 6b2f591 | Distinct checksum asset names per platform; updaters accept new + legacy names. Verified YAML/bash/tests here; human: confirm a tagged release contains both files with correct hashes. |
| BUILD-04 | MEDIUM | FIXED-UNVERIFIED | f99b522 | Checksums now contain bare DMG basename. Human: run build.sh on macOS and verify 'shasum -a 256 -c checksums-macos.txt' succeeds in bin/macos. |
| BUILD-05 | MEDIUM | FIXED-UNVERIFIED | b8e640e | macOS release upload waits for release creation with bounded retry. Human: push a tag and confirm both Windows and macOS assets land on one release. |
| EDGE-07 | MEDIUM | FIXED | da5392c | Corrupt settings.json quarantined; writes blocked if quarantine fails. Test: TestOpenQuarantinesCorruptSettings. |
| FE-02 | MEDIUM | FIXED-UNVERIFIED | f8f776c | Backend call failures emit error toast centrally; refreshClips catches. Human: make a backend call fail (e.g. delete a missing clip) and confirm an error toast appears. |
| FE-03 | MEDIUM | FIXED-UNVERIFIED | 06200a5 | Reprobe buttons use try/catch/finally so the spinner always clears. Human: make reprobe fail and confirm the button becomes usable again with an error toast. |
| FFMPEG-06 | MEDIUM | FIXED | e8d88fe | Replace-original stages and verifies export before trashing source. Tests: TestReplaceOriginalStagesBeforeTrashing, TestReplaceOriginalFailureKeepsSource. |
| LIB-04 | MEDIUM | FIXED | ed94f2c | Add Library.Close to stop timers and persist synchronously; Core.shutdown calls it. Test: TestCloseFlushesPendingDebounce. |
| LIB-05 | MEDIUM | FIXED | bc5ecd7 | DeleteFolder now saves first, then applies deletion and clears assignments. Test: TestDeleteFolderSaveFailureKeepsAssignments. |
| LIB-06 | MEDIUM | FIXED | ebf6ad9 | Thumb/Sprite flags require a non-empty output file. Test: TestOutputProducedRequiresFile. |
| MAC-07 | MEDIUM | FIXED-UNVERIFIED | a2ee358 | Mic frames are resampled to 48 kHz mono or dropped with an error. Human: use a microphone whose native rate is not 48 kHz, capture with mic on, and verify the track is in tune and in sync. |
| NET-01 | MEDIUM | FIXED | 25e6c3f | Semver-aware newerVersion: strip build metadata, compare pre-release identifiers. Test: TestNewerVersionSemver. |
| REC-02 | MEDIUM | FIXED | 0311408 | Increment audioN before the header branch; PSI every 30 audio frames. Test: TestAudioPSICadence. |
| REC-04 | MEDIUM | FIXED | 2d3e777 | DropSilentMic handles never-loud mic (timestamp 0). Test: TestDropSilentMic. |
| REC-05 | MEDIUM | FIXED-UNVERIFIED | 6dedf60 | Separate game/mic silence activity flags and per-source padding. Human: capture with only game audio loud (mic quiet) and confirm the mic track still stays aligned; measure padded audio per second. |
| WIN-02 | MEDIUM | FIXED-UNVERIFIED | f1eb376 | Use effective monitor index after MonitorAt fallback. Windows test compiles here; human: unplug/reorder monitors on Windows and confirm ddagrab captures the selected display. |
| WIN-07 | MEDIUM | FIXED-UNVERIFIED | b6b3a00 | Fullscreen detection requires no WS_CAPTION, not just monitor-covering bounds. Windows test compiles here; human: maximize a browser on Windows and confirm Smart Mode does not start. |
| WIN-08 | MEDIUM | FIXED-UNVERIFIED | 7a14e79 | Restart counter resets only after 30s healthy capture; nil-safe failure message. Windows test compiles here; human: force repeated immediate GPU-pipeline failures on Windows and confirm the recorder reaches Failed. |
| B-LIB-07 | MEDIUM | FIXED | 96f5648 | Unique CreateTemp names + package-wide write mutex + serialized Library.persist. Tests: TestWriteFileAtomicIgnoresStaleTemp, TestWriteFileAtomicConcurrent. |
| B-LIB-09 | MEDIUM | FIXED | defecc6 | Budget pruning skips while jobs are busy via Library.SetBusy. Test: TestPruneSkippedWhileBusy. |
| B-MAC-10 | MEDIUM | FIXED | 03e27c2 | Stop sets Idle and bumps generation so immediate Start is not swallowed. Test: TestStopAllowsImmediateStart. |
| CONC-03 | MEDIUM | FIXED-UNVERIFIED | b0c7b95 | Voice capture uses a cancelable child context so resampler failure cannot leak the WASAPI thread. Human: on Windows, force resampler failure and confirm no orphan capture thread remains. |
| CONC-05 | MEDIUM | FIXED | 64c8cdc | Task goroutines bounded to 8; job list trims never drop running work. Tests: TestSubmitTaskBoundedConcurrency, TestTrimKeepsRunningJobs. |
| CONC-06 | MEDIUM | FIXED-UNVERIFIED | b504bc7 | applySettings serialized by Core.applyMu. Human: change several settings rapidly and confirm no overlapping restarts/probes or duplicate hotkeys. |
| CONC-07 | MEDIUM | FIXED-UNVERIFIED | 3b58074 | Audio pipe cleanup drains Accept goroutines and avoids starting capture after cancellation. Human: repeatedly start/stop capture on Windows during device startup and check for hangs or orphan WASAPI threads. |
| WIN-06 | MEDIUM | FIXED-UNVERIFIED | a1ee596 | Async WAV buffers rotate through 8 mutex-protected slots. Human: trigger rapid overlapping save sounds on Windows and confirm no corruption or crash. |
| B-MAC-06 | MEDIUM | FIXED | 2e7c8b9 | Fire-and-forget macOS helper processes are reaped via StartDetached. Test: TestStartDetachedReapsChild. |
| EDGE-09 | MEDIUM | FIXED | a40f0b2 | Display watcher detects label changes, not just resolution. Test: TestDisplayChanged. |
| EDGE-10 | MEDIUM | FIXED-UNVERIFIED | 1b35b55 | macOS restart budget resets after a 30s healthy session. Human: on macOS, let a capture run >30s then force four startup failures and confirm it retries instead of staying Failed. |
| FFMPEG-02 | MEDIUM | FIXED | 570be19 | VT encoders added to Candidates; macOS bypasses availability gate for VT hevc shrink. Test: TestVideoToolboxShrinkReachable. |
| MAC-03 | MEDIUM | FIXED-UNVERIFIED | 66eb19a | Unexpected SCK stream stop now emits error and exits for fast restart. Human: disrupt ScreenCaptureKit during capture (display sleep/wake) and confirm recovery without an 8s stall. |
| WIN-03 | MEDIUM | SKIPPED | d3bd87a | See ledger: needs Windows COM device notifications, untestable here. |
| WIN-04 | MEDIUM | FIXED-UNVERIFIED | 09d8f01 | Toast scale uses per-monitor DPI from GetDpiForMonitor. Windows test compiles here; human: on a mixed-DPI Windows setup, show toasts on each monitor and confirm consistent sizing. |
| WIN-05 | MEDIUM | FIXED-UNVERIFIED | 4479ac9 | Display affinity success tracked and exposed to UI. Human: on Windows, force SetWindowDisplayAffinity to fail and confirm the UI stops claiming exclusion. |
| WIN-09 | MEDIUM | FIXED-UNVERIFIED | 8095f9c | RunAfterExit uses a temporary batch file to preserve quoting. Windows test compiles here; human: run an uninstall/relaunch with spaces in Program Files and confirm the cleanup command executes. |
| WIN-10 | MEDIUM | FIXED-UNVERIFIED | a9ad596 | Uninstall removes Snag.exe.old/.new and ignores them when deciding whether to delete app dir. Windows test compiles here; human: self-update then uninstall on Windows and confirm no Snag files remain. |
| EDGE-11 | MEDIUM | FIXED | 0544d23 | Disk segment writes queued off mutex; Feed/Snapshot/FlushDisk synchronize. Tests: ring + disk suite under -race. |
| EDGE-04 | MEDIUM | FIXED-UNVERIFIED | a2618df | Onboarding checks microphone === granted; mock updated. Human: on macOS with mic permission granted, confirm the optional mic card is hidden. |
| EDGE-05 | MEDIUM | FIXED-UNVERIFIED | c904c92 | Onboarding offers Skip when FFmpeg is not ready on macOS. Human: launch a build without bundled FFmpeg and confirm onboarding can be completed. |
| EDGE-06 | MEDIUM | FIXED | 8fc6663 | macOS encoder list never falls back to generic ffmpeg encoders. Test: TestEncoderListForProbe. |
| EDGE-14 | MEDIUM | FIXED-UNVERIFIED | 52ffa78 | Hotkey registration deferred until Wails event loop is running. Human: bind a conflicting system hotkey, launch Snag, and confirm the conflict is reported. |
| FE-04 | MEDIUM | FIXED-UNVERIFIED | 937b5c0 | Viewer shortcuts skip focused interactive controls so Space/Enter work natively. Human: Tab to a button in the viewer and press Space; confirm the button activates instead of toggling playback. |
| FE-05 | MEDIUM | FIXED-UNVERIFIED | 69477b8 | Viewer shortcuts ignored while a dialog is open. Human: open a viewer dialog, press Escape, confirm only the dialog closes and the viewer stays open. |
| FE-08 | MEDIUM | FIXED-UNVERIFIED | 0f10623 | Context-menu trash action now confirms and toasts success. Human: use Move to Trash on a clip card and confirm cancel/success/failure paths. |
| BUILD-02 | MEDIUM | BLOCKED | 7d09a7f | See ledger: tied to BUILD-01 licensing/vendor decision. |
| BUILD-06 | MEDIUM | FIXED-UNVERIFIED | e9281b0 | Info.plist versions stamped from SNAG_VERSION via plutil. Human: build with SNAG_VERSION=vX.Y.Z and check Info.plist and About show X.Y.Z. |
| BUILD-07 | MEDIUM | BLOCKED | 9fa67b1 | See ledger: needs Developer ID/notary credentials. |
| BUILD-08 | MEDIUM | FIXED-UNVERIFIED | c03a76d | Installer build rejects missing/tiny Snag.exe payload. Human: on Windows, run build.bat with a 0-byte placeholder and confirm it fails before embedding. |
| BUILD-12 | MEDIUM | BLOCKED | 10b34ed | See ledger: needs protected GitHub environment/reviewers. |
| B-NET-10 | LOW | FIXED-UNVERIFIED | 1ef60b2 | Update download/mount/stage paths made unique. Human: stage an update on Windows and macOS and confirm the swap and restart still work. |
| BUILD-10 | LOW | FIXED | 3e73b8b | All workflow actions pinned to commit SHAs with version comments. Verified YAML parse and no mutable @vN tags. |
| BUILD-11 | LOW | FIXED-UNVERIFIED | 2777e84 | macOS PR runs use read-only token; release job has scoped write permission. Human: open a PR and confirm the macOS workflow token has no write scope. |
| BUILD-14 | LOW | FIXED-UNVERIFIED | 9b460a4 | Signing helper hardened; no trusted root installed. Human: run it on a Mac with SNAG_SIGN_PASS set and confirm keychain import works without a hardcoded CA. |
| LIB-07 | LOW | FIXED | 32f28f0 | Media server rejects foreign Host/Origin and drops wildcard CORS. Test: TestOriginAllowed. |
| NET-06 | LOW | FIXED | 1289a81 | Diagnostics redact bundle path to ~/... or basename. Test: TestRedactPath. |
| B-LIB-08 | LOW | FIXED | 857d88f | dropFiles globs all waveform caches, not just tracks 0-3. Test: TestDropFilesRemovesAllWaveformCaches. |
| B-REC-06 | LOW | FIXED | 2493ff7 | Feed slides past false sync bytes instead of discarding 188 bytes. Test: TestFeedRecoversFromFalseSyncByte. |
| EDGE-08 | LOW | FIXED | 079ea69 | Settings store merges unknown raw JSON keys on save. Test: TestSetPreservesUnknownSettings. |
| FE-06 | LOW | FIXED-UNVERIFIED | 910f5c0 | Viewer merges overlapping cuts before estimating kept duration. Human: add two overlapping cuts and verify the estimate matches the exported duration. |
| FE-07 | LOW | FIXED-UNVERIFIED | ff52f0e | Any cut now marks export as re-encoded in UI, matching backend canCopy. Human: add a cut outside the trim and confirm the UI no longer promises instant original quality. |
| FFMPEG-03 | LOW | FIXED | 973eb07 | Merge names use the shared safeJobName sanitizer. Test: TestSafeJobName. |
| FFMPEG-05 | LOW | FIXED | ec2a855 | Extraction/move .part temps cleaned up via defer. Test: TestExtractLeavesNoPartFiles. |
| FFMPEG-07 | LOW | FIXED | f4fd111 | Discarded shrinks no longer set Shrunk flag. Test: TestShrinkWorthKeeping. |
| NET-02 | LOW | FIXED | 24a3a95 | Check NewRequestWithContext errors at all 8 call sites (updaters, fetchSum, ffmpeg download). Tests: TestFetchSumBadURL, TestFetchChecksumBadURL. |
| CONC-08 | LOW | FIXED-UNVERIFIED | d06f53f | cmd.Wait now waits for stdout feed to finish. Human: run a live macOS capture and save immediately after stopping; confirm the end of the clip is present. |
| EDGE-15 | LOW | SKIPPED | 49a91e0 | See ledger: needs pre-Wails cross-platform instance lock. |
| FFMPEG-04 | LOW | FIXED | 80c6948 | Stale preview files purged at manager startup. Test: TestPurgePreviews. |
| B-EDGE-15 | LOW | FIXED | 159ce25 | SafeName prefixes Windows reserved device names. Test: TestSafeNameReservedWindowsDevices. |
| B-MAC-05 | LOW | FIXED | 640e3d1 | Capture uses unchecked continuation so no runtime warning is emitted. Verified swiftc + selftest. |
| FE-09 | LOW | FIXED | 207c6a5 | Platform-specific UI labels corrected. Verified tsc/build; human: check labels on both Windows and macOS. |
| MAC-06 | LOW | FIXED-UNVERIFIED | 85650de | App Nap assertion starts only after successful stream start. Human: force capture startup to fail on macOS and confirm no lingering latency-critical assertion (ps/pmset -g assertions). |
| WIN-11 | LOW | SKIPPED | 25854aa | See ledger: needs Windows COM validation. |
| PERF-01 | LOW | FIXED | c8390d4 | macOS self-usage from getrusage instead of ps fork. Bench: 4.10ms/46.7KB/94 allocs -> 559ns/0B/0 allocs; 1 fork/s eliminated. Tests: TestProcessUsageSelf, BenchmarkProcessUsage. |
| PERF-02 | LOW | FIXED | c5ea47d | Muxer caches PAT/PMT and reuses PES/output buffers; packets written in place. Bench: 65.3KB/3 allocs/15.3us -> 0B/0 allocs/4.46us. Test: BenchmarkMuxVideoFrame. |
| PERF-03 | LOW | FIXED-UNVERIFIED | a7252f4 | WASAPI poll interval 10ms -> 50ms (100 -> 20 wakeups/s). Human: on Windows, verify audio continuity and sync during capture after the change. |
| FFMPEG-08 | LOW | FIXED | 160ae62 | Canceling a queued job emits jobs:changed. Test: TestCancelQueuedJobEmitsChange. |
| B-BUILD-06 | LOW | FIXED | a07c840 | Local macOS builds default updateRepo to empty so self-update is disabled; CI still sets SNAG_REPO. Verified bash -n. |
| BUILD-09 | LOW | FIXED | aadcc06 | Windows build uses npm ci and go mod tidy -diff; verified locally. Human: run build.bat on Windows and confirm no tracked manifest changes. |
| BUILD-13 | LOW | FIXED | 1368066 | macOS strips leading v from SNAG_VERSION, matching Windows. Verified bash -n; human: compare version strings from one tag on both OSes. |
| BUILD-15 | LOW | FIXED-UNVERIFIED | 4efe81c | Font license texts copied into macOS Resources and Windows payload; README corrected. Human: inspect built DMG/installer for both license files. |
| BUILD-16 | LOW | FIXED | d6ce8ce | Plain go build links at macOS 13.0 via cgo LDFLAGS. Verified linker target; SDK-26 objects still warn. |
| BUILD-17 | LOW | FIXED | 122bca0 | Windows CI runs go test ./... (root + installer included). Verified YAML parse; human: confirm the CI job passes on Windows. |
| B-FFMPEG-07 | LOW | FIXED | d3d6cbb | Discord limits defined once in lib/limits.ts and used by UI/mock. Verified tsc/build. |
| WIN-12 | LOW | FIXED-UNVERIFIED | 396d672 | Per-process audio toggle disabled below Windows 11 build 22000. Human: check the setting is disabled on Windows 10 and enabled on Windows 11. |
| PERF-04 | INFO | FIXED | 5ae8d96 | Default BufferMaxMB is 1024; 0 remains explicit unlimited. Test: TestDefaultBufferHasByteCap. |
| B-FE-11 | INFO | N/A | 8fd1a54 | See ledger: pure observation. |
| FE-10 | INFO | FIXED | a9cd16d | Vite 7.1.5 -> 7.3.8 (non-major); npm audit now 0 vulnerabilities. Verified tsc/build. |
| NET-07 | INFO | FIXED | 2eef9fd | README now lists Windows voice-trigger model downloads from sherpa-onnx releases. |
| ADD-01 | HIGH | FIXED | 6601201 | Snapshot jobs under m.mu in SubmitTask/enqueue/List/OnDone; no cancel leaked. Test: TestSubmitSnapshotsRaceFree (-race). |
| ADD-02 | HIGH | FIXED | 79e76fb | Active segment rolls over at budget/maxDur so trim enforces caps. Test: TestActiveSegmentHonorsByteCap. |
| ADD-03 | LOW | FIXED | 6a17ea4 | hostOf uses url.Parse and drops userinfo. Test: TestHostOfDropsUserinfo. |

Statuses: FIXED, FIXED-UNVERIFIED, INVALID, BLOCKED, SKIPPED, N/A (INFO observation), PENDING.

## Final verification summary (2026-11-29)

**125 findings processed.** Counts by status: FIXED 66, FIXED-UNVERIFIED 51, BLOCKED 4, SKIPPED 3, N/A 1.

Final check suite on branch `main` HEAD: `gofmt -l` clean; `go build ./...`, `go vet ./...`, `go test ./...`, `go test -race ./...` all pass; `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...` passes; frontend `npx tsc --noEmit`, `npm run build` pass and `npm audit` reports 0 vulnerabilities; `swiftc -O mac/SnagCapture.swift` compiles and `selftest | scripts/check_selftest_pts.py` reports 60 frames with PTS deltas 2999-3001 ticks. Baseline had the same commands passing.

### BLOCKED - human decisions required
- **BUILD-01** (HIGH): See ledger note: licensing decision, recommended LGPL-only build.
- **BUILD-02** (MEDIUM): See ledger: tied to BUILD-01 licensing/vendor decision.
- **BUILD-07** (MEDIUM): See ledger: needs Developer ID/notary credentials.
- **BUILD-12** (MEDIUM): See ledger: needs protected GitHub environment/reviewers.

### SKIPPED - not changed here
- **WIN-03** (MEDIUM): See ledger: needs Windows COM device notifications, untestable here.
- **EDGE-15** (LOW): See ledger: needs pre-Wails cross-platform instance lock.
- **WIN-11** (LOW): See ledger: needs Windows COM validation.

### N/A
- **B-FE-11** (INFO): See ledger: pure observation.

### FIXED-UNVERIFIED - exact items a human must test
- **B-MAC-01** (HIGH): Async VT status != noErr now emits an error event. Human: force an encoder reset/GPU switch during live capture and confirm the error toast instead of an 8s stall.
- **MAC-01** (HIGH): Video frames stamped from SCK/VT sample PTS on a shared monotonic clock; selftest PTS deltas 2999-3001. Human: verify live capture A/V sync with ScreenCaptureKit.
- **MAC-02** (HIGH): Window target missing now throws instead of full-display fallback. Human: select a window, move it to another Space/minimise it, save a clip and confirm an error rather than a desktop capture.
- **CONC-04** (HIGH): AACEncoder uses recursive lock; lastSound guarded. Human: run live capture with mic + system audio for several minutes under TSan and check for audio glitches/crashes.
- **WIN-01** (HIGH): Windows Save() metadata reads moved under r.mu; Windows-tagged race test compiles here. Human: run go test -race ./internal/recorder -run TestSaveMetadataNoRaceWindows on Windows and press F8 during capture startup/restart.
- **EDGE-01** (HIGH): Platform screenshot boundary; macOS uses screencapture. Human: press Cmd+F8 with Screen Recording granted and confirm a PNG in Movies/Snag/Screenshots.
- **MAC-04** (HIGH): Fresh-instance relaunch flag + awaited 'open -n' shared helper. Human: stage an update and click Restart to update on macOS; confirm one instance remains.
- **B-PERF-01** (HIGH): README CPU claim corrected; hot spots fixed with recorded before/after benches. Human: re-measure instantaneous CPU of app+helper during a 1440x900@60 HEVC capture with webview open/closed and update docs table.
- **B-EDGE-02** (HIGH): Permission relaunch uses fresh-instance helper and waits before quitting old instance. Human: deny Screen Recording, grant it in System Settings, click Allow Screen Recording, confirm the menu-bar icon stays.
- **NET-04** (MEDIUM): AI key now sent to keychain helper on stdin, not argv. Human: save an AI key on macOS, watch ps during the write, then restart Snag and confirm the saved key still works.
- **B-EDGE-12** (MEDIUM): Trash fallback now exits non-zero with a clear 'permanently deleted' message. Human: delete a clip on a volume where Finder Trash is unavailable and confirm the warning.
- **B-FE-09** (MEDIUM): Optimistic settings change is rolled back on backend error. Human: make settings file unwritable, toggle a setting, confirm UI reverts after the error toast.
- **B-FE-10** (MEDIUM): Viewer mix reconciled from clip.tracks; setTrack upserts by index. Human: open a clip whose tracks arrive via a late refresh and toggle mute/volume, checking ExportOptions.
- **BUILD-03** (MEDIUM): Distinct checksum asset names per platform; updaters accept new + legacy names. Verified YAML/bash/tests here; human: confirm a tagged release contains both files with correct hashes.
- **BUILD-04** (MEDIUM): Checksums now contain bare DMG basename. Human: run build.sh on macOS and verify 'shasum -a 256 -c checksums-macos.txt' succeeds in bin/macos.
- **BUILD-05** (MEDIUM): macOS release upload waits for release creation with bounded retry. Human: push a tag and confirm both Windows and macOS assets land on one release.
- **FE-02** (MEDIUM): Backend call failures emit error toast centrally; refreshClips catches. Human: make a backend call fail (e.g. delete a missing clip) and confirm an error toast appears.
- **FE-03** (MEDIUM): Reprobe buttons use try/catch/finally so the spinner always clears. Human: make reprobe fail and confirm the button becomes usable again with an error toast.
- **MAC-07** (MEDIUM): Mic frames are resampled to 48 kHz mono or dropped with an error. Human: use a microphone whose native rate is not 48 kHz, capture with mic on, and verify the track is in tune and in sync.
- **REC-05** (MEDIUM): Separate game/mic silence activity flags and per-source padding. Human: capture with only game audio loud (mic quiet) and confirm the mic track still stays aligned; measure padded audio per second.
- **WIN-02** (MEDIUM): Use effective monitor index after MonitorAt fallback. Windows test compiles here; human: unplug/reorder monitors on Windows and confirm ddagrab captures the selected display.
- **WIN-07** (MEDIUM): Fullscreen detection requires no WS_CAPTION, not just monitor-covering bounds. Windows test compiles here; human: maximize a browser on Windows and confirm Smart Mode does not start.
- **WIN-08** (MEDIUM): Restart counter resets only after 30s healthy capture; nil-safe failure message. Windows test compiles here; human: force repeated immediate GPU-pipeline failures on Windows and confirm the recorder reaches Failed.
- **CONC-03** (MEDIUM): Voice capture uses a cancelable child context so resampler failure cannot leak the WASAPI thread. Human: on Windows, force resampler failure and confirm no orphan capture thread remains.
- **CONC-06** (MEDIUM): applySettings serialized by Core.applyMu. Human: change several settings rapidly and confirm no overlapping restarts/probes or duplicate hotkeys.
- **CONC-07** (MEDIUM): Audio pipe cleanup drains Accept goroutines and avoids starting capture after cancellation. Human: repeatedly start/stop capture on Windows during device startup and check for hangs or orphan WASAPI threads.
- **WIN-06** (MEDIUM): Async WAV buffers rotate through 8 mutex-protected slots. Human: trigger rapid overlapping save sounds on Windows and confirm no corruption or crash.
- **EDGE-10** (MEDIUM): macOS restart budget resets after a 30s healthy session. Human: on macOS, let a capture run >30s then force four startup failures and confirm it retries instead of staying Failed.
- **MAC-03** (MEDIUM): Unexpected SCK stream stop now emits error and exits for fast restart. Human: disrupt ScreenCaptureKit during capture (display sleep/wake) and confirm recovery without an 8s stall.
- **WIN-04** (MEDIUM): Toast scale uses per-monitor DPI from GetDpiForMonitor. Windows test compiles here; human: on a mixed-DPI Windows setup, show toasts on each monitor and confirm consistent sizing.
- **WIN-05** (MEDIUM): Display affinity success tracked and exposed to UI. Human: on Windows, force SetWindowDisplayAffinity to fail and confirm the UI stops claiming exclusion.
- **WIN-09** (MEDIUM): RunAfterExit uses a temporary batch file to preserve quoting. Windows test compiles here; human: run an uninstall/relaunch with spaces in Program Files and confirm the cleanup command executes.
- **WIN-10** (MEDIUM): Uninstall removes Snag.exe.old/.new and ignores them when deciding whether to delete app dir. Windows test compiles here; human: self-update then uninstall on Windows and confirm no Snag files remain.
- **EDGE-04** (MEDIUM): Onboarding checks microphone === granted; mock updated. Human: on macOS with mic permission granted, confirm the optional mic card is hidden.
- **EDGE-05** (MEDIUM): Onboarding offers Skip when FFmpeg is not ready on macOS. Human: launch a build without bundled FFmpeg and confirm onboarding can be completed.
- **EDGE-14** (MEDIUM): Hotkey registration deferred until Wails event loop is running. Human: bind a conflicting system hotkey, launch Snag, and confirm the conflict is reported.
- **FE-04** (MEDIUM): Viewer shortcuts skip focused interactive controls so Space/Enter work natively. Human: Tab to a button in the viewer and press Space; confirm the button activates instead of toggling playback.
- **FE-05** (MEDIUM): Viewer shortcuts ignored while a dialog is open. Human: open a viewer dialog, press Escape, confirm only the dialog closes and the viewer stays open.
- **FE-08** (MEDIUM): Context-menu trash action now confirms and toasts success. Human: use Move to Trash on a clip card and confirm cancel/success/failure paths.
- **BUILD-06** (MEDIUM): Info.plist versions stamped from SNAG_VERSION via plutil. Human: build with SNAG_VERSION=vX.Y.Z and check Info.plist and About show X.Y.Z.
- **BUILD-08** (MEDIUM): Installer build rejects missing/tiny Snag.exe payload. Human: on Windows, run build.bat with a 0-byte placeholder and confirm it fails before embedding.
- **B-NET-10** (LOW): Update download/mount/stage paths made unique. Human: stage an update on Windows and macOS and confirm the swap and restart still work.
- **BUILD-11** (LOW): macOS PR runs use read-only token; release job has scoped write permission. Human: open a PR and confirm the macOS workflow token has no write scope.
- **BUILD-14** (LOW): Signing helper hardened; no trusted root installed. Human: run it on a Mac with SNAG_SIGN_PASS set and confirm keychain import works without a hardcoded CA.
- **FE-06** (LOW): Viewer merges overlapping cuts before estimating kept duration. Human: add two overlapping cuts and verify the estimate matches the exported duration.
- **FE-07** (LOW): Any cut now marks export as re-encoded in UI, matching backend canCopy. Human: add a cut outside the trim and confirm the UI no longer promises instant original quality.
- **CONC-08** (LOW): cmd.Wait now waits for stdout feed to finish. Human: run a live macOS capture and save immediately after stopping; confirm the end of the clip is present.
- **MAC-06** (LOW): App Nap assertion starts only after successful stream start. Human: force capture startup to fail on macOS and confirm no lingering latency-critical assertion (ps/pmset -g assertions).
- **PERF-03** (LOW): WASAPI poll interval 10ms -> 50ms (100 -> 20 wakeups/s). Human: on Windows, verify audio continuity and sync during capture after the change.
- **BUILD-15** (LOW): Font license texts copied into macOS Resources and Windows payload; README corrected. Human: inspect built DMG/installer for both license files.
- **WIN-12** (LOW): Per-process audio toggle disabled below Windows 11 build 22000. Human: check the setting is disabled on Windows 10 and enabled on Windows 11.
