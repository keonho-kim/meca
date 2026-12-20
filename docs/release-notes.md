# MECA — The Coding Agent

Swarm assignments can share results while work is still in progress. For example, an agent building an API can send the response format to a teammate so client work can start before the endpoint is finished.

## Installation and upgrade

**Existing installations need a one-time manual upgrade.** Older updaters pass a shell option that the new installer no longer accepts. Stop MECA, back up `~/.meca` and [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) for your platform. From the extracted directory, run

```sh
./meca install --migrate-sessions
```

This migrates supported conversations and refreshes bundled prompts and skills. Use `meca upgrade` for subsequent updates.

**New installations** use `./meca install`. The installer returns to your current shell. If PATH changed, open a new terminal or run `~/.local/bin/meca` directly. All three releases include the terminal, WebUI, CLI and API for macOS ARM64 or Linux ARM64/AMD64.

## Team and Swarm

- **Team** peers can share command results and coordinate handoffs. MECA reserves individual file changes automatically. Peers keep independent contexts and can investigate different solutions to the same problem.
- **Swarm** shows the latest activity for each assignment on the [live board](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#swarm-board). Follow who sent a finding, who received it and which work is waiting. Press F2 in the terminal to inspect the board.
- **Steering** lets the parent redirect an assignment or contact specific participants. A child can request a decision when blocked. Routine progress updates the board while the parent waits for results.
- **Handoffs** can resume an existing session or start a new one with the previous findings. The parent can switch a follow-up from Single to Team this way.

## Working with large results

- [History](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#reusing-tool-results) can recover earlier results by reference or find them by author and title. Saved file reads remain private to the reader.
- MECA can shorten automatic previews of successful commands with the bundled RTK OSS filter. The recorded output remains available without running the command again. Lossless JSON compaction is available across models.
- Agents can search [skills and references](https://github.com/keonho-kim/meca/blob/main/docs/skills.md) throughout a request. Loaded instructions remain active through context compaction.

## Custom scripts and integrations

- [Code Mode](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#calling-tools) checks TypeScript 7 and runs it locally in Cloudflare workerd. Allow write and execute access under `~/.meca/runtime/`. No separate JavaScript installation is required.
- Tool calls return `{ status, value }`. Read text from `value.text` and lists from `value.entries`. Use `tools.history` to list or read results. For [Swarm delegation](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#swarm-delegation), use `team: true` for Team or omit it for a new Single assignment.
- [Server clients](https://github.com/keonho-kim/meca/blob/main/docs/server.md) can use JSON or binary Protobuf. Swarm updates can contain multiple assignments. Apply every row in slot order. [External hosts](https://github.com/keonho-kim/meca/blob/main/docs/host.md) can register typed model descriptors.
