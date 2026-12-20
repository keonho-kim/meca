# WebUI dependency patches

Run `bun run --cwd webui deps` from the repository root to install or refresh dependencies. The command assembles the Astryx patch before running Bun with `--frozen-lockfile --ignore-scripts`. The WebUI build runs this step automatically. A bare install skips assembly.

## Astryx Core

MECA uses the published JavaScript and declarations in `dist`. Keep changes in [astryx-0.7.26](../webui/patches/astryx-0.7.26) scoped to these entry points. The package's optional `source` export stays upstream.

| Patch | Required behavior |
| --- | --- |
| [chat-scroll](../webui/patches/astryx-0.7.26/chat-scroll.patch) | Expose follow state and navigation to virtual history. Reader input and explicit unlock pause automatic following. Layout corrections and late scroll events preserve that choice. |
| [markdown-render](../webui/patches/astryx-0.7.26/markdown-render.patch) | Separate incremental parsing from character reveal. Report when the displayed text catches up and release the incremental state on completion. |
| [markdown-parser](../webui/patches/astryx-0.7.26/markdown-parser.patch) | Reuse settled blocks, parse the untrimmed final tail and reparse syntax extensions at completion. |
| [streaming-text](../webui/patches/astryx-0.7.26/streaming-text.patch) | Stop scheduling animation frames at catch-up. Keep the visible prefix on instant updates and reduced-motion changes. |

[The assembler](../webui/scripts/astryx-patch.ts) reads the pinned Core version and combines the four diffs into the single `patchedDependencies` path in [package.json](../webui/package.json). Edit the tracked diffs and keep each target file in one patch. Leave the generated file under `.cache` untracked.

When updating Core, compare each change with the published package and remove fixes provided upstream. Keep Core, Neutral and CLI aligned. Review [license inputs](webui-licenses.md) for the new version. Follow [WebUI verification](development.md#embedded-webui) and run the [chat browser tests](../webui/e2e/chat) against the rebuilt bundle.

## Code editor

[The editor patch](../webui/patches/react-simple-code-editor@0.14.1.patch) exposes the published TSX entry, checks input before recording changes and groups IME composition into one undo operation. It provides a native textarea for large documents and bounds undo metadata to 100 records.

[The editor adapter](../webui/src/shared/ui/code-editor) owns UTF-8 admission, undo-text budgets and deferred highlighting. Editing and preview share the same history. Render user content as text.
