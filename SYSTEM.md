# MECA architecture

The terminal, one-shot CLI and server share an execution engine. A project defines the working directory and instructions. A session owns the conversation, one execution mode (Single, Team or Swarm) and model selection. The server projects this mode into mutually exclusive Team and Swarm flags. A request owns one run, including its model calls, tool effects and cancellation.

[Using MECA](docs/usage.md) · [Server API](docs/server.md) · [Development](docs/development.md)

## Execution sequence

1. Admit the request and select its project, instructions, skills, model and available tools.
2. Reserve context and catalog work, then restore the committed compaction boundary and selected history.
3. Build the model request and receive ordered text, Thinking and complete tool calls.
4. For Code Mode, type-check the single `code` argument with the bundled TypeScript 7 worker and run successful output in QuickJS. Before each native effect, recheck current targets and instructions.
5. Commit related outcomes and checkpoints before resolving host-call Promises or acknowledging completion.
6. Deliver selected results, compact when required and continue until completion, cancellation or failure.
7. If a model answers with unsettled commands, return their IDs and states for a decision. Commit completed effects before accepting the final answer. Join request workers and release their resources. Explicitly kept processes belong to the open conversation until stopped or closed.

## Team execution

A Team request starts two equal peers with private contexts and a shared cancellation signal. Peers can inspect immediately. The team overview describes current ownership. User assignments, peer agreements and invitations guide the split. Peers coordinate shared changes through public discussion and declared paths. File reservations coordinate overlapping changes. MECA checks detected literal output redirects on simple commands against declared paths. Arbitrary shell effects can extend beyond those paths.

Each active agent receives a name from the root conversation registry. Public discussion and command results are discoverable through the board. The room owns [work dependencies](docs/codemode.md#team-coordination) for one request. Pending work suspends a peer after releasing the JavaScript VM and generation slot. Peers share command outcomes and coordinate test runs. Team children in Swarm use the same room rules.

A plain answer completes a contribution. The room serializes departures, delivers handoffs and checks for unread feedback or user input. The last active peer gives the combined answer. The room joins all workers before completing the request.

## Swarm execution

The parent runs outside Team mode and coordinates private Single and Team sessions through [native delegation](docs/codemode.md#swarm-delegation). Children share a request-scoped skill catalog preview and load their own instructions. The runtime forwards explicit user skill mentions to them. Children run in the MECA process. Each child has its own journal, generation identity and workspace lease. The scheduler queues overlapping assigned directories and admits disjoint directories independently. The workspace gate still coordinates unrestricted commands. Team children also coordinate file reservations among their members.

- The parent can answer directly from current context. The model decides when new work is needed. Only `delegate` is available until it submits the first assignment. A request-owned scheduler releases directories, admits dependent work and rechecks memory pressure independently of the parent. It retains reports until the parent can consume them. It returns new results and outstanding task numbers to the parent without waiting for unrelated work. One parent decision runs at a time. Its text is progress while assignments remain. Only a settled request can publish a final answer. Directed board posts wake a waiting parent without ending a child assignment. A shared scope limits the parent to board and runtime access until the conflicting work settles.
- A replacement session can consume a settled child's redacted report. A mode change creates a new session. Delegation returns after admission. The parent can use Code Mode for shared files outside reserved child directories. It collects ready reports before the next decision and waits for all children before using shell commands or external tools.
- The parent and children share a cancellation lifetime. Elapsed time, model calls and completed assignments do not consume slots. A single server task owns the request. Each running or queued child takes one assignment slot. Only ready children run, in assignment order. Agent generation uses a separate [process-wide limit](docs/configuration.md#resource-limits) shared by Single sessions, parents and Team members.
- The dashboard publishes the full ordered roster at each batch boundary, then sends only changed rows with stable IDs and increasing revisions. It projects the latest activity from model and tool events and public progress messages. It excludes reasoning, tool arguments and raw output.
- A dependent assignment receives the completed prerequisite's report. When a child commits a streamable final message, its receipt identifies the session and timeline position. The receiving worker reads that exact original, even after a later reply. Other reports stay inline. Each child closes its store and releases its lease before returning a bounded, redacted report. The owner cancels and joins outstanding children on every exit. A cleanup or usage persistence warning is separate from the child outcome.
- Related runs share a 16 MiB encoding cache budget with up to 2 MiB per active run. Children without a free share can proceed without caching. Model admission precedes request preparation and ends before final usage persistence.
- The same parent can continue a child in its original mode. Accounting replaces that child's recorded totals on completion to avoid counting earlier work twice.

## Request measurements

The [request meter](internal/agent/usage/) owns model timing and usage for one execution tree. Each attempt replaces its current sample and settles once, including retries. Child scopes update their ancestors under the same short lock. No storage, network or presentation work runs under that lock. The UI reads bounded snapshots and the journal stores the final request measurement. Per-call speed and combined throughput use separate denominators. Session speed derives from timed root summaries so child generation intervals count once. See [counter semantics](docs/usage.md#reading-the-counters).

## Resource ownership

MECA selects history for each model call and compacts it when space is needed. SQLite preserves original messages and tool results. [Code Mode history](docs/codemode.md#reusing-tool-results) reads session-local results on demand through the existing event index and masked payload reader. Each list entry binds its lookup key to a script-local `read()` method. Committed results can supply exact private recovery expressions. The conversation board stores names, scoped notes, reply relationships and small references to selected evidence. It pages entries by sequence and resolves authorized originals only on read. Live and saved native results share a compact public projection. The journal retains the full operation, including edit spans and command diagnostics. Complete outputs cross the Code Mode bridge as one masked value. Oversized results use bounded text windows. After verifying a blocked original in full, the request can resume its primary text on the same manifest. Each selected block is checked again. Other cursors replay from the verified source. The continuation holds only the position, manifest identity and pending mask state. Script-local page methods reuse the normal dispatcher and its checks. The active context keeps selected findings and retrieval calls. Acknowledged web pages leave a receipt. Within a compaction page, identical stored results for the same path share the newest lookup. The journal keeps every operation. Code Mode events count history lists, reads, failures and encoded response bytes separately from tool executions. When input pressure triggers compaction, the engine can replace earlier identical large tool observations with a notice while preserving the latest full result. Views can fold content and read large originals in pages without changing the conversation.

The context window includes input and output. A separate budget covers retained context and temporary work such as restoring history and encoding a model request. A prepared request releases its temporary reservation on completion, cancellation, retry or replacement. The budget does not cap operating-system RSS or the memory used by a model server or Chromium. [Configuration](docs/configuration.md#resource-limits)

Complete file reads and skill reads can reuse the latest bounded result after verifying the source and credential version. Skill reads also recheck invocation policy. Live browser actions, commands and mutations always use their normal execution paths.

Parsed tool arguments share a 16 MiB process allowance with up to 8 MiB per executor. Code Mode releases these entries after its dispatch workers finish. When the allowance is busy, execution continues without caching new entries. The terminal indexes independent Markdown paragraphs and flat lists in segments. Mixed documents keep whole-document parsing to preserve references and nesting.

The process owns the browser engine. Read-only HTML rendering uses fresh browser contexts. Interactive sessions keep separate profiles. Each workspace owns its MCP connections and checks registration revisions before execution.

## Persistent and external state

SQLite commits messages, events and payload references atomically. Large text and captured logs are encoded in verified blocks. Each staging area keeps up to 1 MiB of compressed blocks in memory and writes overflow to an anonymous temporary file.

SQLite stores one execution mode per conversation. Conversation data and credentials live under `~/.meca`. Stop running processes before backup or upgrade. [Storage and recovery](docs/configuration.md#api-key-encryption-and-recovery)

The [conversation picker](docs/usage.md#find-and-manage-saved-conversations) searches local session metadata. It reuses normalized labels for case-insensitive substring matches across titles, project paths and session IDs. Message search within a conversation uses the server's `searchHistory` operation.

Server tasks continue when an observer disconnects. An external host can provide a model, tools or both. MECA manages scheduling, context and history. [Server](docs/server.md) · [Host integration](docs/host.md)

## Responsibility boundaries

| Owner | Responsibility |
| --- | --- |
| `cmd/meca` | Executable composition, distribution routing and process lifetime |
| `internal/agent/run` | Serial request orchestration, decisions and committed tool outcomes |
| `internal/agent/context`, `internal/agent/compact` | Working-context selection, projections and automatic compaction |
| `internal/agent/team` | Cooperative membership, public work and joined peer lifetimes |
| `internal/commands` | User commands, request admission and conversation ownership |
| `internal/commands/teamrequest` | Team runtime, Swarm scheduling, child sessions and reports |
| `internal/tools/workspacegate` | Workspace leases and conflict coordination |
| `internal/provider` | Model discovery, selected connections, protocols and HTTP lifetime |
| `internal/tools`, `internal/policy` | Native contracts, preparation, effects and execution metadata |
| `internal/storage/content` | Payload/block codecs, integrity and bounded document storage |
| `internal/storage/sqlite` | Database identity, atomic commits, selected reads, indexes and migrations |
| `internal/processmemory` | Aggregate/category reservations and process-memory observations |
| `internal/mcp` | Workspace-scoped MCP client, registration, credential references, interaction and connection lifetime |
| `internal/host` | Versioned external catalogs, private calls and replay identities |
| `internal/serverapi` | Authentication, transports and allowlisted public projections |
| `internal/tui`, `webui` | Terminal/browser presentation, input and view-owned resources |
| `internal/nativeruntime`, `internal/tools/searchbin` | Private executable verification, lazy installation, search admission and execution |
| `internal/config`, `internal/skills`, `internal/diagnostics` | Configuration/bootstrap, instruction resources and bounded diagnostics |

[Development](docs/development.md) · [Tool execution](docs/codemode.md#execution-boundaries)
