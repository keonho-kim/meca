#!/usr/bin/env bash
# Purpose: Verify the three platform archives, checksums, notices and build settings.
# Pattern: Sourced offline artifact gate.
# Usage: publish.sh supplies a validated tag; the caller cleans release_stage and consumes release_assets after success.
# Related: scripts/release/publish.sh, scripts/release/publish_test.go, scripts/release/build.sh.

source "$(dirname "${BASH_SOURCE[0]}")/targets.sh"

verify_platform() {
    local release_platform=$1 release_archive=$2 release_metadata release_system release_architecture
    release_system=${release_platform%_*}
    release_architecture=${release_platform##*_}
    local members
    members=$(tar -tzf "dist/$release_archive" | LC_ALL=C sort) || return
    if [[ "$members" != "$release_members" ]]; then
        printf 'Release archive is missing its binary or license notices: %s\n' "$release_archive" >&2
        return 1
    fi
    tar -xOzf "dist/$release_archive" meca > "$release_stage/$release_platform" || return
    if ! release_metadata=$(go version -m "$release_stage/$release_platform"); then
        printf 'Cannot read Go build metadata: %s\n' "$release_archive" >&2
        return 1
    fi
    if ! awk -v target_os="$release_system" -v architecture="$release_architecture" '
        $1 == "build" && $2 ~ /^-tags=/ {
            count = split(substr($2, 7), tags, ",")
            for (i = 1; i <= count; i++) {
                if (tags[i] == "godbus_no_tcp") found = 1
                if (tags[i] == "tui" || tags[i] == "server" || tags[i] == "desktop") variant = 1
            }
        }
        $1 == "build" && $2 == "GOOS=" target_os { os = 1 }
        $1 == "build" && $2 == "GOARCH=" architecture { arch = 1 }
        $1 == "build" && $2 == "CGO_ENABLED=0" { static = 1 }
        END { exit !found || !os || !arch || !static || variant }
    ' <<< "$release_metadata"; then
        printf 'Release binary has missing or conflicting platform or distribution build settings: %s\n' "$release_archive" >&2
        return 1
    fi
}

verify_release_artifacts() {
    local release_version=${1#v} platform index pid failed=0
    local -a archives workers
    archives=()
    workers=()
    for platform in "${release_targets[@]}"; do
        archives+=("meca_${release_version}_${platform/darwin/macos}.tar.gz")
    done
    if [[ $(awk '{ print $2 }' dist/checksums.txt | LC_ALL=C sort) != $(printf '%s\n' "${archives[@]}" | LC_ALL=C sort) ]]; then
        printf 'Release checksums must describe exactly the expected archives.\n' >&2
        return 1
    fi
    (cd dist && "${release_sha[@]}" --check checksums.txt) || return
    mkdir -p .cache || return
    release_stage=$(mktemp -d .cache/release-verify.XXXXXX) || return
    release_assets=()
    local release_members
    release_members=$(printf '%s\n' LICENSE NOTICE THIRD_PARTY_NOTICES.md WORKERD_LICENSE TYPESCRIPT_LICENSE TYPESCRIPT_NOTICE.txt WEBUI_THIRD_PARTY_NOTICES.txt meca | LC_ALL=C sort)
    for index in "${!release_targets[@]}"; do
        verify_platform "${release_targets[index]}" "${archives[index]}" &
        workers+=("$!")
        release_assets+=("dist/${archives[index]}")
    done
    for pid in "${workers[@]}"; do
        wait "$pid" || failed=1
    done
    return "$failed"
}
