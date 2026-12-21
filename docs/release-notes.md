# MECA — The Coding Agent

**Update CLI scripts before upgrading.** Replace `--mode json` with `--format json` for JSON Lines output. For plain text, use `-p`, `--print` or `--format text`. The `--mode` flag now selects how agents work.

## Run a prompt from the command line

```sh
meca -p "Explain this project"
meca -p --mode team "Review this change"
meca --mode swarm --format json "Implement the API and the client"
```

- `-p` runs one request and prints the final answer. `--format json` streams ordered events. Both run without opening the terminal interface.
- `--mode single`, `--mode team` and `--mode swarm` set the mode for the selected conversation. Omit the flag to keep its saved mode. Using `--mode` alone opens the terminal in that mode.

## Connect a model

- Leave the API key field empty to use a saved key or a [provider environment variable](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#provider-api-keys) for OpenAI, OpenRouter, Gemini or Claude. Automatic detection applies only to default provider endpoints. The WebUI uses the server’s environment. MECA shows the variable name and excludes provider keys from agent shell commands.
- OpenRouter shows up to 30 models ranked by weekly token usage, with input and output prices per million tokens. Recommendations support text and image input, text output and tool calling.
- Search by model name or ID to find models across the full catalog, including those outside the recommendations. Clear the search to return to the weekly list.

## Terminal editing

Ctrl+U clears the focused field in settings, searches, MCP prompts and conversation titles. In a chat draft or queued message, it deletes only the text before the cursor.

## Installation and upgrade

Run `meca upgrade` to update from the previous release. For a new installation, [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) for macOS ARM64, Linux ARM64 or Linux AMD64 and run `./meca install`. If your older updater still passes `--no-shell`, back up `~/.meca` and run `./meca install --migrate-sessions` from the extracted archive.
