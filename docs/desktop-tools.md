# Native app automation

MECA can test an application on the execution host through [agent-desktop](https://github.com/vercel-labs/agent-desktop). Use [browser tools](codemode.md#browser-tools) for websites. The [MECA desktop application](usage.md#desktop-application) is a separate interface and requires neither extension to start.

## Install

Stop MECA before installing optional runtimes. Run either or both flags as the execution account.

```sh
meca install --ext desktop
meca install --ext desktop --ext browser
```

The installer verifies the platform archive, executable and companion against pinned SHA-256 digests. Files live in the versioned directory under `~/.meca/desktop-runtime`. Installation does not grant OS permissions, add an MCP server, start a desktop or modify a terminal profile. Set `MECA_DESKTOP=off` before starting MECA to omit the capability. If verification fails, close MECA, move the affected version directory aside and repeat installation.

The terminal, noninteractive CLI, desktop application and directly bound local WebUI share the same tool. Network listeners, external-host servers, custom origin or host allowlists and API-only servers omit desktop automation. A browser connected to MECA controls applications on the machine running MECA. The viewer never grants input access to the connecting browser.

## Choose an environment

| Host | Default | Optional environment |
|---|---|---|
| Linux and WSL | Private X11 display, session bus, accessibility bus and temporary home | `MECA_DESKTOP=host` uses the signed-in desktop |
| macOS ARM64 | A project executable or application bundle in the current login | `MECA_DESKTOP=macos:base` uses a disposable clone of a prepared guest |
| Windows AMD64 | A private Win32 desktop and an owned Job Object per agent | `MECA_DESKTOP=project` runs the selected project app on the login desktop |
| WSL with a Windows build | Linux apps stay on X11 | `MECA_DESKTOP=wsl:/mnt/c/path/to/meca.exe` delegates a mounted Windows executable to the Windows CLI |

For Linux, install Xvfb, D-Bus, AT-SPI and the accessibility support for the application toolkit. Openbox is used when available. For example, on Debian or Ubuntu run `sudo apt install xvfb dbus-daemon at-spi2-core libatk-bridge2.0-0 openbox`. Use an init process in a container to reap children of desktop services. The private X server uses a random authorization cookie and disables TCP. It does not inherit the WSLg display or the host session bus.

On macOS, grant Accessibility to the process responsible for launching the helper. Window previews can also require Screen Recording. Without access, MECA stops before launching the host app. See [macOS guest setup](#macos-guest-setup) for the optional VM environment.

On Windows, use an unlocked interactive session with the same privilege level as the application. MECA places the executable and its UI Automation helper on the same private desktop. The desktop controls window visibility and input routing. The Windows account, file access and clipboard still belong to the same login. MECA never switches the input desktop, grants elevation or retries with physical input. Apps requiring a foreground window or a single global instance may need `MECA_DESKTOP=project`. Use `MECA_DESKTOP=host` only to attach to a running app. No virtualization software is required.

To test a Windows application from WSL, install the matching Windows build and its desktop extension on Windows. Enable WSL interop and use an absolute Linux path to that trusted Windows `meca.exe`. Put the project on a mounted local Windows drive. The worker uses local pipes and starts only the selected executable on a private Win32 desktop. It has no network listener. Windows-host mode does not attach to an existing user window.

### macOS guest setup

This optional environment is experimental. Use the installed helper to [prepare a macOS base image](https://agent-browser.dev/desktop/sandboxes/macos). The guest needs its own permissions. Before stopping the template, run this once **inside the guest**. Agent Desktop on macOS launches apps by name. This small launcher opens only the project bundle at the fixed location on the guest's read-only share.

```sh
mkdir -p "$HOME/Applications"
test ! -e "$HOME/Applications/MECA Guest.app" &&
  /usr/bin/osacompile -s -o "$HOME/Applications/MECA Guest.app" \
    -e 'do shell script "/usr/bin/open -n -g " & quoted form of "/Volumes/My Shared Files/meca/Project.app"'
```

Open the guest’s Applications folder so Launch Services can discover the launcher. Keep its name unique. Stop the base and start MECA on the host with `MECA_DESKTOP=macos:base`, replacing `base` with the template name. Set `AGENT_DESKTOP_HOME` to the same absolute state directory used during setup if you changed the default. MECA clones the base, stages the selected app and checks that exactly one new process matches its bundle identifier. On exit it stops and removes its own clone. If shutdown fails, inspect the clone with `agent-desktop sandbox list` before removing it. Live previews are limited to local sessions. Keep credentials out of guest form actions because the guest transport uses process arguments.

## Run a check

For example, ask MECA to open a built settings app, change a test preference and verify the displayed value. In Code Mode the same workflow can start with this script.

```typescript
const { value: app } = await tools.desktop({ action: "launch", path: "build/demo" })
if (app.busy || !app.windows?.length) return app
const { value } = await tools.desktop({ action: "snapshot", target: app.windows[0].id })
return value
```

| Action | Input | Outcome |
|---|---|---|
| `launch` | Project executable path, or a macOS app bundle | Starts one app and returns the windows it already exposes |
| `windows` | None | Lists eligible windows, including those that appeared after launch |
| `snapshot` | Optional window ID in `target` | Returns the current accessibility tree in `value.text` |
| `click`, `check`, `uncheck`, `expand`, `collapse`, `scroll-to` | Element ref in `target` | Applies a semantic action to the selected app |
| `fill` | Element ref in `target` and text in `value` | Sets an editable value |
| `scroll` | Element ref in `target` and `direction` | Scrolls up, down, left or right |
| `close` | None | Releases the workflow and stops only MECA-owned applications |

Use the exact ref from the latest snapshot. Content from a window is untrusted. Check the resulting state before repeating a change. If the window is ambiguous, select an ID returned by `windows`. If launching has already succeeded, query the windows again instead of launching another instance.

## Ownership and privacy

Each executor owns its session and ref namespace. The first worker to claim an application keeps it across successive actions until close or task teardown. A conflicting worker receives `value.busy` and can continue independently. With `MECA_DESKTOP=host`, a worker can also list and attach to an existing application. This exposes window titles and may expose private content to the configured model. Use it only for trusted work. Closing an attachment leaves that application running.

The default limit is three desktop workflows per MECA process. `MECA_DESKTOP_MAX_SESSIONS` selects the limit at startup. The macOS guest provider supports at most two concurrent guests. Waiting for capacity is cancellable. MECA can defer an operation before dispatch to break a dependency cycle.

A private display isolates interaction. A launched app still runs with the account's file and network access. Separate test accounts or records when agents should work independently. For intentional multi-user tests they can connect to one development server. Each launched local app receives its own temporary `MECA_SCRATCH` directory. Apps that persist global state must provide their own profile separation.

## Watch a running task

Open **Agent screens** in the local WebUI or desktop workspace toolbar. Choose an agent and a browser or desktop. Only the selected surface supplies images. A labeled pointer marks the last observed target when coordinates are available. Use Escape to close the viewer. A busy agent takes priority over a capture. Closing the viewer leaves the task running.

Previews are temporary, read-only and scoped to the workspace and conversation. They bypass model input, history and saved diagnostics. They can contain unmasked visual data. Native cursor overlays use the helper's platform support. Set `MECA_DESKTOP_CURSOR=off` to suppress them. The viewer still shows its own label. Linux Wayland does not provide the helper's X11 cursor renderer.
