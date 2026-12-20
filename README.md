<div align="center">

<img src="webui/public/favicon.svg" alt="MECA logo" width="96" height="96">

# MECA

**The Coding Agent**

![Release](https://img.shields.io/github/v/release/keonho-kim/meca)
![Go version](https://img.shields.io/github/go-mod/go-version/keonho-kim/meca)
![Apache 2.0 license](https://img.shields.io/badge/license-Apache%202.0-4f6478)
![macOS ARM64, Linux and WSL ARM64 or AMD64](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20WSL-4f6478)

MECA reads code, edits files and runs checks in your project. Use a local or hosted model from the terminal, a browser or a script.

</div>

## Key features

- **One agent or several.** Work with a single agent, pair equal peers in Team, or let Swarm split a task across private sessions and report back in one conversation.
- **Type-checked tools.** [Code Mode](docs/codemode.md) checks a whole script with TypeScript 7 before QuickJS runs any tool. Independent operations can run in parallel. The agent can search text with bundled ripgrep and match code patterns with ast-grep.
- **A small runtime footprint.** The compiler runs on demand and exits after each check. MECA keeps large tool results on the host and loads details as needed.
- **Resumable work.** Steer a running task, queue a follow-up or branch a saved conversation. When MECA compacts the model context, the original messages and tool results remain available.

## Preview

<table>
  <tr>
    <td width="33%"><a href="docs/images/tui-single.png"><img src="docs/images/tui-single.png" alt="MECA Single in the terminal" width="100%"></a></td>
    <td width="33%"><a href="docs/images/tui-team.png"><img src="docs/images/tui-team.png" alt="MECA Team in the terminal" width="100%"></a></td>
    <td width="33%"><a href="docs/images/tui-swarm.png"><img src="docs/images/tui-swarm.png" alt="MECA Swarm in the terminal" width="100%"></a></td>
  </tr>
  <tr>
    <td width="33%"><a href="docs/images/webui-single.png"><img src="docs/images/webui-single.png" alt="MECA Single in the WebUI" width="100%"></a></td>
    <td width="33%"><a href="docs/images/webui-team.png"><img src="docs/images/webui-team.png" alt="MECA Team in the WebUI" width="100%"></a></td>
    <td width="33%"><a href="docs/images/webui-swarm.png"><img src="docs/images/webui-swarm.png" alt="MECA Swarm in the WebUI" width="100%"></a></td>
  </tr>
</table>

## Installation

[Download the latest release](https://github.com/keonho-kim/meca/releases/latest) for your platform. Every archive includes the terminal, CLI, API and WebUI. No separate Go, Bun or Node.js installation is required.

| Platform | Archive |
| --- | --- |
| macOS on Apple Silicon | `meca_<version>_macos_arm64.tar.gz` |
| Linux or WSL on ARM64 | `meca_<version>_linux_arm64.tar.gz` |
| Linux or WSL on AMD64 | `meca_<version>_linux_amd64.tar.gz` |

[Verify the archive](docs/releases.md#release-archives), extract it and run this command from the extracted directory.

```sh
./meca install
```

The installer places `meca` in `~/.local/bin` and stores state under `~/.meca`. Open a new terminal and run `meca --help` to check the installation.

## Quick start

**MECA can edit files and run commands without asking for approval.** Start in a trusted project. The selected model and connected services can receive project data. [Execution boundaries](docs/codemode.md#execution-boundaries)

1. Open a terminal in your project directory and run `meca .`.
2. Enter `!model` and select a provider and a model with native tool calling.
3. Give MECA a task and tell it how to verify the result. For example, try this request.

> Trace how this project validates incoming requests. Fix one case where malformed input causes a server error, add a regression test and run the relevant tests.

Use `!dir` to include a path, `!config` to [inspect usage](docs/usage.md#session-information) and `meca resume` to [reopen a saved conversation](docs/usage.md#find-and-manage-saved-conversations).

## Execution modes

Choose a mode with `!mode` in the terminal or **Settings → Execution** in the WebUI.

| Mode | How it works | Example |
| --- | --- | --- |
| **Single** | One agent works in the current conversation. | Fix a handler and run its tests. |
| **Team** | Two peers start together, claim files and share findings. Each keeps a private context. | Coordinate an API change with its integration tests. |
| **Swarm** | A parent assigns work to Single or Team sessions, manages dependencies and integrates results. | Ship a feature across the API, storefront and documentation. |

In Swarm, independent sessions can work in separate directories while the parent edits shared files. Follow progress on the board with **F2** in the terminal. [Mode controls and examples](docs/usage.md#execution-modes)

## WebUI

Start the server in your project directory.

```sh
meca . --server --ui
```

Open the printed URL and sign in with the server token. Choose **Settings → Model** to connect a provider. You can edit files, inspect tool output and follow Swarm assignments. Closing the browser leaves accepted tasks running on the server. [WebUI guide](docs/usage.md#web-interface)

## Providers

| Connection | Providers |
| --- | --- |
| Local or self-hosted | Ollama, LM Studio, Unsloth Studio, vLLM, SGLang, LiteLLM |
| Hosted | OpenRouter, OpenAI, Claude, Gemini |

Start self-hosted endpoints before connecting. Image input, reasoning controls and usage or cost reporting depend on the provider and model. [Connection settings and diagnostics](docs/configuration.md#model-connections)

## Extensions

- **[Skills](docs/skills.md)** — Browse with `!skills` or type `#` to select a skill. Put project-wide instructions in `AGENTS.md`.
- **[MCP](docs/configuration.md#mcp-servers)** — Use `!mcp` to add and manage servers that expose tools and resources.
- **[Browser](docs/codemode.md#browser-tools)** — Stop MECA and run `meca install --ext browser` to prepare Chrome or Chromium for page inspection and interaction.

## Automation and API

Use the saved model from a script. The [CLI](docs/cli.md) supports a final answer with `--print` or ordered JSON Lines events with `--mode json`.

```sh
git diff | meca --print "Review this diff for regressions"
meca --mode json "Run the tests and explain any failures"
```

Run `meca . --server` for the [API](docs/server.md). Use [`--external-host`](docs/host.md) when a trusted application supplies its own models or tools. MECA manages scheduling, context and conversation history.

## Upgrade

Stop MECA, [back up your state](docs/configuration.md#api-key-encryption-and-recovery) and run `meca upgrade`. The installer migrates supported sessions and refreshes bundled prompts and skills. Keep personal instructions in project `AGENTS.md` files or separate skills.

[Installation and removal](docs/cli.md#installation-upgrade-and-removal) · [Release notes](docs/release-notes.md)

## Documentation and contributing

[All guides](docs/README.md) · [Architecture](SYSTEM.md) · [Build and verify](docs/development.md) · [Releases](docs/releases.md)

Source builds require Go 1.27.5 or later and the [compiler generation step](docs/development.md#source-builds). Building the embedded WebUI also requires Bun 1.4.4 or later.

[Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

## License

[Apache License 2.0](LICENSE) · [Copyright notice](NOTICE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
