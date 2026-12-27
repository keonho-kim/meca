# MECA — The Coding Agent

Find a conversation by its last request, compare today’s costs with previous days and resume a Swarm with the same workers.

## Changes to saved workflows

- Replace `meca resume` in shortcuts with `meca`. In the [conversation picker](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#find-and-manage-saved-conversations), press **Tab** to include all projects and **/** or **Ctrl+F** to search. To open a known conversation, run `meca [path] --session SESSION_ID`.
- The terminal language selector moved from `!language` to `!config`. Press **Tab** or **Right**, select a language and press **Enter**.
- If your saved provider is no longer available, choose another default with `!model` or `meca config`. Conversations that explicitly selected the retired provider keep their history. Reopen each affected conversation and select its replacement in `!model`.

## Usage and model settings

- Open [Usage](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#usage-dashboard) beside **Skills** in the WebUI or enter `!usage` in the terminal. Compare **Today (UTC)** and total spending for the current conversation or all sessions. The 14-day chart pairs a token trend line with daily costs split by provider.
- In the terminal, `!model` shows providers in a grid. Use **Left** and **Right** to choose one. **Enter** fills a highlighted model ID. Press **Enter** again to review it.
- For standalone llama.cpp, select `vllm` and use the server’s `/v1` address. MECA reads the loaded context window and input capabilities when reported. For LM Studio’s own server, select **LM Studio**.
- Compatible chat streams now show reasoning once when the server sends duplicate fields. Usage includes reasoning tokens when reported.

## Context and tool calls

Leave [context and output settings](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#resource-limits) at zero for automatic operation. Direct OpenAI and Claude connections use a ceiling of one million context tokens. Smaller serving and configured limits still apply. OpenAI, OpenRouter and Gemini normally choose the output limit. When MECA supplies an automatic limit, it adjusts to each agent’s recent output.

Each agent checks its own current input for compaction at 40% of the effective window. Large successful logs can become recoverable references after review. Team peers share a stable instruction prefix to help providers reuse cached input.

[Code Mode](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#calling-tools) shows common result paths beside each call. TypeScript 7 can identify unsupported arguments, required fields and misplaced result properties before a script runs. Each shell command starts in the assigned directory.

## Working in the terminal and WebUI

- Type `@` for case-sensitive project file and folder search. **Enter** inserts a relative Markdown link. Use `$` for skills and **+** in the WebUI composer to change modes.
- Paste [screenshots](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#files-and-images) in iTerm2, Linux or WSL. Look for `[IMAGE:1]` before sending. Try **Alt+V** if your terminal sends no paste event. Use a fenced code block to keep a literal path or Base64 text.
- Click a tool group to inspect it. **Ctrl+O** expands visible and subsequent calls while keeping earlier offscreen history folded. **F2** toggles the Swarm board and **F3** switches focus.
- The [Swarm parent](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#swarm-mode) delegates workspace access to workers. Press **Enter** to steer ongoing work. Press **Esc** in the terminal or **Stop** in the WebUI to suspend it. Reopen the conversation and name the task to continue. Give a new direction to revise completed work.
- Server clients can request [conversation previews](https://github.com/keonho-kim/meca/blob/main/docs/server.md#conversation-previews) and [usage trends](https://github.com/keonho-kim/meca/blob/main/docs/server.md#usage-snapshots). Regenerated Protobuf clients use `SessionUsageRequest` for `session_usage`.

## Installation and upgrade

This build refreshes the existing daily release. Even if you installed an earlier build under this tag, stop MECA, [back up your state](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#api-key-encryption-and-recovery) and run `meca upgrade` to get the update. The installer migrates supported sessions and refreshes unmodified prompts.

For a new installation, [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) and run `./meca install`. For a manual upgrade, run `./meca install --migrate-sessions`. The macOS build supports Apple Silicon and is unsigned and unnotarized. Source builds [reuse verified runtimes](https://github.com/keonho-kim/meca/blob/main/docs/development.md#runtime-cache) when their inputs are unchanged.
