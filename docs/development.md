# Development guide

Run commands from the repository root. See [contributing](CONTRIBUTING.md) for the contribution policy.

## Source builds

Use Go 1.27.5 or later. Building the embedded UI also requires Bun 1.5.0 or later.

```sh
# Generate the embedded compiler, workerd, search executables and RTK OSS before Go builds or tests.
go -C devtools run ./cmd/tsbundle
mkdir -p bin

sh scripts/build-ui.sh
go build -tags=godbus_no_tcp -trimpath -o bin/meca ./cmd/meca
```

### Interface messages

The [shared Go catalog](../internal/locale/catalog.go) serves terminal, CLI and native desktop presentation. Put translated text in the corresponding locale files under `internal/locale/messages`. Use `Language.Text` for labels and `Language.Format` for parameterized messages. Localize registered, static error templates at the presentation boundary. Keep diagnostic identifiers, provider responses, user data and path values intact.

The [WebUI catalog](../webui/src/shared/i18n/catalogs.ts) loads Astryx and MECA messages together. Use ICU arguments and plural forms. Keep tool effect names and argument meanings aligned with the Go catalog. Exercise singular and plural counts, non-English number formatting, narrow layouts and language changes with an unsaved draft. Run `sh scripts/test/check.sh tui` and the [WebUI checks](#embedded-webui).

### Desktop automation checks

The [extension catalog](../internal/commands/extensions/catalog.go) owns platform availability, order and dependencies for the installer and native app. Interactive terminal workspaces leave native control disabled for the root session and every delegated executor. The [desktop bundle](../internal/tools/desktop/bundle/install.go) owns verified host binaries. The [VM provider](../internal/tools/desktop/vm/template_darwin.go) owns template setup and activation. An executor may start a [disposable clone](../internal/tools/desktop/vm/clone_darwin.go) only for an explicitly selected guest. Browser and desktop workflows use the [same session gate](../internal/runtime/surface/gate.go) for actions, opportunistic previews and shutdown.

The [native app tool](desktop-tools.md) has an independent lifetime from the Wails shell. Test against a disposable profile. On Linux install the desktop extension and GTK 3 Python bindings, then run `MECA_TEST_DESKTOP="$HOME/.meca" go test -count=1 -run TestIndependentDisplays ./internal/tools/desktop`. In a container use an init process. On an interactive Windows AMD64 test host, compile the [test form](../scripts/test/desktop-window.cs), set `MECA_TEST_DESKTOP_APP` to its absolute path and `MECA_TEST_DESKTOP` to the installed state directory. Check the default private desktop and the explicit `MECA_DESKTOP=project` mode. On GitHub Actions the test form reports the name of its actual Win32 desktop. The test checks both UI Automation results and each process’s saved value, then closes one worker and checks the other. Both agents reopen their sessions after teardown. The install check repeats this scenario using the verified desktop extension from the installed profile. Do not grant permissions on a developer's behalf.

For a same-origin collaboration test, set `MECA_BROWSER_NATIVE_AGENT` and `MECA_BROWSER_EXECUTABLE` to the installed helper and an isolated test Chrome. Run `go test -count=1 -run '^TestNative(Group|Browser)$' ./internal/tools/browser`. Verify a surviving peer can still change its page after another peer releases its browser context.

The [native room controller](../internal/desktop/monitor/room.go) owns automatic window opening. The [surface registry](../internal/runtime/surface/registry.go) publishes view changes without retaining images. The [monitor endpoint](../internal/serverapi/ui_monitor.go) requires an authenticated local native window. It admits two captures at a time. The [gallery](../webui/src/pages/monitor/ui/room.tsx) subscribes to one list of changes and requests images only for visible tiles. Keep the browser viewer scoped to its conversation. Exercise both with `bun run --cwd webui test:e2e e2e/tools/` after building the embedded UI. In a desktop smoke test, use two surfaces, focus one, close and reopen the room, toggle the preference and verify that the last surface closing releases the window.

### Desktop source build

The desktop companion uses [Wails v3](https://github.com/wailsapp/wails/releases/tag/v3.2.0). It shares the embedded WebUI, local agent engine and server transport with the CLI. The default build does not link Wails. The desktop build is local only. The installer and release pipeline continue to handle the CLI independently.

| Host | Required components | Build |
| --- | --- | --- |
| macOS ARM64 | macOS 13 or later, Xcode Command Line Tools, system WebKit | `sh scripts/build-desktop.sh` |
| Linux AMD64 or ARM64 | GCC, pkg-config, GTK4 and WebKitGTK 6.0 development packages, desktop session bus | `sh scripts/build-desktop.sh` |
| Windows AMD64 | Go, Bun and the WebView2 Runtime | `.\scripts\build.ps1 -Desktop` |

On Ubuntu 24.04, install `build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`. Build on the target OS. Keep the system WebView sandbox enabled. The macOS script produces a locally ad-hoc-signed bundle. Public distribution, notarization and platform installers are outside this build.

The [launcher](../internal/runtime/launch/tickets.go) issues links. The [HTTP adapter](../internal/serverapi/ui_local.go) can only redeem them. Keep [local and remote login](server.md#browser-integration) on the same cookie lifecycle.

The [desktop entry](../cmd/meca/desktop.go) runs the native event loop on the main thread. Its shutdown hook cancels and joins the runtime before the OS can exit. [Window management](../internal/desktop/shell/windows.go) stays separate from [session authentication](../internal/serverapi/ui_auth.go). Each new window loads the same `/ui/` with a single-use fragment. The application removes that fragment before constructing the router and exchanges it for an HttpOnly cookie. The grant expires after one minute. Native sessions end with the process or logout. External browser sessions retain the normal expiry and cannot invoke desktop actions.

After building, run `go test -short -tags=godbus_no_tcp,desktop,production ./internal/desktop/... ./internal/serverapi ./internal/commands/startup`. On a disposable profile launch [MECA Desktop](usage.md#desktop-application), open a second window and a browser, and check that all three observe the same project. Start a local task, close the windows, restore the app and verify that the saved answer appears once. Verify that explicit quit during work asks for confirmation. Check file selection, image paste, file mentions, notifications, geometry and display removal on each host.

### Native Windows development

Use a normal Windows account, a local NTFS checkout, Go and Bun. Run these commands from PowerShell. The script builds the embedded WebUI and the Windows AMD64 tools locally. It does not install MECA, change your registry, or publish a release.

```powershell
.\scripts\build.ps1 -Test
.\bin\meca.exe --help
.\bin\meca.exe 'D:\Work\Sample app'
```

Omit `-Test` for a build only. The checks cover real PowerShell launches, cancellation, temporary and persisted data, the terminal, file operations, TS7 and workerd. Windows must allow the test account to create symbolic links for alias fixtures. Use Developer Mode on a test machine if needed. Keep the agent itself unelevated.

Windows supports AMD64 only. To cross-build on another host, first generate the native Windows inputs with `go -C devtools run ./cmd/tsbundle -target windows_amd64`. Then use `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags=godbus_no_tcp -o bin/meca.exe ./cmd/meca` after building the embedded UI. Each of TS7, workerd, RTK, ripgrep, ast-grep and the optional browser helper has its own Windows x64 executable. The `-all` generator still targets only the three published platforms.

[Windows verification](../.github/workflows/windows.yml) runs independently of distribution builds. It runs the source checks on a Windows x64 runner. Only the hosted runner opts into clipboard writes and [desktop integration checks](../scripts/test/windows.ps1), which install a disposable copy, verify startup and PATH ownership, remove that copy and exercise the managed browser. No Windows executable is published.

### Native platform verification

The [platform workflow](../.github/workflows/platforms.yml) runs on pushes to `feat/platform-verification` and supports manual dispatch. It has read-only repository permissions and does not publish binaries. Verify the run's commit before comparing results.

- Windows AMD64 and Linux AMD64/ARM64 run the functional Go profile, the server build, concurrency checks, static analysis and dependency audits. The Go counters cover the host build and CLI subprocesses. The native desktop, browser and Playwright jobs report their own results separately.
- Windows runs the [native installation checks](../scripts/test/windows.ps1), two Windows desktops and the managed Chromium pipe. Linux exercises two independent Xvfb sessions, clipboard transfers, mounted storage and recovery after access is restored. Both test the desktop build and its dependencies.
- All three hosts run the full WebUI suite in Chromium, Firefox and WebKit. Browser fixtures close through a parent-owned pipe so the server can drain requests on each OS. All model responses come from test fixtures.

POSIX installer scripts and executable upgrade handoffs run on their supported hosts. Windows tests verify that the source-only command cannot install a distribution. Archive validation, signature checks and credential selection still run there with local fixtures.

### Operating system boundaries

The CLI, TUI, server, Single, Team and Swarm use the same request and action contracts. The host running MECA chooses the adapters, including for a remote WebUI client.

| Area | Linux and macOS | Native Windows |
| --- | --- | --- |
| Command execution | `/bin/sh -c` in a process group | `pwsh.exe` or inbox Windows PowerShell without profiles. A suspended child joins a kill-on-close Job Object before running. |
| Command inputs | UTF-8, `$MECA_SCRATCH` | UTF-16 encoded command, UTF-8 streams, `$env:MECA_SCRATCH`. Long scripts use a private file and preserve stdin. |
| Runtime and search | Native worker binaries, Unix socket for workerd | Verified x64 PE executables. Workerd chooses a loopback port and reports it through its control pipe. The WebSocket requires a per-process secret. Stdio MCP servers receive a limited Windows environment. |
| Workspace and claims | Native path identity and descriptor-relative access | Drive and selected UNC workspace roots, case-insensitive claims, resolved aliases, device and stream rejection, and handle-relative renames. Search queries stay case-sensitive. |
| Private data | Owner and mode checks, flock, unlinked spill files | Owner and DACL checks, LockFileEx leases and exclusive delete-on-close spill files. State locks use volume and directory identity in the user cache. |
| Durability | Flush file and parent directory | Flush file before publishing the name. Windows has no equivalent directory flush in this path. |
| Resource accounting | Native process and memory counters | Working sets, process snapshots, available physical memory and free disk space. |
| Terminal and desktop | Terminal paste, local platform clipboard and folder picker, `open` or `xdg-open` | Windows Terminal, Unicode text and image clipboard, user locale, native folder dialog and the default URL handler. |
| Browser and WebFetch | Chromium pipes and local system trust | Inherited debugging pipe handles, Chrome or Edge discovery, PE version checks and offline Windows certificate-chain verification. |
| Installation | Shell startup files | Per-user `Path` registration and `meca.exe`. See [CLI maintenance](cli.md#installation). |

For a desktop smoke test, copy and paste non-ASCII text, attach a screenshot with Alt+V, navigate a project on a second drive, cancel a running child and check that a separate process survives. Exercise the optional browser through `install --ext browser` only when network access and a desktop are available.

### Bundled runtimes

Run [tsbundle](../devtools/cmd/tsbundle/main.go) before building. It checks existing files by content, so an unchanged checkout can reuse them. The source installer and test runner call the same generator. The default target is the host. Use `-target linux_arm64` for one cross-build or `-all` for every release target.

- **TypeScript 7** — The builder verifies the pinned [Microsoft compiler](https://github.com/microsoft/TypeScript/tree/v7.1.2/tsc) module checksum and builds [the worker](../devtools/cmd/tsbundle/worker.go) with its [diagnostic formatter](../devtools/cmd/tsbundle/worker_diagnostics.go) in a disposable copy. [Compiler-only imports](../devtools/cmd/tsbundle/deps.go) keep the worker’s dependencies in the [development module](../devtools/go.mod) through `go mod tidy`. The worker uses those versions for `xxh3`, `x/sync`, `x/sys`, `x/text` and Protobuf.
- **Native executables** — The [workerd](../devtools/cmd/tsbundle/workerd.go), [search](../devtools/cmd/tsbundle/search.go) and [RTK OSS](../devtools/cmd/tsbundle/rtk.go) builders verify release archives against pinned SHA-256 digests. Check targets, licenses and notices when updating a pin.

#### Runtime cache

Use `go -C devtools run ./cmd/tsbundle -all -keys` to inspect the two [input fingerprints](../devtools/cmd/tsbundle/cache.go) without generating assets. The output keys include the selected targets. Both groups track the Go version and shared generator sources. When adding a build input, include it in the owning fingerprint.

| Group | Additional inputs |
| --- | --- |
| Compiler | TypeScript module and notice pins, compiler builder, worker sources, compiler wire files, license and notice, development module files, Go experiments and FIPS settings |
| Native | Runtime and search builders, download locations and archive digests |

The generator checks the executable format and architecture when building. A receipt in `.cache/tsbundle/` binds each compressed payload and executable digest to the input fingerprint, name and target. Missing or damaged files rebuild individually. Go embed declarations are generated locally on every run and unchanged files keep their timestamps. The separate `meca-build` directory in the OS user cache holds upstream archives verified against their pinned digests.

The [release action](../.github/actions/runtime-bundle/action.yml) caches only compressed assets and receipts. Read the job summary for actual reuse and generation time, and the action log for transfers. Only restore caches from trusted builds. Receipts detect corruption and stale inputs, not malicious replacement of both the payload and its receipt. If the same corrupt entry keeps returning, evict that exact cache key in GitHub Actions. To force a local rebuild, remove the corresponding receipts before running the generator.

The host exchanges a single [compiler request and result](../internal/tools/codemode/tscompiler/wire/compiler.proto) over stdin and stdout. After a schema change, regenerate the binding with the pinned `protoc-gen-go` and rebuild the bundles.

```sh
wire=internal/tools/codemode/tscompiler/wire
protoc -I "$wire" --go_out="$wire" --go_opt=paths=source_relative compiler.proto
go -C devtools run ./cmd/tsbundle
```

A request can reuse the TypeScript declarations and tool bindings across Team peers with identical capabilities, schemas and channel roles. Each script gets its own worker, agent name, working directory and dispatch callbacks. Rebuild the bindings when capabilities change. Swarm parents resolve controls from the current task state.

The compiler sees an in-memory program with the active declarations. Derive hints from resolved symbols. Preserve full responses for scripts with bindings, nested calls, control flow or computed results. Verify inference, diagnostic locations and tool signatures when changing the compiler. For a sequence of discarded direct awaits, the runtime can close workerd and return its memory reservation before the last host batch waits. A group in `Promise.all` is one batch. A script that needs a reply keeps its isolate through the continuation.

The `tui` and `server` build tags isolate adapters for development checks without frontend assets. Release builds use `godbus_no_tcp` and embed the WebUI.

## Change verification

Group checks by feature and extend the nearest useful case. Test public rules at unit level, boundary contracts with minimal integration fixtures and essential user journeys end to end. Keep each regression at the simplest level that catches it. Preserve concurrency, security and recovery checks. Avoid duplicating assertions across levels or testing incidental text and styling.

Keep input variations with the code that interprets them. For example, test stream framing in the provider and check one final transcript through the runtime. Use [scripted model events](../internal/agent/modeltest/generator.go) for decisions and [host fixtures](../internal/host/hosttest/serve.go) for external calls. The [runtime fixtures](../internal/agent/run/local_fixture_test.go) use isolated projects and journals. Tests in the same runtime package process share the bundled executables in a disposable home.

Use [screen fixtures](../internal/tui/session/fixture_test.go) for keyboard and rendering checks. Use a session fixture when a scenario opens a file, runs tools or persists state. In [browser scenarios](../webui/e2e/fixture.ts), use `openChat` to sign in and create an empty conversation. Drive those steps individually when checking login, restoration or creation. Load the bundled skills only in scenarios that need them.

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
| `sh scripts/test/check.sh coverage` | Go statement coverage across packages and isolated CLI processes |
| `sh scripts/test/check.sh deadcode` | Check the release executable, then all Go packages including tests |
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

Keep simple, rarely used transformations inline at the call site. Extract shared behavior where the same decision or resource lifecycle would otherwise be repeated. Check build tags, interface methods and callbacks before removing an apparent single-use function.

The [pinned Go analyzer](../devtools/go.mod) checks `./cmd/meca` without test entry points, then `-test ./...` in both the product and `devtools` modules for unused packages and test helpers. Findings and analysis errors fail the check. Keep test helpers in `_test.go` or shared test packages. Scope OS-specific code and tests with filename suffixes.

The [integration workflow](../.github/workflows/integration.yml) checks reachability on Linux AMD64 and ARM64 and macOS ARM64. To check another target locally, generate the runtime assets with `go -C devtools run ./cmd/tsbundle -all` first, then run `GOOS=linux GOARCH=arm64 sh scripts/test/check.sh deadcode`.

Use local fixtures for providers and remote tools. Keep timings and allocation counts in [performance checks](#performance-change-criteria). For documentation alone, run `python3 -B scripts/test/documentation.py` and inspect embedded HTML images and command examples separately.

### Functional coverage

After a [source build](#source-builds), run `sh scripts/test/check.sh coverage`. The runner builds a temporary instrumented CLI and merges Go test and child-process counters by source block. It does not call a live model. Use the same commit, target, build tags and integration options for comparisons. A package-local `go test -cover` run misses calls made by other packages and child executables.

- Add `--web` for the Go side of all Playwright scenarios against the current embedded UI. This does not measure JavaScript statements.
- Add `--native` to also run the opt-in headless browser scenarios. Set `MECA_BROWSER_NATIVE_AGENT` and `MECA_BROWSER_EXECUTABLE` to absolute paths to trusted local Agent Browser and Chrome executables. They use a temporary home and loopback fixtures.
- Add `--output /path/to/new.cover` for a Go profile. Inspect it with `go tool cover -func=/path/to/new.cover`. The path must be new.

The product row counts hand-written Go in `cmd/` and `internal/` for this host build. Generated sources and test support have separate rows and remain in the combined profile. Use the missed statements to find untested behavior, especially at trust and recovery boundaries. Keep routine CI independent of the optional browser runs.

### CI coverage

- [Contracts](../.github/workflows/contracts.yml) runs on pull requests and manual dispatch. A new commit supersedes the previous run for that pull request. It covers the server suite, isolated adapter boundaries, source analysis, concurrency, development tools and documentation. Go runs deterministic fuzz seeds with the regular suite. Dispatch Contracts manually to explore new inputs for 5 or 60 seconds per target.
- [Integration](../.github/workflows/integration.yml) runs with Contracts or independently. Linux AMD64 and macOS ARM64 verify the managed browser. Linux AMD64 also builds the embedded UI once for the external-host scenario, frontend checks and Astryx Doctor. Linux ARM64 runs the isolated clipboard and installation recovery tests in Docker.
- [Release](releases.md#automatic-publication) checks the integrated product from the exact main commit. Run `go test -tags=godbus_no_tcp ./...` after building the UI to include local executable and upgrade tests. The [candidate rehearsal](releases.md#local-verification) supplies the host archive and extracted CLI to these tests so both exercise the same packaged build. The release Go cache uses the module checksums and release series. [Runtime cache](#runtime-cache) keys track their own inputs independently.

### Swarm timing

Set `MECA_LOG_LEVEL=debug` and group JSON events by `swarm_id`. Sort by UTC `time`. Assignment 0 is the parent. Use `assignment` and `run_id` to distinguish children, peers and resumed attempts. Join `swarm_phase` send and receive events by `message_id`. The receive event follows the durable context write. `superseded` indicates that a pending decision was discarded before tool execution.

Compare `model_queue`, `request_prepare`, `request_encode`, `response_headers` and `first_output` on the same timeline as tool events, report waits and completion. The intervals can overlap. First output includes provider and transport latency. A successful wait tool admission precedes the actual `wait_start` and `wait_end`. For automatic waits use `collect_start` and `collect_end`. To estimate wall time, reconstruct each generation interval from its end and duration, sort by start and merge overlaps. Separate queueing and first output from the rest of each call. Debug runtime phases include bootstrap, session restoration, first paint, context projection, encoding, response headers, workspace and execution waits. For context projection, count measures unchanged historical messages and bytes measures retained history. Compare provider cache reads independently. Logging is bounded and can drop events under load. Check for gaps against session usage. Coordination diagnostics contain identifiers and counts only.

The `terminal_init` phase includes tcell capability negotiation. MECA skips probing when both `TERM_PROGRAM` and `COLORTERM` are absent. Use `TCELL_NEGOTIATE=auto meca` to request negotiation or `TCELL_NEGOTIATE=disable meca` to suppress it. This can change keyboard, color and mouse detection.

Debug `file_io` events record operation names and argument and result sizes. Correlate these with their parent Code Mode calls. The provider bills the complete request. Tool byte counts do not identify individual charges.

A terminal `request_id` links submission, `input_paint` and `output_paint`. Within one execution, pair `wire_prefix` and `cache_comparison` by `run_id` and `wire_index`. The accepted payload reports matching full 1 KiB blocks as a lower bound, `suffix_bytes_upper` as an upper bound, and the first changed logical message. Compare provider `cache_read`, `cache_write`, `input_tokens` and `output_tokens` separately. Losing repeated cached data can reduce the hit rate and the bill at the same time. A wire estimate does not establish a cache hit. No request bodies or fingerprints are logged.

A `resource_wait` edge links a waiting execution to a holder. If an execution needs capacity to release a workspace held by a process, a cycle yields a pending workspace operation before it runs. Interactive Swarm children leave one model permit available to the parent. Under saturation, an eligible interactive parent has priority for the next opening, then ordinary queue order resumes. Already running requests keep their permits. Assignment limits and worker memory remain independent.

### Task ownership

[Session writers](../internal/storage/sqlite/store.go) acquire ownership before the first effect. Use `OpenWriter` for an existing session or `ClaimSession` for an already opened store. Closing the store releases its writer lock and deletion guard. Keep the store open until all workers have joined.

[Installation leases](../internal/commands/install/lease.go) protect the home directory before opening private state. Skill search only needs the home lease. Only uninstall can resume interrupted removal.

The [workspace](../internal/runtime/workspace/workspace.go) owns MCP connections across terminal, headless and server conversations. It borrows the browser engine and credential vault. Each session or delegated worker closes its own executors. [File browsing](../internal/tools/local/file_access.go) acquires filesystem handles independently of command execution. A view releases its MCP input subscription when it leaves the workspace.

[Model resolution](../internal/config/model.go) preserves an explicit conversation selection even if its provider becomes unavailable. [Reasoning options](../internal/provider/connection/reasoning.go) define valid choices. Each protocol encodes those choices in its own wire format.

[Request admission](../internal/commands/server/submission.go) checks the durable identity before resolving temporary uploads. The [receipt types](../internal/runtime/receipt/receipt.go) define stable identities and persisted outcomes independently of the running service. The ledger verifies retries read-only and checks new admissions again inside its transaction. The [request registry](../internal/commands/server/state.go) owns the live task and session indexes. Keep the direct and attachment [digest formats](../internal/commands/server/identity.go) stable across restarts. [Decision handling](../internal/agent/run/loop.go) routes tools through execution checks and answers through settlement. Only [committed entries](../internal/agent/run/journal.go) advance the local conversation. [History reads](../internal/agent/recall/reader.go) verify scope and the redaction revision before returning a page. Only a complete observation can stand in for the original tool result.

The Swarm coordinator exposes scheduling and messaging throughout the request. Workers own workspace actions. Ordinary progress updates the board. Only a worker question, a user update or an explicit wait needs an early parent decision. Each settlement carries the final answer or the failure reason. Tool logs and file details remain in the worker journal.

The parent commits the batch and dependency edges before launching workers. The [job registry](../internal/commands/teamrequest/jobs.go) owns retry identity, dependency links and handoff snapshots. The [dashboard](../internal/commands/teamrequest/dashboard.go) publishes row revisions. A late transport observation cannot reopen a settled attempt. Task numbers belong to the conversation and survive interruption. Each attempt has a separate generation. A slot locates a row for transport and rendering only. Recovery follows only unfinished predecessors. A directed early report removes the dependency in the delivery transaction. The parent reconciles an unclosed attempt against the child’s published answer and the last report sequence known at launch. Only the current generation can settle its balance. Recipient delivery and the parent journal preserve directed reports across interruption. A new attempt reuses the child store with a new generation, so late completion cannot overwrite current status or charge usage twice.

Swarm resolves a recipient list against one membership snapshot and commits the delivery before notifying recipients. A queued assignment can receive evidence before its peers join. A late acknowledgement belongs to the original recipient and cannot mark a replacement peer as having read the instruction.

Commands acquire the workspace in the process registry after receiving an ID. A queued command can be inspected or stopped. A declared nonmutating service releases its claim after launch. Other shell commands hold it through exit. File writes retain their own prepare-to-commit protection.

### Tool input acceptance

The [local executor](../internal/tools/local/prepare.go) binds each prepared action to a [single-use operation](../internal/tools/local/operation.go). Both execution and abandonment claim the same reservation. Only the winner may release it. Keep target-specific checks with the action, including the live guard before a mutation. MCP acquires its workspace reservation at execution time because the external catalog can change after preparation.

The owning catalog defines arguments and execution limits. Code Mode exposes these contracts to the model. Use the same bounds for schemas and runtime checks. Report rejected fields together without quoting their values. Test invalid inputs before effects and preserve exact JSON values across display and transport.

Define the public route and field aliases in the [action mapping](../internal/agent/tool/actions.go). Keep the inputs, effect, result and guidance together in the owning [tool definition](../internal/agent/tool/schema.go). The initial index uses `Description` and any executable `Example`. Put additional guidance in `Detail` and parameter descriptions. Avoid repeating call syntax in system prompts.

The [active catalog](../internal/tools/codemode/catalog.go) supplies the index, lookup, search and TS7 declarations. The worker uses the same public field names. Each executor validates the underlying operation and its live conditions. Add mode-specific behavior to the selected definitions, as in [Team handoffs](../internal/tools/team/catalog/catalog.go). A historical operation name alone grants no access. Registered apps keep their original argument names under `args` and cannot supply native declarations.

Build records and status alternatives with [ResultShape](../internal/agent/tool/result_shape.go). Derive the short `value` outline and exact TypeScript type from the same fields. Test examples through Code Mode and check actual dispatch. The [TS7 checker](../devtools/cmd/tsbundle/worker_diagnostics.go) uses the active types to explain invalid inputs and misplaced properties before any effects.

Keep the [Code Mode result contract](codemode.md#calling-tools) consistent in the catalog, TypeScript declarations and runtime. Project native results at the script boundary and reuse that projection for History. Keep provider payloads and stored originals intact. Commit skill loads before activating their instructions. Keep reference pages on the ordinary result path. Never inspect a returned JSON object to infer whether guidance was delivered. Use ordered entries when position or duplicates matter, and key a record by ID only when the ID uniquely identifies each entry.

### MCP discovery and inspection

[Method definitions](../internal/mcp/methods.go) supply the model actions, inputs, known result fields, inspector choices and access classification. The [workspace index](../internal/mcp/index.go) checks current registrations before execution. Verify that shared discovery avoids duplicate reads, independent calls overlap, cancellation stays local, stale registrations fail and refreshed settings replace omitted fields. The request shares compact previews within a 32 KiB target. Team has a separate 32 KiB target for [eligible masked reads](configuration.md#concurrent-access). Test separate Team scopes, fresh reads, invalidation and concurrent cancellation. Check the original server's call count independently of logical tool calls. Each caller still binds its own recovery reference.

```sh
go test -race -tags=godbus_no_tcp,server ./internal/mcp ./internal/tools/local ./internal/agent/run
go test -tags=godbus_no_tcp,tui ./internal/tui/session -run TestMCP
```

## Project mentions

The terminal and WebUI use the same [project search](../internal/fileview/mentions.go). Each workspace reader admits one cancellable traversal at a time. It rechecks directory metadata before reusing names, ranks candidates and checks current path access and redaction before returning results. Visibility decisions and file contents stay out of the index.

The [name snapshots](../internal/fileview/mention_index.go) have a 2 MiB retention budget per reader and expire after 30 seconds of inactivity. Larger directories are still searched. Both interfaces coalesce keystrokes for 16–90 ms based on the last successful lookup and discard superseded replies.

## Embedded WebUI

Workspace state is organized by responsibility. [Navigation](../webui/src/pages/workspace/model/navigation/use-workspace-navigation.ts) owns selection and the unsaved-file guard. The [store](../webui/src/pages/workspace/model/store.ts) combines the view, composer and stream slices. File operations and timeline presentation consume those slices. Virtualized lists share [focus and key options](../webui/src/pages/workspace/ui/focused-range.ts). Call the virtualizer hook at the point of use so scrolling can change visible rows without replacing the virtualizer instance.

[Live events](../webui/src/pages/workspace/model/stream/stream-projection.ts) and [reconnect snapshots](../webui/src/pages/workspace/model/stream/stream-slice.ts) share [task state](../webui/src/pages/workspace/model/stream/task-state.ts) and [draft ownership](../webui/src/pages/workspace/model/stream/stream-drafts.ts). The [history handoff](../webui/src/pages/workspace/model/stream/history-handoff.ts) releases live content once its saved replacement is available. Use the execution identity when reconciling tool updates. A returned command observation can still describe a running process.

Edit theme and icon sources. The build installs locked dependencies with the [tracked patches](webui-patches.md) and embeds the generated assets.

For frontend work, initialize dependencies before running checks or starting Vite. Repeat `deps` after a dependency or patch change.

```sh
bun run --cwd webui deps
bun run --cwd webui verify
bun run --cwd webui dev
```

The `build` script type-checks the generated inputs, compiles the application and embeds its assets. Run `test:built` on this output for source quality checks, WebUI and host tests, and one Astryx Doctor scan of the source and built assets. The WebUI quality check runs Knip twice. `bun run --cwd webui deadcode` includes tests and tooling. Add `--production` to check the browser entry points without test imports.

Build the embedded UI before running browser checks. Run related Playwright scenarios together so they share a single fixture build. Browser cases use separate temporary state under the run directory. Failed checks keep diagnostics in `webui/test-results` until the next run. Use `--output` for separate concurrent runs. The Chromium project uses a standard local Chrome Stable installation when available. CI and runs with `PLAYWRIGHT_BROWSERS_PATH` use Playwright-managed browsers. Missing managed browsers are downloaded on first use, so a cold cache requires network access.

```sh
sh scripts/test/check.sh web
sh scripts/test/check.sh browser
```

Use the relevant browser feature checks for navigation, keyboard input, streaming and recovery. Check narrow layouts and reduced motion when presentation changes.

## Performance and long-lived resources

The [generation loop](../internal/agent/run/usage.go) owns provider admission and retries. Each [attempt](../internal/agent/run/model_attempt.go) records its last usage and throughput before the next one starts. The [encoder](../internal/provider/protocol/encoder.go) releases excess prefix capacity when history shrinks. The request body remains independently replayable.

[Memory leases](../internal/processmemory/lease.go) charge both the category and the process before a buffer grows. [Idle timers](../internal/runtime/watchdog/watch.go) exclude local processing and user interaction. Resume the remaining interval after local work. Begin a fresh interval for a network read or an MCP user response.

File readers choose the path and open flags. [Descriptor checks](../internal/filemeta/info.go) bind metadata to the handle and close it on failure. A snapshot comparison checks file identity, size and modification time. Preserve any stronger hash, permissions, path or revision checks required by the operation.

Use [atomic file publication](../internal/atomicfile/publish.go) for complete replacements. The caller rechecks ownership and revisions before publishing. The [private SQLite lifecycle](../internal/storage/privatedb/database.go) opens credential and receipt stores with their own permissions, format identifiers and durability settings. Conversation databases retain their independent migration and recovery path.

### Performance change criteria

Compare the same inputs, build settings and environment. Measure elapsed time, allocation volume, retained memory and process RSS separately. Include cold and repeated use, large inputs and cancellation. Confirm that workers, subscriptions and subprocesses stop when their owner closes.

Measure total projected bytes separately from the suffix that follows the first change. A provider cache miss can make a shorter representation cheaper even if the prefix changes. Count only reported cache reads as hits. The local encoder can reuse verified native groups at unchanged positions after an earlier message changes. Compare the wire body to a fresh encoding after revisions, transient input and truncation.

On failed memory admission, release only committed bodies already represented by smaller, recoverable receipts. Rebuild the projection before retrying. Keep current results, model-selected values, native pairs and the durable journal intact.

Use `BuildJournal` only for an append-only execution journal. Invalidate an in-place replacement with `ForgetMessage` and reset the projection on history replacement or compaction. Independent message slices use `Build`. A provider can set `BorrowedMessages` only if it releases the message slice when a prepared send completes or is discarded. The execution then clears the slice before reuse.

For multi-agent comparisons, keep the deliverables and acceptance checks identical. Report assignment count, Team size and actual overlap. Compare total cost per verified outcome and compare runtime changes at similar parallelism. Dividing a total by the assignment count includes a share of parent costs and can hide changes in the work per agent. Keep model trials and timing thresholds out of the regression suite.

For [preview changes](codemode.md#automatic-previews), compare the next model request with the original journal data across automatic output, explicit returns, console arguments and History. Use the same data and tokenizer. Check a mixture of original rows, calculated values, reordered rows and error output. Verify that History provides the saved data for calculations without rerunning the operation and that returning the unchanged result still uses a preview. Record lossless reductions, RTK process starts, adopted RTK previews and reuse separately. Measure total model input and output in live trials independently of tool-message tokens. Include tracked subprocesses in RSS measurements.

For storage changes, verify round trips and recovery with `go test ./internal/storage/...`. For UI changes, check interaction latency, scroll position and retained views during streaming. Distinguish local work from model and network latency.

The optional local model evaluator prints measurements to the terminal. Pass `-output PATH` to `go run ./scripts/contexteval` only when you need a JSON report.

### Offline journal replay

Set `SNAPSHOT` to the absolute path of an isolated, migrated snapshot of the sessions directory. Use a consistent copy from a stopped instance and restrict access to its owner. The benchmark opens SQLite databases for reading, assembles working context and encodes OpenAI requests locally. It never sends them or executes recorded tools.

```sh
MECA_REPLAY_DIR="$SNAPSHOT" go test -tags=godbus_no_tcp ./internal/storage/sqlite \
  -run '^$' -bench '^BenchmarkJournalProjection$' -benchtime=1x -count=3
```

Set `MECA_REPLAY_MODEL` to an OpenAI catalog ID to apply its cache rates to the offline projection. Set `MECA_REPLAY_RUNS` to restrict each journal to its first N runs. Use the same snapshot, run count and build flags for comparisons. The benchmark reports ordinary requests, recorded compaction boundaries, serialized bytes and bytes beyond the previous request’s identical prefix within each run. Compare time and allocation totals within each profile. Snapshot loading takes place before the timed loop.

This measures a reconstruction using stored messages and default policies. It excludes images, historical summary versions, live Team snapshots, provider cache behavior and model generation. Wire bytes and suffix bytes are separate from billable tokens. Use small live tasks to check the actual cost and tool choices.

### PGO build ownership

Use [the profile script](../scripts/performance/pgo.sh) for a representative workload. Check the effect on the target platform before using the profile. Keep local profiles untracked.

## External host verification

Build the server and run the [reference host](host.md#connection-and-request-sequence) for a local integration check. Verify registration, cancellation and reconnect without repeating completed effects.

```sh
go test -race -tags=server,godbus_no_tcp ./internal/host ./internal/provider/external ./internal/tools/external ./internal/commands/server ./internal/serverapi
go test -race -tags=server,godbus_no_tcp ./cmd/meca -run '^TestExternalHost' -count=1
```

[Release procedure](releases.md) · [Distribution notices](THIRD_PARTY_NOTICES.md)
