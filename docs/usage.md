# Terminal and WebUI

Run `meca [path]` for the terminal. For the browser, [start the WebUI](#web-interface). Use `!model` to [connect a model](configuration.md#model-connections) with native tool calling.

## Commands and keyboard

The empty terminal conversation shows common commands. During work, the header shows activity and usage. When measured, the cache hit rate appears above the input as space allows.

Type `!` for commands, `$` for [skills](skills.md) or `@` for a [project file or folder](#files-and-images). Move through suggestions with Up and Down. Enter inserts the selected skill or file without sending the draft. In the terminal, Enter runs a selected command and Tab fills it for editing. Esc dismisses suggestions.

| Command | Action | WebUI location |
| --- | --- | --- |
| `!model` | Connect a model and configure reasoning | Settings → Model |
| `!mode` | Choose Single, Team or Swarm and set the Swarm limit | Composer **+** for mode, Settings → Execution for the limit |
| `!config` | Inspect the session and change the interface language | Settings → Execution and the header language menu |
| `!usage` | Compare tokens and costs | [Usage tab](#usage-dashboard) |
| `!mcp` | [Manage MCP servers](configuration.md#mcp-servers) | Settings → MCP servers |
| `!dir [path]` | Browse files and choose references | Files tab |
| `!skills` | Browse skill instructions and references | Skills tab or composer menu |
| `!compact` | Summarize the active context of an idle conversation | Composer command |
| `!new` | Start a new terminal conversation | Use the new conversation button |
| `!quit` | Exit the terminal | Close the browser tab to disconnect |

## Execution modes

Each conversation has one mode. Changing between Single and Team during a task affects the next request. Enter or leave Swarm while idle.

- **Terminal** — Open `!mode`. Use Up or Down to choose a mode. On Swarm, press Tab or Right to focus the session limit. Up increases it and Down decreases it. The check mark shows the saved mode and the arrow marks your selection. Tab or Left returns to the list. Press Enter to save or Esc to cancel.
- **WebUI** — Open **+** in the composer and choose Single, Team or Swarm. The change saves immediately. The current mode appears below the composer. Selecting a new mode before the first message creates a conversation and keeps the draft. For the concurrency limit, open **Settings → Execution** with `!mode` or `!config` and choose **Save**.

| Mode | Who handles the request | When to use it |
| --- | --- | --- |
| Single | One agent works in the selected conversation. | A focused change or question |
| Team | Two agents start together and can invite others. They share the project and public discussion while keeping private contexts. | Work that needs ongoing coordination |
| Swarm | A parent delegates assignments to private Single or Team sessions and reports back in the same chat. | Several deliverables or steps with dependencies |

### Team mode

Two equal peers start by default. Each has a name and a private context. Teammates can invite more peers, investigate different explanations and challenge each other’s conclusions. A useful discovery can complete a contribution. The last working peer reports the combined result.

- **Chat** — The [Team chat](codemode.md#sharing-a-result) groups unread notices. Peers can open a message or thread, mention a teammate, reply or forward a useful finding. User instructions, relevant conflicts and handoffs reach the affected peers directly.
- **Participation** — A peer is **working** while contributing or waiting and **complete** after finishing its contribution. An interruption does not count as success. A new invitation can bring a completed peer back with the same name and session. The room keeps earlier messages for lookup.
- **Shared files** — MECA reserves individual changes and checks for conflicts before saving. Peers can [claim work](codemode.md#team-coordination) for longer edits, handoffs and commands that produce files. Reuse earlier checks when their inputs still apply.

### Swarm mode

The parent answers questions from context, assigns work and combines the results. Each worker handles its own investigation, file changes, commands and verification. A worker can be a Single agent or a Team of equal peers. The parent chooses the initial Team size. Workers receive skills you select with `$`.

For example, an API worker can pass field names to a client worker while the server is still under construction. An integration check that requires a complete server can wait for the API worker to finish.

- **Capacity** — Each assignment uses one slot, including a Team. The [limit](configuration.md#resource-limits) is 1–16, initially four. It controls outstanding work. Model calls and available memory have separate limits. A restored dependency chain can be longer than the current limit. Only ready work runs.
- **During work** — Routine activity stays on the board. Each worker returns its final answer once. A worker can [share evidence or ask for a decision](codemode.md#sharing-a-result) before completion. Send a message to the parent to get an update or redirect work.
- **Interrupt and resume** — Press Esc from the terminal input or select **Stop** in the WebUI. To continue in the same conversation, ask the parent to resume a task by number or objective. MECA retains the worker session, instructions, dependencies and Team membership. Unfinished prerequisites resume first. Check partial effects before retrying. Exited processes stay stopped.
- **Revise or hand off** — Ask for a correction to a completed assignment to reopen it with new instructions. A handoff starts a new session and is required to change the worker’s mode. Cancelling one assignment also cancels work that still depends on it. A recipient that already received the required early result can continue.

### Swarm board

Reopening a Swarm restores its task titles, attempts and outcomes. An interrupted task is suspended. An older stop with uncertain intent needs an explicit request to resume. Resuming work keeps the task numbers, including when only part of the original batch resumes. A fresh batch replaces the restored view. Asking a question preserves the current rows. A queued job does not add an attempt until execution starts.

Press **F2** in Swarm chat to hide or show the board. Hiding it gives the parent conversation the full chat area. Workers continue, and you can still ask the parent a question or change direction. In the WebUI the network button in the toolbar provides the same toggle.

Press **F3** to focus the board, even when hidden. Press F3 again to return to the draft. The assignment and activity lists scroll independently. The terminal fits both lists to the available height and the WebUI shows up to eight compact rows per list.

| View | What to look for |
| --- | --- |
| Assignments | Start time, number, mode and objective. Open the completed count to inspect finished work. |
| Activity | One row per assignment shows its status and latest message. Running and completed rows keep the same labels through tool and model changes. Directed messages show the sender and recipient. |
| Details | Select a row for instructions, the current phase when available, progress or a failure. Use **Collapse** to return. |

A retry keeps its board number. A handoff identifies the original assignment (`← #2`).

In the terminal, Tab switches lists. Use the arrow keys to select a row, Enter to inspect it and Esc to close details or return to the input. Page Up and Page Down move by the visible list height. In the WebUI, use Up and Down inside a list, Enter to inspect an item and Esc to return to the composer. Use **Follow latest** or press End in terminal Activity to resume following.

The last shared message stays visible while the worker reads files or runs tools. A directed message shows the sender and recipient. `@Hana` identifies a peer and `#2` identifies an assignment. Team discussions distinguish replies from forwards and show the original author for forwarded messages.

Open an active assignment to check its current tool or wait reason. Token totals update when the provider sends usage.

## Command history

The terminal and WebUI fold consecutive Code Mode calls by the same agent into one row. A message, reasoning step or change of agent starts a new group. A script that runs two shell commands counts as two executions. A wrapper failure is shown even when no command ran.

| Work | What the summary means |
|---|---|
| Swarm | Delegation counts assignments accepted by the scheduler, including queued work. Resume and stop identify the requested task. A stop request becomes a confirmed stop only after a matching cancellation. The [board](#swarm-board) shows current progress. |
| Team and messaging | A pending invitation differs from a new member joining. A held claim identifies the owner. Sending or queuing a message does not confirm that the recipient has read it. |
| Files and folders | Reads and listings count operations. Creation, updates and unchanged content are distinct. Multiple updates can affect the same file. |
| Browser, images, skills and history | The summary describes the observation or action. A recorded skill name identifies the guidance loaded. |
| Shell and external tools | Shell execution and nonzero exit codes appear separately. Skipped or interrupted actions remain distinct from failures. External applications keep their own result details. |

While the model streams tool arguments, an animated status shows that input is being prepared. No partial arguments are executed. During execution, **Running 1 | Completed 1/2** identifies one pending and one completed command. A background launch is a recorded event. The process can finish later, with its own result.

A mixed group highlights up to three distinct outcomes and indicates how many more are available. Expand it to inspect individual requests and results. Older history may omit the number or target when it was never recorded.

- Click a summary to open or close just that group. In the WebUI, open an individual command for its request and result.
- Press **Ctrl+O** to expand the groups currently in view and follow new calls. Earlier groups outside the viewport stay folded. Press it again to fold the visible groups and stop expanding new calls.
- Scrolling back does not expand old groups. Reloading a conversation starts with the history folded.

## Session information

Open `!config` for the session, model, mode, speed, memory, storage and connections. **Extensions**, between the mode and performance sections, shows Agent Browser and MCP. Terminal sessions omit Agent Desktop, VM status and desktop permission checks. The top row lists interface languages. Use **Left** or **Right** to change the highlighted choice, then **Enter** to save or **Esc** to discard the change. Wait for active work to finish before saving. Scroll the session details with the wheel, Up, Down or Page Up and Page Down. Esc closes the panel when no change is pending.

In the WebUI and desktop app, use the header language menu or **Settings → General**. See [interface language](configuration.md#interface-language) for automatic selection and how the saved preference applies across interfaces.

For costs by provider or model, use [`!usage`](#usage-dashboard).

In the WebUI, `!config` opens execution settings. Select Swarm to enable the minus and plus buttons and numeric field. Select **Save** at the bottom right to apply the execution settings. In both interfaces, the [global limit](configuration.md#resource-limits) applies to new requests and leaves active sessions unchanged. The composer status line shows usage and current work. Cache counts describe provider-reported activity. [Resource limits](configuration.md#resource-limits) explains the separate memory budget.

### Reading the counters

The terminal header and WebUI composer separate two measurements.

- **CTX** is the input of the latest completed agent call divided by that agent’s serving window. An estimate carries `≈`. The percentage is absent when the window is unknown. In Team it follows the last peer to complete a model call. In Swarm it tracks the parent. Each worker and peer has its own [compaction trigger](configuration.md#resource-limits).
- **Σ** marks conversation totals. Each reported call contributes its input once, including cached input. Two requests that each send 50,000 tokens contribute 100,000 input tokens even if most of the second request was cached. Repeated updates during one call replace the earlier counters.

Open `!config` in the terminal for the last input count, serving window and compaction threshold when available. The completion line covers one request, including Team peers, Swarm children, retries and context compaction. Resuming a child counts only its new calls toward the current request.

- **Model queue** measures time spent acquiring generation slots. **Request prep** includes context assembly and provider request preparation. The terminal’s `!config` panel sums these intervals across calls. Parallel calls can overlap, so their sum may exceed elapsed time. A provider cooldown or retry delay releases the model slot. A waiting call reacquires a slot before sending again. Provider admission waits do not count as idle streaming time.
- **Memory** shows the current RSS of MECA plus tracked workers for TypeScript, workerd, native search and RTK previews. Short tasks can finish between samples. Model servers, browsers and unrelated shell processes are excluded. Shared pages may count toward more than one process.
- Live **TPS** is the arithmetic mean of fresh per-call rates. **Throughput** sums those rates. A call with no recent reading is excluded from both.
- Final TPS divides the request’s reported output tokens by the sum of the individual measured generation intervals. Final throughput divides them by the time at least one model call was active. Overlapping calls count once for throughput. Tool-only work, waiting for slots and retry backoff are excluded.
- **Average** during an active request shows the measured rate of finished calls when there is no fresh sample. **Pending usage** means a provider has not yet sent complete counters. Some providers report token usage only at the end of a response. MECA does not substitute estimates or count tool results as generated tokens.
- **Session TPS** uses total output and generation time from timed request summaries. A dash indicates that no measurement is available. Open `!config` for throughput and active calls. Use Up, Down, Page Up, Page Down, Home or End to scroll in the terminal.
- Cost is in USD. Open [Usage](#usage-dashboard) for the breakdown by provider and model. The total includes Team and Swarm calls. Changing models keeps earlier charges under their original IDs.
- A provider-reported amount takes priority, including zero. When the provider supplies only token counts, MECA estimates charges for listed models using standard paid rates from [OpenAI](https://developers.openai.com/api/docs/pricing/), [Google](https://aistudio.google.com/docs/pricing) and [Anthropic](https://platform.claude.com/docs/en/about-claude/pricing). Estimates account for reported cache tokens and OpenAI’s long-context tier. Free quotas, discounts, service tiers and separate tool fees can change the invoice.
- `≈` marks an estimate or a total containing estimates. A trailing `+` means some charges are unknown. Older charges without a recorded model remain in the total. MECA does not reprice earlier calls.
- Narrow terminals shorten counts and may hide fields. Use Space in `!usage` for exact counts and cache usage. Open `!config` for request timing.

### Usage dashboard

Type `!usage` in either composer or select the **Usage** tab beside **Skills** in the WebUI. Both dashboards open with **All sessions**, which includes saved conversations across projects on this installation. MECA counts private Team and Swarm work once through the parent, excludes deleted conversations and flags unreadable sessions. Branches start with no usage.

| Action | Terminal | WebUI |
| --- | --- | --- |
| Switch scope | Tab or Left/Right | Choose **Current conversation** or **All sessions** when a saved conversation is selected. |
| Refresh saved usage | Enter | Select **Refresh**. |
| Inspect details | Space switches between charts and details. Scroll with Up/Down, Page Up/Page Down or the mouse wheel. Home and End jump to either end. | Open **View details** for daily figures and provider charges or **Execution details** for the usage breakdown. |
| Return to chat | Esc | Select **Chat**. |

**Total cost** covers the full selected history. **Today (UTC)** counts requests completed since midnight UTC in the same scope. It uses the last day of the 14-day charts. A settled call can appear in the total before its request finishes. Refresh the dashboard to update the snapshot. An empty day shows zero. A dash means no usable price is available. An estimate is marked `≈` only on the days it affects.

- The line tracks daily input plus output tokens. Compare it with the bar on the same date to see whether a cost spike coincided with more tokens.
- Each bar shows a daily USD total, split by provider. The four highest-spending providers over the period have separate colors. The remaining providers share one **Other** segment. **Unattributed** keeps known charges that lack a recorded provider separate.
- In the terminal, `·` means no recorded activity, `—` means no price was reported and `0` means a known zero charge. A trailing `+` indicates incomplete coverage. For example, `0+` means the known charges were zero and some requests had no price.
- The model list ranks known costs across the full selected history. Horizontal bars show each provider and model’s share of that spending.

Small terminals shorten counts and can omit the plots or legend. Press Space for provider totals and execution details. If the panel asks for more room, enlarge the terminal. On a narrow browser window, select the chart icon in the header to open Usage and expand **View details** to read the figures without relying on color.

| Measure | How to read it |
| --- | --- |
| Input | Plain input, cache reads and cache writes are parts of the same total. Cache hit rate measures the share read from cache. A dash indicates missing or partial coverage. A measured zero remains zero. |
| Output | The reasoning split covers calls that reported this detail. |
| Cost | Inference and compaction have separate call counts and charges. Child and retry costs overlap with those amounts. A retried child call counts once toward total spending. |
| Mode | Single, Team and Swarm totals include input and output. Swarm includes each worker once. |

Compare the total cost of completed work alongside elapsed time. Parallel workers can finish sooner while generating more tokens. A higher cache hit rate alone does not guarantee a lower bill. Older records can lack a breakdown.

## During a task

The bottom shortcut bar follows keyboard focus. In Swarm, F2 toggles the [board](#swarm-board) and F3 switches focus between the board and the draft.

During context compaction, a temporary indicator appears over the conversation. The draft and reading position stay in place. The indicator clears when the work finishes or stops.

In the terminal, press Enter to send. Shift+Enter, Alt+Enter and Ctrl+J insert a new line. Use Ctrl+J if the terminal sends identical input for Return and Shift+Return. During a task, use Enter to steer or Tab to queue a follow-up. Messages with images join the queue.

**Steer** interrupts the current model response, even before the first token. MECA keeps the conversation, completed tool results and any partial answer. The next response uses the new instruction in the same task. The partial answer is an unfinished draft. A tool call still being written cannot run. An operation already in progress can finish and report its result before the next decision.

In Team, working peers receive the instruction through the shared conversation. In Swarm, steering reaches the parent and leaves child assignments running. A waiting parent wakes immediately. The preview stays by the composer until the instruction enters the conversation.

- Shift+Up or Shift+Left edits the last queued request. Enter saves, Esc cancels the edit and Ctrl+Backspace removes the item.
- In Windows Terminal, Ctrl+V, Ctrl+Shift+V and Shift+Insert use terminal paste when handled there. Forwarded paste shortcuts insert clipboard text into the focused input without submitting it. If you change inputs while the clipboard is busy, MECA cancels that paste and shows a retry notice. Use Alt+V for a screenshot. Ctrl+Up and Ctrl+Down recall input when forwarded. Alt+Up and Alt+Down also work.
- Press Option+Up or Option+Down on macOS to recall a draft. Ctrl+Up and Ctrl+Down also work when the terminal forwards them. Plain arrows navigate the current text.
- Drag over text and release to copy it. Wait for **Copied** in the footer, then paste normally. No extra key or terminal setting is needed. A click still opens a tool or Swarm detail. The scrollbar keeps its own drag behavior.
- While text is selected, MECA handles Cmd+C, Ctrl+Shift+C, Ctrl+C and Ctrl+Insert when forwarded. Esc clears the selection. **Ctrl+C exits when nothing is selected.** Terminal.app can intercept Cmd+C and beep even after a successful copy. In that case, paste directly after releasing the mouse.
- A [terminal clipboard request](clipboard.md#copying-text) is unconfirmed. This is common over SSH, tmux and screen. If your terminal owns the selection, use its regular copy shortcut.
- Use [direct image paste](#attaching-images) in the composer. Regular paste follows the terminal’s own key bindings.
- Ctrl+U clears the entire active field in settings, searches, MCP prompts and conversation titles. In chat drafts and queued messages, it deletes only the text before the cursor.
- Esc closes a foreground menu or stops active work. Check for partial effects before retrying.
- Ctrl+G toggles **Fold thinking** in Single and Swarm. When folding is off, the Swarm parent's reasoning appears as the provider streams it, including before the first assignment. Use `!model` for reasoning settings.
- Ctrl+O toggles [visible and future tool output](#command-history). Page Up and Page Down scroll the conversation. Use Ctrl+Page Up and Ctrl+Page Down to page through expanded output.

### Model settings

Open `!model` to review connection details, generation settings and the save destination. The top of the panel shows the context budget, image support and pricing when available.

- Use **Left** and **Right** to select a provider in reading order. A check mark identifies the selection. On small screens the grid scrolls to keep the selected provider visible.
- Use Up and Down or Tab and Shift+Tab to move between settings. With the model list open, Up and Down select a suggestion. Enter fills the highlighted model ID and closes the list. Press Enter again to review before saving.
- Use Page Up and Page Down in Model information to inspect details.

### Skills and MCP servers

Use Up and Down to navigate lists. In `!skills`, Esc or Left returns from a document to its list. In `!mcp`, Enter or Right opens an item and Left or Esc returns one level.

## Files and images

Type `@` in a draft to list project-root entries. Continue with part of a name or relative path to search the project without reading file contents. Names and paths are case-sensitive, including on case-insensitive filesystems. The menu shows up to 20 matches. Exact paths and names that start with the query rank first. Type more of the path to narrow the list, then press Enter. For example, selecting the folder `docs/` inserts `[docs/](docs/)`. Spaces in link destinations are encoded. Search stays inside the current project and skips symbolic links and Git metadata. Include `node_modules` in the query to search dependencies there.

Open `!dir` in the terminal to browse columns, preview documents or select several references. The current folder, position and selection count appear above the list. Space toggles a reference. The agent reads the content it needs.

| Key | Action |
| --- | --- |
| Up / Down | Move to another entry |
| Enter / Right | Open a folder |
| Left / Backspace | Return to the parent column |
| `/` | Find a name on this page using the exact letter case. Use Up or Down to cycle matches, Ctrl+U to clear and Esc to leave search. |
| Home / End | Jump to the first or last entry on this page |
| Page Up / Page Down | Switch directory pages |
| Tab / Enter on a file | Open a split or full-screen preview |
| Shift+R | Switch Markdown between rendered and raw text in the preview |
| Shift+Tab | Switch between the browser and draft |
| Esc | Close the preview or return to chat with the draft intact |

### Attaching images

Choose an image-capable model in `!model`. In the terminal, check for `[IMAGE:1]` before submitting. This marker belongs to the composer. Typing it or mentioning a file with `@` does not attach pixels. Backspace at the beginning of the draft or Alt+Backspace anywhere removes the last image.

- **Regular paste.** Use your terminal’s normal paste command. MECA inserts ordinary text and recognizes pasted image paths or encoded images. On an empty bracketed paste, it checks the local clipboard for an image. A key event alone never triggers this automatic check. If the terminal sends nothing, use direct image paste.
- **Direct image paste.** Use Ctrl+V on a local Mac or Alt+V on Windows and Linux. Option+V also works when forwarded as Alt+V or when MECA detects the local Option modifier. If the terminal consumes a shortcut, use another binding or paste a file path. On Windows, copy a screenshot with Win+Shift+S or choose **Copy** in Edge and then press Alt+V. No saved file is required.
- **Paths.** Paste one absolute path or local `file://` URL. Windows also accepts `"C:\My Photos\shot.png"`, `D:/Pictures/shot.png` and `file:///C:/My%20Photos/shot.png`. Unreadable paths stay as text. Automatic file and clipboard reads are disabled over SSH, tmux and screen.
- **Encoded images.** The terminal recognizes standalone Base64 raster images and `data:image/…;base64,…` URLs, including wrapped data. Separate images and captions with blank lines. If a recognized image fails validation, the composer keeps the caption and reports the error without inserting the encoded payload. Paste inside a fenced code block to keep a path or Base64 literal. The 16 MiB editor limit applies before decoding. Use direct paste or a file for large images.
- **WebUI.** Use the browser’s paste command for text or images. Alt+V reads an image directly while the composer has focus. If the browser denies clipboard access, drop the image or choose it from the composer menu. Messages with images join the queue during an active task.
- **CLI and API.** Prompt text stays literal. Repeat [`--image`](cli.md#non-interactive-execution) for project files. API clients upload the binary to `POST /v1/attachments` before starting a request.

### What the model receives

The model receives image parts alongside text. MECA keeps the accepted snapshot in session history. PNG, JPEG and static WebP retain their original bytes there. BMP, GIF, TIFF and animated PNG or WebP are normalized to a single PNG frame. A request accepts up to eight images, 64 MiB per image, 128 MiB combined and 67,108,864 pixels per image.

For the model, MECA passes through images that fit and need no orientation correction. Larger images keep their aspect ratio and are never enlarged. The working limit is 2,048 patches of 32 × 32 pixels, including partial patches, with a 4,096-pixel edge limit. For example, a 3,840 × 2,160 screen becomes 1,920 × 1,080, while a 512 × 4,096 capture can keep its full length.

MECA averages pixels by area and encodes transformed images as lossless PNG. If the image still exceeds 3.75 MiB before Base64 encoding, MECA reduces it again from the original snapshot. Resizing can remove fine detail. Attach a cropped region when individual pixels or small text matter. Provider token counts and request limits vary.

User attachments and tool images are labeled separately. In Swarm, the parent [selects the images to pass on](codemode.md#swarm-delegation) for each assignment. If a provider rejects an unread user attachment, switch to a vision-capable model and resubmit it.

## Find and manage saved conversations

Run `meca` in the project directory or `meca /path/to/project`. The opening table shows the local time of the last update and a preview of the latest user request. The preview is separate from the saved title. New conversation is selected initially. Use Up or Down to choose a saved conversation and Enter to open it. To open one directly, use `meca --session SESSION_ID` in its project.

| Shortcut | Action |
| --- | --- |
| Tab | Switch between this project and all projects. |
| / or Ctrl+F | Search by title, last request, project or session ID. Esc clears the filter. |
| Ctrl+R | Rename the selected conversation. |
| Ctrl+P | Toggle its pin. Pinned conversations appear first on the next listing. |
| Ctrl+B | Branch into a separate text conversation. Choose how many completed answers to step back with Up or Down, then press Enter. |

Branching requires a completed answer. A branch carries the summary and visible user and assistant text from the active context, subject to a 16 MiB read budget. It leaves the working files in place. Tool calls, images and charges stay with the original conversation.

## Desktop application

The desktop app groups live Agent Browser and Agent Desktop screens in a single [Monitoring Room](desktop-tools.md#watch-a-running-task). Double-click a tile to focus it and press **Esc** to restore the grid. The local WebUI keeps a conversation-specific viewer. Both use the existing local server.

Use the [desktop source build](development.md#desktop-source-build) and keep both outputs together. Run `./bin/meca /path/to/project --desktop` or `.\bin\meca.exe C:\work\project --desktop`. You can also start `bin/MECA.app` on macOS, `bin/meca-desktop` on Linux or `bin/meca-desktop.exe` on Windows. Opening the app without arguments creates or opens the MECA folder in your home directory. A second launch brings the existing window forward. Use the sidebar to change projects. Desktop windows sign in automatically. If the local session ends, use **New Window** to reconnect.

- The app offers missing optional tools once on entry. Choose **Later** to keep working. Open **Settings → Extensions** to add tools, check permissions or retry a failed installation. Installations apply to subsequent requests. On Apple Silicon, the [macOS VM tutorial](desktop-tools.md#macos-guest-setup) separates downloading a guest, approving it and enabling it. [App automation and permissions](desktop-tools.md#install)
- **New Window** (Cmd+N or Ctrl+N) opens another independent view. **Open in Browser** (Cmd+Shift+B or Ctrl+Shift+B) connects a browser to this same local server without exposing its bearer token. Closing a view leaves the running task with the server. Save drafts before closing their window.
- **Show MECA** restores the window from the tray. Closing the last macOS window hides it. During work, the last Windows window hides and the last Linux window minimizes. Use **Quit MECA** to exit. Quitting during a task asks for confirmation and interrupts the task if confirmed.
- Choose **Enable Notifications** to allow completion and failure notices. They contain no prompt or reply text. **Mute Notifications** turns them off. Delivery depends on OS permission and notification services. Some Linux desktops require a tray extension.
- Paste an image using the system paste shortcut or drop images on the composer. Dropping a single non-image file starts an `@` lookup by name. Confirm the correct project match. The dropped file's contents stay local. Use **Show in file manager** in the file toolbar to reveal a saved file or open its containing directory.
- The app saves appearance, notification preference, the extension offer and normal window bounds in `~/.meca/desktop.json`. Conversations and model settings use the existing MECA profile. Window placement depends on the OS and compositor.

All windows share one loopback listener and the server's normal task capacity. Closing the app stops its server. For an independent browser session, start the standalone WebUI below.

## Web interface

Start `meca /path/to/project --server --ui`. In an interactive terminal with the default loopback listener, the browser opens already signed in. If it does not open, use the separate **Web UI** link in the terminal within one minute. Keep that link private. Each link works once.

Reopen the same address in the same browser profile to reuse a valid session. A different profile, an expired link or a switch between `127.0.0.1` and `localhost` can show the sign-in form. Use the current server token from `~/.meca/server.token` or the file selected with `--token-file`. Remote and proxied connections require normal sign-in. See [browser access](server.md#browser-integration).

- Choose a workspace in the sidebar. On a small screen, open it from the header. Select a saved conversation or send a first request to create one.
- When space permits, the **Recent conversations** list in an empty chat shows the local update time and latest request for each conversation. Select a row to reopen it. The sidebar remains available when the preview list is hidden. Search saved messages from the chat header.
- Use Enter to send or [steer](#during-a-task), Shift+Enter for a new line and Ctrl+Enter or Cmd+Enter to queue a follow-up while a task runs.
- Open **Files** to browse, preview or edit a document. Open the folder tree to navigate or choose a move destination. Preview uses the current draft. Save or discard edits before switching away. If the file changed on disk, review the current version before saving again.
- Open **Skills** to inspect instructions or insert a mention. Use the composer menu to attach images.
- Open [**Usage**](#usage-dashboard) for saved costs and tokens. On narrow screens, the composer keeps the mode and prioritizes elapsed time and cost during a task. The dashboard retains the token breakdown.

### WebUI commands and settings

Press Ctrl+K or Cmd+K in the composer to open the command palette. Choose a skill to preview a linked reference, or choose an MCP server and list tools, resources or prompts. Listing can connect to the server. Inserting a reference keeps the current draft and leaves submission to you.

The [command table](#commands-and-keyboard) lists the corresponding controls. Use `!`, `$` and `@` for inline selection.

Closing the tab leaves accepted server tasks running. Reconnect to review saved results. Unsent drafts and queued browser input belong to the open page. After a server restart, use the new launch link or the new token.

[Server access](server.md#authentication-and-network) · [Configuration](configuration.md) · [Automation](cli.md)
