<div align="center">

<img src="../webui/public/favicon.svg" alt="MECA logo" width="96" height="96">

# MECA

**The Coding Agent**

![Release](https://img.shields.io/github/v/release/keonho-kim/meca)
![Go version](https://img.shields.io/github/go-mod/go-version/keonho-kim/meca)
![Apache 2.0 license](https://img.shields.io/badge/license-Apache%202.0-4f6478)
![macOS ARM64 and Linux ARM64 or AMD64](https://img.shields.io/badge/platform-macOS%20%7C%20Linux-4f6478)

MECA works in your project from the terminal, a browser or a script. Connect a local or hosted model to explore code, make changes and run checks.

</div>

## Key features

- **Choose how to collaborate.** Use a single agent, solve one problem with equal Team peers or run independent assignments in a Swarm.
- **Search by text or syntax.** [Project search](codemode.md#searching-a-project) can find mentions of a function or match calls whose arguments span several lines.
- **Catch tool mistakes before execution.** [Code Mode](codemode.md) checks a TypeScript script against the available tools before running it locally. Independent operations can run in parallel.
- **Reuse evidence.** Agents can retrieve an earlier file read or command result from [History](codemode.md#reusing-tool-results). Large outputs stay on disk until needed.
- **Stay in control.** Steer a running task, resume a suspended assignment or [branch a saved conversation](usage.md#find-and-manage-saved-conversations).

## Preview

<table>
  <tr>
    <td width="33%"><a href="images/tui-single.png"><img src="images/tui-single.png" alt="MECA Single in the terminal" width="100%"></a></td>
    <td width="33%"><a href="images/tui-team.png"><img src="images/tui-team.png" alt="MECA Team in the terminal" width="100%"></a></td>
    <td width="33%"><a href="images/tui-swarm.png"><img src="images/tui-swarm.png" alt="MECA Swarm in the terminal" width="100%"></a></td>
  </tr>
  <tr>
    <td width="33%"><a href="images/webui-single.png"><img src="images/webui-single.png" alt="MECA Single in the WebUI" width="100%"></a></td>
    <td width="33%"><a href="images/webui-team.png"><img src="images/webui-team.png" alt="MECA Team in the WebUI" width="100%"></a></td>
    <td width="33%"><a href="images/webui-swarm.png"><img src="images/webui-swarm.png" alt="MECA Swarm in the WebUI" width="100%"></a></td>
  </tr>
</table>

## Installation

[Download the latest release](https://github.com/keonho-kim/meca/releases/latest) for your platform. Every archive includes the terminal, CLI, API and WebUI. No separate Go, Bun or Node.js installation is required.

| Platform | Archive |
| --- | --- |
| macOS on Apple Silicon | `meca_<version>_macos_arm64.tar.gz` |
| Linux on ARM64 | `meca_<version>_linux_arm64.tar.gz` |
| Linux on AMD64 | `meca_<version>_linux_amd64.tar.gz` |

[Check the requirements and verify the archive](releases.md#release-archives), then extract it. Run the installer from the extracted directory as your usual user.

```sh
./meca install
```

MECA installs to `~/.local/bin` and keeps local state under `~/.meca`. If the installer registered PATH, open a new terminal and run `meca --help`. You can also run `~/.local/bin/meca --help` immediately. [Installation options](cli.md#installation)

## Quick start

**MECA can edit files and run commands without asking for approval.** Start in a trusted project. The selected model and connected services can receive project data. [Execution boundaries](codemode.md#execution-boundaries)

1. Run `meca .` from your project directory or [open the WebUI](#webui).
2. Use `!model` or **Settings → Model** to choose a provider and a model with native tool calling. You can also set the default from the command line with [`meca config`](cli.md#global-model).
3. Describe the outcome and how to check it. For a first request, try the following.

> Trace how this project handles a request. Identify the entry point, cite the relevant files and suggest one test. Leave the files unchanged.

Type `@` to mention a file or folder, use `!dir` to browse and preview files, `!usage` to [compare costs and tokens](usage.md#usage-dashboard), `!config` to [inspect the session](usage.md#session-information) and `meca` to [reopen a conversation](usage.md#find-and-manage-saved-conversations).

## Execution modes

Choose a mode with `!mode` in the terminal or **+** in the WebUI composer.

| Mode | How it works | Example |
| --- | --- | --- |
| **Single** | One agent works in the current conversation. | Fix a handler and run its tests. |
| **Team** | Equal peers investigate one problem, discuss evidence in threads and coordinate changes. | Coordinate an API change with its integration tests. |
| **Swarm** | A parent coordinates Single or Team workers and combines their final answers. Workers deliver and verify their own assignments. | Ship a feature across the API, storefront and documentation. |

In Swarm, press **F2** to show or hide the [live board](usage.md#swarm-board) and **F3** to switch keyboard focus. Send a question while work continues or ask to resume a specific task in the same conversation. [Mode controls and examples](usage.md#execution-modes)

## WebUI

Start the server in your project directory.

```sh
meca . --server --ui
```

On the same computer, use the browser that opens automatically or the one-time link in the terminal. Remote users sign in with the server token. Choose **Settings → Model** to connect a provider. You can edit files, inspect tool output and follow Swarm assignments. Closing the browser leaves accepted tasks running on the server. [WebUI guide](usage.md#web-interface)

## Providers

| Connection | Providers |
| --- | --- |
| Local or self-hosted | Ollama, LM Studio, vLLM, SGLang, LiteLLM |
| Hosted | OpenRouter, OpenAI, Claude, Gemini |

Start self-hosted endpoints before connecting. Hosted providers can use [environment API keys](configuration.md#provider-api-keys). [OpenRouter](configuration.md#openrouter-suggestions) shows the weekly top 30 compatible models with token prices. Search by name or ID across the full catalog. Image input, reasoning controls and usage or cost reporting depend on the provider and model. [Connection settings and diagnostics](configuration.md#model-connections)

## Bundled runtimes and tools

Every [release archive](releases.md#release-archives) includes these components. They run locally and need no separate installation.

| Component | Role in MECA |
| --- | --- |
| [Microsoft TypeScript 7](https://github.com/microsoft/TypeScript) | The official native compiler checks [Code Mode](codemode.md#calling-tools) scripts against the available tools and compiles them to JavaScript. |
| [Cloudflare workerd](https://github.com/cloudflare/workerd) | Runs the compiled JavaScript in V8 with access to MECA’s [host functions](codemode.md#available-host-functions). |
| [ripgrep](https://github.com/BurntSushi/ripgrep) | Finds literal text in project files and locates relevant Markdown references for skills. |
| [ast-grep](https://github.com/ast-grep/ast-grep) | Matches syntax patterns in source files, such as `fetch($$$ARGS)` in TypeScript. |
| [RTK OSS](https://github.com/rtk-ai/rtk) | Shortens [large text outputs](codemode.md#automatic-previews) when repeated rows and sequences still leave too much text. [History](codemode.md#reusing-tool-results) keeps the original. |
| [SQLite](https://pkg.go.dev/modernc.org/sqlite) and [Zstandard](https://pkg.go.dev/github.com/klauspost/compress/zstd) | SQLite stores conversations and tool records. Zstandard compresses saved content. |

## Extensions

- **[Skills](skills.md)** — Browse with `!skills` or type `$` to select a skill. Put project-wide instructions in `AGENTS.md`.
- **[MCP](configuration.md#mcp-servers)** — Use `!mcp` to connect tools and resources. Team peers can [reuse identical read-only results](configuration.md#concurrent-access) or request a fresh check.
- **[Extensions](cli.md#installation)** — Run `meca install` to choose with ↑/↓, Space and Enter, or `meca install --ext browser desktop` for browser and native app automation. In the desktop app, open **Settings → Extensions**. Apple Silicon also offers an [experimental macOS VM](desktop-tools.md#macos-guest-setup).
- **[Native apps](desktop-tools.md)** — Run `meca install --ext desktop` to test project applications through their accessibility trees. Watch browser and desktop agents together in the desktop app’s [Monitoring Room](desktop-tools.md#watch-a-running-task) or select a worker in the local WebUI’s **Agent screens**.
- **[Browser](codemode.md#browser-tools)** — Stop MECA and run `meca install --ext browser` to prepare Chrome or Chromium for page inspection and interaction.

## Automation and API

Use the saved model from a script. The [CLI](cli.md#non-interactive-execution) can run once in Single, Team or Swarm. Use `-p` (`--print`) for the final answer or `--format json` for ordered JSON Lines events.

```sh
git diff | meca -p --mode team "Review this diff for regressions"
meca --format json "Run the tests and explain any failures"
```

Run `meca . --server` for the [API](server.md). Use [`--external-host`](host.md) when a trusted application supplies its own models or tools. MECA manages scheduling, context and conversation history.

## Upgrade

Check the [release notes](release-notes.md#installation-and-upgrade) for any required manual step. For routine updates, stop MECA, [back up your state](configuration.md#api-key-encryption-and-recovery) and run `meca upgrade`. The installer migrates supported sessions and refreshes bundled prompts and skills. Keep personal instructions in project `AGENTS.md` files or separate skills.

[Installation, upgrade and removal](cli.md#installation-upgrade-and-removal)

## Documentation and contributing

[All guides](guides.md) · [Build and verify](development.md) · [Releases](releases.md)

Source builds require Go 1.27.5 or later and the [runtime generation step](development.md#source-builds). Building the embedded WebUI also requires Bun 1.5.0 or later.

[Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

## License

[Apache License 2.0](../LICENSE) · [Copyright notice](../NOTICE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
