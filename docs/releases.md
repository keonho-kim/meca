# Releases

Download a [release](https://github.com/keonho-kim/meca/releases/latest) for your platform. Check its SHA-256 against `checksums.txt` before extraction. Follow the [installation, upgrade and removal guide](cli.md#installation-upgrade-and-removal).

## Release archives

Every archive bundles TypeScript 7, Cloudflare workerd, ripgrep, ast-grep and RTK OSS in `meca` and includes `TYPESCRIPT_LICENSE`, `TYPESCRIPT_NOTICE.txt` and `WORKERD_LICENSE` alongside MECA’s notices.

[The release builder](../scripts/release/build.sh) uses Go, tar and SHA-256 to produce three archives named `meca_<version>_<platform>.tar.gz`. Each includes the CLI, terminal, API, embedded WebUI and license notices.

| Platform suffix | Target |
| --- | --- |
| `macos_arm64` | Apple Silicon Mac |
| `linux_arm64` | Linux or WSL on ARM64 |
| `linux_amd64` | Linux or WSL on AMD64 |

The [upstream workerd build](https://github.com/cloudflare/workerd#readme) targets macOS 13.5+ and Linux with glibc 2.35+. AMD64 requires SSE4.2 and CLMUL. ARM64 requires CRC instructions (ARMv8.1-A). Allow about 150 MiB of free space for the extracted workerd executable in addition to the application and other tools.

Use `shasum -a 256 <archive>` on macOS or `sha256sum <archive>` on Linux and compare the digest with the matching filename in `checksums.txt`. Extract only a matching archive. macOS binaries are unsigned by Apple Developer ID and are not notarized.

Run `./meca install` from the extracted directory. Code Mode needs write and execute access under `~/.meca/runtime/`. Browser automation has a [separate installation step](codemode.md#browser-tools).

## Signed checksums

To require signatures, configure the repository variable `MECA_RELEASE_PUBLIC_KEY` with the single-line Minisign public key and the secrets `MECA_RELEASE_PRIVATE_KEY` and `MECA_RELEASE_PASSWORD` with the encrypted signing key and passphrase. The builder pins the public key in each executable. The publication job signs `checksums.txt` and verifies `checksums.txt.minisig` against the same key before upload.

A pinned updater rejects missing or invalid signatures before extracting any archive. Builds without a configured key verify SHA-256 only. Keep the signing key available for all updates consumed by pinned clients.

## Version rules

Tags use `v<major>.<minor>.<YYYYMMDD>`. The [version file](../.release-version) sets the major and minor numbers. Automatic publication uses the date in Asia/Seoul. A same-day release refreshes that tag and its assets.

## Automatic publication

1. Update [release notes](release-notes.md) for the current capabilities and operating constraints. Check the diff, upstream branch and existing release.
2. Run the [applicable checks](development.md#change-verification). A push to `main` starts the serialized [release workflow](../.github/workflows/release.yml). Use manual dispatch only when necessary.
3. Monitor the single Ubuntu release job. It restores [verified runtimes](development.md#runtime-cache) or builds missing assets for all three targets, checks the embedded compilers, builds the WebUI once, runs the integrated Go tests including installation and upgrade, checks dependencies and runs the Chromium smoke cases. It then packages and verifies the archives before publishing.
4. Verify public visibility, tag commit and notes. Confirm all three platform archives and `checksums.txt`. For signed builds, verify `checksums.txt.minisig` is present. Check the [archive verification](../scripts/release/artifacts.sh) result.
5. If publication stops, inspect the workflow, remote tag, draft and uploaded assets before retrying. A superseded run can skip publication. Verify that the public commit includes the intended changes before removing merged branches.

The [development checks](development.md#ci-coverage) run separately. When pushing directly to `main`, run the relevant development checks before the push. The release job does not wait for macOS, Docker or randomized fuzzing.

Release archives use the commit timestamp and normalized ownership so identical inputs produce comparable checksums on the same runner image. Compiler vulnerability checks, archive verification and configured signatures still run on a cache hit.

A same-day retry replaces the three named archives, checksum manifest and configured signature. It leaves other assets untouched. The publication script checks the current remote commit and tag, uses a tag lease, and publishes the release only after all uploads succeed.

## Local verification

Run these commands from the repository root. They require Bash, Go, Bun, tar and either `sha256sum` or `shasum`.

```sh
go -C devtools run ./cmd/tsbundle -all
sh scripts/build-ui.sh
bash scripts/release/build.sh
```

With no argument the builder writes dated `-snapshot` archives and `checksums.txt` to `dist/`. No tag is created and nothing is uploaded. CI passes the prepared tag to build release archives. Each target builds in its own staging directory. All three builds must succeed before the builder replaces the named outputs and writes the checksum manifest last. Other files in `dist/` are left alone.

Use the [publication script](../scripts/release/publish.sh) and workflow as the authoritative implementation. Test failure recovery with `go test ./scripts/release -run TestPublishRelease`.
