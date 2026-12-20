# Development guide

Run commands from the repository root. See [architecture](../SYSTEM.md) for package responsibilities and [contributing](../CONTRIBUTING.md) for the contribution policy.

## Source builds

Use Go 1.27.5 or later. Building the embedded UI also requires Bun 1.4.4 or later.

```sh
# Generate the embedded compiler and search executables before Go builds or tests.
go -C devtools run ./cmd/tsbundle
mkdir -p bin

sh scripts/build-ui.sh
go build -tags=godbus_no_tcp -trimpath -o bin/meca ./cmd/meca
```

The [compiler builder](../devtools/cmd/tsbundle/main.go) verifies the pinned [Microsoft TypeScript compiler](https://github.com/microsoft/TypeScript/tree/release-7.0/tsc) module checksum and builds [MECA’s compiler entry point](../devtools/cmd/tsbundle/worker.go) in a disposable copy of the upstream Go module. The worker uses the product’s `golang.org/x/text` and `golang.org/x/sync` pins. Run the generator again after changing those pins, the worker, Go toolchain or TypeScript revision. Use `-all` for cross-platform builds. The generator writes ignored, target-specific assets into [tscompiler](../internal/tools/codemode/tscompiler/).

The same command runs the [search bundler](../devtools/cmd/tsbundle/search.go). It verifies the pinned ripgrep and ast-grep release archives against SHA-256 digests and embeds only the executable for the selected platform. When updating these pins, verify the release assets, target architectures and license notices. The build cache is under the OS user cache directory in `meca-build`.

The worker uses the TS7 scanner, type checker and diagnostic writer. Keep strict inference for evolving arrays and limit annotation exceptions to script locals. Derive tool hints from the active declarations and resolved symbols. When updating the pin, verify the upstream license and notices, all target builds, diagnostic locations and tool signatures. The runtime uses a virtual filesystem and accepts no project configuration or plugins.

The `tui` and `server` build tags isolate adapters for development checks without frontend assets. Release builds use `godbus_no_tcp` and embed the WebUI.

## Change verification

Group checks by feature and extend the nearest useful case. Test public rules at unit level, boundary contracts with minimal integration fixtures and essential user journeys end to end. Keep each regression at the simplest level that catches it. Preserve concurrency, security and recovery checks. Avoid duplicating assertions across levels or testing incidental text and styling.

Use the smallest feature check that covers the behavior, then run the shared checks for changes that cross packages. Reuse current evidence and keep live trials separate from the routine suite.

| Command | Scope |
| --- | --- |
| `sh scripts/test/check.sh agent` | Agent and team requests, execution, process memory and skill discovery |
| `sh scripts/test/check.sh tools` | Tools, file scopes, file views and media |
| `sh scripts/test/check.sh provider` | Providers, external host and redaction |
| `sh scripts/test/check.sh server` | Server, browser adapters and HTTP encoding |
| `sh scripts/test/check.sh storage` | Storage, migrations and original content |
| `sh scripts/test/check.sh tui` | Terminal, commands and search |
| `sh scripts/test/check.sh config` | Configuration, installation and upgrade |
| `sh scripts/test/check.sh unit` | Default shared Go suite with the server build tag and short tests |
| `sh scripts/test/check.sh race` | Shared concurrent ownership checks |
| `sh scripts/test/check.sh scripts` | Documentation links and runner cleanup |
| `sh scripts/test/check.sh web` | Build and embed the UI, run units, host replay and Astryx Doctor |
| `sh scripts/test/check.sh browser` | Required Chromium smoke tests against the current embedded UI |
| `sh scripts/test/check.sh browser files` | One [browser feature](../webui/e2e/). Use `all` for all behavior cases |

For Go changes, format edited files and run the relevant builds. Run these checks with the server build tag from a source checkout.

```sh
GOFLAGS=-tags=godbus_no_tcp,server go vet ./...
GOFLAGS=-tags=godbus_no_tcp,server go tool -modfile=devtools/go.mod staticcheck ./...
go -C devtools run ./cmd/diagnosticscheck -C=.. ./...
```

Use [pinned development tools](../devtools/go.mod) for dependency and dead-code reviews. Check build tags, platform-specific paths and tests before removing a symbol.

Test a user action or public contract and its observable outcome. Include meaningful failure, security, cancellation and cleanup paths. Use local fixtures for providers and remote tools. Keep timings, allocation counts, internal object identity and visual snapshots out of functional checks.

### Tool input acceptance

The owning catalog defines arguments and execution limits. Code Mode exposes these contracts to the model. Use the same bounds for schemas and runtime checks. Report rejected fields together without quoting their values. Test invalid inputs before effects and preserve exact JSON values across display and transport.

### MCP discovery and inspection

[Method definitions](../internal/mcp/methods.go) supply the model actions, inspector choices and metadata classification. The [workspace index](../internal/mcp/index.go) checks current registrations before execution. Verify that shared discovery avoids duplicate reads, stale registrations fail and refreshed settings replace omitted fields.

```sh
go test -race -tags=godbus_no_tcp,server ./internal/mcp ./internal/tools/local ./internal/agent/run
go test -tags=godbus_no_tcp,tui ./internal/tui/session -run TestMCP
```

## Embedded WebUI

Follow the [design contract](../webui/DESIGN.md). Edit theme and icon sources. The build prepares the [runtime patches](../webui/patches/README.md), installs dependencies and embeds the generated assets.

For frontend work, initialize dependencies before running checks or starting Vite. Repeat `deps` after a dependency or patch change.

```sh
bun run --cwd webui deps
bun run --cwd webui verify
bun run --cwd webui dev
```

Build the embedded UI before running browser checks. The Chromium project uses a standard local Chrome Stable installation when available. CI and runs with `PLAYWRIGHT_BROWSERS_PATH` use Playwright-managed browsers. Missing managed browsers are downloaded on first use, so a cold cache requires network access.

```sh
sh scripts/test/check.sh web
sh scripts/test/check.sh browser
```

Use the relevant browser feature checks for navigation, keyboard input, streaming and recovery. Check narrow layouts and reduced motion when presentation changes.

## Performance and long-lived resources

### Performance change criteria

Compare the same inputs, build settings and environment. Measure elapsed time, allocation volume, retained memory and process RSS separately. Include cold and repeated use, large inputs and cancellation. Confirm that workers, subscriptions and subprocesses stop when their owner closes.

For storage changes, verify round trips and recovery with `go test ./internal/storage/...`. For UI changes, check interaction latency, scroll position and retained views during streaming. Distinguish local work from model and network latency.

### PGO build ownership

Use [the profile script](../scripts/performance/pgo.sh) for a representative workload. Check the effect on the target platform before using the profile. Keep local profiles untracked.

## External host verification

Build the server and run the [reference host](host.md#connection-and-request-sequence) for a local integration check. Verify registration, cancellation and reconnect without repeating completed effects.

```sh
go test -race -tags=server,godbus_no_tcp ./internal/host ./internal/provider/external ./internal/tools/external ./internal/commands/server ./internal/serverapi
go test -race -tags=server,godbus_no_tcp ./cmd/meca -run '^TestExternalHost' -count=1
```

[Release procedure](releases.md) · [Distribution notices](../THIRD_PARTY_NOTICES.md)
