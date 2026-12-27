# WebUI dependency patches

Run `bun run --cwd webui deps` from the repository root. Bun applies the tracked diffs in [package.json](../webui/package.json) during the frozen install. The build uses the same command. No generated patch or install script is required.

## Astryx Core

Keep Core, Neutral and CLI on the same release. Review the [upstream releases](https://github.com/meta/astryx/releases) and the published package before carrying a patch forward. Preview migrations with `bun run --cwd webui astryx upgrade --from <previous-version>` before applying them.

- [Chat integration](../webui/patches/astryx-chat@0.7.36.patch) exposes the existing ChatLayout scroll controls to [virtual history](../webui/src/pages/workspace/ui/chat/use-history-viewport.ts). They share a single scroll owner. An explicit pause for focus, search or position restoration survives late events. The jump button reflects growth while paused.
- [Markdown](../webui/src/shared/ui/markdown/index.tsx) uses the public streaming prop during an active burst. The regular Astryx renderer shows the complete source when the burst settles. [History rows](../webui/src/pages/workspace/ui/chat/history-row.tsx) finalize reasoning when the answer arrives. No parser or reveal patches are needed.

The CLI's development-only HTML parser pulls in an older `domutils`. Keep the override while that dependency requires the affected 3.x version. Recheck `bun why domutils`, `bun audit` and `bun run astryx doctor --built .` from `webui/` when upgrading.

Review [license inputs](webui-licenses.md). Follow [WebUI verification](development.md#embedded-webui) and run the [chat browser tests](../webui/e2e/chat) against the rebuilt bundle.

## Code editor

[The editor patch](../webui/patches/react-simple-code-editor@0.14.1.patch) exposes the published TSX entry, checks input before recording changes and groups IME composition into one undo operation. It accepts the final composed value even when the browser dispatches the last input event after composition ends. It provides a native textarea for large documents and bounds undo metadata to 100 records.

[The editor adapter](../webui/src/shared/ui/code-editor) owns UTF-8 admission, undo-text budgets and deferred highlighting. Editing and preview share the same history. Render user content as text.
