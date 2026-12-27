#!/usr/bin/env bash
# Purpose: Verify the three platform archives, checksums, notices and build settings.
# Pattern: Sourced offline artifact gate.
# Usage: publish.sh supplies a validated tag; the caller cleans release_stage and consumes release_assets after success.
# Related: scripts/release/publish.sh, scripts/release/publish_test.go, scripts/release/build.sh.

verify_release_artifacts() {
    local release_tag=$1
    local release_version=${release_tag#v}
    local release_archive release_metadata release_members release_platform release_system release_architecture
    local -a release_archives
    release_archives=()
    for release_platform in linux_amd64 linux_arm64 macos_arm64; do
        release_archives+=("meca_${release_version}_${release_platform}.tar.gz")
    done
    if [[ $(awk '{ print $2 }' dist/checksums.txt | LC_ALL=C sort) != $(printf '%s\n' "${release_archives[@]}" | LC_ALL=C sort) ]]; then
        printf 'Release checksums must describe exactly the three expected archives.\n' >&2
        return 1
    fi
    (cd dist && sha256sum --check checksums.txt) || return
    mkdir -p .cache || return
    release_stage=$(mktemp -d .cache/release-verify.XXXXXX) || return
    release_assets=(dist/checksums.txt)
    release_members=$(printf '%s\n' LICENSE NOTICE THIRD_PARTY_NOTICES.md WORKERD_LICENSE TYPESCRIPT_LICENSE TYPESCRIPT_NOTICE.txt WEBUI_THIRD_PARTY_NOTICES.txt meca | LC_ALL=C sort)
    for release_archive in "${release_archives[@]}"; do
        release_platform=${release_archive#"meca_${release_version}_"}
        release_platform=${release_platform%.tar.gz}
        release_system=${release_platform%_*}
        release_architecture=${release_platform##*_}
        if [[ "$release_system" == macos ]]; then release_system=darwin; fi
        if [[ $(tar -tzf "dist/$release_archive" | LC_ALL=C sort) != "$release_members" ]]; then
            printf 'Release archive is missing its binary or license notices: %s\n' "$release_archive" >&2
            return 1
        fi
        tar -xOzf "dist/$release_archive" meca > "$release_stage/meca" || return
        if ! release_metadata=$(go version -m "$release_stage/meca"); then
            printf 'Cannot read Go build metadata: %s\n' "$release_archive" >&2
            return 1
        fi
        if ! awk -v target_os="$release_system" -v architecture="$release_architecture" '
            $1 == "build" && $2 ~ /^-tags=/ {
                count = split(substr($2, 7), tags, ",")
                for (i = 1; i <= count; i++) {
                    if (tags[i] == "godbus_no_tcp") found = 1
                    if (tags[i] == "tui") tui = 1
                    if (tags[i] == "server") server = 1
                }
            }
            $1 == "build" && $2 == "GOOS=" target_os { os = 1 }
            $1 == "build" && $2 == "GOARCH=" architecture { arch = 1 }
            $1 == "build" && $2 == "CGO_ENABLED=0" { static = 1 }
            END { exit !found || !os || !arch || !static || tui || server }
        ' <<< "$release_metadata"; then
            printf 'Release binary has missing or conflicting platform or distribution build settings: %s\n' "$release_archive" >&2
            return 1
        fi
        release_assets+=("dist/$release_archive")
    done
}
