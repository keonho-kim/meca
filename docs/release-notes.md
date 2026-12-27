# MECA — The Coding Agent

You can now interrupt a Swarm, reopen the conversation and continue with the same workers. While a task runs, ask the parent a question or redirect work without losing your place.

## Paste screenshots in the terminal

Paste an image into the [composer](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#files-and-images) and look for `[IMAGE:1]` before sending. MECA recognizes a single local image path, a local file URL or Base64 image data. Ordinary text stays editable. Use a fenced code block to paste a literal path or encoding.

- **macOS** supports both choices when iTerm2 asks how to paste an image with Cmd+V.
- **Linux** can read an image from Wayland or X11 when the terminal sends an empty paste event.
- **WSL** reads screenshots from the Windows clipboard without requiring a saved file. You can also paste a Windows path such as `"C:\My Pictures\shot.png"`.

If your terminal sends no paste event or key, use **Alt+V** to attach the image directly. On macOS, **Ctrl+V** also works. Automatic clipboard and file reads are disabled in SSH, tmux and screen sessions.

## Faster repeat builds from source

MECA now [reuses verified runtimes](https://github.com/keonho-kim/meca/blob/main/docs/development.md#runtime-cache) across source installs and local checks. The TypeScript compiler and native tools are cached separately. Changing a prompt or the WebUI leaves both groups reusable. If a file is missing or damaged, the builder regenerates just that file.

The downloadable archives still include all runtimes. If you installed the earlier build today, you can keep using it. Run `meca upgrade` to get the refreshed binary under the same release tag.

## Before upgrading

- Stop MECA, [back up your state](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#api-key-encryption-and-recovery) and run `meca upgrade`. MECA migrates supported sessions and refreshes unmodified prompts. Older Swarm tasks with an uncertain stop reason require an explicit request to resume.
- Review custom prompts and saved shortcuts. Skills now use `$` in place of `#`. Code Mode groups operations by action, and the Swarm parent delegates file, shell and browser work to workers.

## Work from the composer

- Type `@` to find a file or folder in the current project. File searches are case-sensitive. Enter inserts a relative Markdown link. Use `$` for skills, including `$project:review`.
- Choose Single, Team or Swarm from **+** in the WebUI. Your draft stays in place.
- In the terminal, `!config` groups session measurements, `!mode` distinguishes the saved mode from your selection and `!dir` supports finding entries with `/`. In `!model`, Enter fills the highlighted ID. Press Enter again to review. Tab moves between fields.
- The WebUI filters loaded model lists immediately. Quick selections keep the chosen model ID when settings reopen.
- File editing preserves the final character of a composition in Firefox. Streamed reasoning keeps its last Markdown line when the answer begins.

## Inspect command history

- Consecutive Code Mode calls share a compact summary until the agent speaks or starts reasoning. Click one group to inspect it, or press **Ctrl+O** to expand visible and subsequent calls while leaving earlier offscreen history folded.
- Press **F2** to show or hide the larger Swarm board and **F3** to switch between board navigation and the parent conversation. The WebUI also has a toolbar toggle.
- Command summaries show the number of assignments accepted, the task being resumed or stopped, and the effects of file and browser work. Nonzero command exits are visible without expanding the result. Swarm activity keeps the latest shared message visible during file operations. Open an assignment for its current phase.
- Team replies and forwards show who is involved. The WebUI can reopen conversations that contain forwarded messages.

## Continue Swarm work in the same conversation

The [Swarm parent](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#swarm-mode) answers questions, delegates work and combines results. Each worker owns its deliverable and verification. A completed assignment returns its final answer once. Routine progress stays on the board.

- Press Enter to steer the current task. To queue a separate follow-up, use Tab in the terminal or Ctrl+Enter or Cmd+Enter in the WebUI. A worker can pass evidence directly to another assignment or ask the parent for a decision.
- Press Esc from the terminal input or select **Stop** in the WebUI to suspend unfinished work. Reopen the conversation and name the task you want to continue. MECA can reuse its session, working directory and Team members.
- Ask for a correction to completed work to reopen that task with new instructions. Switching an assignment between Single and Team starts a new session with a handoff.
- The board shows which assignments are running, waiting, suspended or finished. The WebUI now accepts suspended tasks in live updates and after a reload.

## Coordinate with equal Team peers

[Team chat](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#team-mode) supports mentions, threaded replies and forwarding. Peers receive unread notices and open the messages relevant to their work. Each peer can complete its contribution with a normal answer. The last working peer reports the combined outcome.

Teams start with two peers by default. A Swarm parent can choose a larger initial team. An invitation can bring a completed peer back into the same session.

## Keep long tasks manageable

- Each agent checks its own context window. Automatic compaction starts at 40% when there is eligible history. It keeps the current request separate and summarizes execution facts without copying tool output bodies. Full results remain available to authorized workers through History.
- Attach images to a print request with `meca -p --image diagram.png "Explain this diagram"`.
- [Usage](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#usage-dashboard) separates inference and compaction, shows cache reads and writes when available, and identifies child and retry costs already included in the total.
- Temporary services can release the workspace after launch. A worker can inspect or stop a queued command without waiting for the workspace to become free.

## Update custom tool instructions

[Code Mode](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#calling-tools) now bundles TypeScript 7.1.2 and workerd 1.20261223.1. For example, read a file with `await tools.io({action:"read", path:"README.md"})` or find a tool with `await tools.catalog({action:"search", query:"directory"})`. Use `patch` for line changes, exact fragments and appending at the end of a file.

The Swarm parent has coordination tools only. Move file, command and browser instructions to workers. Workers finish with a plain answer. Use `share` for another assignment and `ask` for a decision from the parent.

## Installation and upgrade

For a new installation, [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) and run `./meca install`. For a manual upgrade, run `./meca install --migrate-sessions` from the extracted directory.
