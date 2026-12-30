# Command line

Run `meca --help` to see the available commands and options. Put the project path before flags and the prompt after them.

## Supported commands

| Command or option | Purpose |
| --- | --- |
| `meca [path]` | Start or resume a terminal conversation |
| [`meca config`](#global-model) | Show or change the global model without opening a conversation |
| `--mode single`, `--mode team`, `--mode swarm` | Select the conversation’s execution mode |
| `-p`, `--print` | Run once and print the final answer |
| `--image PATH` | Attach a project-relative image to a print request. Repeat for multiple files. |
| `--format text`, `--format json` | Run once with text or JSON Lines output |
| `--export`, `--diagnose` | Export a conversation or check a connection |
| `meca develop [--skill NAME] "keywords"` | Search local guides without a model |
| `meca install`, `meca upgrade`, `meca uninstall` | Install, update or remove MECA |
| `meca [path] --desktop` | Open the [local desktop companion](usage.md#desktop-application) when built beside the CLI |
| `meca [path] --server` | Serve the API |
| `--server --ui` | Serve the API and embedded WebUI |
| `--server --external-host` | Use application models and tools |

## Projects and saved conversations

```sh
meca
meca /path/to/project
meca /path/to/project --session SESSION_ID
meca --mode team
```

With no path, MECA uses the current directory. Press Tab in the [conversation picker](usage.md#find-and-manage-saved-conversations) to search across projects or `--session` to continue a conversation in the selected project. Both terminal and one-shot requests use the saved [execution mode](usage.md#execution-modes). New conversations default to Single.

Use `--mode` to set and save the mode for the selected conversation. On its own, `meca --mode team` opens the terminal. Add `-p` or `--format` to run without the terminal interface. The mode does not apply to a later `!new` conversation. Server, export and diagnostic commands do not accept `--mode`.

## Global model

Run `meca config` to see the current default and the source of its API key. This reads local settings without contacting a provider. Use `meca config --help` to see the options. To open a project named `config`, use `meca ./config`.

```sh
meca config --provider openrouter --model "$MODEL_ID:floor"
meca config --thinking on --thinking-level high
meca config --thinking auto
meca config
```

Use a serving ID from your [provider](configuration.md#model-connections). Supply both `--provider` and `--model` on first setup or when switching providers. Add `--endpoint URL` for a custom API base. For OpenRouter, append `:floor` or `:nitro` to the model ID to select [routing](configuration.md#routing-and-reasoning).

You can change individual settings. A specific `--thinking-level` enables thinking. Use `--thinking-level auto` to clear just the level. Both `--thinking off` and `--thinking auto` clear the level. The available controls depend on the provider and model. Changing the model or connection resets these choices unless you supply new ones.

MECA checks changed settings against provider metadata before saving. This requires a reachable provider and a discoverable model. It does not generate a response or confirm access to paid inference. If validation fails, the previous default stays in place. Conversations with an explicit model keep their selection.

Omit `--api-key` to reuse the saved key or, at the provider’s default endpoint, automatically read a [provider environment variable](configuration.md#provider-api-keys). MECA does not save automatically detected keys.

To replace the key for an existing OpenAI connection, first check the provider and endpoint with `meca config`. Then run `meca config --api-key "$OPENAI_API_KEY"`. The shell expands the variable and MECA stores the key encrypted for that connection. The expanded value can be visible in process listings.

## Non-interactive execution

Configure a [model](configuration.md#model-connections) first. A session selection takes precedence over the global default. MECA combines prompt text with piped input and saves the conversation.

```sh
meca -p "Explain this project"
meca -p --image diagram.png "Explain this diagram"
meca /path/to/project -p --mode team "Review this change"
meca --mode swarm --format json "Implement the API and the client"
meca /path/to/project --session SESSION_ID --print "Continue the change"
git diff | meca --print "Review the supplied diff"
```

`-p` and `--print` write the final answer to stdout. `--format text` has the same effect. `--format json` streams ordered JSON Lines events, including when combined with `-p`. Keep stderr separate when piping output into another program. Interactive MCP questions are declined in headless runs. Tools run with the host account's permissions. [Execution boundaries](codemode.md#execution-boundaries)

### Conversation export

```sh
meca /path/to/project --session SESSION_ID --export > conversation.jsonl
```

Export requires a session ID. It includes saved messages and tool output. Treat the file as private.

### Model diagnostics

```sh
meca /path/to/project --diagnose
meca /path/to/project --session SESSION_ID --diagnose
```

Run diagnostics without a task prompt to check the configured connection. [Troubleshooting](configuration.md#troubleshooting)

## Development reference search

Search project, installed and shared skill guides without a model connection. Use English keywords for the bundled guides. A bare `--skill` name selects a MECA skill. Use a qualified ID for other locations.

```sh
meca develop "circuit breaker"
meca develop --skill frontend "infinite scroll"
meca develop --skill project:review "database"
```

[Using and writing skills](skills.md)

## Installation, upgrade and removal

### Installation

On native Windows use the [source build](development.md#native-windows-development). From PowerShell in the checkout, run `.\bin\meca.exe install`. This copies the binary to `%USERPROFILE%\.local\bin\meca.exe` and registers that directory on the user PATH when needed. Open a new terminal and run `meca --help`. If your installation home differs from the Windows profile, the installer leaves the registry untouched and prints the executable path to use. To update, close running sessions, rebuild and run the new copy's install command. Windows has no release feed for `meca upgrade`. For removal, run `.\bin\meca.exe uninstall` from the build directory after closing the installed app. The same [data removal warning](#uninstall) applies.

For Linux and macOS use the downloaded executable.

```sh
./meca install
./meca install --ext browser
./meca install --ext desktop
./meca install --ext browser desktop
```

In an interactive terminal, bare `meca install` shows the optional tools before writing the installation. Move with **↑/↓**, toggle each choice with **Space**, then press **Enter** to install. An empty selection installs the base application. **Esc** or **Ctrl+C** cancels. Existing extensions are retained when left unchecked.

Use one `--ext` followed by one or more names to skip the picker. Names may appear in any order. Each name can occur only once. Redirected input or output, CI, migrations and the API-only binary skip the picker. They install only the requested components.

On Apple Silicon, `meca install --ext macos-vm` adds the experimental VM provider and Agent Desktop. To install all three components, use `meca install --ext browser desktop macos-vm`. The VM option is off by default. Run `meca setup macos-vm` to [create the template, approve the guest and enable future tasks](desktop-tools.md#macos-guest-setup). With redirected input or output this command only shows status.

Run one command as the account that will use MECA. Installation puts `meca` in `~/.local/bin` and returns to the caller. If that directory is missing from PATH, MECA uses `SHELL` to register it in the startup files for zsh, bash, sh or dash.

Open a new terminal to pick up the updated PATH. In a script or the current terminal, use `"$HOME/.local/bin/meca" --help` immediately. In a minimal environment, set `SHELL` to the path of a supported shell or include `$HOME/.local/bin` in PATH before installing.

The optional `desktop` extension installs [native app automation](desktop-tools.md) for the desktop app, directly bound local WebUI and noninteractive `meca -p` requests. Interactive terminal sessions keep it disabled. The `browser` extension prepares [browser tools](codemode.md#browser-tools) and tests a blank page. If one extension fails, independent selections can still finish. The VM installer waits for Agent Desktop to succeed. Retry just the failed tool. Check **Extensions** in the terminal’s `!config` panel or use **Settings → Extensions** in the desktop app.

Installation checks the compiler and workerd under `~/.meca/runtime/`. See [runtime recovery](configuration.md#troubleshooting) if either fails to start.

### Upgrade

Check the [release notes](release-notes.md#installation-and-upgrade) for manual upgrade requirements. Stop MECA and [back up your state](configuration.md#api-key-encryption-and-recovery) first.

```sh
meca upgrade
```

MECA selects the archive for the current platform, verifies the release, checks the target sessions and requires 1 GiB of free space on the state filesystem before installation. See [signed checksums](releases.md#signed-checksums) for verification requirements.

For authenticated GitHub downloads, MECA checks `GH_TOKEN`, then `GITHUB_TOKEN`, then the signed-in `gh` account.

The installer refreshes unmodified prompt defaults and bundled skills, publishes the executable and migrates supported session databases. For a manual upgrade, [verify and extract the archive](releases.md#release-archives). From the extracted directory run `./meca install --migrate-sessions`.

The session migration preserves the selected execution mode, titles and pins. Earlier Swarm assignments are linked to their saved sessions. If an older stop has uncertain intent, [request a resume explicitly](usage.md#swarm-board). Conflicting execution settings stop migration for the affected database. Keep its original files for recovery.

**If an upgrade stops**, check the reported failure before running it again. Cancellation rolls back the open database transaction. Completed migrations and a published executable can remain in place. Preserve unsupported databases and restore from a complete backup if needed.

### Uninstall

**`meca uninstall` deletes the executable, PATH registration and all of `~/.meca`, including conversations, credentials and encryption keys.** Stop running processes and make a backup first.

## Server and embedded WebUI

Use `meca [path] --server` for the API or add `--ui` for the WebUI. See [server startup](server.md#startup) for network and transport options.

## Exit status

| Code | Meaning |
| --- | --- |
| `0` | Completed |
| `1` | Input, configuration, execution or cleanup error |
| `130` | Cancelled |
