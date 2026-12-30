#!/usr/bin/env bash
# Purpose: Package the three integrated MECA binaries and their required notices.
# Pattern: Build in isolated directories, then publish the checksum manifest last.
# Usage: bash scripts/release/build.sh [vMAJOR.MINOR.YYYYMMDD] from the repository root.
# Related: scripts/release/prepare.sh, scripts/release/artifacts.sh, docs/releases.md.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/targets.sh"

tag=${1-v$(<.release-version).$(TZ=Asia/Seoul date +%Y%m%d)}
if (( $# > 1 )) || [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]{8}$ ]]; then
    printf 'Usage: bash scripts/release/build.sh [vMAJOR.MINOR.YYYYMMDD]\n' >&2
    exit 2
fi
version=${tag#v}
if (( $# == 0 )); then version+=-snapshot; fi

umask 022
mkdir -p dist
stage=$(mktemp -d dist/.package.XXXXXXXX)
trap 'wait; rm -rf -- "$stage"' EXIT
export CGO_ENABLED=0 COPYFILE_DISABLE=1
ldflags="-s -w -X github.com/keonho-kim/meca/internal/commands/upgrade.releaseKey=${MECA_RELEASE_PUBLIC_KEY:-}"

package_target() {
    local target=$1
    local archive="meca_${version}_${target/darwin/macos}.tar.gz"
    local files="$stage/$target"
    printf 'Building %s\n' "$archive"
    mkdir "$files"
    cp LICENSE NOTICE docs/THIRD_PARTY_NOTICES.md "$files/"
    cp internal/tools/codemode/workerd/LICENSE "$files/WORKERD_LICENSE"
    cp internal/tools/codemode/tscompiler/LICENSE "$files/TYPESCRIPT_LICENSE"
    cp internal/tools/codemode/tscompiler/NOTICE.txt "$files/TYPESCRIPT_NOTICE.txt"
    cp webui/dist/THIRD_PARTY_NOTICES.txt "$files/WEBUI_THIRD_PARTY_NOTICES.txt"
    GOOS=${target%_*} GOARCH=${target#*_} go build -tags=godbus_no_tcp -trimpath \
        -ldflags "$ldflags" -o "$files/meca" ./cmd/meca
    # Keep local file provenance and other extended attributes out of archives.
    (cd "$files" && LC_ALL=C tar --no-xattrs -czf "../$archive" -- *)
}

workers=()
for target in "${release_targets[@]}"; do
    package_target "$target" &
    workers+=("$!")
done
for pid in "${workers[@]}"; do wait "$pid"; done
(
    cd "$stage"
    "${release_sha[@]}" -- *.tar.gz
) > "$stage/checksums.txt"
mv "$stage"/*.tar.gz dist/
mv "$stage/checksums.txt" dist/
