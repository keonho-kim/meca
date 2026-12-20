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

Each conversation has one mode. In the terminal, open `!mode` and select with Up or Down. On Swarm, press Tab or Right to focus the session limit. Up increases it and Down decreases it. Tab or Left returns to the mode list. Press Enter to save or Esc to cancel. In the WebUI, the status line below the composer shows the mode beside memory usage. Open **Settings → Execution**, `!mode` or `!config`, select a mode and choose **Save**. Before your first message, saving a mode change from the sidebar settings creates a conversation and keeps your draft.

| Mode | Who handles the request | When to use it |
| --- | --- | --- |
| Single | One agent works in the selected conversation. | A focused change or question |
| Team | Two agents start together and can invite others. They share the project and public discussion while keeping private contexts. | Work that needs ongoing coordination |
| Swarm | A parent delegates assignments to private Single or Team sessions and reports back in the same chat. | Several deliverables or steps with dependencies |

### Team mode

Switching between Single and Team during a task affects the next request. Both peers have equal authority. Describe any desired split in your request. Peers coordinate around independent outcomes and share evidence. For one change, they agree on ownership and inspect related callers or risks. The last active peer reports the combined result.

Each peer gets a unique name in the conversation. The [shared board](codemode.md#sharing-a-result) lets collaborators reuse completed command results and reply to findings. A peer can continue independent work or wait for another contribution. If both claim the same path, the current owner keeps it. Peers coordinate tests using shared command outcomes. The last peer reports the combined result and takes over unfinished checks. See [Team coordination](codemode.md#team-coordination).

### Swarm mode

Choose Swarm while the conversation is idle. The parent leaves Team mode. Each child independently runs in Single or Team mode.

- The parent can answer questions and report known status directly. It delegates work that needs fresh inspection or action. Entering the mode and running local commands do not start children.
- The parent chooses Single or Team for each task. A child can use skills named with `#` in your request. A failed prerequisite blocks its dependents.
- Running and queued assignments each occupy one slot. The [global limit](configuration.md#resource-limits) is 1–16, with a default of four. The parent can reuse slots as often as needed while other children continue. The limit applies to new requests.
- When every active task has its own scope, the parent can work on common files outside those directories. It can share intermediate findings, stop a child or assign a follow-up. The scheduler releases completed assignments and starts ready work even while the parent is generating a response. Nearby completions can share an update. The parent waits for a model slot when all are busy. If every assignment fails, the parent can still explain the outcome.
- A handoff starts a new session and shows the previous assignment number, such as `← #2`. Switching a task between Single and Team uses a handoff. A stopped child's changes remain in the workspace. If a child finishes before the stop arrives, the parent receives its pending result unchanged.
- The board shows up to five assignments and five activity entries at a time. Scroll each list independently. The remaining space below the board shows the parent conversation. Completed assignments fold into a count. Select the count to show them. Select a row to read the parent's original assignment in Markdown. **Collapse** returns to the list.
- The Assignments list shows the original time, number, mode and objective. Activity shows the update time, current state or tool and latest progress. Each assignment updates in place under its original number. Activity shows the author and, for directed notes, the recipient. A child can notify the parent before finishing. A retry keeps the original number and shows the attempt count (for example, `↻2`). A new assignment gets a new number. Select a row for its original instructions and current progress or failure.
- During generation, the parent status (↓) and each Activity row show their own streamed text and tool input sizes when available. This is per model response. Token totals update when the provider reports usage. A quiet stream for 30 seconds is a status indication. It does not cancel the task. Active work takes priority over a waiting teammate.
- Activity follows changes within its own viewport. Manual scrolling or inspection pauses following. Select **Follow latest** to resume. Reconnecting restores the current rows.
- In the terminal, use F2 to focus activity and Tab to switch between activity and all assignments. Use Up and Down to select, Enter to expand and Esc to collapse. End resumes following in the activity list. Esc or F2 returns focus from the list to the draft.
- To leave during a task, stop the request with Esc in the terminal or Stop in the WebUI. Wait for the parent and children to finish stopping, then use `!mode` to choose Single or Team. Files already changed remain changed.

## Session information

In the terminal, `!config` is read-only. It shows the session ID, provider and model, input and output tokens, cache reads and writes, reported cost, time to first output (TTFT), throughput when available, process memory, reserved memory, session database usage, browser availability and enabled MCP servers. Press Esc or Enter to close it.

In the WebUI, `!config` opens execution settings. Select Swarm to enable the minus and plus buttons and numeric field. Select **Save** at the bottom right to apply the execution settings. In both interfaces, the [global limit](configuration.md#resource-limits) applies to new requests and leaves active sessions unchanged. The composer status line shows usage and current work. Cache counts describe provider-reported activity. [Resource limits](configuration.md#resource-limits) explains the separate memory budget.

### Reading the counters

The terminal header and the WebUI composer show conversation totals. The completion line covers one request, including Team peers, Swarm children, retries and context compaction. Resuming a child counts only its new calls toward the current request.

- **Model queue** measures time spent acquiring generation slots. **Request prep** includes context assembly and provider request preparation. The terminal configuration and WebUI execution details sum these intervals across calls. Parallel calls can overlap, so their sum may exceed elapsed time.
- **Memory** shows the current RSS of MECA plus active TypeScript and detected native search workers. Short tasks can finish between samples. Model servers, browsers and unrelated shell processes are excluded. Shared pages may count toward more than one process.
- Live **TPS** is the arithmetic mean of fresh per-call rates. **Throughput** sums those rates. A call with no recent reading is excluded from both.
- Final TPS divides the request’s reported output tokens by the sum of the individual measured generation intervals. Final throughput divides them by the time at least one model call was active. Overlapping calls count once for throughput. Tool-only work, waiting for slots and retry backoff are excluded.
- **Average** during an active request shows the measured rate of finished calls when there is no fresh sample. **Pending usage** means a provider has not yet sent complete counters. Some providers report token usage only at the end of a response. MECA does not substitute estimates or count tool results as generated tokens.
- **Session TPS** uses total output and generation time from timed request summaries. A dash indicates that no measurement is available. Open `!config` for throughput, active calls and conversation totals. Use Up, Down, Page Up, Page Down, Home or End to scroll in the terminal.
- Cost uses reported charges. A trailing `+` marks a partial amount. A reported zero is free. Missing prices are never estimated. OpenRouter, LiteLLM and external hosts can report costs.
- Narrow terminals shorten counts and may hide fields. Open `!config` to inspect exact totals, cache usage and request timing.

## During a task

The bottom shortcut bar follows keyboard focus. With the Swarm board focused, Tab switches lists and Enter opens a detail. Esc closes the detail or returns from the list. F2 returns to the input from either view.

In the terminal, press Enter to send or Shift+Enter for a new line. During execution, Enter steers the current request at the next safe point. Tab queues a follow-up. Messages with images join the queue.

- Shift+Up or Shift+Left edits the last queued request. Enter saves, Esc cancels the edit and Ctrl+Backspace removes the item.
- Esc closes a foreground menu or stops active work. Check for partial effects before retrying.
- Ctrl+G toggles **Fold thinking** in Single and Swarm. When folding is off, the Swarm parent's reasoning appears as the provider streams it, including before the first assignment. Use `!model` for reasoning settings.
- Ctrl+O toggles tool output. Page Up and Page Down scroll the conversation. Use Ctrl+Page Up and Ctrl+Page Down to page through expanded output.

Use Up and Down to navigate lists. In `!model`, Tab moves to the next field or accepts a highlighted model suggestion. Shift+Tab returns to the previous field. In `!skills`, Esc or Left returns from a document to its list. In `!mcp`, Enter or Right opens an item and Left or Esc returns one level.

## Files and images

In `!dir`, use Enter or Right to open a folder and Left to return. Space selects a path. Home and End move within the current page. Page Up and Page Down switch pages. Shift+Tab switches between files and the draft. On a file, Tab opens a split preview and Enter opens it full screen. Esc closes the preview. Shift+R switches Markdown between rendered and raw text. References supply paths. The agent reads the content it needs.

Paste an image with Alt+V or Ctrl+V on macOS. Image input requires a compatible model. Review attachments before sending them to a remote provider.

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
