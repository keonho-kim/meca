#!/usr/bin/env bash
# Purpose: Publish verified current-main artifacts under the existing same-day tag lease.
# Pattern: Release publication boundary.
# Usage: GitHub Actions supplies its commit, repository, token and prepared version outputs.
# Related: scripts/release/prepare.sh, scripts/release/artifacts.sh, .github/workflows/release.yml, docs/release-notes.md.
set -euo pipefail

: "${GITHUB_REPOSITORY:?Repository is required}"
: "${GITHUB_SHA:?Build commit is required}"
: "${GITHUB_STEP_SUMMARY:?Step summary file is required}"
: "${GH_TOKEN:?GitHub authentication is required}"
: "${MECA_RELEASE_TAG:?Prepared release tag is required}"
if [[ ! ${MECA_PREVIOUS_TAG+x} || ! "$MECA_RELEASE_TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]{8}$ ]]; then
    printf 'A valid prepared release tag and previous tag state are required.\n' >&2
    exit 1
fi
release_tag=$MECA_RELEASE_TAG
release_commit=$(git rev-parse HEAD)
if [[ "$release_commit" != "$GITHUB_SHA" || $(git rev-parse "$release_tag^{commit}") != "$GITHUB_SHA" ]]; then
    printf 'Prepared tag and checkout must match the built commit.\n' >&2
    exit 1
fi

release_refs=$(git -c 'credential.helper=!gh auth git-credential' ls-remote origin refs/heads/main "refs/tags/$release_tag")
release_main=$(awk '$2 == "refs/heads/main" { print $1 }' <<< "$release_refs")
release_previous=$(awk -v ref="refs/tags/$release_tag" '$2 == ref { print $1 }' <<< "$release_refs")
if [[ "$release_main" != "$GITHUB_SHA" ]]; then
    printf 'A newer main commit is available; skipping this release.\n'
    exit 0
fi
if [[ "$release_previous" != "$MECA_PREVIOUS_TAG" ]]; then
    printf 'The release tag changed after preparation; rerun against its current state.\n' >&2
    exit 1
fi

release_stage=
trap '[ -z "$release_stage" ] || rm -rf -- "$release_stage"' EXIT
source "$(dirname "${BASH_SOURCE[0]}")/artifacts.sh"
verify_release_artifacts "$release_tag"
manifest=(dist/checksums.txt)
if [[ -n "${MECA_RELEASE_PUBLIC_KEY:-}" ]]; then
    go -C devtools run ./cmd/signrelease
    manifest+=(dist/checksums.txt.minisig)
fi

# Use the already verified archive hashes. Only the small manifest files
# need hashing here. Treat names from the remote as data, never as arguments.
expected="$release_stage/expected"
{
    cat dist/checksums.txt
    (cd dist && "${release_sha[@]}" -- "${manifest[@]#dist/}")
} | awk '{printf "%s\tsha256:%s\n", $2, $1}' > "$expected"

read_release() {
    gh release view "$release_tag" --repo "$GITHUB_REPOSITORY" --json isImmutable,assets \
        --jq '.isImmutable, (.assets[] | select(.state=="uploaded" and .digest!=null) | [.name,.digest] | @tsv)'
}

release_error=$release_stage/api-error
release_exists=true
# Resolve drafts left by interrupted publication. Authentication failures are fatal.
if remote=$(read_release 2>"$release_error"); then
    if [[ ${remote%%$'\n'*} != false ]]; then
        printf 'Daily release updates require a mutable GitHub release.\n' >&2
        exit 1
    fi
elif grep -Fxq 'release not found' "$release_error"; then
    remote=
    release_exists=false
else
    cat "$release_error" >&2
    exit 1
fi

git -c 'credential.helper=!gh auth git-credential' push \
    "--force-with-lease=refs/tags/$release_tag:$release_previous" origin "refs/tags/$release_tag:refs/tags/$release_tag"
if [[ "$release_exists" == false ]]; then
    gh release create "$release_tag" --repo "$GITHUB_REPOSITORY" --draft --verify-tag --title "MECA $release_tag" --notes-file docs/release-notes.md
fi
# An interrupted retry only sends missing or changed bytes. Upload the
# manifest after the archives so a failed transfer cannot advertise new hashes.
uploaded=0
upload_changed() {
    local file line
    local -a pending
    pending=()
    for file in "$@"; do
        line=$(awk -v name="${file##*/}" '$1 == name {print}' "$expected")
        if [[ -z "$line" ]]; then
            echo "Missing local digest for $file" >&2
            return 1
        fi
        if ! grep -Fxq -- "$line" <<< "$remote"; then
            pending+=("$file")
        fi
    done
    if (( ${#pending[@]} )); then
        gh release upload "$release_tag" "${pending[@]}" --clobber --repo "$GITHUB_REPOSITORY"
        uploaded=$((uploaded+${#pending[@]}))
    fi
}
upload_changed "${release_assets[@]}"
upload_changed "${manifest[@]}"
if (( uploaded )); then
    remote=$(read_release)
fi
while IFS= read -r line; do
    if ! grep -Fxq -- "$line" <<< "$remote"; then
        echo "GitHub did not confirm the expected digest for ${line%%$'\t'*}." >&2
        exit 1
    fi
done < "$expected"

gh release edit "$release_tag" --repo "$GITHUB_REPOSITORY" --draft=false --latest --title "MECA $release_tag" --notes-file docs/release-notes.md
printf 'Published [MECA %s](https://github.com/%s/releases/tag/%s) for macOS ARM64 and Linux AMD64/ARM64.\n' \
    "$release_tag" "$GITHUB_REPOSITORY" "$release_tag" >> "$GITHUB_STEP_SUMMARY"
printf 'Uploaded %d assets, reused %d verified assets.\n' "$uploaded" "$(($(wc -l < "$expected")-uploaded))" >> "$GITHUB_STEP_SUMMARY"
