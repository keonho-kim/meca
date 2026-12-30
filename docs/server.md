# Server API

Use the server to run tasks from a client or the embedded WebUI. MECA owns the agent loop, tools and saved sessions. Enable [external hosts](host.md) when an application also provides a model or tools.

## Startup

```sh
meca /path/to/project --server
meca /path/to/project --server --ui
meca /path/to/project --server --protocol grpc --listen 127.0.0.1:8788
```

Use `--server` for the API and add `--ui` for the embedded WebUI. Pass the project path before the flags.

| Option | Behavior |
| --- | --- |
| `--listen IP:port` | Bind to `127.0.0.1:8787` by default. |
| `--session ID` | Select a saved conversation in the startup project. |
| `--concurrency N` | Limit active tasks across workspaces. The default is one. Each session runs at most one task at a time. Admitted tasks can wait for a [model slot](configuration.md#resource-limits). |
| `--protocol` | Choose `sse` (default), `socket` or `grpc`. HTTP commands and SSE remain available. |
| `--external-host` | Allow trusted applications to register [model and tool catalogs](host.md). |

## Authentication and network

Each standalone server writes a fresh token to `~/.meca/server.token` or the path selected with `--token-file`. An interactive local WebUI prints a [one-time link](#browser-integration). API-only servers, non-loopback listeners and servers with redirected output print the token, so protect their output. Pass `Authorization: Bearer <token>` for HTTP, SSE and RPC. Keep the token private. Authenticated clients can initiate host commands.

For a workspace-scoped resource or file watch, use one workspace identifier. If both the URL and `X-Meca-Workspace` specify a workspace, they must agree. Repeated workspace headers are rejected.

Outside loopback, provide both `--tls-cert` and `--tls-key`. Use repeatable `--allow-host` and `--allow-origin` options for exact additional authorities and origins.

The [local screen viewer](desktop-tools.md#watch-a-running-task) uses a same-origin browser cookie, the UI request header and direct loopback checks. `POST /v1/ui/views` lists the live sources for a workspace and session or returns a selected PNG. The transport rejects forwarded requests. A matching `X-Meca-Frame` digest suppresses unchanged image bytes. The viewer cannot send keyboard or pointer events.

## Common commands

Send one operation per request to `POST /v1/command`. With the default listener and token file, create a session in the startup workspace.

```sh
curl -sS http://127.0.0.1:8787/v1/command \
  -H "Authorization: Bearer $(cat ~/.meca/server.token)" \
  -H 'Content-Type: application/json' \
  -d '{"id":"new-session","selectSession":{"create":true}}'
```

Read the session ID from `state.session.id`. If no model is available, use `setModel` with `sessionId` for this conversation or `defaultModel: true` for the global default. Submit the next command with a caller-generated `start.key` of 8–128 bytes.

```json
{"id":"submit","start":{"sessionId":"<returned-session-id>","key":"<stable-request-key>","text":"Review README"}}
```

| Task | Operations |
| --- | --- |
| Inspect the runtime | `capabilities`, `resources`, `commandCatalog`, `parseInput` |
| Choose a workspace | `listWorkspaces`, `addWorkspace`, `browseFolders` |
| Manage conversations | `listSessions`, `selectSession`, `closeSession`, `deleteSession` |
| Read a conversation | `state`, `history`, `searchHistory`, `draft`, `detail`, `historyImage` |
| Configure execution | `providers`, `discoverModels`, `diagnoseModel`, `setModel`, `setSettings` |
| Browse and select files | `directory`, `previewFile`, `fileSelections`, `selectFile` |
| Edit files | `editorRead`, `editorProbe`, `editorSave`, `createFolder`, `mutateFile`, `lookupMutation` |
| Find and read skills | `suggestSkills`, `listSkills`, `getSkill`, `readSkillFile` |
| Connect to services | [`mcp`](#mcp-operations) |
| Run and steer work | `start`, `lookupRequest`, `steer`, `cancel` |
| Track execution | `listTasks`, `taskStatus`, `commands`, [`sessionUsage`, `allUsage`](#usage-snapshots) |

Set `workspaceId` for another workspace. The optional `id` correlates a reply with a command. Inspect `reply.error` as well as the transport status. A capacity error returns HTTP 429.

### Conversation previews

`listSessions` returns saved titles and session metadata for one workspace. To show a preview of each conversation’s latest user request, opt in on the pages that need it.

```json
{"listSessions":{"limit":20,"includeRequest":true}}
```

Read `sessions.items`. The optional `lastRequest` is a shortened, single-line preview. `requestImage` indicates that the request included an image. An image-only request can have an empty preview. The response keeps `summary` as the saved title and contains no image bytes. Use `history` for the original message.

Pass `sessions.nextCursor` as `listSessions.cursor` in the same workspace and repeat `includeRequest: true` to include previews on the next page. The default page size is 50 and the maximum is 100. Omitting the flag skips preview reads.

### Model discovery

`providers.items[].environmentKey` names the available server environment variable for a provider’s default endpoint. The key value stays on the server. Omit `credential` to reuse a saved key or allow [environment lookup](configuration.md#provider-api-keys).

For OpenRouter, `discoverModels` without a model ID returns the catalog in weekly popularity order. Show rows marked `recommended` for an empty query. Search all rows by `id` and `catalogName` as the user types. See [OpenRouter suggestions](configuration.md#openrouter-suggestions). Model candidates can include `inputUsdPerMillion` and `outputUsdPerMillion` as decimal strings. Treat a missing field as unknown. Keep the returned ID separate from display prices.

### Encodings

The command endpoint accepts `application/json` and `application/protobuf`. Send `Accept: application/protobuf` for a binary `Reply`. JSON is the default response. A client can negotiate these independently. The WebUI posts JSON commands and requests binary replies. Its cookie-authenticated `/v1/ui/events` socket carries binary `ObserverBatch` frames with a subscription ID and notifications, a file change or an error. An empty batch is a heartbeat. Subscription controls and acknowledgements use text frames.

The [command](../api/meca/v1/control.proto), [reply](../api/meca/v1/state.proto) and [service](../api/meca/v1/service.proto) definitions specify the full contract. JSON uses lower camel case, decimal strings for 64-bit integers and Base64 for bytes.

### Project mentions

Send `{"directory":{"query":"guide"}}` in the selected workspace to search for files and folders by case-sensitive relative path. An empty query lists root suggestions. The server returns up to 20 entries with a project-relative `name`, a `directory` flag and a Markdown `reference` ready to insert. Omit `query` for normal paged directory browsing. A suggestion does not select a file or send its contents.

### Execution mode

Send only changed execution settings for the target session. An idle conversation can enable [Swarm](usage.md#swarm-mode) and set its global concurrency limit in one request.

```json
{"setSettings":{"sessionId":"<session-id>","swarm":true,"swarmConcurrency":4}}
```

- Set `team: true` or `swarm: true` to select one mode and clear the other. Setting both to true is invalid. Set both to false for Single. Switching into or out of Swarm requires an idle conversation.
- Set `swarmConcurrency` (1–16) while the resulting mode is Swarm. Send `language` separately.
- The response contains the saved state. Session modes commit together in SQLite. The global limit commits separately in the configuration file. If the global write fails, the mode remains saved. Refresh state before retrying only the missing change.
- `settings_changed` events with `preferences` provide the session mode flags and any updated global limit. Other settings events require a refresh.

A Swarm parent uses one server task slot. Stopping the server task interrupts running assignments and preserves unfinished work for resumption. Treat `canceling` as active. Wait for a terminal `taskStatus` before reading final usage. The `commands` operation identifies a Single child by session ID and a Team member by `sessionID/peer`.

### Usage snapshots

Send `{"sessionUsage":{"sessionId":"<session-id>"}}` to read persisted totals in `usage`. Totals include recorded child usage. During a task, use the latest `statistics.sessionUsage` for live conversation totals. It already includes this request. Replace previous values on each snapshot or update, including after reconnecting.

- `statistics.lastContext` describes one completed agent call. `input`, `window` and `compactThreshold` are token counts. `source` distinguishes provider usage, tokenization and estimates. Older records can omit this measurement. Display a percentage only when the window is known. A Team reports its most recent peer call and a Swarm reports its parent.
- `statistics.usage` covers only this request. `usage_progress` can carry aggregate statistics without an individual call's `usage`. A completed call, final checkpoint and `request_finished` may describe the same work.
- `tps` is the per-call mean. `throughputTps` is the aggregate rate. `averageTps` is the last measured request average for completed calls. Live snapshots include `activeCalls` and `pendingUsage`. Session totals include `sessionTps` when timed summaries exist.
- `activeMillis` counts overlapping model calls once, `generationMillis` sums per-call usage intervals and `firstOutputMillis` measures the wait from request start to first output. See [counter semantics](usage.md#reading-the-counters).
- To include the dashboard, send `{"sessionUsage":{"sessionId":"<session-id>","trends":true}}` for one conversation or `{"allUsage":{}}` without a workspace ID for installation-wide totals. The latter reports `sessions` and `unavailableSessions` across saved projects and exposes no project paths or conversation IDs.
- An absent `cost` means unavailable. `costPartial` flags incomplete coverage. Each `costs` entry identifies a `provider`, `model` and `usd` subtotal. `estimated` is true when any part of that subtotal uses standard token prices. Older usage can lack a breakdown. Cache reads and writes are part of input usage.

The dashboard returns `usage.trends.days` for the last 14 UTC dates, oldest first. Each point contains a `date`, total `tokens` and an optional USD `cost`. The last point is today in UTC. The day’s `estimated` flag is true if its total includes an estimate. An explicit zero is a known free charge. A day with missing prices sets `partial`, even if it has no priced requests. Each entry in `usage.trends.providers` has a `usd` array aligned with the same dates. Up to four named providers appear in descending order of spend. A series with `other: true` groups the remainder. An unnamed series without that flag represents charges with no recorded provider. The main totals cover the full selected history.

The [usage breakdown](usage.md#usage-dashboard) distinguishes `inferenceCalls` and `compactCalls` with their corresponding USD subtotals. The child and retry figures are overlapping subsets. Use the reported total for billing comparisons. Compare `measuredInput` with `input` before computing a cache hit rate and `measuredOutput` with `output` before interpreting reasoning coverage.

## Request state and restoration

Keep `task.id` from the `start` reply. To check a task after reconnecting, send a command with that ID.

```json
{"taskStatus":{"taskId":"<returned-task-id>"}}
```

A completed answer has `task.status` set to `answered`. Verify `task.persistence` is `confirmed` before relying on the saved result. If persistence is uncertain, check the conversation and working files before repeating any action.

Reuse the same `start.key` and unchanged input after a lost acknowledgement. Use `lookupRequest` to check admission before submitting again. Changing input requires a new key. Inspect uncertain changes before retrying a file mutation or a command.

Closing the client leaves accepted tasks running. Selecting another conversation preserves explicitly kept processes in their original session. Use `closeSession` on the owning session to release them. Use `steer` to send text or paths to the current task. It interrupts model generation and keeps the task ID. The partial reply remains in history as an unfinished draft. Watch for `user_message` and the next generation on the same stream. [Steering](usage.md#during-a-task) preserves completed effects and allows running tools to settle. Send `cancel` with the task ID to stop work. Wait for `request_finished` and check persistence before treating the result as saved.

### Live activity

`tool_input_started` signals the first streamed tool argument for a generation. It has no argument body and does not count as a tool execution. Track it per task and agent. Clear it on final usage, generation completion, retry or tool start. Track `compaction_started` and `compaction_finished` independently for each participant. Reset transient state on request completion and restore active phases from the snapshot on reconnect.

### Team messages

The event's `team` fields describe public links. `replyTo` identifies the immediate parent and `replyAuthor` names its author. `mentions` lists the intended recipients. `forward` and `forwardAuthor` identify the original message and author, while the event's `agent` is the sender. Resolve these numbers within the same room. They grant no access to private sessions.

### Swarm assignment updates

Start with `state.assignments`. Apply `swarm_changed.assignmentUpdate` in cursor order using the [event schema](../api/meca/v1/events.proto).

1. On `replace`, replace the entire roster with `rows`. Otherwise apply every row in one-based `slot` order. Append new rows in order.
2. Match by stable `id`. Ignore older or equal revisions. Reload the snapshot for a revision gap or inconsistent slot. Preserve selection across batches.
3. Keep the redacted objective in `title` when a status update omits it. Accept a new title on retry. Render `author` and `notify` with the current progress when present.

An assignment can be `queued`, `running`, `suspended`, `completed`, `failed`, `blocked` or `cancelled`. Accept the same states in updates and snapshots. A suspended assignment can resume. A cancelled assignment has been discarded.

The roster can exceed the concurrency limit as slots are reused. A resumed assignment keeps its ID and increments `attempt`. A handoff has a new ID and `sourceTask` points to the original board number.

`time` records assignment and `updated` records the latest change. For each attempt, `queuedMs`, `launchedMs` and `finishedMs` are offsets from request start. A blocked assignment can finish without launching. The earliest launch measures time to first delegation.

At completion, `recipients` counts participants who received instructions and `changedFiles` counts distinct observed paths. Verify the outcome separately from delivery.

## SSE

All transports expose the HTTP command endpoint and event stream. Open the stream before submitting work to see progress.

```sh
curl --no-buffer -H "Authorization: Bearer $(cat ~/.meca/server.token)" \
  http://127.0.0.1:8787/v1/events
```

Use `workspace_id`, `session_id` or `task_id` to scope the stream. Track event IDs in order, including cursor-only events. Reconnect with `Last-Event-ID`. Reload state and saved history if replay is unavailable.

### Tool outcomes

A [tool event](../api/meca/v1/events.proto) can include an optional `tool.effect` in live updates and saved history. Its `kind` names the observed effect, `count` gives a quantity when available and `target` identifies a public subject such as a task number or peer name. For example, `{"kind":"delegated","count":4}` indicates four accepted assignments. For deferred controls, the enclosing script can supply the settlement after the initial host call. Match it by execution identity. A missing or unknown effect should fall back to the tool phase. Do not infer a successful child result from successful delegation.

## WebSocket

With `--protocol socket`, connect to `/v1/socket` and authenticate within five seconds. The first frame selects the encoding for the connection.

- **Binary** — encode `SocketFrame.authenticate` with Protobuf. Send binary `SocketFrame` messages and decode each binary response as a `Notification`.
- **Text** — send `{"authenticate":"<token>"}` and use Protobuf JSON for all subsequent frames.

Use the same encoding for commands, watches and replay. Reconnect to change encodings. Both paths enforce the same authentication and admission limits.

## gRPC, gRPC-Web and Connect

With `--protocol grpc`, use `MecaService.Call` for commands and `MecaService.WatchEvents` for streaming notifications. Authenticate through Bearer metadata.

## MCP operations

Send an authenticated `mcp` command in the selected workspace and parse `mcp.resultJson` as JSON. Local MCP support works without `--external-host`.

```json
{"id":"inspect","mcp":{"action":"catalog"}}
```

- `catalog` returns servers and inspector methods. `list` returns only registrations. Both work offline.
- `save` accepts a [server definition](configuration.md#mcp-servers) and optional `secret` or `clearSecret`. Include the current revision when updating or removing a registration.
- Supply `name`, `scope` and `revision` for a selected server. Use `connect`, `reconnect` or `disconnect` to manage its connection. Refresh the registration if its revision is stale.
- Encode method inputs as a JSON string in `paramsJson`. Use [tool discovery](codemode.md#mcp-tools) before `tools/call` when needed. Available methods depend on the connected server.
- `pending` lists OAuth and elicitation questions. Use `respond` with the question ID, action and content. Each response is single-use. [Interactive input](configuration.md#interactive-input-and-apps) explains inactivity and progress.

The [method catalog](../internal/mcp/methods.go) identifies model-visible and inspector-only operations. Clients can discover the supported methods at runtime with `catalog`.

## Browser integration

The [desktop app](usage.md#desktop-application) starts a private listener on a dynamically assigned loopback port. It does not publish a token file or reuse another server. Its **Open in Browser** command grants a browser session on that listener. The desktop-only endpoint for appearance, file reveal and web links requires a native session.

When `--server --ui` binds to a loopback address and standard output is a terminal, MECA creates independent one-use links for the browser launcher and the terminal. Each expires after one minute. The client removes the fragment from browser history before routing. The server checks the launch secret against the exact origin, the actual peer and local socket addresses, the host and port, and the browser's origin. Forwarding headers disqualify the connection. These checks also apply to subsequent use of a local session. Neither a `localhost` header nor a loopback connection alone grants access.

Open `/ui/` and use the current token for a fresh browser without a launch link, a reverse proxy or a remote connection. Login sets an HttpOnly, SameSite=Strict cookie. A cookie is valid only for the scheme, host and port that issued it. An invalid Authorization header cannot fall back to a cookie. An application on another allowed origin must supply its own bearer token. Browser sessions expire after eight hours. Native sessions end with logout or process exit. Cookie-authenticated writes require the matching Origin and `X-Meca-UI: 1`. Browser event sockets require the matching Origin. Logout revokes the cookie and closes its observers. External host calls always require Bearer authentication.

[WebUI controls](usage.md#web-interface) · [Configuration](configuration.md)
