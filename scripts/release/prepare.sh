#!/usr/bin/env bash
# Purpose: Validate the explicit release series and prepare a local dated tag without changing GitHub.
# Pattern: Release preparation boundary.
# Usage: Pass --remote on CI for a shallow checkout. Outputs go to GitHub Actions.
# Related: .release-version, .github/workflows/release.yml, scripts/release/publish.sh.
set -euo pipefail

release_series=$(<.release-version)
if [[ ! "$release_series" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
    printf '.release-version must explicitly contain major.minor, for example 0.0.\n' >&2
    exit 1
fi
release_day=$(TZ=Asia/Seoul date +%Y%m%d)
release_tag="v${release_series}.${release_day}"

if [[ $# == 1 && ${1:-} == --remote ]]; then
    # A one-commit checkout needs just two remote refs. Keep the observed tag
    # object (including an annotated tag) as the lease until publication.
    refs=$(git -c 'credential.helper=!gh auth git-credential' ls-remote origin refs/heads/main "refs/tags/$release_tag")
    main=$(awk '$2 == "refs/heads/main" {print $1}' <<< "$refs")
    if [[ -z "$main" || $(git rev-parse HEAD) != "${GITHUB_SHA:?Build commit is required}" ]]; then
        echo 'Cannot verify the checkout against main.' >&2
        exit 1
    fi
    if [[ "$main" != "$GITHUB_SHA" ]]; then
        echo 'A newer main commit is available. No release work is needed.' >&2
        exit 0
    fi
    release_previous=$(awk -v ref="refs/tags/$release_tag" '$2 == ref {print $1}' <<< "$refs")
elif (( $# == 0 )); then
    release_previous=$(git rev-parse --verify --quiet "refs/tags/$release_tag" || true)
else
    echo 'Usage: bash scripts/release/prepare.sh [--remote]' >&2
    exit 2
fi
git tag --force "$release_tag" HEAD >/dev/null
printf 'tag=%s\nprevious=%s\n' "$release_tag" "$release_previous"
