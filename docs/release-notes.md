# MECA — The Coding Agent

You can now see how much context the current agent is using, when MECA is compacting a conversation, and whether a command is still running.

## Long conversations

- **CTX** shows the latest agent input against its serving window. **Σ** shows cumulative conversation usage, including cached input. Open `!config` to see the compaction threshold.
- Automatic compaction keeps a recent history target of one eighth of the agent's window, with a floor of 25,600 tokens. Higher configured targets still apply when capacity permits. Set `compaction.keep_recent_tokens` to zero to opt out of the recent tail. See [context limits](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#resource-limits).
- Tool results adapt to the space available for the next decision. Repeated reads of the same file revision can share a reference. The original results remain available in History.

## Terminal and WebUI

- Both interfaces show when MECA prepares tool input or compacts history. Command counts distinguish running processes from completed calls, including after reconnecting.
- The terminal keeps previously loaded conversation details visible during scrolling. The first row of `!config` shows language choices. Use Left or Right to select and Enter to save.
- On a local Mac, drag to copy conversation text on release. Use Ctrl+V to attach an image and Option+Up or Option+Down to recall drafts. Regular paste keeps the terminal's own bindings. See [image shortcuts](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#attaching-images).
- WebUI model settings report validation errors on the affected field. The skill list and follow-up queue keep keyboard focus while scrolling.

## Tools and sessions

- The Code Mode catalog shows each action's return structure. For command output, use `const { value } = await tools.command({action:"run", command:"pwd"})` and read `value.stdout`.
- Session writers hold ownership until the store closes. Retried server requests can recover a saved task even after temporary attachments expire.

## Installation and upgrade

Stop MECA, [back up your state](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#api-key-encryption-and-recovery) and run `meca upgrade`. For a manual upgrade, run `./meca install --migrate-sessions`.

For a new installation, [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) and run `./meca install`. The macOS build supports Apple Silicon and is unsigned and unnotarized.
