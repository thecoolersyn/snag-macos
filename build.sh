#!/usr/bin/env bash
# Build Snag.app and a notarization-ready .dmg.
#
#   ./build.sh                 release, universal2 (arm64 + x86_64)
#   ./build.sh --arm64         Apple Silicon only (faster local iteration)
#   ./build.sh --skip-frontend reuse an existing frontend/dist
#
# Requirements: Go 1.26+, Node 22+, Xcode command line tools.
set -euo pipefail
cd "$(dirname "$0")"

VERSION="${SNAG_VERSION:-0.1.0}"
# Tags arrive as vX.Y.Z; Windows strips the v, so do the same here.
VERSION="${VERSION#v}"
# Local builds have no update repo by default: an empty value disables self-update.
# Release CI sets SNAG_REPO explicitly.
REPO="${SNAG_REPO:-}"
ARCHS="arm64 amd64"
SKIP_FRONTEND=0
NO_FFMPEG=0
for arg in "$@"; do
  case "$arg" in
    --arm64) ARCHS="arm64" ;;
    --skip-frontend) SKIP_FRONTEND=1 ;;
    --no-ffmpeg) NO_FFMPEG=1 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

export MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_ENABLED=1
LDFLAGS="-s -w -X main.appVersion=${VERSION} -X main.updateRepo=${REPO}"
BUILD_DIR=bin/macos
STAGE="$BUILD_DIR/Snag.app"
rm -rf "$BUILD_DIR"
mkdir -p "$BUILD_DIR" "$STAGE/Contents/MacOS" "$STAGE/Contents/Resources"

if [[ "$SKIP_FRONTEND" -eq 0 ]]; then
  echo "==> frontend"
  (cd frontend && npm ci --no-audit --no-fund && npm run build)
fi
test -f frontend/dist/index.html || { echo "frontend/dist missing" >&2; exit 1; }

echo "==> native helper ($ARCHS)"
helper_objects=()
for arch in $ARCHS; do
  swift_arch="$arch"
  [[ "$arch" == "amd64" ]] && swift_arch="x86_64"
  swift_target="$swift_arch-apple-macos13.0"
  if [[ "$arch" == "amd64" && "$(uname -m)" == "arm64" ]]; then
    # Swift's clang importer needs the x86_64 compiler under Rosetta when
    # cross-compiling from Apple Silicon. CI runners have Rosetta installed.
    arch -x86_64 swiftc -O -target "$swift_target" mac/SnagCapture.swift \
      -o "$BUILD_DIR/SnagCapture-$arch"
  else
    swiftc -O -target "$swift_target" mac/SnagCapture.swift \
      -o "$BUILD_DIR/SnagCapture-$arch"
  fi
  helper_objects+=("$BUILD_DIR/SnagCapture-$arch")
done
if [[ ${#helper_objects[@]} -eq 1 ]]; then
  cp "${helper_objects[0]}" "$STAGE/Contents/MacOS/SnagCapture"
else
  lipo -create -output "$STAGE/Contents/MacOS/SnagCapture" "${helper_objects[@]}"
fi
# Do not leave standalone intermediates around: macOS gives each executed
# binary its own Screen Recording TCC row.
rm -f "${helper_objects[@]}"

echo "==> Go application ($ARCHS)"
go_objects=()
for arch in $ARCHS; do
  if [[ "$arch" == "amd64" ]]; then
    export GOARCH=amd64
    export CC="clang -target x86_64-apple-macos13.0"
  else
    export GOARCH=arm64
    export CC="clang -target arm64-apple-macos13.0"
  fi
  go build -tags production -trimpath -buildvcs=false \
    -ldflags "$LDFLAGS" -o "$BUILD_DIR/Snag-$arch" .
  go_objects+=("$BUILD_DIR/Snag-$arch")
done
if [[ ${#go_objects[@]} -eq 1 ]]; then
  cp "${go_objects[0]}" "$STAGE/Contents/MacOS/Snag"
else
  lipo -create -output "$STAGE/Contents/MacOS/Snag" "${go_objects[@]}"
fi
rm -f "${go_objects[@]}"
chmod +x "$STAGE/Contents/MacOS/Snag" "$STAGE/Contents/MacOS/SnagCapture"

echo "==> bundle resources"
# Ship the SIL OFL licenses for the bundled variable fonts.
for font in instrument-sans mona-sans; do
  license="frontend/node_modules/@fontsource-variable/$font/LICENSE"
  if [[ -f "$license" ]]; then
    cp "$license" "$STAGE/Contents/Resources/Font-$font-LICENSE.txt"
  fi
done
cp build/darwin/Info.plist "$STAGE/Contents/Info.plist"
# Stamp the bundle with the release version (tags arrive as vX.Y.Z).
plutil -replace CFBundleShortVersionString -string "$VERSION" "$STAGE/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$VERSION" "$STAGE/Contents/Info.plist"
cp build/darwin/Snag.icns "$STAGE/Contents/Resources/Snag.icns"
# FFmpeg is a lazy dependency: only save/export/jobs use it. By default we
# bundle pinned, checksum-verified static builds from eugeneware/ffmpeg-static
# (b6.1.1). They link only system frameworks, not Homebrew dylibs. Set
# FFMPEG_BIN/FFPROBE_BIN to override with your own static builds.
FFMPEG_TOOLS_VERSION=b6.1.1
CACHE_DIR=build/.ffmpeg-cache
fetch_pinned() {
  local name="$1" sha="$2" out="$3"
  mkdir -p "$CACHE_DIR"
  local cached="$CACHE_DIR/$name"
  if [[ -f "$cached" && "$(shasum -a 256 "$cached" | awk '{print $1}')" == "$sha" ]]; then
    cp "$cached" "$out"
    return
  fi
  local url="https://github.com/eugeneware/ffmpeg-static/releases/download/${FFMPEG_TOOLS_VERSION}/${name}"
  curl -fsSL --retry 3 -o "$cached" "$url"
  cp "$cached" "$out"
  local got
  got=$(shasum -a 256 "$out" | awk '{print $1}')
  if [[ "$got" != "$sha" ]]; then
    echo "checksum mismatch for $name: got $got, want $sha" >&2
    exit 1
  fi
}

if [[ "$NO_FFMPEG" -eq 1 ]]; then
  echo "==> skipping FFmpeg bundle (--no-ffmpeg); export will need a system FFmpeg"
elif [[ -z "${FFMPEG_BIN:-}" || -z "${FFPROBE_BIN:-}" ]]; then
  echo "==> pinned static ffmpeg/ffprobe ($FFMPEG_TOOLS_VERSION)"
  ffmpeg_parts=()
  ffprobe_parts=()
  for arch in $ARCHS; do
    case "$arch" in
      arm64)
        fsha=8923876afa8db5585022d7860ec7e589af192f441c56793971276d450ed3bbfa
        psha=d986a8ec7b030899fe66a8a288ed809a3543338705a3ce178cfb85869c5d80be
        suffix=arm64 ;;
      amd64)
        fsha=929b375c1182d956c51f7ac25e0b2b0411fb01f6f407aa15c9758efeb4242106
        psha=d4da574d6e2e197bd259b47d69cf262df9e312af24ad960444f6d806d3d4c186
        suffix=x64 ;;
    esac
    fetch_pinned "ffmpeg-darwin-$suffix.gz" "$fsha" "$BUILD_DIR/ffmpeg-$suffix.gz"
    fetch_pinned "ffprobe-darwin-$suffix.gz" "$psha" "$BUILD_DIR/ffprobe-$suffix.gz"
    gunzip -c "$BUILD_DIR/ffmpeg-$suffix.gz" > "$BUILD_DIR/ffmpeg-$arch"
    gunzip -c "$BUILD_DIR/ffprobe-$suffix.gz" > "$BUILD_DIR/ffprobe-$arch"
    chmod +x "$BUILD_DIR/ffmpeg-$arch" "$BUILD_DIR/ffprobe-$arch"
    ffmpeg_parts+=("$BUILD_DIR/ffmpeg-$arch")
    ffprobe_parts+=("$BUILD_DIR/ffprobe-$arch")
  done
  if [[ ${#ffmpeg_parts[@]} -eq 1 ]]; then
    cp "${ffmpeg_parts[0]}" "$STAGE/Contents/MacOS/ffmpeg"
    cp "${ffprobe_parts[0]}" "$STAGE/Contents/MacOS/ffprobe"
  else
    lipo -create -output "$STAGE/Contents/MacOS/ffmpeg" "${ffmpeg_parts[@]}"
    lipo -create -output "$STAGE/Contents/MacOS/ffprobe" "${ffprobe_parts[@]}"
  fi
  rm -f "${ffmpeg_parts[@]}" "${ffprobe_parts[@]}" "$BUILD_DIR"/*.gz
  fetch_pinned "darwin-arm64.LICENSE" cb48bf09a11f5fb576cddb0431c8f5ed0a60157a9ec942adffc13907cbe083f2 \
    "$STAGE/Contents/Resources/FFmpeg-LICENSE.txt"
else
  cp "$FFMPEG_BIN" "$STAGE/Contents/MacOS/ffmpeg"
  cp "$FFPROBE_BIN" "$STAGE/Contents/MacOS/ffprobe"
fi
cp build/tray.png "$STAGE/Contents/Resources/tray.png"
cp build/tray-live.png "$STAGE/Contents/Resources/tray-live.png"
cp build/appicon.png "$STAGE/Contents/Resources/appicon.png"

# Use a stable signing identity when supplied: TCC remembers the signer, so
# Screen Recording permission survives rebuilds. Otherwise sign ad-hoc.
if [[ -n "${SIGN_IDENTITY:-}" ]]; then
  echo "==> codesign as $SIGN_IDENTITY"
  # Sign each executable explicitly: --deep can fail on nested universal
  # tools (ffmpeg) with errSecInternalComponent for local identities.
  for bin in ffmpeg ffprobe SnagCapture Snag; do
    f="$STAGE/Contents/MacOS/$bin"
    [[ -f "$f" ]] || continue
    codesign --force --options runtime --timestamp=none \
      --entitlements build/darwin/entitlements.plist \
      --sign "$SIGN_IDENTITY" "$f"
  done
  codesign --force --options runtime --timestamp=none \
    --entitlements build/darwin/entitlements.plist \
    --sign "$SIGN_IDENTITY" "$STAGE"
else
  echo "==> ad-hoc codesign"
  codesign --force --deep --options runtime --timestamp=none \
    --entitlements build/darwin/entitlements.plist \
    --sign - "$STAGE"
fi

echo "==> dmg"
DMG="$BUILD_DIR/Snag-${VERSION}-universal.dmg"
if [[ "$ARCHS" == "arm64" ]]; then
  DMG="$BUILD_DIR/Snag-${VERSION}-arm64.dmg"
fi
hdiutil create -volname "Snag" -srcfolder "$STAGE" -ov -format UDZO "$DMG"
(cd "$BUILD_DIR" && shasum -a 256 "$(basename "$DMG")" > checksums-macos.txt)
echo "done: $DMG"
cat "$BUILD_DIR/checksums-macos.txt"
