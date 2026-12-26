# Terminal and WebUI

Run `meca [path]` for the terminal. For the browser, [start the WebUI](#web-interface). Use `!model` to [connect a model](configuration.md#model-connections) with native tool calling.

## Commands and keyboard

Type `!` for commands or `#` for [skills](skills.md). In the terminal, move through suggestions with the arrow keys. Enter selects a command and Tab inserts it.

| Command | Action | WebUI location |
| --- | --- | --- |
| `!model` | Connect a model and configure reasoning | Settings → Model |
| `!mode` | Choose Single, Team or Swarm and set the Swarm limit | Settings → Execution |
| `!config` | Inspect session and runtime information | Settings → Execution |
| `!mcp` | [Manage MCP servers](configuration.md#mcp-servers) | Settings → MCP servers |
| `!language` | Choose the interface language | Header language menu |
| `!dir [path]` | Browse files and choose references | Files tab |
| `!skills` | Browse skill instructions and references | Skills tab or composer menu |
| `!compact` | Summarize the active context of an idle conversation | Composer command |
| `!new` | Start a new terminal conversation | Use the new conversation button |
| `!quit` | Exit the terminal | Close the browser tab to disconnect |

## Execution modes

Each conversation has one mode. Changing between Single and Team during a task affects the next request. Enter or leave Swarm while idle.

- **Terminal** — Open `!mode`. Use Up or Down to choose a mode. On Swarm, press Tab or Right to focus the session limit. Up increases it and Down decreases it. Tab or Left returns to the list. Press Enter to save or Esc to cancel.
- **WebUI** — Check the mode below the composer. Open **Settings → Execution** with `!mode` or `!config`. Select a mode and choose **Save**. Saving a mode before the first message creates a conversation and keeps the draft.

| Mode | Who handles the request | When to use it |
| --- | --- | --- |
| Single | One agent works in the selected conversation. | A focused change or question |
| Team | Two agents start together and can invite others. They share the project and public discussion while keeping private contexts. | Work that needs ongoing coordination |
| Swarm | A parent delegates assignments to private Single or Team sessions and reports back in the same chat. | Several deliverables or steps with dependencies |

### Team mode

Two equal peers start by default with independent contexts. They can investigate different explanations, share findings and agree on a solution. A useful discovery can be a full contribution. Only the last working peer reports the combined result. When a task resumes, MECA can leave peers with confirmed contributions inactive. At least two peers participate, and teammates can invite someone back.

Each peer has a name and a private context. The [Team chat](codemode.md#sharing-a-result) groups unread notices. A general message waits until the next decision. A mention or a reply alerts its recipient. Peers can open a single message, follow a thread or forward evidence. User instructions, relevant conflicts and final handoffs still reach the affected peers directly.

A peer is **working** while contributing or waiting, and **complete** after finishing its contribution. Stopping a worker does not count as success. A new invitation can bring a completed peer back with its existing name and session. Unread counts belong to the current participation. The room retains earlier messages for lookup.

MECA keeps the latest Team status in each peer’s context. If the provider reports a cache miss on repeated input and has yet to report a cache read or write, MECA drops older status updates from subsequent requests. This leaves the conversation, shared evidence and unread messages intact.

MECA reserves individual file changes automatically. Use an explicit [claim](codemode.md#team-coordination) to coordinate a longer contribution, handoff or shell output. Competing changes stop before publication. Check the latest state before continuing and reuse any completed checks.

A single file change uses a short reservation. For several edits in the same file, MECA can apply [ordered line changes](codemode.md#changing-files) together. A long document can be extended one section at a time. After a stop, check the latest saved section before continuing.

### Swarm mode

The parent can answer from context. For fresh inspection or implementation it delegates one or more assignments and combines the results. A child works alone or with equal Team peers. Each child can use skills you selected with `#`. The parent specifies the initial Team size when delegating collaborative work.

For example, one child can define an API and share the contract with another building the client. The client can start as soon as it receives the contract. Work that needs a completed prerequisite waits for success.

- **Capacity** — New assignments reserve one slot each, including a Team. A restored dependency chain can be longer than the current limit. Only ready tasks run, within the selected concurrency. The [global limit](configuration.md#resource-limits) is 1–16, initially four. Slots become available as work settles.
- **Coordination** — Routine progress updates the board. An ordinary report received during a parent reply travels with the next batch update. A child can request an earlier decision or send findings directly to another assignment. Send a message to request a status update or redirect work.
- **Workspace** — When all active children have separate directories, the parent can edit shared files outside those scopes. Shell commands and browser actions become available to the parent after the children finish.
- **Stopping and continuing** — Esc from the terminal input or **Stop** in the WebUI interrupts running work. Ask the parent to continue unfinished work in the same conversation to reuse the saved child sessions. The parent selects which tasks to resume. A correction to completed work can reopen the same task and session with new instructions. A handoff starts a separate session. Queued assignments retain their instructions and dependencies. Resuming a dependent task also reopens its unfinished prerequisites. Lowering concurrency serializes the work that no longer fits side by side. Stopping one assignment also cancels work that still depends on it. A recipient that already received its requested early report can continue. A new attempt keeps prior results and rechecks partial effects. A process that exited is not restarted automatically.

### Swarm board

Reopening a Swarm restores its task titles, attempts and outcomes. An interrupted task is suspended. An older stop with uncertain intent needs an explicit request to resume. Resuming work keeps the task numbers, including when only part of the original batch resumes. A fresh batch replaces the restored view. Asking a question preserves the current rows. A queued job does not add an attempt until execution starts.

The board sits above the parent conversation. Each list shows up to five rows at a time and scrolls independently. A row can show model, workspace, runtime or dependency waits and context compaction. A wait does not imply a failed task.

| View | What to look for |
| --- | --- |
| Assignments | Start time, number, mode and objective. Open the completed count to inspect finished work. |
| Activity | One live row per assignment with the most recent state, tool or message. Directed notes show the sender and recipient. |
| Details | Select a row to expand the full instructions, progress or failure. Use **Collapse** to return. |

Within one request a retry keeps its board number and shows the attempt count (`↻2`). A handoff starts a new session and identifies the original assignment (`← #2`). Changing a child between Single and Team requires a handoff.

Press **F2** to focus Activity and Tab to switch lists. Up and Down select a row, Enter expands it and Esc collapses it. Esc from a list or F2 returns to the draft. Scrolling pauses automatic following. Press End in Activity or choose **Follow latest** to resume.

Streamed text and tool input sizes describe the current model response. A quiet stream indicator after 30 seconds is informational. Token totals update when the provider sends usage.

## Session information

In the terminal, `!config` is read-only. It shows the session ID, provider and model, input and output tokens, cache reads and writes, costs by provider and model, time to first output (TTFT), throughput when available, process memory, reserved memory, session database usage, browser availability and enabled MCP servers. Press Esc or Enter to close it.

In the WebUI, `!config` opens execution settings. Select Swarm to enable the minus and plus buttons and numeric field. Select **Save** at the bottom right to apply the execution settings. In both interfaces, the [global limit](configuration.md#resource-limits) applies to new requests and leaves active sessions unchanged. The composer status line shows usage and current work. Cache counts describe provider-reported activity. [Resource limits](configuration.md#resource-limits) explains the separate memory budget.

### Reading the counters

The terminal header and the WebUI composer show conversation totals. The completion line covers one request, including Team peers, Swarm children, retries and context compaction. Resuming a child counts only its new calls toward the current request.

- **Model queue** measures time spent acquiring generation slots. **Request prep** includes context assembly and provider request preparation. The terminal configuration and WebUI execution details sum these intervals across calls. Parallel calls can overlap, so their sum may exceed elapsed time. A provider cooldown or retry delay releases the model slot. A waiting call reacquires a slot before sending again. Provider admission waits do not count as idle streaming time.
- **Memory** shows the current RSS of MECA plus tracked workers for TypeScript, workerd, native search and RTK previews. Short tasks can finish between samples. Model servers, browsers and unrelated shell processes are excluded. Shared pages may count toward more than one process.
- Live **TPS** is the arithmetic mean of fresh per-call rates. **Throughput** sums those rates. A call with no recent reading is excluded from both.
- Final TPS divides the request’s reported output tokens by the sum of the individual measured generation intervals. Final throughput divides them by the time at least one model call was active. Overlapping calls count once for throughput. Tool-only work, waiting for slots and retry backoff are excluded.
- **Average** during an active request shows the measured rate of finished calls when there is no fresh sample. **Pending usage** means a provider has not yet sent complete counters. Some providers report token usage only at the end of a response. MECA does not substitute estimates or count tool results as generated tokens.
- **Session TPS** uses total output and generation time from timed request summaries. A dash indicates that no measurement is available. Open `!config` for throughput, active calls and conversation totals. Use Up, Down, Page Up, Page Down, Home or End to scroll in the terminal.
- Cost is in USD. Open `!usage` or the WebUI execution settings for the session breakdown by provider and model. The total includes Team and Swarm calls. Changing models keeps earlier charges under their original IDs.
- A provider-reported amount takes priority, including zero. When the provider supplies only token counts, MECA estimates charges for listed models using standard paid rates from [OpenAI](https://developers.openai.com/api/docs/pricing/), [Google](https://aistudio.google.com/docs/pricing) and [Anthropic](https://platform.claude.com/docs/en/about-claude/pricing). Estimates account for reported cache tokens and OpenAI’s long-context tier. Free quotas, discounts, service tiers and separate tool fees can change the invoice.
- `≈` marks an estimate or a total containing estimates. A trailing `+` means some charges are unknown. Older charges without a recorded model remain in the total. MECA does not reprice earlier calls.
- Narrow terminals shorten counts and may hide fields. Open `!config` to inspect exact totals, cache usage and request timing.

### Usage dashboard

Type `!usage` in the terminal to see the combined cost, input and output tokens, and cache read share of all saved conversations. Switch between all conversations and the current one with Tab or Left/Right. Press Enter to refresh, scroll the model breakdown with Up/Down or the mouse wheel, and press Esc to return to chat.

When space permits, the dashboard separates plain input from cache reads and writes. A dash means cache coverage is missing or partial. A measured zero remains zero. Cache hit rate is the share of input tokens read from cache. Writes have a separate count and can cost more than ordinary input. Compare the total cost for a completed task, including retries and compaction. The output split covers only calls reporting reasoning detail. Estimated component prices are shown when available. Inference and compaction show separate counts and charges. Child work and retries are subsets of those amounts and may overlap. A retried child call counts once toward total spending. Counts in this breakdown cover attempts with reported usage. Mode totals count input and output together. Swarm includes every child once. Reasoning details and price components cover only calls with those measurements. Older records may lack these details.

The charts cover the last 14 UTC days of completed requests. A narrow terminal prioritizes the cost chart. Totals include settled calls, so an unfinished request can contribute to the total before it appears in the charts. Bars in the model list show each provider and model’s share of known spending.

The **All sessions** view includes saved conversations across projects on this installation. It counts private Team and Swarm work through the parent, excludes deleted conversations and flags unreadable sessions. Branches start with no usage. In the WebUI, `!usage` opens the execution settings with the current and combined totals.

## During a task

The bottom shortcut bar follows keyboard focus. Press F2 to return from the [Swarm board](#swarm-board) to the input.

In the terminal, press Enter to send or Shift+Enter for a new line. During execution, Enter steers the current request at the next safe point. A text message wakes a waiting Swarm parent even if no child has finished. Tab queues a follow-up. Messages with images join the queue.

- Shift+Up or Shift+Left edits the last queued request. Enter saves, Esc cancels the edit and Ctrl+Backspace removes the item.
- Ctrl+U clears the entire active field in settings, searches, MCP prompts and conversation titles. In chat drafts and queued messages, it deletes only the text before the cursor.
- Esc closes a foreground menu or stops active work. Check for partial effects before retrying.
- Ctrl+G toggles **Fold thinking** in Single and Swarm. When folding is off, the Swarm parent's reasoning appears as the provider streams it, including before the first assignment. Use `!model` for reasoning settings.
- Ctrl+O toggles tool output. Page Up and Page Down scroll the conversation. Use Ctrl+Page Up and Ctrl+Page Down to page through expanded output.

Use Up and Down to navigate lists. In `!model`, Tab moves to the next field or fills the highlighted model ID. Enter accepts a highlighted suggestion and opens the save prompt. Shift+Tab returns to the previous field. In `!skills`, Esc or Left returns from a document to its list. In `!mcp`, Enter or Right opens an item and Left or Esc returns one level.

## Files and images

In `!dir`, use Enter or Right to open a folder and Left to return. Space selects a path. Home and End move within the current page. Page Up and Page Down switch pages. Shift+Tab switches between files and the draft. On a file, Tab opens a split preview and Enter opens it full screen. Esc closes the preview. Shift+R switches Markdown between rendered and raw text. References supply paths. The agent reads the content it needs.

Paste an image with Alt+V or Ctrl+V on macOS. Image input requires a compatible model. Review attachments before sending them to a remote provider. In a terminal, the composer recognizes a complete Base64 image on its own line or wrapped across lines. Separate multiple images with blank lines. It keeps the surrounding text. To work on the literal encoding, paste it inside a fenced code block. CLI and API text remains literal.

## Find and manage saved conversations

Run `meca resume` to browse projects and conversations.

| Shortcut | Action |
| --- | --- |
| Ctrl+F | Search by title, project or session ID. Esc clears the filter. |
| Ctrl+R | Rename the selected conversation. |
| Ctrl+P | Toggle its pin. Pinned conversations appear first on the next listing. |
| Ctrl+B | Branch into a separate text conversation. Choose how many completed answers to step back with Up or Down, then press Enter. |

Branching requires a completed answer. A branch carries the summary and visible user and assistant text from the active context, subject to a 16 MiB read budget. It leaves the working files in place. Tool calls, images and charges stay with the original conversation.

## Web interface

Start `meca /path/to/project --server --ui`. Open the printed URL, normally [the local WebUI](http://127.0.0.1:8787/ui/), and enter the current server token.

- Choose a workspace and conversation in the sidebar. The first request can create a conversation. Search saved messages from the chat header.
- Use Enter to send or steer, Shift+Enter for a new line and Ctrl+Enter or Cmd+Enter to queue a follow-up while a task runs.
- Open **Files** to browse, preview or edit a document. Open the folder tree to navigate or choose a move destination. Preview uses the current draft. Save or discard edits before switching away. If the file changed on disk, review the current version before saving again.
- Open **Skills** to inspect instructions or insert a mention. Use the composer menu to attach images.

### WebUI commands and settings

Press Ctrl+K or Cmd+K in the composer to open the command palette. Choose a skill to preview a linked reference, or choose an MCP server and list tools, resources or prompts. Listing can connect to the server. Inserting a reference keeps the current draft and leaves submission to you.

The [command table](#commands-and-keyboard) lists the corresponding controls. Use `!` and `#` for quick selection.

Closing the tab leaves accepted server tasks running. Reconnect to review saved results. Unsent drafts and queued browser input belong to the open page. After a server restart, sign in with the new token.

[Server access](server.md#authentication-and-network) · [Configuration](configuration.md) · [Automation](cli.md)
