#!/usr/bin/env bash
# Purpose: Package and exercise the exact candidate without access to publication secrets.
# Pattern: Two joined lanes, with one writer for dist and independent read-only checks.
# Usage: Run from a prepared checkout after building the WebUI and all embedded runtimes.
# Related: .github/workflows/release.yml, scripts/release/build.sh, docs/releases.md.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/targets.sh"

archive_options=${TAR_OPTIONS:-}
public_key=${MECA_RELEASE_PUBLIC_KEY:-}
unset TAR_OPTIONS MECA_RELEASE_PUBLIC_KEY
scratch=$(mktemp -d "${TMPDIR:-/tmp}/meca-accept.XXXXXXXX")
trap 'wait; rm -rf -- "$scratch"' EXIT

phase() {
    local label=$1 start=$SECONDS
    shift
    printf 'Starting %s\n' "$label"
    "$@"
    printf '%s passed in %ds\n' "$label" "$((SECONDS-start))"
    if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
        printf -- '- %s · %ds\n' "$label" "$((SECONDS-start))" >> "$GITHUB_STEP_SUMMARY"
    fi
}

browser() {
    (
        cd webui
        bun run playwright install --no-shell --no-remove chromium
        # The release runner normally has the required shared libraries.
        # Probe the actual pinned channel before changing system packages.
        if [[ ${RUNNER_ENVIRONMENT:-} == github-hosted && ${RUNNER_OS:-} == Linux ]] && ! node --input-type=module -e '
            import { chromium } from "@playwright/test";
            const browser = await chromium.launch({ channel: "chromium" });
            await browser.close();'; then
            bun run playwright install-deps chromium
        fi
        bun run test:e2e:smoke --workers=2
    )
}

dependencies() {
    go mod verify
    go tool -modfile=devtools/go.mod govulncheck -tags=godbus_no_tcp ./...
    local platform
    for platform in "${release_targets[@]}"; do
        gzip -dc "internal/tools/codemode/tscompiler/ts7_$platform.gz" > "$scratch/worker"
        go tool -modfile=devtools/go.mod govulncheck -mode=binary "$scratch/worker"
    done
}

(
    phase 'Chromium smoke tests' browser
    phase 'Product and compiler dependencies' dependencies
) &
checks=$!

phase 'Release archives' env TAR_OPTIONS="$archive_options" MECA_RELEASE_PUBLIC_KEY="$public_key" \
    bash scripts/release/build.sh "$@"
host=$(go env GOHOSTOS)_$(go env GOHOSTARCH)
host=${host/darwin/macos}
# Read the new manifest, never a leftover archive from an older local run.
archive=$(awk -v suffix="_$host.tar.gz" 'substr($2,length($2)-length(suffix)+1)==suffix {print $2}' dist/checksums.txt)
if [[ -z "$archive" || "$archive" == */* || "$archive" == *$'\n'* ]]; then
    echo "Expected one packaged CLI for $host." >&2
    exit 1
fi
ln -s "$PWD/dist/$archive" "$scratch/release.tar.gz"
tar -xOzf "$scratch/release.tar.gz" meca > "$scratch/meca"
chmod 700 "$scratch/meca"
phase 'Integrated Go, install and upgrade tests' env MECA_TEST_RELEASE_DIR="$scratch" go test -tags=godbus_no_tcp ./...
wait "$checks"
