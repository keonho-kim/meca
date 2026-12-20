# MECA guides

Start with [installation](README.md#installation) and [your first request](README.md#quick-start). Run `meca --help` to see the available commands.

## Use MECA

| Task | Guide |
| --- | --- |
| Send, steer or queue a request | [Terminal controls](usage.md#during-a-task) · [WebUI](usage.md#web-interface) |
| Divide work and follow progress | [Execution modes](usage.md#execution-modes) · [Swarm board](usage.md#swarm-board) |
| Understand tokens, speed and memory | [Reading the counters](usage.md#reading-the-counters) · [Resource limits](configuration.md#resource-limits) |
| Inspect or recover a tool result | [Previews](codemode.md#automatic-previews) · [History](codemode.md#reusing-tool-results) |
| Find prior work | [Resume and branch](usage.md#find-and-manage-saved-conversations) · [Export](cli.md#conversation-export) |
| Connect a provider or service | [Models](configuration.md#model-connections) · [MCP](configuration.md#mcp-servers) |
| Supply project instructions | [Skills](skills.md) · [Local reference search](cli.md#development-reference-search) |
| Automate a request | [CLI and JSON Lines](cli.md#non-interactive-execution) |
| Manage local state | [Storage locations](configuration.md#local-state) · [Backup](configuration.md#api-key-encryption-and-recovery) · [Upgrade and removal](cli.md#installation-upgrade-and-removal) |

## Integrate

- [Code Mode](codemode.md) covers tool discovery, file and command execution, browser automation and data sharing.
- [Server API](server.md) covers authenticated commands, task status, streaming and reconnect.
- [External hosts](host.md) explains how an application provides models and tools.

## Develop and distribute

[Development](development.md) · [Runtime patches](webui-patches.md) · [WebUI licenses](webui-licenses.md) · [Clipboard dependency](clipboard.md) · [Releases](releases.md) · [Release notes](release-notes.md)

[Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [License](../LICENSE) · [Notices](THIRD_PARTY_NOTICES.md)
