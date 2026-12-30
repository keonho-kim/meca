# Code Mode and tools

MECA exposes one model tool, `codemode`. Send one async TypeScript body in `code` per response. The script can call multiple [host functions](#available-host-functions). Group independent operations with `Promise.all` and await dependent changes in order. If a response contains multiple Code Mode calls, none execute.

## Execution boundaries

Tools run without interactive approval. The prompt asks for a Preflight Summary before code changes. This is guidance for the model. Shell commands run with the host account’s permissions, starting in the assigned directory. Treat project files and external content as untrusted. Send only necessary data to providers and services.

- **Before execution** — TypeScript 7 checks the complete ES2023 script against the active tool signatures. A compiler error prevents every call in the script. For a direct tool call, the checker can identify unsupported fields and show required and optional keys for the selected action. When the action is ambiguous, it can list available choices. A misplaced result property can produce a suggested path such as `.value.stdout`. Correct the script before submitting it again. MECA never edits the submitted code to guess your intent.
- **During execution** — MECA validates each submitted operation or group, checks ownership and rechecks the target. A rejected group has no effects. Field positions in feedback start at one. An unexecuted sibling appears as `skipped`.
- **After interruption** — Earlier calls may have completed. Inspect `completed_calls`, the last receipt in `advice` and the actual target before retrying. A rejected host call can expose `error.output` in a catch block or `last_tool_failure.response` in the model result.

## Calling tools

Each group is a function under `tools`. Call it with one object whose `action` selects the operation. Include only the fields for that action. Use [`tools.catalog`](#discovery) to check the active signatures and result types. Omit imports, wrappers, Markdown fences and suppression directives. Use erasable TypeScript and return the information needed for the next decision.

```typescript
const { status, value } = await tools.io({action:"list"});
if (status !== "ok") return status;
return value.entries.map(entry => entry.name);
```

Resolved calls share `{ status, value }`. Check `status` before using the data. A normal outcome such as a missing file or a conflicting claim can resolve with its own status. A rejected call throws.

| Result | Read |
| --- | --- |
| File, skill reference or web text | `value.text` |
| Ordered list, directory or search results | `value.entries` |
| File change | `value.path` and `value.changed` |
| Shell command | `value.state`, `value.exitCode`, `value.stdout` and `value.stderr` |
| Process or Swarm snapshot | `value[id]` or `value[task]`, then the record’s `state` |
| MCP or app response | Original keys in `value`, `value.entries` for an array or `value.data` for a scalar |

Use `read` for a known file and `list` for a directory. Alias bindings to keep different results distinct. Destructure mixed tuples in input order to preserve each type.

```typescript
const [{ status: readStatus, value: file }, { status: listStatus, value: files }] =
  await Promise.all([tools.io({action:"read", path:"README.md"}), tools.io({action:"list", path:"src"})]);
return {
  heading: readStatus === "ok" ? file.text.split("\n")[0] : readStatus,
  files: listStatus === "ok" ? files.entries : listStatus
};
```

### Discovery

Search by keyword and pass a returned path to `describe`. Omit `query` to list each available function once.

```typescript
const { value: matches } = await tools.catalog({action:"search", query:"directory"});
const path = matches.entries[0];
if (!path) return "No matching tool";
const { value: help } = await tools.catalog({action:"describe", path});
return help.text;
```

The initial index shows each available action and its result after `await`. For example, `{status,value:{text,path,truncated,nextCursor}}` places the file text at `value.text`. A question mark marks an optional field. A result of `never` means the action ends the script. The same notation applies to Single, Team and Swarm workers.

`describe` adds argument guidance and exact TypeScript types for the current role. A Team read can return `pending` with `value.owner` and `value.workRef`. A Single read has no such branch. The Swarm coordinator sees only discovery and its available coordination actions.

Use the visible signature directly when it answers your question. To inspect a group's full types, pass its path to `tools.catalog({action:"describe", path:"tools.io"})`. Use `await tools.catalog({action:"describe", path:"runtime"})` for script APIs. For [skill search, activation and reference reads](skills.md#using-a-skill), use `tools.skill`. Loading activates instructions for the next decision. Reading a reference returns text to the current script.

## Script environment

A local Cloudflare workerd process runs the emitted JavaScript in V8. It supports `Intl.Segmenter`, `TextEncoder` and `TextDecoder`. On Unix, MECA supplies tools over a private Unix socket. On Windows AMD64, the worker binds an ephemeral loopback port and accepts the private WebSocket using a fresh capability. The worker has no direct outbound network access and receives no provider credentials. The compiler uses an in-memory program and bundled declarations. Access project files through the tools.

OpenAI Responses accepts the script as raw TypeScript when supported. If the provider explicitly rejects the custom tool type before streaming, MECA retries with a JSON function and remembers that format on the connection for the selected model. The JSON input has one field, `code`.

An output limit can interrupt a raw script before execution. With automatic output sizing, MECA can request a continuation when the provider confirms the draft and a unique line boundary is available. The overlap must match exactly. MECA rechecks the joined body and compiles it before any effect. If a provider instead stops on an unfinished tool call or reasoning alone, MECA can request a fresh response once when its own automatic limit can grow and no text or effects need to be replayed. Partial JSON, unmatched drafts and incomplete network streams never execute. A draft lives only within its decision. A resumed task uses committed outcomes.

Each script starts in a fresh scope. Keep dependent reads, calculations and writes together. Use `return` to send the next decision just the facts it needs. For example, a search can provide a count and a sample in one call.

```typescript
const { value } = await tools.io({ action: "search", query: "render($$$ARGS)", language: "ts" })
return { matches: value.entries.length, first: value.entries[0], truncated: value.truncated }
```

Code Mode also accepts a final top-level data expression such as `value.text`, `value.entries.length` or `({ count: rows.length })`. TS7 checks the original script and emits the return without evaluating the expression twice. Enclose an object in parentheses to distinguish it from a block. For a function call, use an explicit `return`, as in `return rows.map(row => row.name)`.

Bare calls, assignments and standalone `await` statements keep their [automatic preview](#automatic-previews) behavior. Await tool calls before using their results. A later script must define its own variables and refresh inputs that may have changed.

The journal preserves original tool results. MECA sizes observations for each agent using the effective context window, input occupancy and space reserved for the next answer. The execution memory budget is independent. Active file reads and History selections can stay visible across several decisions while they fit. Repeated identical reads can share one visible copy. Consecutive selections from distinct successful commands can be compared at the next decision if they fit beside the active files. A large log cannot displace those files. With discounted prompt caching, a write to a different file can leave a still-useful view in the cached prefix. Peer messages leave the comparison intact. Editing a file can retire earlier reads and invalidate successful checks. Unresolved failures remain available.

Once a decision has seen a large successful command or console log, later decisions can receive exit codes and recovery references. MECA weighs the cost of replacing cached input and rebuilding the following prefix. Short selected findings remain visible. Use the supplied `saved_result` expression to recover the script’s return value in `value.result`, the console in `value.console` or a paged text view. For individual operations, `sources` lists History IDs. Recovery receipts can instead include `saved_outputs` expressions. Both lists follow the invocation order of saved calls for explicit results and console output, even when parallel calls finish in a different order. Unsaved operations and page continuations have no slot in the displayed list. Attach labels when reordering or filtering results. Automatic observations keep their own references in completion order. Both forms use `tools.history({action:"read",ref})`.

On a successful write MECA records the changed paths. When an earlier read of the same file has a durable reference, its automatic result becomes a receipt with that reference. Unrelated reads, later reads, command failures and explicit returns remain available. Use History to inspect an earlier version.

`console.log` and `console.info` write to `console.stdout` in the result. `console.error` and `console.warn` write to `console.stderr`. MECA masks both streams before recording them. The script’s JSON return and both streams share a 4 MiB transport budget. An oversized write can leave a masked head and tail preview if space remains. Check `console.truncated` for omitted output. Extract the needed facts in the script before logging.

`setTimeout(callback, ms, ...args)` schedules a one-shot callback. Cancel it with `clearTimeout(id)`. Timers run on the script's event loop after pending host calls settle. They share the execution time budget and are canceled with the script. Use the [command controls](#command-lifetime) for pending jobs.

`process` provides `cwd()` for the project root, the host platform and Go architecture through `platform` and `arch`, `nextTick` through the Promise queue, and `stdout.write` and `stderr.write` through the same output capture. Its `env` starts empty and is local to the script. The host environment and process controls are unavailable through this object.

## Available host functions

| Task | Function under `tools` and available `action` values |
| --- | --- |
| [Discover tools](#discovery) | `catalog` (search, describe) |
| [Call an app tool](#app-provided-tools) | `app` (registered tool names) |
| Run and monitor commands | `command` (run, list, status, wait, stop, keep) |
| [Search](#searching-a-project), inspect and change files | `io` (search, list, read, image with a vision model, mkdir, write, patch) |
| Read instructions | `skill` (search, load, read) |
| Use enabled servers | `mcp` (list and supported protocol actions) |
| Inspect and operate a local application | [`desktop`](desktop-tools.md#run-a-check) when installed and enabled |
| Read and interact with pages | `web` (fetch, open, snapshot, click and other browser actions when available) |
| [Coordinate a team](#team-coordination) | `team` (discuss, messages, members, invite, claim, wait, finish) |
| [Recover evidence](#reusing-tool-results) | `history` (list, read) |
| [Coordinate agents](#sharing-a-result) | `swarm` (delegate, resume, instruct, ask, share, status, wait, stop according to role) |

### Searching a project

Use `tools.io` with `action: "search"` for read-only project searches. Omit `language` for case-sensitive literal text with ripgrep. Supply a language only with a complete ast-grep pattern. A partial name such as `fetch(` is a literal search even in TypeScript files. In the example below, a comment containing `fetch(` counts as a text hit. The syntax pattern matches calls even when there is a space before the opening parenthesis.

```typescript
const [{ value: mentions }, { value: calls }] = await Promise.all([
  tools.io({ action: "search", query: "fetch(", path: "src" }),
  tools.io({ action: "search", query: "fetch($$$ARGS)", language: "ts", path: "src" })
])
return {
  matchingLines: mentions.entries.length,
  callSites: calls.entries.length,
  examples: calls.entries.slice(0, 3),
  truncated: mentions.truncated || calls.truncated
}
```

Omit `path` for the project root or pass one project file or directory. Both searches run directly without shell expansion. Recursive searches follow the engines’ ignore rules and skip hidden entries and symlinks. No matches gives an empty `value.entries` array.

Each entry has a project-relative `path`, a one-based starting `line` and a masked `text` excerpt. The available context and the safe response size determine how many matches fit. If `value.truncated` is true, narrow the query or path, or [read the relevant lines](#reading-files) for more context. Read the file before replacing it. A search excerpt is insufficient to establish its current contents.

If a syntax search misses a known call, include its surrounding statement or check the literal name. For example, ast-grep can parse a standalone Go pattern such as `pkg.Open($ARG)` as a type conversion. The pattern `$$$LEFT = pkg.Open($ARG)` supplies the context for an assignment.

For file names, regular expressions or custom flags, use [a shell command](#running-commands) such as `rg --files src` or `rg -n -i 'session' src`. Quote shell patterns containing dollar signs. A ripgrep exit code of 1 means no matches.

MECA detects literal `rg` and `ast-grep` names in the submitted command or stdin and adds the corresponding private directories to that shell's PATH. Scripts that construct a name dynamically or invoke it only in another file should not assume a bundled executable is on PATH. Shell commands run with the user's permissions.

### Running commands

Each `tools.command({action:"run", command})` starts a fresh shell in `project_root`. Use `stdin` to pass literal text, independently of the script. The next call starts back at the root.

| MECA host | Shell | Example command |
| --- | --- | --- |
| macOS and Linux | POSIX `/bin/sh` | `cd src && pwd` |
| Native Windows | PowerShell 7 when on PATH, otherwise Windows PowerShell | `Set-Location -LiteralPath 'src' -ErrorAction Stop; Get-Location` |

Use `cmd.exe /d /c` explicitly for a Windows batch command. PowerShell profiles are disabled. Prefer forward slashes for file action paths, such as `src/app.ts`. Quote Windows command paths containing spaces. File tools reject drive-relative paths, alternate streams and device paths. Network paths must belong to an explicitly opened UNC workspace. Pasting a path never opens a network share.

```typescript
const { status, value } = await tools.command({action:"run", command:"python3 -", stdin: 'print("hello")\n'});
return { status, state: value.state, exit: value.exitCode, output: value.stdout, error: value.stderr };
```

The command returns a `ToolResult<CommandValue>`. The streams belong to `value` for run, status, wait and stop. Returning `value` from a script places its fields directly under the script’s `result`. Console output is separate.

An exited command can have `status: "ok"` and a nonzero exit code. Inspect the exit code and output. Launch, interruption, cleanup and capture failures are separate errors. MECA records masked output. Live status checks use small excerpts. A settled command can use more of the decision’s available space, shared between stdout and stderr. Larger captures retain their log paths.

Use `"$MECA_SCRATCH"` on POSIX shells and `$env:MECA_SCRATCH` on PowerShell for temporary files. MECA creates a private directory on demand and removes it when the run ends. Keep deliverables in the working directory.

### Coordinating shell writes

For Windows command batches and Team work, MECA uses the local PowerShell parser and parameter binder to identify literal destinations before execution. It handles quoted paths, argument order, pipelines and redirection. The parser receives scripts as data. Unresolved write targets require exclusive project access. The runtime rechecks known paths against current ownership when a queued command can start.

An arbitrary program or script can still make changes that are invisible to syntax analysis. Use file actions for precise changes and declare overlapping Team work before invoking external programs.

### Command lifetime

For a finite build use `tools.command({action:"run", command, mode:"background"})` to receive an ID while retaining its workspace reservation. For a **temporary service that does not write project files**, use `const {status, value} = await tools.command({action:"run", command:"python3 server.py", mode:"service"})`. The service releases the workspace after launch. This declaration is not a sandbox. Check readiness before use and stop the service by ID when finished. Unkept services stop at the end of the request. A daemon outside the process group, including a detached container, requires its own cleanup.

- Stop temporary work with `tools.command({action:"stop", id})`.
- Inspect a command immediately with `tools.command({action:"status", id})`.
- Wait for finite work with `tools.command({action:"wait", id})`. If the command holds a workspace claim that a peer needs, an open-ended wait returns with `value.blocking` while that contention persists. The process stays alive. Stop an unneeded server by ID or take independent work. Avoid polling a blocked claim.
- Only when the user requests continued operation, call `tools.command({action:"keep", id})` on a running process. The same process moves to the open conversation. Request-scoped output capture and workspace reservations end at handoff. Keep only independent services that do not rely on scratch files or continue editing the workspace.
- Use `tools.command({action:"list"})` to find retained IDs marked `kept`. The owning conversation can inspect or cancel them in later requests. Closing the conversation or exiting MECA stops retained groups, including in one-shot mode.

An early final answer with outstanding finite commands sends their status back to the model. A second answer without resolving the same pending work ends the request as incomplete and cleans up request-owned processes. MECA does not infer process lifetime from the command text.

## Automatic previews

Use `return` to select what the next decision needs. An explicit `return null` is a result. If a completed script returns no value, MECA uses its console output and any pending or unsuccessful command receipts. With neither a value nor console output, it can show a bounded preview of committed results.

Automatic results, explicit returns and console output share the available space for the next decision. The script operates on the original values of each page. MECA retains masked originals in the journal. A complete compact representation can remain in context across decisions. Recover a missing detail from its individual source only when needed.

If the steps are known, compute on the data while it is in scope. Use a typed collection for dynamic keys. This example returns file lengths without sending both file bodies back to the model.

```typescript
const paths = ["README.md", "go.mod"]
const pages = await Promise.all(paths.map(path => tools.io({action: "read", path})))
const lengths: Record<string, number> = {}
for (const page of pages) {
  const {status, value} = page
  if (status !== "ok" || value.nextCursor) return {path: value.path, status, more: !!value.nextCursor}
  lengths[value.path] = value.text.length
}
return lengths
```

For a successful, recoverable tool result, the runtime checks the shape of the masked data. The same rules apply to project search, commands, files, web observations, MCP and other tools.

1. **Remove repetition without losing data.** A `sequence` describes every line in the returned text. MECA verifies each literal and number before showing the pattern. In `part-{007..013..2}.txt`, the four numbers are `007`, `009`, `011` and `013`. Multiple ranges advance together, once per line. A backslash escapes literal braces and backslashes. The separator and final line ending are recorded separately.
2. **Keep row order.** Large arrays of records with the same fields in the same order can appear as `rowCount` and `columns`. The values at the same position belong to the same row. A column may have a `constant`, an inclusive numeric range with `step`, or a common `prefix` and `suffix` around each item in `values`. The row count describes the returned array, which may itself be one page.
3. **Filter remaining text when useful.** The bundled RTK OSS filter can shorten multiline text of at least 2 KiB. For a table, MECA offers at most the largest remaining eligible text column. RTK reads masked text locally. MECA requires at least 25% savings against the best existing view. A busy filter, memory pressure or insufficient savings leaves the previous representation in place.

A `preview` marked `truncated: true` can omit details. Only use complete columns for positional comparisons. If a needed detail was omitted, [recover it from the saved result](#reusing-tool-results) without rerunning the tool.

If an MCP server sends identical JSON as both structured data and a single plain text block, the automatic preview can keep just the structured copy. Annotations, distinct values and separate explanations stay visible. A background command that completes during a successful wait can also use a recovery reference after the script commits. Failures and command diagnostics remain visible.

Within one request, agents can reuse a compact representation after independently obtaining the same masked text. Each recipient keeps its own History reference. The request releases all shared representations at the end. This summary is independent of [Team read sharing](#mcp-tools). It never grants access to other results.

### Explicit returns

MECA compares complete arrays, structured objects and large strings against the recoverable results of the current script. An unchanged value can become a compact view even inside an object, a console argument or one layer of `JSON.stringify`. Calculations, filtered or reordered rows and edited text keep their values within the [result budget](#reading-large-results). An exact copy is indistinguishable from the original.

```typescript
const { value } = await tools.io({ action: "search", query: "TODO", path: "src" })
const files = [...new Set(value.entries.map(hit => hit.path))]
return { files, hits: value.entries, truncated: value.truncated }
```

Here `files` is computed from the original entries. Only `hits` can become a table. If the task only needs the affected files, return `files` directly. The same matching applies to complete arguments of `console.log`, `console.info` and `process.stdout.write`. The journal retains the script’s masked return value and captured console within their limits.

## Reading large results

For paged results, read `value.text` or `value.entries`. A nonempty `value.nextCursor` means another page is available. A truncated [project search](#searching-a-project) instead needs a narrower query or path. For a full scan, keep the original page and destructure its fields separately. The page owns the async iterator. Iteration starts with the first line or item, including the preview. Stop as soon as you have the answer.

```typescript
const page = await tools.io({action:"read", path:"build.log"});
const { status } = page;
if (status !== "ok") return status;
for await (const line of page) {
  if (line.includes("ERROR")) return line;
}
return null;
```

Text yields strings without LF or CRLF endings. Lines can cross internal read boundaries. Use the original `value.text` for exact formatting or edits. Lists yield individual entries.

```typescript
const page = await tools.io({action:"list", path:"src"});
const { status } = page;
if (status !== "ok") return status;
for await (const entry of page) {
  if (entry.name === "main.go") return entry;
}
return null;
```

MECA reads the next part on demand and checks access and source revisions again. If a source changes, discard the partial result and restart. Each native continuation counts as a tool call. Use `rg` for pattern searches across large local files. Keep only the matches or aggregates you need.

For manual continuation in a later script, save the current preview's `value.nextCursor` and pass it to the original operation. An iterator stays local to its script. Browser and WebFetch cursors are single-use and request-scoped. Return useful facts before raw web pages and screenshots leave active context. Check the live source for unread or updated material.

## Reusing tool results

A complete sequence or table can answer a question directly. A `sources` ID or a Team observation’s `ref` identifies the evidence. For a missing detail or a new calculation, pass that ID to `tools.history` with `action:"read"`. A recovery receipt may also include a ready-to-use expression in `saved_outputs`. Use a live tool when you need current state.

Without a reference, search saved metadata. For example, if the latest command was a Go test run, extract its first failure from the saved page.

```typescript
const { value: history } = await tools.history({action:"list", query:"command.run"});
const check = history.entries.find(item => item.tool === "command" && item.action === "run");
if (!check) return "No match on this page";
const { status, value } = await tools.history({action:"read", ref:check.ref});
const failure = value.stdout?.split("\n").find(line => line.includes("--- FAIL:"));
return { status, exitCode: value.exitCode, failure, truncated: value.truncated };
```

History entries and Code Mode observations identify grouped operations with separate fields. For example, `tools.io({action:"read", path})` has `tool: "io"` and `action: "read"`. The newest records appear first. Search by tool or action, such as `command.run`. Private records also support target paths. Shared records support titles and authors, including an exact `author` filter. Queries do not scan command output or file contents.

Lists contain metadata for saved file reads, completed commands, fetched documents and authorized messages or reports. Single can also list MCP calls and resource reads. File reads remain private even if the file later changes. A saved reference can only resolve within its original access scope.

Complete tool results use the same `{status, value}` contract as live calls. A saved page can indicate truncation, but its original live cursor is not reusable. For an oversized saved output, MECA sizes each text window in `value.text` using the available input space. A complete structured result keeps its original fields for calculations. A diagnostic also uses `value.text`. Use `for await` to stream a large saved result or list. A saved file read covers only its original range. Subsequent native reads retain their own history records. Restart after a credential mask change.

The script receives the saved page with current credential masking, even if the file has changed. Returning or logging it unchanged can produce the same compact preview. To quote lines 21–23 from a saved file page with reference `r21`, extract just those lines.

```typescript
const { value } = await tools.history({ action: "read", ref: "r21" })
const lines = value.text?.split("\n")
return { excerpt: lines?.slice(20, 23), truncated: value.truncated }
```

### Sharing a result

Use `agent.name` and the working roster to address peers. Team chat is public within the room. Mentions and replies direct attention without assigning work or granting access to private sessions.

| `tools.team` call | Result |
| --- | --- |
| `{action:"discuss", message, to:"Ren"}` | Send a message and return its `value.sequence`. Omit `to` for general chat or pass several names. |
| `{action:"discuss", replyTo:12, message}` | Reply to message 12. Use the immediate parent number for a nested reply. |
| `{action:"discuss", to:"Ren", forward:12}` | Share an existing public message by reference. The recipient can identify the sender and original author. |
| `{action:"messages"}` | Open unread chat for this peer. Only the returned messages are marked read. |
| `{action:"messages", sequence:12}` | Open one public message. A forward resolves to the original text and includes `forward` and `forwardAuthor`. |
| `{action:"messages", thread:12}` | Open the conversation from its root, including nested replies in order. Unrelated chat stays unread. |
| `{action:"messages", index:true}` | Browse numbers, senders, mentions and references without bodies, attachments or read receipts. |

Read `value.entries` or iterate pages with `for await`. The index leaves `text` empty. If a script fails to deliver its result, its messages return to the unread queue. A forward keeps its own number. Replying to it starts a separate thread unless the sender linked it to an existing message. Open useful messages alongside independent work to avoid an extra model turn.

```typescript
// Parent, using an assignment number returned by delegate
const { status, value } = await tools.swarm({action:"instruct", task:2, message:"Change the endpoint to /users."});
return { status, recipients: value.count };
```

```typescript
// Child, in a separate script
const { status } = await tools.swarm({action:"ask", message:"Which of the two API versions should remain public?"});
return status;
```

Only the parent can redirect work. It addresses an assignment with `task` or uses `to` for a working peer’s name, an array of names or `"all"`. A queued assignment receives instructions and directed results on admission. A Team assignment delivers them to its working peers. Use paths relative to the assigned directory, including in follow-up instructions.

An instruction returns `status: "queued"` with `value.count` and `value.ref`, or `unavailable` if any destination is absent. For a missing task recipient, check `value.current`. An instruction wakes a waiting child and supersedes a pending decision before new effects. A new instruction releases an outstanding shell observation so the child can act on it. The command remains owned and can be inspected or cancelled by ID. Only `stop` requests cancellation.

The parent receives a live roster. Use `const { status, value } = await tools.swarm({action:"status", task:2})` for additional details. The status call shows `value[2]?.receivedThrough` by participant when an instruction has entered their context. Compare this with the instruction reference to distinguish receipt from execution. Verify the outcome from the completion report.

A delegated Single worker and every peer on a delegated Team receive `ask` and `share` in their `tools.swarm` contract from the first decision. Standalone Single and Team sessions have no Swarm channel. The parent has its own coordination actions. Use Team chat for messages within the same Team.

- A plain final answer completes the assignment. MECA delivers it to the parent once. Routine progress appears on the board automatically.
- Use `ask` for an unresolved decision. A waiting parent wakes up. A busy parent receives the question at its next decision boundary and can respond with `instruct`. The sender can continue independent work.
- Use `share` for evidence needed by another assignment. Working recipients see it at a decision boundary. Queued recipients receive it on admission. The message does not wake the parent. A single assignment has no sibling to address.

## Reading files

Use `tools.io({action:"read", path})` for a page of UTF-8 text or `tools.io({action:"read", path, startLine: 5, endLine: 20})` for an inclusive range. Line numbers start at one. To continue a long document, pass `startLine: -12` without `endLine` for its last twelve lines. Zero is invalid. Check `status` before using `value.text`. An absent file returns `status: "missing"` without throwing. A file can be `ok`, `missing`, `binary`, `not_file` or `changed`. Only Team can return `pending`. In that case, `value.owner` and `value.workRef` identify the peer and the pending work.

A text page reads up to 128 KiB of source data. Line counts depend on the selected range, UTF-8 length and line endings. The result contains text without inserted line numbers. Use the [async iterator](#reading-large-results) to process a range spanning multiple pages.

Every read checks the current file and supplies the requested text to the script. When the same read-only selection and computed value are already visible in this turn, MECA can replace the repeated body with `same_read_as` and a `saved_result` lookup. Different ranges, edited values and failures remain distinct.

For overlapping batches, `same_items_in` points to prior results in selection order. A `null` at index `i` means the value appears under that zero-based index in `new_items`. For example, after reading A and B, a second batch containing B and C can reuse B and show only C. These annotations describe the model view. Use an ID from `sources` to restore an individual operation or `saved_result` to recover the exact script output. The script still receives ordinary tool results.

Within one Team request, peers can share the latest matching masked file page. Each reader independently checks access, file identity, revision, selected lines and the current credential mask. Sharing a page leaves each peer’s journal and write checks independent.

Use `tools.io({action:"list"})` for the root or `tools.io({action:"list", path, limit: 50})` for a directory. The result includes the requested `value.path` and defaults to 100 entries per batch. To resume a listing in a new script, use `tools.io({action:"list", path, cursor})` with the same path and the previous `value.nextCursor`. A file cursor keeps the selected line range. If the status is `changed`, restart without a cursor.

### Changing files

Each operation accepts one path. Use independent calls for unrelated files.

| Operation | Effect |
| --- | --- |
| `tools.io({action:"write", path, content})` | Write a complete UTF-8 file with the supplied line endings, creating missing parents. |
| `tools.io({action:"patch", path, diff})` | Apply one or more independent line or fragment replacements in one file. All changed ranges must match before publication. |
| `tools.io({action:"mkdir", path})` | Create a directory and any missing parents. |

Write and patch return `value.changed`, `value.lineCount` and `value.characters` with the path. Counts describe the final file even when unchanged. Characters are Unicode code points including whitespace and line endings. A final unterminated line counts.

Read an existing file before replacing it completely. MECA tracks the last file read or written at each path by this executor. All file changes check for changes during preparation and again before publication. On `file_changed`, read the current file and reconcile changes before retrying. Shell commands do not establish a file version.

To change part of a long line, use `@@ text` with one exact, unique fragment and its replacement. Use an empty `+` line for deletion. A known fragment needs no preliminary full-file read. For an ambiguous match, inspect the indicated lines and include more surrounding text. An error leaves the entire file unchanged.

```ts
const { status, value } = await tools.io({
  action: "patch", path: "chapter.md", diff: "@@ text\n-north entrance\n+east entrance"
})
return { status, characters: value.characters }
```

For whole lines, start each hunk with a line containing only `@@`. Prefix original lines with `-`, new lines with `+` and unchanged context with a space. Each original range must include a nonempty line and match uniquely in the unchanged source. Hunks must be disjoint. MECA ignores identity replacements, then locates all changes and sorts them by source position. A hunk marked `@@ text` with context or a multiline replacement also requires a unique whole-line match. Send only hunks. Omit filenames, line numbers and wrapper markers. A format error points to the line in the supplied diff.

```ts
const { status, value } = await tools.io({action:"patch", path:"settings.ts", diff:[
  "@@",
  "-const retries = 2",
  "+const retries = 3",
  "@@",
  "-const logging = false",
  "+const logging = true",
].join("\n")})
return { status, value }
```

To append complete lines, use one `@@ EOF` header followed by `+` lines. MECA inserts a separator if the file lacks a final newline and terminates each added line using the file’s newline convention. For example, `await tools.io({action:"patch", path:"notes.md", diff:"@@ EOF\n+Next steps\n+Review the build."})` adds two lines atomically. Each successful section is visible independently. Inspect the current tail after interruption. A new append containing the same text intentionally repeats it. Generate repeated structures locally and use `Promise.all` only for independent paths.

## Team coordination

Peers share work numbers for the current request, including within a Swarm Team child. Use the file operations directly for individual changes. MECA holds a short file reservation through the committed outcome. It respects existing claims without changing your work number. An identical replacement returns `value.changed === false` after rechecking the file.

Use `tools.team({action:"claim", summary, paths})` to reserve planned work, declare shell outputs or arrange a handoff. A file claim permits preparing its parent directories without claiming their other files. File writes create missing parents automatically. Supply the complete intended scope. A successful change replaces your previous declaration and can fail outstanding dependencies on it. Check the returned `status`.

Submit independent operations together. Team updates publish in order. A message that depends on the claim outcome must wait for that result.

```typescript
const [{ status, value }, { status: readStatus }] = await Promise.all([
  tools.team({action:"claim", summary: "Implement the cache", paths: ["cache.go"]}),
  tools.io({action:"read", path:"cache.go"})
]);
if (status !== "acquired") return { status, value };
return { work: value.sequence, readStatus };
```

- `acquired` gives the work number in `value.sequence`. Return a `conflict` as a normal result. It identifies the owner and lists the caller’s retained paths in `value.owned`. Choose independent work or arrange a handoff. Conflicting edits remain blocked.
- Set `dependsOn` to up to 16 peer work numbers for a dependent claim. Omit it for independent work. For a domain or invitation, omit `workRef` unless you have the sequence returned by `tools.team({action:"discuss", message})` for that proposal.
- Pass exactly one of `path`, `member` or `workRef` to `tools.team({action:"wait", member})`. Waiting by name follows the peer’s replies even while the peer holds a claim. A reply directed only to someone else does not satisfy this wait. A path with no owner returns `unassigned`. For `ambiguous`, choose a work number from the candidates.
- A reply or completed handoff can return immediately even during a command. If suspension would create a cycle or leave an active command unattended, `blocked` returns control with guidance in `value.next`. Settle the identified command before retrying or releasing its claim.
- An immediately available result lets the script continue. A suspended wait ends the script and releases the VM. Complete independent calls before entering a wait that may suspend. A handoff yields `ready` or `failed`, feedback or a parent instruction yields `notified`, and user steering yields `superseded`. Check the prerequisite again when needed.
- A plain answer releases the current claim and hands off the result. Use `tools.team({action:"finish", status: "ready"})` only to release early while continuing other work. It wakes dependents without forcing every peer to generate a new answer. If no work was claimed, the result is `unassigned` with `value.changed` set to false. No work is published. Signal a blocked handoff with `status: "failed"`. An identical handoff already reviewed by the recipient stays in public history without a second inbox delivery.
- Use `tools.team({action:"members"})` for details beyond the working roster. `state` is `working` during execution and waits, or `complete` after a committed contribution. A previous interruption without a confirmed outcome may have no state. Invite a completed peer by `name` to reuse the same session for new work. A mention alone never restarts a peer.

Run builds and tests with `tools.command({action:"run", command:"go test ./api"})`. Agree on one owner for a shared check after handoff. On failure, share the failing input and expected and actual results with the file owner. Repeat a check after a relevant change or when the outcome is unclear. Each call starts a new command.

The overview shows active commands and recent passive results. It can omit a completed command from its owner’s view when the corresponding result is already present. The latest shared success can remain after its author finishes until a new observation or user update arrives. Failures reach teammates through the shared conversation. Check that the result still applies before relying on it.

## Swarm delegation

A [Swarm parent](usage.md#swarm-mode) answers from context, assigns work and combines the final answers. Its active catalog covers coordination and discovery. Only workers have access to workspace tools. Delegate file inspection, commands, browsing, implementation and verification to workers. Delegate independent outcomes together with `tools.swarm({action:"delegate", tasks})`. Keep coupled edits and checks together. The concurrency setting limits outstanding assignments (default four, maximum 16). One assignment can cover the whole request.

Put shared requirements in `contract` once. Each child receives the contract and its own nonblank `objective` on its first decision and on resume. Include exact requirements and relative paths in the objective. Children inherit skills selected by the user. The runtime resolves explicit `$` mentions in user messages. Assignment text and handoff reports never trigger skill lookups.

Swarm tools resolve relative paths from the current assignment directory. Code can obtain the physical directory with `process.cwd()`. At startup, Team peers and delegated workers can see when their directory lacks a `.git` entry. A parent worktree may still exist.

For a shared dependency, have one worker obtain the facts and send them to the consumers. Assign integration and its check to a worker with the required scope. A worker’s final answer should state the outcome, verification and any remaining gap. If the answer itself is the deliverable, include it in full.

Omit `root` for the current project. For a new project, set `root` to its relative directory. Independent tasks can run concurrently in the same root, even when their files share a folder. Omit `directory` for these tasks.

```typescript
const { status, value } = await tools.swarm({
  action: "delegate", root: "course",
  contract: "Both examples use GET /items and an array of {id, name}.",
  tasks: [
    {objective: "Write lessons/api.md and verify the server example."},
    {objective: "Write lessons/cli.md and verify the client example."}
  ]
});
return { status, assignments: value };
```

Set `directory` to reserve a separate subtree relative to the root. Overlapping directory reservations run in sequence. MECA prepares the working directories before starting the children. Each child sees its working directory as `project_root`. File changes stay within the assigned directory. Unrestricted shell commands reserve the full workspace and retain the host user's permissions. Sharing a contract grants no additional access.

Use `after` when a task requires its predecessor to succeed. For a task that can start with an intermediate result, use `afterReport`. Choose a single earlier task in the batch by its one-based position. For multiple prerequisites, let the batch finish before dispatching the dependent work. MECA tells the producer which task to notify. The consumer becomes eligible after the directed report is committed or the producer finishes successfully. Directory and resource checks still apply.

Pass tasks inline or as `SwarmTask[]`. Omit `team` for Single. To start equal peers, set `team` to the initial count (2–200). Team members can invite other peers. Every Team uses one Swarm slot. To give a child access to specific shell or report results from this Swarm, include `share: ["b12"]` using references explicitly shared with the parent. A reference in prose alone confers no access. Private reads and directed messages cannot be granted this way.

```typescript
const tasks: SwarmTask[] = [
  {objective: "Identify the API contract and affected callers."},
  {team: 3, objective: "Update the endpoint and its callers, then verify the contract.", after: 1}
];
const { status, value } = await tools.swarm({action: "delegate", tasks});
return { status, assignments: value };
```

Keep the task number returned by delegation for reports, instructions, status, stopping and resuming. The number stays with the task across attempts and can differ from its row position. For a directed report in a new shared batch, a child can look up the task numbers in its own status. Other objectives and private histories stay private. Only `after` and `afterReport` use the earlier position within the same submission, starting at 1.

After the script, MECA waits for the batch without holding a worker or inference slot. The parent can address an explicit user change in the same script using the returned task number. The roster supplies contacts and task states. Request status for delivery receipts.

| Action | Behavior |
| --- | --- |
| `delegate` | Admit tasks and return immediately with assignment numbers. MECA also accepts a canonical absolute directory inside the assigned project. An absolute `directory` must stay inside the selected root. Parent traversal and paths crossing symlinks are rejected. Use `from` for a handoff to a new session. A failed prerequisite blocks dependent work. |
| `resume` | Reopen the same task and session. Include a new `message` to revise completed work. |
| `instruct` | Change outstanding work by task or recipient. A late instruction cannot restart a completed session. |
| `ask` | Request a decision from the parent when blocked. |
| `share` | Deliver evidence to another assignment by its task number. |
| `status` | Inspect active assignments or one task. A child sees only its own assignment. Its optional `batch` lists the task numbers in this submission, including its own. |
| `wait` | Request a decision at the next settlement, user input or decision request. Use only when an early result matters. Both `wait` and `stop` end the script. A parent text response while children remain publishes progress and resumes automatic collection. |
| `stop` | Pass the task number returned by delegation. Cancel only that assignment and wait for its resources to be released. |

To start a client as soon as the API owner publishes a contract, submit both tasks together.

```typescript
const { status, value } = await tools.swarm({action:"delegate", tasks:[
  {directory:"api", objective:"Send the field name as soon as it is known, then implement the endpoint."},
  {directory:"client", objective:"Use the shared field name in the client.", afterReport:1}
]});
return { status, assignments: value };
```

A child can send a result before it finishes. For example, if assignment 2 needs the new field name, its producer can run the following call.

```typescript
const { status, value } = await tools.swarm({action:"share", task:2, message:"The response field is user_id."});
return { status, ref: value.ref };
```

Use `share` on a delegated task for [selected current attachments](usage.md#what-the-model-receives) such as `["image:1"]` (one-based). Use the optional `share` field on `instruct`, `ask` or `share` to authorize access to specific shell and report references. Children may share results from their own assignment. A reference written only in prose grants no access.

A sibling report is evidence. It cannot replace an instruction, cancel an action or open another session. `queued` confirms delivery was scheduled. An unavailable target may have finished. Report any unresolved dependency to the parent. Use `after` when the entire prerequisite must succeed.

Delegation returns a record keyed by task number. Each `value[task]` contains `mode` and `state`. The scheduler delivers the outcome separately.

- For a successful assignment, the parent receives `task`, `mode`, `status` and the full redacted final answer in `report` once. Tool logs, changed paths and intermediate updates stay outside this message. A dependent worker can receive a History reference for a large report.
- On failure, `failure` contains a code and a public reason. A task with `resumable: true` can be retried. If MECA cannot save the child outcome, it stops the batch. Reopen the conversation to reconcile committed work before retrying.
- To revise completed work in the same child session, use `const {status, value} = await tools.swarm({action:"resume", task:2, message:"Adjust the existing counter to increment by three."})`. A new direction is required. The task number, mode, directory and Team membership stay with the worker. If a required directory has become a file, restore its layout or deliberately hand the work to a different session. A running task takes `instruct` instead.
- For a handoff, set `from` to a settled board number. This starts a new session with the prior objective and report as untrusted data. Assignment text and reports have no separate Swarm length limit. Common request, memory, storage and transport limits still apply. The board shortens previews and keeps the original text for inspection. Include any specific constraints or outstanding checks in the new objective.
- To continue a queued, suspended or failed task from the list supplied to the parent, use `const {status, value} = await tools.swarm({action:"resume", task:2})`. Select the saved number of the desired outcome. Unfinished predecessors resume first. Completed predecessors supply their report reference. A directed report already delivered to a queued task still satisfies its early dependency. The same number addresses the resumed attempt. An optional `message` updates the direction before admission. It survives interruption while the task waits for a prerequisite. MECA reopens the original session and restores its scope and Team roster. Inspect partial effects before retrying. Use a handoff to change mode.

## MCP tools

Use the supplied server name directly. When the name is missing or ambiguous, call `tools.mcp({action:"list"})` and select the appropriate scope. Use its `@`-prefixed ID to resolve a collision. [Server setup](configuration.md#mcp-servers)

Call a known tool directly. If its name or inputs are unclear, search with a capability keyword. Group independent reads in `Promise.all`. Await dependent operations in order. MECA uses the server’s `readOnlyHint` to decide which calls can [run concurrently or share a result](configuration.md#concurrent-access). The hint grants no extra access. No tool names need to be configured.

```typescript
const { status, value } = await tools.mcp({action: "tools/search", server: "learn", params: {query: "search"}});
return { status, tools: value.tools, next: value.nextCursor };
```

In Team, the first identical read from each peer can use one [shared observation](configuration.md#concurrent-access). A reused response has `value.reused === true`. Each participant can inspect the complete result and has a separate local History reference. For a separate measurement or a live value, use `fresh: true` on `tools/call`. It applies to the current call and is never sent to the remote tool. An ordinary repeat by the same peer also requests a new observation.

Search returns up to eight matches per page. Check `value.partialMatch` and `value.alternatives` against the tool description and input schema. Use `value.nextCursor` to continue or narrow the query if `value.narrowQuery` is true.

For a single text block, `tools/call` and `resources/read` also expose `value.text`. It uses the same string in the script and stays out of serialized responses. This view is available when reading the complete result from History. For multiple blocks, inspect `value.content` or `value.contents` and narrow the block type before reading its fields. Check the server schema for `structuredContent`.

After checking the schema of `microsoft_docs_search` on the registered Learn server, call it with a search query.

```typescript
const { status, value } = await tools.mcp({
  action: "tools/call",
  server: "learn",
  params: {name: "microsoft_docs_search", arguments: {query: "Azure Functions"}}
});
return { status, error: value.isError, content: value.text ?? value.content };
```

## Browser tools

In the desktop app open **Settings → Extensions**, or stop running MECA processes and run `meca install --ext browser` as the execution account. The installer checks Chrome or Chromium and can provision a managed browser. Set `MECA_BROWSER_EXECUTABLE` to an absolute path to select an installed executable.

- Use `tools.web({action:"fetch", url})` for text, Markdown and JavaScript-rendered HTML. Iterate the text or resume with `tools.web({action:"fetch", cursor: value.nextCursor})` without the URL. Extraction runs locally. The first and subsequent pages use the available input space and the document safety limit. Private or local addresses must match the URL supplied by the user. HTML rendering restricts resource requests to validated same-origin reads.
- Use `tools.web({action:"snapshot"})` to inspect controls. The same interface accepts navigation, input, text, errors, screenshot and close actions. Screenshots require image support. The first page and continuations use the remaining input budget. Iterate the text or resume with `tools.web({action:"more", cursor: value.nextCursor})`.
- Open a static page with `tools.web({action: "open", path: "site/index.html"})`. Supply either a project-relative HTML path or an HTTP(S) URL. The file path may be relative or absolute within the project. Local previews use a session-owned loopback server restricted to the page directory and static resources. Hidden entries and symbolic links are excluded. Use the application’s own server for API calls and root-relative routes.
- Read `value.text` for text. If the managed browser is unavailable, reuse existing project checks or inspect the files and report which interactions remain unverified.
- In Swarm, assign browser checks to a worker. Opening the current page preserves its state. A recent document can return `reused: true` for read-only inspection. Request a snapshot or reload before interacting.
- Single uses a dedicated browser. In one Team or Swarm request, workers can share the Chromium process. Each has a separate disposable browser context, pinned target, storage, cookies and helper session. A browser crash can affect the entire group. Set `MECA_BROWSER_ISOLATION=process` for independent processes. Never share live element references between agents.
- Close the session when finished. `MECA_BROWSER_MAX_SESSIONS` sets the combined interactive and document session limit, which defaults to three. Capacity waits are cancellable. A deferred open can return `value.busy` when it would block an owner. An already open interactive session cannot wait for itself to release a WebFetch slot.

## App-provided tools

A trusted application can register tools through [the external host API](host.md). A task selects an app catalog independently of its model. With `externalOnly: true`, the app supplies the task tools while skill readers and applicable team functions remain available.

Call `tools.app` with the registered name as `action` and the tool's own input object as `args`. You can omit `args` when the tool has no required fields. For example, an app can register a `canvas` tool that accepts a list of named items.

```typescript
const { status, value } = await tools.app({action:"canvas", args:{items:[{name:"one"}]}});
return { status, value };
```

MECA forwards the registered name and original arguments using the existing [host protocol](host.md#private-calls-and-payloads).

## Resource limits

One compiler at a time runs per MECA process with a 10-second timeout and a 64 MiB Go soft memory target. Each program runs in a fresh environment with a 1 MiB source limit and a 64 MiB V8 isolate budget. Worker RSS also includes the engine and native allocations. Script execution and transport share a 10-second budget that excludes time spent waiting for host tools. MECA stops the worker after the script ends or the request is cancelled. A script can issue up to 4,096 host calls with 32 pending at once. The 4 MiB JSON limit protects the worker transport. The same ceiling applies to automatic fallback results. These per-script guards leave the agent free to run further scripts. A history scan can process more data across bounded windows. The process admits up to four simultaneous workerd programs, subject to memory availability. Memory use also depends on the longest line and any values your script retains.
