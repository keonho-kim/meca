# MECA — The Coding Agent

MECA now sends smaller images to vision models while preserving the accepted snapshot in session history. This release also adds project search, parallel MCP reads and automatic returns for final data expressions in Code Mode.

**Already installed today’s earlier build?** Run `meca upgrade` again to get the image and clipboard changes. The release tag is unchanged.

**If you keep custom scripts**, remove the `exact` option from `tools.history` calls. Scripts still receive the saved data within the requested page. No MCP configuration changes are required.

## Image attachments

- Use your terminal or browser’s usual paste command. MECA keeps ordinary text editable and detects images in pasted content. For [direct image paste](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#attaching-images), press **Alt+V** (Option+V on macOS) in the TUI or WebUI composer. This also works in WSL when the terminal forwards the shortcut.
- The terminal recognizes standalone Base64 images and image data URLs. If a recognized image fails validation, the composer keeps your caption and existing attachments without inserting encoded image data as text.
- MECA [sizes each image for the model](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#what-the-model-receives), correcting orientation when needed. A typical 4K screenshot becomes 1920 × 1080. Transformed images use lossless PNG encoding, but resizing can remove fine detail. Attach a crop when small text matters.
- The model can distinguish your attachments from tool images. If the provider rejects a new attachment, MECA reports the failure and stops the request. Select a vision-capable model and resubmit the image.

## Project search

- Use [`tools.io` with `action: "search"`](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#searching-a-project) for case-sensitive text search with ripgrep. Supply a syntax pattern and `language` to match code with ast-grep. For example, a syntax search can distinguish a function call from its name in a comment.
- Results include project-relative paths, line numbers and excerpts. Independent searches and reads can run in parallel.

## Parallel MCP reads

- Up to four independent reads can overlap on a [shared MCP connection](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#concurrent-access). MECA uses the server’s read-only hints. Changes, unknown effects and requests that need exclusive access still run one at a time.
- Team peers, including those working in a Swarm, can reuse a successful read-only HTTP tool result within the same request. Each peer gets its own History reference. A reused result carries `value.reused`.
- For an independent check, pass `fresh: true` to [`tools.mcp`](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#mcp-tools) with `action: "tools/call"`. A peer that repeats its own lookup also gets a fresh result.
- A response, resource or restored result with a single text block exposes it directly as `value.text`.

## Code Mode results and History

- A [final data expression](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#script-environment) such as `value.text` or `({ count: rows.length })` now delivers the value. Use an explicit `return` for function calls. Standalone `await` statements keep automatic previews.
- MECA can represent repeated lines and rows as [complete sequences and ordered columns](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#automatic-previews). RTK OSS can shorten remaining large text when it saves space. Truncated previews are marked.
- Unchanged data in [return values and console output](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#explicit-returns) follows the same preview rules. Scripts can use [History](https://github.com/keonho-kim/meca/blob/main/docs/codemode.md#reusing-tool-results) to calculate a new result or select a missing passage without rerunning a command.
- Parallel results now keep `sources` and `saved_outputs` in call order for return values and console output. Previously a faster call could put its reference in the wrong position. Team command updates now include the shared reference without repeating the lookup code.

## Installation and upgrade

Stop MECA, [back up your state](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#api-key-encryption-and-recovery) and run `meca upgrade`. For a manual upgrade, run `./meca install --migrate-sessions`.

For a new installation, [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) and run `./meca install`. The macOS build supports Apple Silicon and is unsigned and unnotarized.
