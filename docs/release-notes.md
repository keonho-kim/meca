# MECA — The Coding Agent

MECA can recover earlier tool results after a conversation is compacted, keep a development server running while work continues, and search project and installed skills on demand.

## Upgrade

Run `meca upgrade` to update the executable, bundled tools and configuration. Back up custom prompts and skills before upgrading. For a first installation, download and [verify the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) for macOS ARM64 or Linux ARM64/AMD64 and run `./meca install`.

- Requests no longer have a total elapsed-time or model-call limit. Provider charges can continue until completion or cancellation. Model inactivity detection, context budgets and operation safeguards still apply.
- TypeScript, ripgrep and ast-grep ship in the executable. On Linux, ast-grep requires glibc. First use requires write and execute access under `~/.meca/runtime/`.
- Review custom prompts and scripts for the [Code Mode calling conventions](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#calling-tools).

## Reuse earlier results

- Reuse the exact expressions in `saved_outputs`. Search shared results with `history.search(query).items` and read a selected entry with `entry.read()`.
- Agents see their own name in `agent.name`. Team and Swarm can post findings, reply and send directed notifications during a task. The dashboard shows who published a note and who it addresses.
- Upgrade existing sessions to install the board revision. The board indexes new results. The original journal keeps previous work.
- Stored results remain local to the session and use the current credential mask. Check the live source for current state.
- Search project, installed and shared Markdown guides with `meca develop`. Use keywords in the document language. The new engineering guide covers implementation, testing and performance.

## Run and coordinate work

- Swarm can answer questions from existing context and delegate work that needs fresh inspection. Ready assignments start independently of parent inference. The parent can hand off completed assignments and continue work outside reserved directories.
- Team peers coordinate shared checks and path ownership. Only Team reads report pending peer handoffs.
- MCP progress renews the operation inactivity timer. Closing a client leaves accepted server tasks running.
- Large transcripts and command output use bounded previews and on-demand restoration. Current memory reporting includes active TypeScript compiler processes.

## Update custom scripts

- Use `tools.read(path)`, `tools.list(path)`, `tools.write(path, content)` and `tools.edit(path, oldText, newText)`. Use one path per call and group independent operations with `Promise.all`. File changes return `{path, changed}`.
- Use `tools.shell(command, {stdin, background})` with either option or just pass the command. Check a running process with `tools.command({action:"status", id})`. Stop temporary services and keep a service only on user request. Use `$MECA_SCRATCH` for temporary shell files.
- Pass a URL string to `tools.web_fetch(url)`. Continue text results with `page.next()`. Use `tools.skill({action:"search", query})` for guidance and `catalog.describe("runtime")` for script APIs.

[Usage](https://github.com/keonho-kim/meca/blob/main/docs/usage.md) · [Skills](https://github.com/keonho-kim/meca/blob/main/docs/skills.md) · [Upgrade and recovery](https://github.com/keonho-kim/meca/blob/main/docs/cli.md#upgrade)
