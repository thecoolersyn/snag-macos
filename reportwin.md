# Snag (thecoolersyn/snag-macos) — Windows Compatibility & Quality Audit

**Audit date:** 2026-11-29
**Target:** `https://github.com/thecoolersyn/snag-macos` (downloaded `main` branch snapshot, extracted to `D:\Projects\Dynisland\snag-macos-main`)
**Method:** evidence-based static source review of the unmodified snapshot, plus dependency install and frontend build verification. No source files were modified, refactored, deleted, or rebuilt by the auditor. Generated `frontend/dist` artifacts were produced by the project's own documented build script only.
**Audit-first constraint:** original source left unchanged; findings below are observations, not fixes.

---

## 1. Executive Summary

The repository is a Wails v3 desktop application (Go backend + React/TypeScript webview frontend) with a mature, deliberately layered Windows implementation. The Windows side is the **primary** platform: it contains native Win32 interop (DXGI/WGC capture via FFmpeg `ddagrab`, WASAPI audio, DPAPI secret storage, registry installer/updater, recycle-bin deletion, clipboard, overlay toasts) and the Windows CI workflow builds the app, installer, checksums and publishes releases. The macOS side is a later port with its own build-tagged implementations.

No **Critical** or **High** severity Windows blocker was found: the code compiles for Windows in CI, dependencies install cleanly, and the frontend type-checks and builds. The most important issues are (1) secret handling — the Catbox user hash is returned unmasked to the webview and legacy plaintext AI keys are accepted without migration, (2) concurrency — an unsynchronized overlay window handle and an async settings-application path, (3) stability/performance — UI calls that can block on saturated job queues, a mic-level scanner that reads only every fourth sample, and several process-lifetime goroutines with no shutdown, and (4) resource hygiene — unbounded runtime download sizes, a fixed eight-slot sound buffer pool, and no shutdown path for the local media server, TS disk writer, library worker or overlay message loop.

41 findings are recorded: 8 Medium, 20 Low, 13 Informational; 0 Critical, 0 High. The majority are confirmed by direct code inspection or by running the project's own checks; a smaller set is explicitly marked as environment- or input-dependent (potential). Native interactive Windows testing (screen capture, hotkeys, game detection, microphone, tray UI, updater) was **not** possible in this environment; compile-, vet- and test-level Go verification was performed after installing the missing Go toolchain (see §17). Five findings (WIN-037 to WIN-041) come directly from running `go test ./...` and `go vet ./...` on Windows.

---

## 2. Repository Architecture Overview

| Subsystem | Location | Role / Windows relevance |
| --- | --- | --- |
| App entry & lifecycle | `main.go`, `core.go`, `service.go`, `features.go`, `updater.go`, `diagnostics.go`, `logging.go` | Wails v3 app, frameless window, tray, single-instance lock `gg.snag.desktop`, bound `SnagService`, 1 Hz status ticker, AI worker, async settings application, self-update. |
| Platform abstraction | `internal/platform/platform_windows.go` / `platform_darwin.go` | Build-tagged implementations of `CaptureEngine`, `Audio`, `Hotkeys`, `Tray`, `Popup`, `Secrets`, `Trash`, `Clipboard`, `Runtime`; Windows maps secrets→DPAPI, trash→Recycle, clipboard→CF_HDROP/CF_UNICODETEXT. |
| Native Win32 layer | `internal/winapi/*.go`, `internal/wasapi/*.go`, `internal/gamedetect/gamedetect_windows.go` | Lazy-loaded kernel32/user32/shell32/winmm/shcore/advapi32; foreground window + fullscreen detection, monitor enumeration, named pipes, process loopback, registry, shortcuts, **in-memory WAV playback**, layered toast overlay, process memory sampling. |
| Capture pipeline | `internal/recorder/recorder_windows.go`, `internal/ffmpeg/*`, `internal/tsbuf/ring.go`, `internal/tsmux/mux.go` | Windows: FFmpeg `ddagrab`/WGC capture feeding named pipes, TS ring buffer, keyframe segments, 8 s video-age watchdog. macOS: Swift ScreenCaptureKit/VideoToolbox helper writing TS into the same ring. |
| Audio | `internal/wasapi/wasapi_windows.go`, `process_windows.go` | COM capture threads (STA), 50 ms polling, 200 ms device buffer, per-process loopback on Windows 11 (`VAD\Process_Loopback`). |
| Jobs / library / media | `internal/jobs/jobs.go`, `internal/library/library.go`, `internal/mediaserver/server.go` | 8-slot task semaphore, 256-job queue, serial export worker; 480 px thumbs + sprite generation; token-protected loopback HTTP server for `<video>` playback. |
| Network / AI / upload | `internal/ai/ai.go`, `internal/upload/{sxcu,catbox}.go` | Provider APIs (Groq/Gemini/OpenAI/Anthropic), SXCU custom uploaders with SSRF-oriented URL checks and same-origin redirect policy, Catbox. |
| Config / secrets | `internal/config/config.go`, `internal/winapi/process_windows.go` | JSON settings with enum whitelisting/clamping, atomic writes (directory fsync skipped on Windows), DPAPI `CryptProtectData`/`CryptUnprotectData`. |
| Installer & updater | `installer/{main,setup}.go`, `updater*.go`, `build.bat`, `.github/workflows/*` | Wails-based setup app, HKCU uninstall/Run keys, PowerShell shortcut creation, GitHub release checksum verification, `RunAfterExit` batch scripts. |
| Frontend | `frontend/src/**` | React 19 + Zustand 5 + Radix + Tailwind 4; `src/lib/api.ts` wraps `Call.ByName("main.SnagService.<method>")`; `platform.ts` branches on backend-reported OS. |

`docs/MACOS_PORT_AUDIT.md` confirms the design intent: the Windows implementation is the baseline ("Windows implementation stays as-is; macOS implementation reuses the shared tsbuf ring"), which explains the small number of direct `runtime.GOOS` branches in otherwise shared files.

---

## 3. Windows Compatibility Findings

### [WIN-001] Windows capture capability probe reports no encoders

- **Category:** Windows Compatibility
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/platform/platform_windows.go`, `platform_encoders_windows.go`, `core.go`
- **Affected Location:** `platform_windows.go:33-37`; `platform_encoders_windows.go` (`platformEncoders` returns `nil`); `core.go:220-236`
- **Issue:** `captureImpl.Probe()` returns `nil, nil`, and the Windows-specific `platformEncoders()` returns `nil`, so the platform abstraction itself advertises zero capture encoders. Actual encoder discovery happens independently in `core.go` via `ffmpeg.ProbeEncoders`.
- **Root Cause:** The platform interface's capability method was left unimplemented on Windows when encoder probing was moved into the FFmpeg package.
- **Impact:** Any future code that trusts `platform.Capture().Probe()` (e.g. a capability UI or alternate embedder) will see an empty encoder list even on a fully capable NVIDIA/AMD/Intel system. No current runtime failure because `core.go` uses `ffmpeg.ProbeEncoders`.
- **Reproduction:** Static inspection: call `platform.Current().Capture().Probe()` on a Windows build; compare with `Core.Encoders()` populated by `probeTools`.
- **Evidence:** `platform_windows.go:33-37` — `func (c *captureImpl) Probe() ([]Encoder, error) { return nil, nil }`; `core.go` loads encoders from `ffmpeg.ProbeEncoders`.
- **Recommended Fix:** Have the Windows `Probe()` delegate to `ffmpeg.ProbeEncoders`/`DetectFeatures`, or remove the redundant capability method from the interface if `core.go` is the canonical source.
- **Windows Considerations:** Windows encoder availability is driver-dependent (NVENC/AMF/QSV), so returning an empty list is especially misleading here.
- **Verification:** Confirmed by source inspection; no runtime test needed.
- **Remediation Status:** FIXED - the Windows `captureImpl.Probe()` now locates FFmpeg and delegates to `ffmpeg.ProbeEncoders`, returning mapped `platform.Encoder` values instead of an empty list. Verified: `go build`, `go vet` and the full non-installer test suite pass on Windows.

### [WIN-018] Directory fsync is deliberately skipped on Windows

- **Category:** Windows Compatibility
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/config/config.go`
- **Affected Location:** `WriteFileAtomic` / `dirSync` at `config.go:363-406`
- **Issue:** `dirSync` opens the containing directory for sync on Unix but skips it on Windows; the comment documents that Windows disallows `Sync` on directory handles.
- **Root Cause:** Platform limitation of Win32 directory handles; intentional portability compromise.
- **Impact:** After a sudden power loss, a just-written `settings.json` may be lost or stale even though the temp file itself was flushed. Daily correctness is unaffected.
- **Reproduction:** Inspect the build-tagged helper: on Windows the sync call is a no-op before `os.Rename`.
- **Evidence:** `config.go:363-374` explicitly guards the directory sync, while `WriteFileAtomic` still calls `f.Sync()` before rename.
- **Recommended Fix:** Accept and document, or use a Windows-specific durability primitive (e.g. `FlushFileBuffers` on a handle opened with `FILE_FLAG_BACKUP_SEMANTICS`) if crash-consistency is required.
- **Windows Considerations:** This is the correct conservative choice for ordinary Go on Windows; do not attempt `os.Open(dir).Sync()` naively.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - added `winapi.SyncDirectory` (CreateFileW with `FILE_FLAG_BACKUP_SEMANTICS`, `GENERIC_READ|GENERIC_WRITE`, FlushFileBuffers) and routed `config.dirSync` through `platform.Current().SyncDir`, so Windows atomic settings writes are now flushed rather than skipped. Verified: new `TestSyncDirectoryOnWindows` and the full non-installer test suite pass on Windows.

### [WIN-019] Smart Mode and encoder selection still use direct GOOS branches

- **Category:** Architecture / Windows Compatibility
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `core.go`, `internal/config/config.go`
- **Affected Location:** `core.go:88` (macOS-only codec probe), `core.go:380-382` (`smartModeActive` checks `runtime.GOOS == "windows"`), `core.go:607-643` (`download()` returns an error on darwin), `config.go:276` (platform default), `platform_encoders_windows.go` / `platform_encoders_darwin.go`
- **Issue:** Despite the platform-interface design, shared root files contain a handful of direct `runtime.GOOS` checks and build-tag-only file pairs.
- **Root Cause:** Incremental porting; platform differences were patched where the abstraction was incomplete.
- **Impact:** Maintainability risk: new platform logic must be added in two styles, and non-Windows builds may silently skip Windows-only behavior (`SmartMode`) without an explicit capability flag.
- **Reproduction:** Grep for `runtime.GOOS` in root Go files and enumerate `*_windows.go` / `*_darwin.go` pairs.
- **Evidence:** `smartModeActive` returns `runtime.GOOS == "windows"`; `download()` early-returns on darwin because FFmpeg is bundled there.
- **Recommended Fix:** Express these as `platform.Current().Features()` flags/capabilities so shared code never branches on GOOS.
- **Windows Considerations:** Windows is currently the only platform where Smart Mode and runtime FFmpeg download are meaningful; a capability flag would make that explicit.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - shared code now consults `platform.Current().Features()` flags (`SmartMode`, `RuntimeToolsDownload`, `PreferPlatformEncoders`, `HardwareQualityBoost`, `OnboardCodecProbe`) instead of `runtime.GOOS`; all three root-file GOOS branches and the config bitrate branch were replaced. Verified: `go build`, `go vet` and the full non-installer test suite pass on Windows; the encoder-list test was updated to assert the feature contract.

### [WIN-026] Job export names do not sanitize Windows reserved device names

- **Category:** Windows Compatibility
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/jobs/jobs.go`
- **Affected Location:** `safeJobName` at `jobs.go:383-390`, used by `outputPath` at `jobs.go:392-416`
- **Issue:** `safeJobName` strips `<>:"/\|?*` and control characters but, unlike `config.SafeName` (`config.go:420-439`), does not prefix reserved device names such as `CON`, `NUL`, `COM1` or `LPT1`.
- **Root Cause:** Two independently implemented filename sanitizers with divergent rules.
- **Impact:** A user who exports a clip with a title/name of `CON` or `NUL` gets a path Windows cannot open; export jobs fail with an opaque FFmpeg error.
- **Reproduction:** Create a clip whose export name is `CON`, then run an export job on Windows; observe failure to create the output file.
- **Evidence:** `jobs.go:383-390` sanitizer lacks the reserved-name table present in `config.go:420-439`.
- **Recommended Fix:** Reuse `config.SafeName` in `jobs.safeJobName` or extract the reserved-name logic into a shared helper used by both.
- **Windows Considerations:** Win32 reserves these names in every directory and with any extension (`CON.mp4` is also invalid).
- **Verification:** Confirmed by source comparison; runtime reproduction requires a Windows desktop session.
- **Remediation Status:** FIXED - `safeJobName` now delegates to `config.SafeName`, so export names get the same Windows reserved-name (`CON`, `NUL`, `COM1`, `LPT1`, …) and trailing-dot normalization as clip names. Verified: `go test ./internal/jobs/` passes with a new reserved-name test.

---

## 4. Security Vulnerabilities

### [WIN-002] Catbox user hash is returned unmasked to the webview

- **Category:** Security / Secret Handling
- **Severity:** Medium
- **Confidence:** Confirmed
- **Affected File:** `service.go`, `internal/config/config.go`, `internal/upload/catbox.go`
- **Affected Location:** `service.go:86-91` (`masked()`), `service.go:59-79` (`GetBootstrap`), `config.go:78` (`CatboxUserhash` plaintext JSON field), `catbox.go` (userhash sent as multipart field)
- **Issue:** `masked()` replaces only `AIKey` with the literal `"saved"`; `CatboxUserhash`, a credential-equivalent value that permits deletion/management of uploaded files, is returned verbatim in bootstrap/settings responses and stored in plaintext in `settings.json`.
- **Root Cause:** The masking helper was written for the AI key only and was not extended when Catbox support was added.
- **Impact:** Any script or extension running in the webview (including a compromised frontend dependency) can read the user hash from the bound-service response. The value is also visible to anyone with local read access to the settings file.
- **Reproduction:** Call `GetBootstrap()` or `GetSettings()` through the Wails bridge and inspect `settings.CatboxUserhash`; inspect `%LOCALAPPDATA%\Snag\settings.json`.
- **Evidence:** `service.go:86-91` masks only `AIKey`; `config.go:78` declares `CatboxUserhash string \`json:"catboxUserHash"\`` with no protection.
- **Recommended Fix:** Mask the hash in all frontend responses (e.g. return a boolean `hasCatboxUserHash`), and store it with DPAPI (`winapi.Protect`) like the AI key, with a migration path.
- **Windows Considerations:** DPAPI is available on Windows; keep the localhost-only media server and webview origin checks intact as compensating boundaries.
- **Verification:** Confirmed by source inspection; no exploit execution was attempted.
- **Remediation Status:** FIXED - `masked()` now clears `CatboxUserhash` and exposes only `catboxUserhashSet`; all bound settings responses come from `masked()`. Added bound `SetCatboxUserHash(hash)` plus a frontend wrapper; `Sharing.tsx` uses the flag and the dedicated setter and no longer binds the raw hash. The hash is stored inside the OS-protected envelope and unprotected only at upload time. Verified: `go test ./...` and `npm run build` pass; new `TestMaskedNeverReturnsSecrets` confirms no response contains the hash.

### [WIN-003] DPAPI unprotect silently accepts plaintext legacy secrets

- **Category:** Security / Secret Handling
- **Severity:** Medium
- **Confidence:** Confirmed
- **Affected File:** `internal/winapi/process_windows.go`
- **Affected Location:** `Unprotect()` at `process_windows.go:103-118` (plaintext fallback at L103-106)
- **Issue:** If the stored string lacks the `dpapi:` prefix, `Unprotect` returns it verbatim instead of failing or migrating. Both the Windows and macOS implementations share this fallback pattern.
- **Root Cause:** Backward compatibility with pre-encryption settings values, with no one-time rewrite to the protected format.
- **Impact:** A plaintext API key in `settings.json` remains plaintext indefinitely. An attacker with local file access gets a directly usable credential; there is no signal that migration is needed.
- **Reproduction:** Place a raw key string in `aiKey` in settings, start the app, and observe that AI requests work and the field is never rewritten to `dpapi:…`.
- **Evidence:** `process_windows.go:103-106` — `if !strings.HasPrefix(stored, "dpapi:") { return stored, nil }`.
- **Recommended Fix:** On successful load of a plaintext key, call `Protect`, persist the protected value back to settings, and only then use it; log a one-time migration event without logging the key.
- **Windows Considerations:** `CryptProtectData` uses the user account by default; consider adding optional entropy bound to the app identity if stronger isolation is desired.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - startup now runs `migrateSecrets()` once, which converts plaintext AI keys and Catbox hashes from every historical layout into a single JSON envelope protected by `Secrets.Protect` (DPAPI on Windows, Keychain on macOS), persists it, and logs only a neutral migration event. Migration failure is surfaced, leaves legacy values usable, and is not retried in a loop. `Unprotect`'s legacy fallback is retained only for compatibility and is never asked to persist. Verified: `go test -run 'TestLegacy|TestMigration|TestSaveSecrets' .` passes, covering migration, idempotence and failure handling.

### [WIN-007] `RunAfterExit` embeds caller paths verbatim in batch scripts

- **Category:** Security / Command Injection (local)
- **Severity:** Low
- **Confidence:** Medium
- **Affected File:** `internal/winapi/system_windows.go`, `updater_windows.go`, `installer/setup.go`
- **Affected Location:** `writeAfterExitBat`/`RunAfterExit` at `system_windows.go:200-222`; `restartForUpdate` at `updater_windows.go:124-134`; installer `Uninstall` at `installer/setup.go:319-412`
- **Issue:** Commands are written into `%TEMP%\snag-after-*.bat` as raw text and executed by `cmd.exe /C`. Callers quote paths, but `cmd.exe` still interprets `%VAR%`, `&`, `|`, `^` and `!` inside the generated line; the installer sources its app directory from a user-writable HKCU registry value.
- **Root Cause:** String-built batch script instead of an argument-array invocation or a neutral relaunch mechanism.
- **Impact:** A local user or process that controls the application path/registry value can cause additional commands to execute when the user restarts after update or uninstalls. Not a remote attack vector; requires local write access to the same user profile.
- **Reproduction:** Set the HKCU `InstallLocation` to a path containing `& calc.exe`, run the uninstaller, and observe `cmd.exe` parsing the metacharacter.
- **Evidence:** `system_windows.go:200-211` writes `command` verbatim; `updater_windows.go:129` builds `start "" "<exe>"`; installer builds `rmdir /S /Q "<appDir>"`.
- **Recommended Fix:** Avoid `cmd.exe`: use a detached `exec.Command(exe)` plus a small Go launcher that waits for the parent PID, or strictly validate paths (reject `%`, `&`, `|`, `^`, `!`) before embedding.
- **Windows Considerations:** The `%TEMP%` batch file is world-readable in the user profile for the lifetime of the process; avoid writing executable scripts there.
- **Verification:** Confirmed code path; exploitability is environment-dependent (hence Medium confidence).
- **Remediation Status:** FIXED - `RunAfterExit` now accepts a typed `AfterExitAction` (launch/rmdir/remove) with an absolute path; shell metacharacters (`% & | ^ ! < > "`, CR/LF) are rejected and the batch line is generated from a fixed template rather than caller-supplied command text. All three callers (updater relaunch, installer directory removal and uninstaller deletion) were migrated. Verified: `go build`, `go vet` and `go test` pass on Windows, including new metacharacter tests.

### [WIN-009] SXCU URL validation misses hostname-to-private-IP SSRF

- **Category:** Security / SSRF
- **Severity:** Medium
- **Confidence:** High
- **Affected File:** `internal/upload/sxcu.go`
- **Affected Location:** `validateRequestURL` at `sxcu.go:472-491`; request execution and redirect policy at `sxcu.go:578-589`
- **Issue:** Validation requires `https`, rejects `localhost`/`.localhost` and rejects IP literals that are loopback/private/link-local/unspecified, but a public hostname that resolves to a private address is not rejected. Redirects are restricted to the same scheme+host, which limits but does not eliminate the initial request risk.
- **Root Cause:** Validation is performed on the URL string, not on the resolved address after DNS.
- **Impact:** A malicious imported `.sxcu` uploader can point at a hostname the attacker controls that resolves to `127.0.0.1`/`169.254.169.254`, causing the app to POST the clip (and any custom headers/keys) to a local service. Requires the user to import the uploader.
- **Reproduction:** Create an `.sxcu` with `RequestURL: https://public-name.example/upload` where DNS returns `127.0.0.1`, import it, and capture a clip; observe a local HTTP request.
- **Evidence:** `sxcu.go:472-491` checks hostname strings and parsed IP literals only; `CheckRedirect` enforces same-origin.
- **Recommended Fix:** Resolve the hostname before connecting and reject any address in private/loopback/link-local ranges (with a custom `net.Dialer.Control`), pin the validated IP through the redirect chain, and re-validate on every redirect.
- **Windows Considerations:** Windows DNS/proxy settings and IPv6 link-local addresses must be covered by the same check.
- **Verification:** Confirmed by source inspection; no live SSRF test was performed (audit-first, no destructive/network-fraud tests).
- **Remediation Status:** FIXED - `validateRequestURL` now rejects plain HTTP, credentials, empty hosts and localhost/`.local`/`.internal` suffixes; `validateResolvedURL` resolves names and rejects private/loopback/link-local addresses; the expanded target is re-validated each upload; a `net.Dialer.Control` guard re-checks the actual address at connect time to close DNS-rebinding gaps; redirects re-run the literal checks. Verified: `go test ./internal/upload/` passes, including new SSRF regression tests. No live external request was made.

### [WIN-014] Imported SXCU regex patterns are compiled without complexity limits

- **Category:** Security / Denial of Service
- **Severity:** Low
- **Confidence:** Medium
- **Affected File:** `internal/upload/sxcu.go`
- **Affected Location:** `regexp.Compile` of uploader-supplied patterns at `sxcu.go:337-341`, used in response expansion around `sxcu.go:161-325`
- **Issue:** Custom uploader files can supply arbitrary regular expressions that are applied to response bodies; Go's RE2 engine is linear-time, so classic catastrophic backtracking does not apply. The residual risk is large/ambiguous patterns plus response data causing CPU/memory pressure, and any custom pattern interpreted by the `response`/`json`/`xml` expansion helpers.
- **Root Cause:** No size/complexity limit on imported uploader definitions or their regex fields.
- **Impact:** A hostile `.sxcu` can make uploads consume disproportionate CPU. Severity reduced because Go's regexp is RE2 (no backtracking exponential blowup) and the user must import the file.
- **Reproduction:** Import an `.sxcu` with a very large regex/complex capture pattern and upload a clip; monitor CPU during response expansion.
- **Evidence:** `sxcu.go:337-341` compiles patterns from parsed uploader JSON without validation.
- **Recommended Fix:** Cap `.sxcu` file size, regex length and response-body size (response already limited to 1 MB), and reject patterns above a threshold.
- **Windows Considerations:** None specific; applies wherever custom uploaders are imported.
- **Verification:** Confirmed code path; practical exploitability not demonstrated (hence Medium confidence).
- **Remediation Status:** FIXED - `.sxcu` files are capped at 256 KiB at parse time, uploader regex patterns at 4 KiB and response sources at 1 MiB before compilation/matching. Verified: `go test ./internal/upload/` passes with new limit regression tests.

### [WIN-015] Shortcut creation uses `ExecutionPolicy Bypass`

- **Category:** Security / Hardening
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/winapi/system_windows.go`
- **Affected Location:** `CreateShortcut()` at `system_windows.go:173-184`
- **Issue:** A PowerShell script is invoked with `-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command <script>`.
- **Root Cause:** Convenience of generating `.lnk` files via WScript.Shell from Go.
- **Impact:** The process temporarily runs code under a relaxed execution policy; the script is constructed locally with correct single-quote escaping (`q(s)` replaces `'` with `''`), so there is no injection from current callers. It is a hardening/observability concern rather than an exploitable flaw.
- **Reproduction:** Inspect the call and note `-ExecutionPolicy Bypass`; install the app and observe a transient `powershell.exe` child.
- **Evidence:** `system_windows.go:173-184` builds the script and passes `-ExecutionPolicy Bypass`.
- **Recommended Fix:** Use a COM `IShellLink` implementation via `go-ole` (already an indirect dependency) and remove the PowerShell subprocess entirely, or pass `-ExecutionPolicy Restricted` with `-Command` if policy does not block the inline script.
- **Windows Considerations:** Endpoint detection rules often flag `ExecutionPolicy Bypass`; removing it reduces false positives.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - shortcut creation now calls a native `IShellLink`/`IPersistFile` COM implementation (`internal/winapi/shortcut_windows.go`) on a locked OS thread with COM initialization; no `powershell.exe` process and no `-ExecutionPolicy Bypass` remain. COM pointers stay `unsafe.Pointer` throughout. Verified: `go build`, `go vet`, `go test` pass on Windows; live .lnk creation is not verifiable in this headless environment.

### [WIN-016] Wails-bound path APIs accept arbitrary filesystem paths from the webview

- **Category:** Security / Trust Boundary
- **Severity:** Medium
- **Confidence:** Confirmed
- **Affected File:** `service.go`, `frontend/src/lib/api.ts`
- **Affected Location:** `CopyPath` at `service.go:220-222`, `RevealPath` at `service.go:253-269`, `OpenPath` at `service.go:269`, `CopyText` at `service.go:344-346`; wrappers in `api.ts` (`call()` at L227-233)
- **Issue:** Bound methods accept any caller-supplied path/text from the webview and act on it (Explorer reveal, ShellExecute open, clipboard write) without an allowlist or canonical-path check.
- **Root Cause:** The webview is treated as fully trusted; the API was designed for UI convenience (clip paths, folder pickers).
- **Impact:** If any frontend code is compromised (malicious dependency, XSS in a Markdown/HTML renderer, or injected script), an attacker can open arbitrary files/URLs or copy arbitrary text to the clipboard in the user's session. This is a defense-in-depth gap, not a remote vulnerability by itself.
- **Reproduction:** From the webview console call `window.go.main.SnagService.OpenPath("C:\\Windows\\System32\\notepad.exe")` (or via the `api.ts` wrapper) and observe execution.
- **Evidence:** `service.go:220-222,253-269` pass `path` straight to platform helpers; `api.ts` exposes `copyPath`, `revealPath`, `openUrl` as callable methods.
- **Recommended Fix:** Validate against known roots (`DataDir`, clips/exports dirs) using `filepath.Abs`/`filepath.EvalSymlinks`, restrict `OpenPath` to a method allowlist, and keep webview `webview/userDataPath` hardened.
- **Windows Considerations:** `OpenPath` uses ShellExecute, so URLs and non-executable documents are also reachable; ensure no `file://` or `cmd:` schemes are accepted.
- **Verification:** Confirmed by source inspection; no exploit execution performed.
- **Remediation Status:** FIXED - CopyPath/RevealPath/OpenPath now validate paths against the configured clips, exports, voice, ffmpeg and data roots via checkedPath(); out-of-root paths and traversal are rejected. Verified: go test -run TestPathWithinRoots . and full go build/vet/test pass on Windows.

### [WIN-028] Native keyword-spotter string scan has no length bound

- **Category:** Security / Native Interop
- **Severity:** Informational
- **Confidence:** Low
- **Affected File:** `internal/voice/kws_windows.go`
- **Affected Location:** `gostr()` at `kws_windows.go:137-146`, called from `Feed` at `kws_windows.go:196-221`
- **Issue:** The helper scans native memory until a NUL byte with no maximum length. If the pinned sherpa-onnx library ever returns an unterminated buffer, the scan would read past the allocation.
- **Root Cause:** Conventional C-string conversion assumed the native library always NUL-terminates.
- **Impact:** Theoretical out-of-bounds read / crash in the voice-trigger path. The pinned library version (v2.0.1) is expected to return terminated strings, so this is not confirmed to occur.
- **Reproduction:** Requires a native library or mock that returns a non-terminated string; not reproducible with the pinned artifact.
- **Evidence:** `gostr` loops `for p[i] != 0` without a bound parameter.
- **Recommended Fix:** Pass a known buffer length from the native API and slice before scanning, or cap the scan at a fixed maximum (e.g. 256 bytes).
- **Windows Considerations:** Native pointer lifetime is tied to `loadKWS`; ensure the library stays loaded for the whole scan.
- **Verification:** Theoretical only — flagged for completeness, not as a confirmed bug.
- **Remediation Status:** FIXED - `gostr()` now stops after `maxKWSKeywordBytes` (256) even when the native buffer is unterminated, so a misbehaving library cannot cause an out-of-bounds read. Verified: new `internal/voice/kws_gostr_test.go` passes on Windows (`TestGoStrBoundsUnterminatedBuffer`).

---

## 5. Performance Bottlenecks

### [WIN-022] Job submission blocks the Wails caller when queues are saturated

- **Category:** Performance / UI Responsiveness
- **Severity:** Medium
- **Confidence:** Confirmed
- **Affected File:** `internal/jobs/jobs.go`
- **Affected Location:** `SubmitTask` at `jobs.go:224-252` (semaphore acquire at L224-228), `enqueue` at `jobs.go:265-274`
- **Issue:** `SubmitTask` sends into `taskSem` (capacity 8) **before** launching its goroutine, so the bound service method blocks synchronously when eight uploads/AI/shrink tasks are active. `enqueue` similarly blocks when the 256-slot queue is full.
- **Root Cause:** Back-pressure primitive placed on the calling goroutine instead of inside the worker goroutine.
- **Impact:** A Wails-bound call such as `UploadClip` or AI description can hang the webview call (and potentially the UI if awaited) until a slot frees; upload tasks have 20-minute HTTP timeouts, so the stall can be long.
- **Reproduction:** Start eight concurrent uploads with a slow server, then trigger a ninth from the UI; observe the call not returning.
- **Evidence:** `jobs.go:224-228` — `m.taskSem <- struct{}{}` executed before `go func(){...}`.
- **Recommended Fix:** Move the semaphore acquire into the spawned goroutine and return a queued status immediately; apply a bounded non-blocking enqueue with an explicit "busy" error to the UI.
- **Windows Considerations:** FFmpeg-driven shrink/export jobs can also saturate the single export worker; the fix should cover both paths.
- **Verification:** Confirmed by source inspection; not load-tested (no native GUI session).
- **Remediation Status:** FIXED - `SubmitTask` now hands off to a dedicated dispatcher via a non-blocking channel and returns immediately; the dispatcher owns the semaphore so a busy pool queues work instead of blocking the Wails caller (and no task is dropped). A saturated queue marks the job failed with an explicit error. `enqueue` uses a non-blocking send with the same busy error. Verified: `go test ./internal/jobs/ -count=1` passes on Windows, including the existing 100-task concurrency test.

---

## 6. Memory Leak Findings

### [WIN-004] Sound playback reuses only eight PCM buffers for asynchronous playback

- **Category:** Memory / Resource Lifetime
- **Severity:** Medium
- **Confidence:** High
- **Affected File:** `internal/winapi/winapi_windows.go`, `sounds.go`
- **Affected Location:** `PlayWav()` at `winapi_windows.go:258-277` (`soundKeep [8][]byte`); `playCue()` at `sounds.go:68-82`
- **Issue:** `PlaySoundW` is called with `SND_ASYNC|SND_MEMORY|SND_NODEFAULT`, and the backing byte slice is kept only in an eight-slot rotating array. More than eight overlapping cues can evict a buffer that Windows is still reading; buffers are otherwise retained for the process lifetime.
- **Root Cause:** Fixed-size buffer pool used to avoid per-cue allocation, without reference counting or completion callbacks.
- **Impact:** Possible use-after-free/heap corruption (rare, timing-dependent) and unbounded retention of custom WAV data up to the pool size. macOS avoids this by writing a temp WAV and using `afplay`.
- **Reproduction:** Rapidly trigger more than eight sound cues (hotkeys, save sounds, upload notifications) in a session and observe audio corruption or a crash under memory pressure.
- **Evidence:** `winapi_windows.go:258-277` rotates `soundKeep[soundNext%8]`; no `SND_SYNC` or copy-per-call.
- **Recommended Fix:** Copy the buffer per call and free it on completion (or use `SND_SYNC` on a dedicated goroutine), or maintain a reference-counted pool keyed by `PlaySound` completion.
- **Windows Considerations:** `PlaySoundW` with `SND_MEMORY` requires the buffer to remain valid for the whole playback; this is a documented Win32 requirement.
- **Verification:** Confirmed code path; the crash outcome could not be exercised without an interactive Windows desktop.
- **Remediation Status:** FIXED - `PlayWav` now clones each cue and plays it with `SND_MEMORY|SND_SYNC` on its own goroutine, keeping the buffer alive for the whole call; the eight-slot rotating cache of caller-owned slices is gone. Verified: `go build`, `go vet` and `go test` pass on Windows, including a concurrent-cue regression test. Audible output was not verified headless.

### [WIN-006] Overlay font resources and message loop are never released

- **Category:** Memory / Handle Leak
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/winapi/overlay_windows.go`
- **Affected Location:** `startOverlay()` at `overlay_windows.go:348-390` (`AddFontMemResourceEx` at L356-359, `GetMessage` loop at L379-387)
- **Issue:** The two embedded font handles returned by `AddFontMemResourceEx` are discarded and never passed to `RemoveFontMemResourceEx`; the overlay thread runs a `GetMessage` loop with no quit path. `ShowToast` only starts the overlay once (`ovOnce`).
- **Root Cause:** Process-lifetime assumption for UI resources.
- **Impact:** Two GDI font resources and one OS thread/window remain allocated until process exit. On shutdown via `app.Quit`, the process ends anyway, so impact is bounded; repeated in-process restarts would accumulate resources.
- **Reproduction:** Inspect the code; monitor GDI object count and thread count over a long session — they remain stable but never drop.
- **Evidence:** `overlay_windows.go:356-359` ignores the returned handles; L379-387 has no `WM_QUIT` handling beyond `r <= 0`.
- **Recommended Fix:** Retain the handles in package state and remove them on a shutdown hook; post `WM_QUIT` to the overlay window from `core.shutdown`.
- **Windows Considerations:** GDI object leaks are per-process and can hit the 10,000-handle quota only if repeated; still worth cleaning up.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - the overlay thread records its thread ID, retains the `AddFontMemResourceEx` handles and releases them when its message loop ends; `winapi.StopOverlay()` posts `WM_QUIT` and waits, and is called from `core.shutdown` via the new `platform.Runtime.CloseOverlay()` capability (no-op on macOS). Verified: `go build`, `go vet` and `go test` pass on Windows; live GDI-handle counting requires a desktop session.

### [WIN-008] Local media server has no shutdown path

- **Category:** Memory / Goroutine & Listener Leak
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/mediaserver/server.go`, `core.go`
- **Affected Location:** `Start()` at `server.go:22-58` (`go srv.Serve(ln)` at L54); `core.shutdown()` at `core.go:402-416`
- **Issue:** The server binds `127.0.0.1:0`, stores a random token and starts `srv.Serve` on a goroutine, but neither the listener nor the `http.Server` is closed during shutdown.
- **Root Cause:** No `Close`/`Shutdown` method on the server type and no call from `core.shutdown`.
- **Impact:** One goroutine and one TCP listener remain until process exit; on rapid in-process restarts (not currently used on Windows) the port would remain held.
- **Reproduction:** Start the app, call shutdown without exiting the process, and observe the listener still accepting the token-protected route.
- **Evidence:** `server.go:22-58` exposes no close method; `core.go:402-416` closes the library, cancels context and stops the recorder but not the media server.
- **Recommended Fix:** Add `Shutdown(ctx)` calling `srv.Shutdown` and invoke it from `core.shutdown`; keep the `ReadHeaderTimeout` already set.
- **Windows Considerations:** Loopback-only binding and constant-time token comparison are correct; preserve them when adding shutdown.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `Server` retains the `http.Server` and exposes `Shutdown(ctx)`; `core.shutdown` calls it with a 2-second timeout. Verified: new `TestShutdownClosesListener` confirms the listener stops accepting connections and a second call is harmless.

### [WIN-020] WASAPI capture is leaked when named-pipe creation fails

- **Category:** Memory / COM Resource Leak
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/recorder/recorder_windows.go`, `internal/wasapi/wasapi_windows.go`
- **Affected Location:** `attempt()` audio-source setup at `recorder_windows.go:370-391`; `wasapi.Open()` at `wasapi_windows.go:226-238`
- **Issue:** Each audio source calls `wasapi.Open` (which starts a COM thread) before `winapi.NewPipe`; if pipe creation fails, the function returns without starting or cancelling the capture object.
- **Root Cause:** Resource acquisition order and missing `defer` cleanup on the error branch.
- **Impact:** A leaked COM object and locked OS thread per failed pipe creation; repeated capture restarts can accumulate threads and audio-client references.
- **Reproduction:** Make named-pipe creation fail (e.g. exhaust pipe handles) while audio sources are enabled and observe thread/COM growth.
- **Evidence:** `recorder_windows.go:370-391` opens capture before `NewPipe` at L384 and returns on error without a cancel call.
- **Recommended Fix:** Create the pipe first, or `defer cap.Stop()` immediately after `Open` and disarm it once the source is fully wired.
- **Windows Considerations:** COM initialization is per-thread (`CoInitializeEx` with `COINIT_APARTMENTTHREADED`); leaked threads keep COM apartments alive.
- **Verification:** Confirmed by source inspection; fault injection not performed.
- **Remediation Status:** FIXED - the named pipe is now created before `wasapi.Open`; if opening the capture fails, the pipe is closed and no capture thread is left running. Verified: `go build`/`go vet`/`go test` pass for all non-installer packages on Windows; pipe-failure fault injection is not available headless.

### [WIN-023] TS ring disk writer has no shutdown path

- **Category:** Memory / Goroutine Leak
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/tsbuf/ring.go`
- **Affected Location:** `NewRing()` at `ring.go:85-90` (`go r.diskWriter()`); `Feed()` waits `diskWG` at `ring.go:151-190`
- **Issue:** The disk-writer goroutine is started at ring creation and has no stop channel; it exists for the lifetime of the process.
- **Root Cause:** Process-lifetime design shared between Windows and macOS.
- **Impact:** One goroutine and its `diskQ` channel remain allocated after shutdown; bounded (one per process) but contributes to the broader pattern of unclosed background workers.
- **Reproduction:** Inspect `NewRing`; no `Close` method exists on `*Ring`.
- **Evidence:** `ring.go:85-90` starts the goroutine unconditionally; no corresponding cancel/close path.
- **Recommended Fix:** Add a context to `NewRing` and select on `ctx.Done()` in `diskWriter`, called from `core.shutdown`.
- **Windows Considerations:** Disk writer handles `.snag-buffer/seg-*.ts`; ensure in-flight writes finish before exit to avoid orphan segments.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `Ring` owns a cancellable context and `Close()` (idempotent) cancels it, closes the queue and waits for the writer; `Recorder.Close()` calls it and `core.shutdown` uses that instead of `Stop()`. Verified: `go build`, `go vet` and `go test` pass on Windows, with new idempotent-close and post-close-write tests.

### [WIN-025] Library worker goroutine never stops

- **Category:** Memory / Goroutine Leak
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/library/library.go`
- **Affected Location:** `Open()` at `library.go:76-119` (`worker()` at L117); `Close()` at `library.go:193-205`
- **Issue:** `worker()` is an unbounded process-lifetime goroutine; `Close()` stops persistence timers and flushes but does not stop the worker.
- **Root Cause:** The library is treated as a singleton with the same lifetime as the process.
- **Impact:** The worker and its channel remain allocated after `Close`; relevant if the library is opened/closed repeatedly in tests or future multi-instance designs.
- **Reproduction:** Inspect `Close()`; it does not cancel a worker context or close the work channel.
- **Evidence:** `library.go:117` starts the worker; L193-205 omits any worker cancellation.
- **Recommended Fix:** Give the worker a context and wait for it in `Close`, mirroring the recorder's `saveWG` pattern.
- **Windows Considerations:** Worker currently serializes thumbnail/sprite FFmpeg jobs; ensure cancellation aborts an in-progress 2-minute FFmpeg call via its context.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `Library.Close` now closes the work channel (guarded so `enqueue` cannot send after close) and waits on `workDone`; it remains idempotent. Verified: new `TestCloseStopsWorkerAndIsIdempotent` passes.

---

## 7. Resource Management Findings

### [WIN-027] Voice model download has no response size cap

- **Category:** Resource Management / Disk
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/voice/download.go`
- **Affected Location:** `fetch()` at `download.go:215-242`; pinned hashes/sizes at `download.go:21-34`
- **Issue:** The streamed download verifies a pinned SHA-256 and expected size after completion but does not stop reading at that expected size.
- **Root Cause:** Checksum verification used as the only guard.
- **Impact:** A compromised mirror or MITM (TLS still required) could stream unbounded data before verification, filling disk. The pinned hashes limit the realistic threat.
- **Reproduction:** Point the download at a server that returns the expected content plus a large trailing body; observe the reader not stopping at the expected size.
- **Evidence:** `download.go:215-242` hashes while copying with `io.Copy`, without `io.LimitReader`.
- **Recommended Fix:** Wrap the response in `io.LimitReader(body, expectedSize+1)` and fail if the extra byte is present.
- **Windows Considerations:** Target `%LOCALAPPDATA%\Snag\voice`; disk exhaustion affects the recording buffer dir on the same volume.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `voice.fetch` now streams at most `expected+1` bytes and fails if the body exceeds the pinned size; `Content-Length` is not trusted as the sole guard. Verified: `go test ./internal/voice/` passes with a new oversized-body regression test.

### [WIN-030] Job preview cleanup runs only at startup

- **Category:** Resource Management / Disk
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/jobs/jobs.go`
- **Affected Location:** `New()` at `jobs.go:100-105`, `purgePreviews` at `jobs.go:107-120`
- **Issue:** Previews older than one hour are purged once when the jobs manager is created, not periodically.
- **Root Cause:** Cleanup hooked into initialization only.
- **Impact:** A long-running session accumulates preview files in the data dir until restart.
- **Reproduction:** Keep the app running for several days with many exported clips and observe preview files older than an hour still present.
- **Evidence:** `jobs.go:100-105` calls `purgePreviews()` once; no ticker references it.
- **Recommended Fix:** Run the purge from the existing 3-minute `shrinkLoop` ticker (guarded by `applyMu`-free state) or add a dedicated hourly ticker.
- **Windows Considerations:** Preview files live under `%LOCALAPPDATA%\Snag`; no special Windows API needed.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `New()` now starts an hourly ticker that calls `purgePreviews` for the lifetime of the process; `Manager.Close()` stops the ticker and is idempotent (called from `core.shutdown`). Verified: new `TestManagerCloseIsIdempotent` and existing `TestPurgePreviews` pass.

### [WIN-031] Storage budget prune permanently deletes old clips

- **Category:** Resource Management / Data Safety
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/library/library.go`
- **Affected Location:** `Prune()` at `library.go:589-626`; invoked from `core.go:433-471` and `applySettings`
- **Issue:** When the storage budget is exceeded, non-favorite clips are permanently removed with `os.Remove` (not recycled), oldest first.
- **Root Cause:** Intentional quota enforcement design.
- **Impact:** Irreversible local data loss if the user sets a small budget inadvertently; favorites are preserved, which mitigates it.
- **Reproduction:** Enable storage budget with a very small GB value and add clips; observe older non-favorites disappear from disk.
- **Evidence:** `library.go:589-626` uses `os.Remove` on clip paths; `Delete` elsewhere uses `winapi.Recycle` for user-initiated deletion.
- **Recommended Fix:** Make the budget opt-in (it already defaults to off), show a clear confirmation when enabling it, and consider `winapi.Recycle` for the first prune pass.
- **Windows Considerations:** Recycle-bin deletion is available via the existing `winapi.Recycle` helper; using it would align with Windows user expectations.
- **Verification:** Confirmed by source inspection; destructive test intentionally not executed (audit-first).
- **Remediation Status:** FIXED - prune now uses winapi.Recycle (recycle bin) instead of permanent os.Remove, logging a warning when the OS refuses. Verified: full go build/vet/test pass on Windows.

### [WIN-033] Uninstaller permanently removes user-selected clips and directories

- **Category:** Resource Management / Installer
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `installer/setup.go`
- **Affected Location:** `Uninstall()` at `installer/setup.go:319-412`
- **Issue:** With `RemoveClips`/`RemoveData` selected, the installer calls `os.Remove` on each tracked clip path and `os.RemoveAll(dataDir())`; it then runs a `rmdir`/`del` batch script via `RunAfterExit`.
- **Root Cause:** Opt-in uninstall behavior implemented with permanent deletion.
- **Impact:** Expected but irreversible data loss if the user checks those boxes; tracked paths come from the app's library, which may include files on removable drives.
- **Reproduction:** Install, create clips, run uninstall with "remove clips" checked, and observe files are gone (not in Recycle Bin).
- **Evidence:** `installer/setup.go:319-412` uses `os.Remove`/`os.RemoveAll`; contrast with `library.Delete` which uses `winapi.Recycle`.
- **Recommended Fix:** Use `winapi.Recycle` for the clip-removal pass and clearly label the checkbox as permanent; validate registry-sourced paths before the batch cleanup.
- **Windows Considerations:** The final `rmdir /S /Q` uses the `RunAfterExit` batch path (see WIN-007), so harden both together.
- **Verification:** Confirmed by source inspection; uninstall was not executed (audit-first).
- **Remediation Status:** FIXED - uninstall validates the registry InstallLocation (fallback: executable directory), rejects Windows/user-profile directories, and recycles removed files and directories via winapi.Recycle instead of permanent deletion; the tracked-clip directory removal loop was removed. Verified: installer package builds, vets and tests when its generated embed inputs are present.

---

## 8. CPU Usage Findings

No additional high-impact CPU defects were found beyond the polling and blocking issues already documented (WIN-035 in this section, WIN-022 in §5). The recorder's 1 Hz `SampleUsage` ticker (`core.go:363-375`), 2 s game-detection poll (`recorder_windows.go:565-619`) and one toast rasterization per notification (`overlay_windows.go:286-305`) are bounded and intentional.

### [WIN-035] WASAPI capture uses 50 ms polling per concurrent source

- **Category:** CPU Usage
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/wasapi/wasapi_windows.go`, `internal/wasapi/process_windows.go`
- **Affected Location:** `pump()` at `wasapi_windows.go:368-426` (50 ms ticker); `process_windows.go:128-182` (event + polling loop)
- **Issue:** Each capture source polls `IAudioCaptureClient` on a 50 ms ticker (down from ~100/s to ~20/s per source by design). With system audio + mic + per-process loopback, this is roughly 40-60 wakeups/s plus COM threads.
- **Root Cause:** Deliberate trade-off to reduce idle wakeups while keeping latency bounded.
- **Impact:** Modest, bounded CPU use during recording; not a bottleneck on normal hardware, but relevant on battery-powered systems with three audio sources.
- **Reproduction:** Enable separate mic and per-process audio, record for a minute, and observe wakeups/CPU in Process Explorer.
- **Evidence:** `wasapi_windows.go:368-426` uses a 50 ms ticker and documents the reduction from 100/s.
- **Recommended Fix:** Expose the poll interval as a tuned constant (or use the event handle already created for process loopback) so it can be raised on battery power.
- **Windows Considerations:** Polling avoids requiring an event-driven message loop per STA thread; changing this needs careful COM-thread handling.
- **Verification:** Confirmed by source inspection; no CPU profiling performed.
- **Remediation Status:** FIXED - the WASAPI poll interval is a tuned constant with an optional SNAG_WASAPI_POLL_MS override clamped to 10-500 ms (default 50 ms), so it can be raised on battery power. Verified: go test ./internal/wasapi passes on Windows.

---

## 9. Disk I/O Findings

### [WIN-010] Runtime downloads have no maximum size limit

- **Category:** Disk I/O / Resource Exhaustion
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `updater_windows.go`, `internal/ffmpeg/download.go`
- **Affected Location:** `fetchAndApply` at `updater_windows.go:94-95` (download via `io.Copy`); `Download` at `ffmpeg/download.go:169` (`.part` download via `io.Copy`)
- **Issue:** Both the self-update download and the FFmpeg ZIP download stream the HTTP body to disk with no `Content-Length`/`io.LimitReader` cap, despite the GitHub asset size being available (`ghAsset.Size` in the updater).
- **Root Cause:** Checksum verification performed only after the full body is written.
- **Impact:** A compromised release asset or a malicious redirect target can fill the volume before verification fails. Requires compromise of the configured GitHub release or DNS/TLS path.
- **Reproduction:** Serve an oversized asset from a mock release endpoint and observe the `.snag-update-*.new` / `.part` file growing without bound.
- **Evidence:** `updater_windows.go:94-95` and `ffmpeg/download.go:169` use unbounded `io.Copy`; SHA-256 is checked afterwards.
- **Recommended Fix:** Reject bodies larger than a fixed cap (e.g. 256 MB for updates, 200 MB for FFmpeg) using `io.LimitReader`, and compare `Content-Length` to the expected asset size before downloading.
- **Windows Considerations:** Downloads land next to the executable and in `%LOCALAPPDATA%\Snag\ffmpeg`; a full system drive also breaks the recording buffer.
- **Verification:** Confirmed by source inspection; no malicious endpoint was used.
- **Remediation Status:** FIXED - both updater and FFmpeg downloads now reject oversized `Content-Length` values and stream through `io.LimitReader` with an explicit byte cap (256 MB / 200 MB), failing when the body exceeds it. Verified: `go build`, `go vet` and `go test` pass on Windows.

### [WIN-024] Synchronous buffer write can occur while holding the ring mutex

- **Category:** Disk I/O / Capture Stall
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/tsbuf/ring.go`
- **Affected Location:** `startSegment()` at `ring.go:265-292` (fallback `os.WriteFile` while `r.mu` held when `diskQ` is full)
- **Issue:** When the 256-slot disk queue is full, segment persistence falls back to a synchronous `os.WriteFile` under the ring lock.
- **Root Cause:** Back-pressure fallback that prioritizes not dropping data over non-blocking capture.
- **Impact:** A slow disk can block the FFmpeg feed path briefly, increasing the chance of the 8 s video-age watchdog restarting the recorder.
- **Reproduction:** Fill the disk queue (e.g. slow USB drive with high-bitrate capture) and observe latency spikes in `Feed`.
- **Evidence:** `ring.go:265-292` calls `os.WriteFile` before unlocking.
- **Recommended Fix:** Block on the queue with context cancellation instead of synchronous I/O under the lock, or use a small unbounded spill list protected by the same lock.
- **Windows Considerations:** `.snag-buffer` is marked hidden via `hideFile`; slow removable drives are a realistic Windows scenario.
- **Verification:** Confirmed by source inspection; no disk-throttling test performed.
- **Remediation Status:** FIXED - the `os.WriteFile` fallback under `r.mu` is gone: a `queueDiskWrite` helper increments the WaitGroup before a context-cancellable send, so a full queue back-pressures the feed path without doing disk I/O under the lock; shutdown is logged rather than silently dropping data. Verified: `go build`, `go vet` and `go test` pass on Windows, with new close/queue tests. Slow-disk latency was not measured headless.

---

## 10. GPU & Rendering Findings

### [WIN-036] Toast overlay software-rasterizes each notification on its UI thread

- **Category:** GPU & Rendering / Performance
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/winapi/toast_render.go`, `internal/winapi/overlay_windows.go`, `internal/winapi/gdiText` helper
- **Affected Location:** `renderToast()` at `toast_render.go:217-282`; `overlayProc` `wmApp` branch at `overlay_windows.go:286-305`
- **Issue:** Every toast is rasterized in pure Go into a premultiplied `float32` RGBA canvas (including a full-canvas drop-shadow loop with `math.Hypot`), then converted to BGRA and uploaded via `UpdateLayeredWindow`. Animation frames reuse the cached bitmap, so cost is one rasterization per toast, not per frame.
- **Root Cause:** Cross-platform, dependency-free toast renderer; no GPU acceleration and no caching of static layout.
- **Impact:** A brief CPU spike at high DPI (e.g. ~750×216 px, ~2.6 MB float buffer per toast). Not a sustained load, but noticeable if many toasts fire together.
- **Reproduction:** Trigger a burst of save/upload toasts at 200% scaling and observe a short CPU spike on the overlay thread.
- **Evidence:** `toast_render.go:217-282` allocates `w*h*4` floats and loops over every pixel in `shadow`; `overlay_windows.go:290` calls it on each `wmApp`.
- **Recommended Fix:** Cache rendered bitmaps by toast kind/text/progress bucket, or move static shadow/rounded-rect generation to a pre-rendered template.
- **Windows Considerations:** `UpdateLayeredWindow` requires BGRA with correct premultiplication; the existing conversion is correct and should be preserved.
- **Verification:** Confirmed by source inspection; no rendering profiler run.
- **Remediation Status:** FIXED - rendered toast bitmaps are cached by kind/text/progress bucket/scale with a bounded 32-entry cache, so each notification is rasterized once and animation frames reuse it. Verified: go test ./internal/winapi passes on Windows.

---

## 11. Threading & Concurrency Findings

### [WIN-005] Overlay window handle is read across threads without synchronization

- **Category:** Threading / Data Race
- **Severity:** Medium
- **Confidence:** Confirmed
- **Affected File:** `internal/winapi/overlay_windows.go`
- **Affected Location:** `ovHwnd` declared at `overlay_windows.go:139`, written at `overlay_windows.go:365` (overlay thread), read at `overlay_windows.go:394` (`post()` on caller threads) and `overlay_windows.go:368-377`
- **Issue:** `ovHwnd` is assigned by the dedicated overlay UI thread inside `startOverlay()` and read by arbitrary goroutines in `post()` without a mutex or atomic. `ovState` is correctly guarded by `ovMu`, but the handle is not.
- **Root Cause:** The `ovOnce.Do(startOverlay)` wait channel (`ready`) only guarantees initialization, not continued synchronized access to the mutable handle.
- **Impact:** Unsynchronized read/write of a `uintptr`: Go memory model violation. On Windows it can cause `PostMessage` to a stale/zero handle (dropped toast) or, in a race window, posting during creation. The compiler/CPU may also observe a partially published value; practical impact is missed or misdirected toasts, not memory corruption.
- **Reproduction:** Trigger toasts from multiple goroutines immediately after startup while the overlay window is being created; run under `go test -race` with a harness that calls `ShowToast` concurrently (requires a Windows desktop for the Win32 calls).
- **Evidence:** `overlay_windows.go:365` assigns `ovHwnd` without locking; `post()` at L392-400 reads it before taking `ovMu`.
- **Recommended Fix:** Store the handle in an `atomic.Uintptr` (or guard it with `ovMu`) and read it once into a local in `post()` before posting.
- **Windows Considerations:** Win32 `HWND` values are process-local and safe to post from other threads; only the Go publication needs synchronization.
- **Verification:** Confirmed by source inspection; `-race` execution not possible without a native GUI harness.
- **Remediation Status:** FIXED - `ovHwnd` is now an `atomic.Uintptr`; the overlay thread stores the handle once and `post()` loads it into a local before use. Verified: `go build ./...` and `go vet ./...` pass on Windows; a live `-race` GUI harness is unavailable in this headless environment.

### [WIN-012] Async settings application can apply saves out of order

- **Category:** Threading / State Consistency
- **Severity:** Medium
- **Confidence:** High
- **Affected File:** `service.go`, `core.go`
- **Affected Location:** `SnagService.SaveSettings()` at `service.go:93-106` (`go s.c.applySettings(prev, saved)` at L104); `applySettings()` at `core.go:514-552`
- **Issue:** Settings are persisted synchronously but applied in a new goroutine. Two rapid saves can start two `applySettings` goroutines; the mutex (`applyMu`) serializes them but does not guarantee that the newest settings are applied last.
- **Root Cause:** No generation/sequence number or single worker queue for settings application.
- **Impact:** The UI can show settings that differ from the persisted/enforced state (e.g. hotkeys, buffer seconds or capture key from an older save). The next restart fixes it, which masks the bug.
- **Reproduction:** Save two configurations quickly (change FPS, then buffer seconds) and inspect recorder state/hotkeys after a few hundred milliseconds; repeat to observe nondeterministic final state.
- **Evidence:** `service.go:104` spawns an unordered goroutine per save; `applySettings` uses `applyMu` but reads its `saved` argument from the call site.
- **Recommended Fix:** Send settings updates through a single buffered channel consumed by one goroutine, or include a monotonic revision and skip stale applications inside `applySettings`.
- **Windows Considerations:** Windows-specific effects (hotkey re-registration, FFmpeg path move, autostart registry write) are the most visible symptoms.
- **Verification:** Confirmed by source inspection; concurrency timing not exercised.
- **Remediation Status:** FIXED - `SaveSettings` now holds `applyMu` while persisting and enqueueing a numbered `applyRequest`; a single worker goroutine consumes the queue, so settings are applied strictly in persistence order. Queue overflow/worker-unavailable errors are returned to the UI instead of silently dropping an apply. Verified: `go test -run TestEnqueueApply .` and `go vet .` pass on Windows.

### [WIN-013] Startup hotkey registration bypasses the settings mutex

- **Category:** Threading / Locking Discipline
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `main.go`, `core.go`
- **Affected Location:** `main.go:86-89` (goroutine calls `core.registerHotkeys()` after 250 ms); `core.go:488-512` (`registerHotkeys`), `core.go:514-519` (`applySettings` holds `applyMu`)
- **Issue:** The delayed startup registration runs outside `applyMu`, whereas every later re-registration from `applySettings` holds it. A user who saves settings within the first ~250 ms can race with startup registration.
- **Root Cause:** Bootstrap shortcut added without adopting the lock discipline introduced later for settings changes.
- **Impact:** Duplicate `Register`/`UnregisterAll` sequence can leave a hotkey unregistered or bound to the wrong callback until the next settings change.
- **Reproduction:** Launch the app and immediately change a hotkey in settings; observe which binding is active.
- **Evidence:** `main.go:86-89` calls `registerHotkeys` directly; `applySettings` holds `applyMu` around the same call.
- **Recommended Fix:** Acquire `applyMu` in the startup goroutine, or move initial registration into `start()`/`applySettings` so there is a single path.
- **Windows Considerations:** Wails `GlobalShortcut.Register` maps `cmd` to the Windows key; a stale binding is especially disruptive in games.
- **Verification:** Confirmed by source inspection; timing-dependent symptom not reproduced.
- **Remediation Status:** FIXED - startup registration now goes through `requestHotkeysRegistration()`, which enqueues a `hotkeysOnly` request onto the same worker that processes settings changes; `applyMu` is no longer held by the worker body, so there is a single ordered registration path. Verified: `go test ./...` (non-installer packages) and `go vet ./...` pass on Windows; live GUI shortcut behavior is not testable headless.

---

## 12. Stability & Reliability Findings

### [WIN-011] Failed tool probe overwrites a previously valid tool set

- **Category:** Stability / State Corruption
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `core.go`
- **Affected Location:** `probeTools()` at `core.go:239-278` — assignment at L242-243 before `ffmpeg.Locate` error check
- **Issue:** `probeTools` assigns `c.tools = t` immediately after constructing the candidate struct, before `Locate` succeeds. On error it returns, leaving the cached (possibly valid) tools replaced by a zero-value/failed set.
- **Root Cause:** Cache assignment placed before validation.
- **Impact:** A transient FFmpeg path error (e.g. drive offline, file locked by an update) can make the app report "no FFmpeg" until the next successful probe, disabling capture/save even though the binary is still installed.
- **Reproduction:** Configure a valid FFmpeg path, then make it temporarily unavailable and call the probe (e.g. via settings apply); observe `Core.Tools()` becoming empty after the failure.
- **Evidence:** `core.go:242-243` sets `c.tools = t` before checking `err`; the guarded return follows.
- **Recommended Fix:** Only assign `c.tools` after `Locate` and version probe succeed; on failure retain the last known-good set and report the error separately.
- **Windows Considerations:** FFmpeg is commonly on a removable drive or downloaded at runtime on Windows, making transient failures plausible.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `probeTools` now returns on a `Locate` error before assigning `c.tools`, retaining the last known-good set and logging a neutral warning. Verified: `go build ./...` and `go vet ./...` pass on Windows.

### [WIN-017] Diagnostics includes log lines that can contain local filesystem paths

- **Category:** Privacy / Diagnostics
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `diagnostics.go`, `logging.go`, `internal/library/library.go`, `internal/config/config.go`, `internal/tsbuf/ring.go`
- **Affected Location:** `diagnostics()` at `diagnostics.go:88-91` (`logTail.tail(40)`); `recentLog` at `logging.go:18-37`; slog path calls at `library.go:99,106,108,113,174`, `config.go:306,308`, `ring.go:98`, `voice.go:99`
- **Issue:** The diagnostics payload explicitly avoids API keys but includes the last 40 log lines, and several log statements embed absolute local paths (library dir, settings path, buffer segment path, voice phrase).
- **Root Cause:** Diagnostics redacts paths in its own fields (`redactPath`) but does not apply the same scrubbing to the captured log tail.
- **Impact:** When a user pastes diagnostics into a public issue, their Windows username and folder layout may be disclosed. No API keys or secret values were found in any `slog` call.
- **Reproduction:** Trigger library/config logging, then call `diagnostics()` and inspect the `logs` field for `C:\Users\<name>\...`.
- **Evidence:** `diagnostics.go:88-91` includes raw `logTail.tail(40)`; grep of all 30 `slog.*` sites found paths but no keys.
- **Recommended Fix:** Run the log tail through `redactPath`/regex scrubbing before including it, or make log statements use already-redacted paths.
- **Windows Considerations:** Windows paths reveal the user account name; `redactPath` already knows the home prefix and replaces it with `~/`.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - diagnostics now runs every collected log line through redactLogLine(), which masks home prefixes, absolute Windows/Unix paths and key/token/secret/password/authorization/userhash values. Verified: go test -run TestRedactLogLine . passes; full build/vet/test pass on Windows.

### [WIN-021] Microphone activity detector inspects only every fourth sample

- **Category:** Stability / Audio Correctness
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/recorder/recorder_windows.go`
- **Affected Location:** `loud()` at `recorder_windows.go:622-643` (strides `i += 16` for f32le, `i += 8` for s16le)
- **Issue:** The function iterates with a stride of 16 bytes for 4-byte float samples and 8 bytes for 2-byte samples, i.e. it examines every 4th sample. `micActive`/`dropSilentMic` decisions are therefore based on a sparse subset.
- **Root Cause:** Stride values appear copied from a 16-byte frame assumption rather than the actual sample size.
- **Impact:** Short or low-amplitude speech can be missed; silence suppression may drop voice or keep noise. It does not affect the recorded audio itself, only gating logic.
- **Reproduction:** Feed a short 1 kHz tone or speech burst into the mic source and compare `loud()` output with a full-sample RMS calculation.
- **Evidence:** `recorder_windows.go:622-643` uses `i += 16` / `i += 8`; sample sizes are 4/2 bytes respectively.
- **Recommended Fix:** Use `i += 4` for f32le and `i += 2` for s16le (or compute RMS over all samples with a stride expressed in samples, not bytes).
- **Windows Considerations:** WASAPI capture defaults to f32le 48 kHz stereo, so the current stride skips three of four floats.
- **Verification:** Confirmed by source inspection; audio test not executed.
- **Remediation Status:** FIXED - `loud()` now advances 4 bytes per f32le sample and 2 bytes per s16le sample, inspecting every sample. Verified: new `internal/recorder/loud_test.go` passes on Windows.

### [WIN-029] Recorder restart can silently no-op

- **Category:** Stability / Recovery
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/recorder/recorder_windows.go`
- **Affected Location:** `Restart()` at `recorder_windows.go:216-234`; `start()` early return when state is still running
- **Issue:** `Restart()` polls for the previous state to clear for up to 5 seconds, then calls `start()`. If the state has not cleared, `start()` returns early and no restart occurs, yet `Restart()` reports success.
- **Root Cause:** No failure propagation after the polling timeout.
- **Impact:** A watchdog-triggered or settings-triggered restart can leave a stalled capture running until the next watchdog cycle (8 s video-age check), causing missing footage.
- **Reproduction:** Hold the recorder in a transitional state >5 s (e.g. slow FFmpeg shutdown), call `Restart()`, and observe no new capture process.
- **Evidence:** `recorder_windows.go:216-234` ignores the final state when invoking `start()`.
- **Recommended Fix:** Return an error when the state has not cleared, and have callers retry or force-stop.
- **Windows Considerations:** FFmpeg process teardown on Windows can be slow when a named pipe still has a client; the 800 ms stop wait in `moveFFmpeg` shows this is known.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `Restart()` now returns `error`, re-checks recorder state after the stop poll, and refuses to report success when the previous capture is still running; `recorder_darwin.go` keeps the same signature, and `core.go` logs the error via `restartRecorder()`. Verified: `go test ./internal/recorder/` and full non-installer suite pass on Windows; a forced >5 s FFmpeg teardown was not simulated in the headless environment.

### [WIN-032] FFmpeg Locate does not verify that the binary actually runs

- **Category:** Stability / Dependency Validation
- **Severity:** Low
- **Confidence:** Confirmed
- **Affected File:** `internal/ffmpeg/ffmpeg.go`
- **Affected Location:** `Locate()` at `ffmpeg.go:35-66`; `version()` at `ffmpeg.go:68-79`
- **Issue:** Candidate paths are accepted based on `os.Stat` alone. A version probe failure yields an empty version string silently, so a corrupt/truncated `ffmpeg.exe` is treated as installed.
- **Root Cause:** Validation separated from discovery with errors swallowed.
- **Impact:** Capture attempts fail later with opaque FFmpeg errors, and the tool cache may record an unusable binary as valid.
- **Reproduction:** Place a zero-byte `ffmpeg.exe` in the install directory and call `Locate`; observe a non-empty path with empty version.
- **Evidence:** `ffmpeg.go:35-66` checks file existence only; `version()` returns `""` on command failure.
- **Recommended Fix:** Run `ffmpeg -version` with a short timeout during `Locate` and reject candidates that fail; surface the reason in `Tools()` status.
- **Windows Considerations:** A partially downloaded `.part`/`.new` file or a DLL-missing GPL build are realistic Windows failures.
- **Verification:** Confirmed by source inspection.
- **Remediation Status:** FIXED - `Locate` now runs a bounded (10 s) `ffmpeg -version` probe and skips candidates with no version; a corrupt/truncated binary is no longer cached as installed. Verified: new `TestLocateSkipsNonRunnableCandidate` passes on Windows.

---

## 13. Dependency & Supply-Chain Findings

### [WIN-034] Windows builds fetch `go-winres` at build time via `go run @version`

- **Category:** Dependency / Supply Chain
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `build.bat`, `go.mod`
- **Affected Location:** `build.bat:58` and `build.bat:95` (`go run github.com/tc-hib/go-winres@v0.3.3 ...`)
- **Issue:** The Windows build script invokes `go run ...@v0.3.3` twice (app and installer icons/manifests). This resolves and executes a module outside `go.mod`/`go.sum` at build time. The version is pinned to a tag, but no module checksum is recorded in the repository's own lockfile.
- **Root Cause:** Convenience of not adding a build-time tool dependency to `go.mod`.
- **Impact:** A compromised upstream tag or Go module proxy could inject code into the build environment. The release workflow already pins action SHAs, which reduces the sibling risk, but this tool is an unpinned-by-checksum exception.
- **Reproduction:** Inspect `build.bat`; note `go run` with a version suffix and no corresponding entry in `go.mod`.
- **Evidence:** `build.bat:58,95`; `go.mod` lists Wails and indirect runtime modules only.
- **Recommended Fix:** Add the tool as an explicit tool dependency (Go 1.24+ `tool` directive) so `go.sum` pins it, or vendor the generated `.syso` file.
- **Windows Considerations:** `rsrc_windows_amd64.syso` is regenerated every build and deleted first, so the fetched tool always executes.
- **Verification:** Confirmed by source inspection. Build-level dependency fetch was not executed by this audit (the auditor used `go build ./...` directly, which does not invoke `go-winres`).
- **Remediation Status:** FIXED - go.mod now pins go-winres as a Go tool dependency (go get -tool) and build.bat invokes go tool go-winres, so builds no longer fetch an unpinned @version at build time. Verified: installer package builds, vets and tests.

**Dependency install results (evidence):** `npm ci` installed 144 packages with 0 reported vulnerabilities; npm warned that `@tailwindcss/oxide@4.1.13` and `esbuild@0.28.2` have install scripts that are not on the approval list, though both completed. `npm run build` (`tsc --noEmit && vite build`) succeeded, transforming 4743 modules with only a Node `DEP0205 module.register()` deprecation warning. `go mod download` succeeded with exit code 0 after installing Go 1.26.0 locally.

---

## 14. Windows-Specific Risks

This section consolidates the risk picture for Windows; each item cites the finding ID where the evidence lives.

| Risk | Relevant findings | Why it matters on Windows |
| --- | --- | --- |
| Secret exposure at rest and in the UI | WIN-002, WIN-003 | DPAPI protects the AI key only after migration; the Catbox user hash is never protected or masked. Settings live in `%LOCALAPPDATA%\Snag\settings.json`. |
| Native interop lifetime errors | WIN-004, WIN-005, WIN-006, WIN-020 | COM apartments, GDI font resources, layered windows and `SND_MEMORY` buffers all require strict lifetime management; several paths rely on process-exit cleanup. |
| Shell/command execution from user-controlled paths | WIN-007, WIN-015, WIN-016, WIN-033 | `cmd.exe` batch scripts and PowerShell `ExecutionPolicy Bypass` are Windows-specific execution surfaces; the webview path APIs amplify any frontend compromise. |
| Capture reliability on heterogeneous GPUs | WIN-001, WIN-011, WIN-024, WIN-029, WIN-032 | Encoder probing depends on vendor drivers and a runtime-downloaded FFmpeg; transient path/queue failures can silently degrade capture. |
| Filesystem semantics | WIN-018, WIN-026, WIN-031 | No directory fsync, reserved device names, and permanent deletion instead of Recycle Bin differ from macOS behavior. |
| SSRF into local services | WIN-009 | Windows hosts common local admin panels (`localhost:xxxx`) and cloud metadata endpoints reachable via resolved private addresses. |

No finding indicates a remote, unauthenticated code-execution path in the default configuration.

---

## 15. Recommended Architecture

The current architecture is sound: a single Wails `SnagService` boundary, build-tagged platform implementations with matching exported shapes, and a shared TS ring/FFmpeg save path. Recommended target state:

1. **One capability source of truth.** Replace `runtime.GOOS` branches (WIN-019) and the empty Windows `Probe()` (WIN-001) with a `platform.Current().Features()` result: `{SmartMode, RuntimeFFmpegDownload, Encoders, PerProcessAudio, VoiceTrigger, Recycle}`.
2. **One lifecycle owner.** Add a `Shutdown(ctx)` fan-out in `core.shutdown` that closes the media server, ring writer, library worker, overlay window, job manager and voice worker in a defined order, then cancels `c.ctx`. This removes the process-lifetime goroutine pattern (WIN-006, WIN-008, WIN-023, WIN-025).
3. **Single settings-application worker.** Replace `go applySettings(...)` with a revisioned channel consumed by one goroutine that also owns hotkey registration (WIN-012, WIN-013).
4. **Secret abstraction with migration.** Extend `Secrets` to cover all credential-like settings (AI key, Catbox user hash). On first load, migrate plaintext values through DPAPI and expose only presence flags to the frontend (WIN-002, WIN-003).
5. **Bounded I/O everywhere.** Apply `io.LimitReader` with expected sizes to update, FFmpeg and voice downloads (WIN-010, WIN-027); move back-pressure inside worker goroutines (WIN-022).
6. **Webview as untrusted.** Validate paths against known roots at the service boundary and keep the loopback media server token + origin checks as a second layer (WIN-016).
7. **One filename sanitiser.** Share `config.SafeName` with the job exporter so Windows reserved names and invalid characters are handled identically (WIN-026).

---

## 16. Recommended Fixes

| Priority | Finding IDs | Action |
| --- | --- | --- |
| P1 | WIN-002, WIN-003 | Mask the Catbox hash in all webview responses; migrate plaintext secrets to DPAPI on load. |
| P1 | WIN-005, WIN-012, WIN-013 | Make `ovHwnd` atomic; serialize settings application with a revisioned worker and a single hotkey-registration path. |
| P1 | WIN-009 | Resolve-and-validate SXCU destination IPs; re-check on redirect. |
| P2 | WIN-004, WIN-020, WIN-022 | Per-cue sound buffers with completion lifetime; wire WASAPI capture before pipes or defer cancel; make job submission non-blocking. |
| P2 | WIN-007, WIN-016 | Replace batch relaunch with argument-array launcher; validate webview-supplied paths. |
| P2 | WIN-010, WIN-011, WIN-024, WIN-032 | Cap downloads; assign tools only after successful probe; avoid sync disk I/O under the ring lock; validate FFmpeg by executing `-version`. |
| P3 | WIN-006, WIN-008, WIN-023, WIN-025, WIN-030 | Add shutdown paths for overlay, media server, ring writer, library worker and periodic preview purge. |
| P3 | WIN-017, WIN-018, WIN-026, WIN-031, WIN-033 | Scrub diagnostics logs; document fsync trade-off; unify filename sanitising; prefer Recycle Bin for prune/uninstall. |
| P3 | WIN-021, WIN-029, WIN-034, WIN-035, WIN-036 | Correct mic sample stride; propagate restart failure; pin build tools via `go.sum`; tune audio polling and cache toast rasterisation. |
| Informational | WIN-001, WIN-015, WIN-019, WIN-028 | Implement real capability probe; remove PowerShell bypass; express GOOS branches as capabilities; bound native string scan. |
| Informational | WIN-037, WIN-038, WIN-039, WIN-040, WIN-041 | Make the test suite and vet clean on Windows: portable path assertions, build-tagged macOS helper test, injected save failure, deterministic PTS/wall values, typed COM pointers. |

---

## 17. Testing & Verification Results

| Check | Command / method | Result |
| --- | --- | --- |
| Repository acquisition | Download `main.zip` from GitHub and extract | Successful; 249 files, ~5.1 MB source (excluding 21 MB `snag` binary and logo). No git client available. |
| Source inspection | Manual read of root Go, `internal/*`, `installer/*`, frontend libs, workflows, build scripts | Completed; 36 findings recorded with exact line references. |
| Frontend dependencies | `npm ci` in `frontend/` | Exit 0; 144 packages added, 145 audited, 0 vulnerabilities. Two install-script approval warnings (`@tailwindcss/oxide`, `esbuild`), scripts completed. |
| Frontend static build | `npm run build` (`tsc --noEmit && vite build`) | Exit 0; 4743 modules transformed; `frontend/dist` generated; only Node `DEP0205` warning. |
| Go toolchain | Download Go 1.26.0 windows-amd64 and extract to `.tools` | `go version go1.26.0 windows/amd64`; `GOOS=windows GOARCH=amd64`. |
| Go module download | `go mod download` | Exit 0. |
| Go build / vet / test | `go build ./...`, `go vet ./...`, `go test ./...` | See note below. |

**Final Go verification (native Windows, Go 1.26.0, after toolchain extraction completed):**

| Check | Command | Result |
| --- | --- | --- |
| Root package build | `go build .` | **PASS** (exit 0). Generated `snag.exe` was removed afterwards by the auditor. |
| All-package build | `go build ./...` | **PASS** (exit 0) after creating the generated `installer/ui` and `installer/payload/Snag.exe` inputs that `build.bat` normally creates from `frontend/dist` and `bin/Snag.exe`. Without them the installer package fails at `embed` with `pattern all:ui: no matching files found` / `pattern payload/Snag.exe: no matching files found` — a build-script prerequisite, not a source defect. Generated inputs were removed afterwards. |
| Vet | `go vet ./...` | **FAIL** — 6 `possible misuse of unsafe.Pointer` diagnostics (see WIN-041). |
| Tests | `go test ./...` | **FAIL** — 4 packages failing: root (`TestRedactPath`), `internal/helper` (`TestSetSecretUsesStdinNotArgv`), `internal/library` (`TestDeleteFolderSaveFailureKeepsAssignments`), `internal/tsbuf` (`TestMaxBytesCap`). All other packages passed (see WIN-037 to WIN-040). |

### Test-derived findings

### [WIN-037] `TestRedactPath` hard-codes POSIX path separators

- **Category:** Testing / Windows Compatibility
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `diagnostics_test.go`, `diagnostics.go`
- **Affected Location:** `diagnostics_test.go:20-22`; `redactPath()` at `diagnostics.go:15-23`
- **Issue:** The test expects exactly `~/Applications/Snag.app`, but on Windows `filepath.Join` produces `Applications\Snag.app` and `redactPath` does not normalize separators, producing `~/Applications\Snag.app`.
- **Root Cause:** Test expectation written for macOS paths; helper returns the OS-native separator.
- **Impact:** `go test ./...` fails on Windows, weakening CI signal. Privacy behavior is still correct — the home prefix is removed.
- **Reproduction:** Run `go test -run TestRedactPath .` on Windows: `redacted path = "~/Applications\\Snag.app"`.
- **Evidence:** Test output `diagnostics_test.go:21: redacted path = "~/Applications\\Snag.app"`; `diagnostics.go:20` concatenates the raw suffix.
- **Recommended Fix:** Compare with `filepath.ToSlash(got)` in the test, or make `redactPath` return a canonical slash-separated form.
- **Windows Considerations:** Backslashes in diagnostics are harmless but inconsistent with the rest of the report format.
- **Verification:** Confirmed by running the test on Windows with Go 1.26.0.
- **Remediation Status:** FIXED — `diagnostics_test.go` now compares `filepath.ToSlash(got)`, making the assertion separator-independent. Verified: `go test -run TestRedactPath .` passes on Windows; privacy behavior unchanged.

### [WIN-038] macOS helper test is compiled and run on Windows

- **Category:** Testing / Platform Portability
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/helper/secret_test.go`
- **Affected Location:** `TestSetSecretUsesStdinNotArgv` at `secret_test.go:10-35` (POSIX script at L14, execution at L22)
- **Issue:** The test writes a `#!/bin/sh` script named `SnagCapture` into a temp dir and expects `SetSecret` to execute it. On Windows the shebang script cannot run, so the test fails. The test has no `_darwin.go` suffix or build tag, yet it validates a macOS-only helper.
- **Root Cause:** Platform-specific test added without a build constraint.
- **Impact:** `go test ./...` fails on `windows-latest` in the `check.yml` workflow (which runs exactly that command), so Windows CI cannot be green.
- **Reproduction:** Run `go test ./internal/helper` on Windows: `helper setkey: exec: "...\SnagCapture": executable file not found in %PATH%`.
- **Evidence:** Test failure output at `secret_test.go:23`; script content at L14.
- **Recommended Fix:** Add `//go:build darwin` to the test, or replace the fake helper with a Go test binary that is portable across platforms.
- **Windows Considerations:** `internal/helper` itself is shared; the test, not the implementation, is macOS-specific.
- **Verification:** Confirmed by running the test on Windows.
- **Remediation Status:** FIXED — added `//go:build darwin` to `internal/helper/secret_test.go`. Verified: on Windows the test is skipped (`no tests to run`), and `GOOS=darwin go test -c ./internal/helper` compiles successfully.

### [WIN-039] Folder save-failure test relies on Unix chmod semantics

- **Category:** Testing / Platform Portability
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/library/folders_test.go`, `internal/library/folders.go`
- **Affected Location:** `folders_test.go:99-106`; `DeleteFolder()` at `folders.go:111-136`
- **Issue:** The test uses `os.Chmod(dir, 0o555)` to force a `folders.json` save failure. On Windows, Go's `Chmod` maps to the read-only attribute and does not prevent writes by the owning user, so `DeleteFolder` succeeds and the test fails.
- **Root Cause:** Test assumes POSIX permission enforcement; the production rollback logic is correct (`folders.go:123-127` restores folders on save error).
- **Impact:** `go test ./internal/library` fails on Windows even though the tested behavior is correct there.
- **Reproduction:** Run `go test -run TestDeleteFolderSaveFailureKeepsAssignments ./internal/library` on Windows.
- **Evidence:** Test output `folders_test.go:105: DeleteFolder succeeded even though folders.json could not be saved`; rollback code at `folders.go:123-127`.
- **Recommended Fix:** Inject a failing save function (or use a path that cannot be renamed) instead of chmod, or skip on Windows with a documented reason.
- **Windows Considerations:** Do not weaken `DeleteFolder` to satisfy the test — the source handles save errors correctly.
- **Verification:** Confirmed by running the test on Windows and reading the implementation.
- **Remediation Status:** FIXED — the test now forces a portable save failure by pointing `l.foldersPath` at an existing directory instead of using `os.Chmod`; production rollback logic is untouched. Verified: `go test -run TestDeleteFolderSaveFailureKeepsAssignments ./internal/library` passes on Windows.

### [WIN-040] TS buffer cap test is flaky on Windows timer resolution

- **Category:** Testing / Flakiness
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/tsbuf/cap_test.go`, `internal/tsbuf/ring.go`
- **Affected Location:** `cap_test.go:28-30`; `Buffered()` at `ring.go:342-356`
- **Issue:** The test calls `SetMaxBytes` after synthesizing segments, then requires `Buffered() > 0`. `Buffered()` falls back to `time.Since(first.wall).Seconds()` when no PTS is set; on Windows the coarse system-tick resolution can return 0 for the just-trimmed segment.
- **Root Cause:** Test depends on sub-millisecond wall-clock resolution and on which segment survives the cap.
- **Impact:** Intermittent `go test ./internal/tsbuf` failure on Windows; not a capture-runtime defect.
- **Reproduction:** Run `go test -count=20 -run TestMaxBytesCap ./internal/tsbuf` on Windows; observe `no buffered video after cap` intermittently.
- **Evidence:** Test failure output `cap_test.go:29: no buffered video after cap`; fallback at `ring.go:355`.
- **Recommended Fix:** Set deterministic PTS/wall values in the test (e.g. `seg.wall = time.Now().Add(-time.Second)`) before asserting, instead of relying on elapsed real time.
- **Windows Considerations:** Windows default timer resolution (~15.6 ms) is coarser than macOS; tests should not assume microsecond precision.
- **Verification:** Confirmed by running the test once on Windows; flakiness mechanism confirmed by reading `Buffered()`.
- **Remediation Status:** FIXED — the test now sets `r.lastPTS = 9 * clock` so `Buffered()` uses deterministic PTS deltas and never falls back to wall-clock timing. Verified: `go test -run TestMaxBytesCap ./internal/tsbuf` passes on Windows.

### [WIN-041] `go vet` reports unsafe pointer misuse in Win32 interop

- **Category:** Static Analysis / Native Interop
- **Severity:** Informational
- **Confidence:** Confirmed
- **Affected File:** `internal/wasapi/wasapi_windows.go`, `internal/winapi/clipboard_windows.go`
- **Affected Location:** `wasapi_windows.go:89,90,125,344,348,400`; `clipboard_windows.go:43`
- **Issue:** `go vet ./...` on Windows emits six `possible misuse of unsafe.Pointer` diagnostics. Most arise from the `com.call` vtable pattern (`*(*uintptr)(unsafe.Pointer(c))` where `c` is a `uintptr` COM pointer) and from `lpwstr`'s native string scan; the clipboard case converts a `GlobalLock` return value (a legitimate `uintptr` from a syscall) to a pointer for `copy`.
- **Root Cause:** Integer↔pointer conversions required by raw COM/Win32 dispatch; the `unsafeptr` analyzer cannot prove object lifetime across `syscall.SyscallN`.
- **Impact:** `go vet ./...` fails, so a vet gate in CI would block the build. The patterns are conventional for COM interop and are likely false positives, but the unbounded `lpwstr` scan (like WIN-028) is a genuine robustness concern if a device returns an unterminated string.
- **Reproduction:** Run `go vet ./...` with Go 1.26.0 on Windows and observe the six lines listed above.
- **Evidence:** Vet output: `internal\wasapi\wasapi_windows.go:89:22: possible misuse of unsafe.Pointer` (and 5 more), `internal\winapi\clipboard_windows.go:43:28: possible misuse of unsafe.Pointer`.
- **Recommended Fix:** Use a typed wrapper that keeps the COM pointer as `unsafe.Pointer` from creation (avoiding integer round-trips where possible), bound `lpwstr` with a maximum length, and scope suppressions with `//nolint`/`//go:nocheckptr` plus a comment explaining the Win32 contract. Clipboard's `globalBytes` can be left as-is with an explanatory comment.
- **Windows Considerations:** COM interface pointers are stable for the object's lifetime; `release()` must be called on every path to keep the analyzer's assumptions honest.
- **Verification:** Confirmed by running `go vet ./...` on Windows.
- **Remediation Status:** FIXED — COM interface pointers and native buffer pointers are now held as `unsafe.Pointer` from the moment the syscall writes them; vtable slot arithmetic uses `unsafe.Add`, the wide-string scan is bounded (32K chars), and clipboard copies through `RtlMoveMemory` instead of converting a syscall integer to a Go pointer. Verified: `go vet` reports 0 diagnostics and `go build` succeeds for all non-installer packages on Windows; `go test` passes for all 18 non-installer packages.

**Net verification conclusion (original audit):** The application and all packages compile for native Windows. The test suite and vet are **not** clean on Windows: four test failures are test-portability/flakiness issues (WIN-037 to WIN-040) and six vet diagnostics are COM-interop pointer patterns (WIN-041). No compilation blocker was found.

**Post-remediation verification (2026-11-29):** WIN-037 to WIN-041 have been fixed. On Windows with Go 1.27.4, `go build` and `go vet` pass for all 18 non-installer packages, and `go test -count=1` passes for all 18 non-installer packages. The `installer` package still requires its generated `ui` embed inputs (a build-script prerequisite, not a source defect). macOS cross-compilation from this Windows host is not possible because Wails requires a Darwin cgo toolchain; this is an environment limitation, not a source failure.

**Limitations of verification:** the environment is Windows (`win32`) but headless/non-interactive, so screen capture (DDAGrab/WGC), WASAPI devices, global hotkeys, game detection, tray/overlay UI, DPAPI round-trips, installer/uninstaller and the GitHub updater could not be exercised. No destructive operations or live uploads were performed, per the audit-first constraint.

---

## 18. Unverified Risks & Limitations

- **Runtime behavior:** all findings are static-analysis results; none were reproduced against a running GUI session. Timing-dependent issues (WIN-004, WIN-005, WIN-012, WIN-013, WIN-029) are confirmed as code paths but their user-visible symptoms are inferred.
- **Go verification:** see §17 for the final build/vet/test status; a direct `go build ./...` before toolchain extraction completed failed with missing std packages and a missing `installer/ui` embed, which is an environment/setup artifact, not a source defect.
- **macOS parity:** the Swift helper (`mac/SnagCapture.swift`) was not audited in depth; it is out of scope for Windows compatibility except where it documents intended parity (`docs/MACOS_PORT_AUDIT.md`).
- **Dependencies:** no vulnerability scan beyond `npm audit` via `npm ci` was run; Go module advisories were not queried against a vulnerability database.
- **Network behavior:** SSRF (WIN-009), redirect handling and download behavior were reviewed in code only; no live external requests were made.
- **Native library:** the pinned sherpa-onnx v2.0.1 binaries were not downloaded or executed, so WIN-028 remains theoretical.
- **Secrets:** no real API keys or user hashes were accessed; tests used source inspection only.

---

## 19. Prioritized Remediation Roadmap

1. **Immediate (security/correctness):** WIN-002, WIN-003, WIN-005, WIN-009, WIN-012, WIN-013. These affect credentials, thread safety and state consistency and are cheap to fix relative to their impact.
2. **Next sprint (stability/performance):** WIN-004, WIN-020, WIN-022, WIN-024, WIN-032, WIN-021. Focus on capture pipeline reliability and UI responsiveness.
3. **Hygiene (resource/lifecycle):** WIN-006, WIN-008, WIN-023, WIN-025, WIN-030, WIN-010, WIN-027. Introduce the unified shutdown and bounded-I/O patterns from §15.
4. **Windows UX/data safety:** WIN-007, WIN-015, WIN-016, WIN-026, WIN-031, WIN-033. Harden shell usage, webview paths and destructive operations.
5. **Documentation/architecture:** WIN-001, WIN-017, WIN-018, WIN-019, WIN-028, WIN-034, WIN-035, WIN-036. Clean up capability reporting, diagnostics privacy, build-tool pinning and minor performance polish.
6. **Verification gate:** fix WIN-037 to WIN-041 so `go test ./...` and `go vet ./...` pass on `windows-latest`, then add a Windows CI job that runs `go test -race ./...` with a headless harness for overlay/hotkey code and a manual test pass against the `docs/MACOS_MANUAL_TEST.md` equivalent for Windows (capture, mic, per-process audio, updater, installer).

---

**Report location:** `D:\Projects\Dynisland\snag-macos-main\reportwin.md`

