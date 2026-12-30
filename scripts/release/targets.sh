#!/usr/bin/env bash
# Purpose: Define the supported CLI release platforms and checksum utility once.
# Pattern: Shared Bash data for packaging, validation and publication.
# Usage: Source from a release script. Platform names use Go's GOOS_GOARCH format.
# Related: scripts/release/build.sh, scripts/release/artifacts.sh, scripts/release/validate.sh.
release_targets=(linux_amd64 linux_arm64 darwin_arm64)
release_sha=(sha256sum)
if ! command -v sha256sum >/dev/null; then
    release_sha=(shasum -a 256)
fi
