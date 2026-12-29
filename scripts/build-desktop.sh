#!/bin/sh
# Purpose: Build a local desktop companion with the same runtime and packaged UI as the CLI.
# Pattern: Host-only development build, independent of release targets.
# Usage: sh scripts/build-desktop.sh
# Related: scripts/build.ps1, cmd/meca/desktop.go, docs/development.md.
set -eu
cd "$(dirname "$0")/.."
host=$(go env GOHOSTOS)
link_flags="-s -w"
case "$host/$(go env GOHOSTARCH)" in
    darwin/arm64)
        # Keep the compiler, native linker and application metadata on one minimum OS.
        MACOSX_DEPLOYMENT_TARGET=$(plutil -extract LSMinimumSystemVersion raw scripts/desktop/Info.plist)
        export MACOSX_DEPLOYMENT_TARGET
        link_flags="$link_flags -extldflags=-mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"
        ;;
    linux/amd64|linux/arm64) ;;
    *) echo 'Use macOS ARM64, Linux AMD64 or Linux ARM64. On Windows AMD64 use scripts/build.ps1 -Desktop.' >&2; exit 1 ;;
esac
go -C devtools run ./cmd/tsbundle
sh scripts/build-ui.sh
mkdir -p bin
go build -trimpath -tags=godbus_no_tcp -o bin/meca ./cmd/meca
if [ "$host" = darwin ]; then
    bundle=bin/MECA.app/Contents
    mkdir -p "$bundle/MacOS" "$bundle/Resources"
    cp scripts/desktop/Info.plist "$bundle/Info.plist"
    icons=$(mktemp -d)
    trap 'rm -r -- "$icons"' EXIT
    mkdir "$icons/MECA.iconset"
    for size in 16 32 128 256 512; do
        target="$icons/MECA.iconset/icon_${size}x${size}"
        sips -s format png -z "$size" "$size" webui/public/favicon.svg --out "$target.png" >/dev/null
        sips -s format png -z "$((2 * size))" "$((2 * size))" webui/public/favicon.svg --out "$target@2x.png" >/dev/null
    done
    iconutil -c icns "$icons/MECA.iconset" -o "$bundle/Resources/MECA.icns"
    output="$bundle/MacOS/MECA"
else
    output=bin/meca-desktop
fi
go build -trimpath -tags=desktop,production,godbus_no_tcp -ldflags="$link_flags" -o "$output" ./cmd/meca
if [ "$host" = darwin ]; then
    codesign --force --sign - bin/MECA.app
fi
