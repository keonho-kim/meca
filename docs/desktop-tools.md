# Native app automation

MECA can test an application on the execution host through [agent-desktop](https://github.com/vercel-labs/agent-desktop). Use [browser tools](codemode.md#browser-tools) for websites. The [MECA desktop application](usage.md#desktop-application) is a separate interface and requires neither extension to start.

## Install

In the desktop app, choose **Settings → Extensions**. If Agent Desktop or Agent Browser is missing, the app offers setup once after opening. An uninstalled experimental option alone never triggers the offer. Choose **Later** to dismiss the offer without downloading anything. The choice applies across windows and restarts. An ordinary browser window cannot install extensions.

For CLI installation, stop MECA and run `meca install` to [select tools with the keyboard](cli.md#installation). You can also specify the names directly.

```sh
meca install --ext desktop
meca install --ext browser desktop
```

The installer verifies the platform archive, executable and companion against pinned SHA-256 digests. Files live in the versioned directory under `~/.meca/desktop-runtime`. Installation does not grant OS permissions, add an MCP server, start a desktop or modify a terminal profile. Set `MECA_DESKTOP=off` before starting MECA to omit the capability. If verification fails, close MECA, move the affected version directory aside and repeat installation.

The interactive terminal (TUI) never offers Agent Desktop, including in Team and Swarm tasks. The noninteractive CLI (`meca -p`), desktop app and directly bound local WebUI can use the extension. Network listeners, external-host servers, custom origin or host allowlists and API-only servers omit desktop automation. A browser connected to MECA controls applications on the machine running MECA. The viewer never grants input access to the connecting browser.

## Choose an environment

If the new window is still being identified, MECA briefly refreshes the window list without repeating the launch. A queued launch rechecks the project path and selected executable, including the executable inside a macOS app bundle. If a build replaces the file while the action waits, launch the new build explicitly. A failed snapshot or a changed window owner invalidates previous controls. Request a fresh snapshot before interacting again.

| Host | Default | Optional environment |
|---|---|---|
| Linux | Private X11 display, session bus, accessibility bus and temporary home | `MECA_DESKTOP=host` uses the signed-in desktop |
| macOS ARM64 | A project executable or application bundle in the current login | [Experimental macOS VM](#macos-guest-setup) with a disposable guest for each executor |
| Windows AMD64 | A private Win32 desktop and an owned Job Object per agent | `MECA_DESKTOP=project` runs the selected project app on the login desktop |

For Linux, install Xvfb, D-Bus, AT-SPI and the accessibility support for the application toolkit. Openbox is used when available. For example, on Debian or Ubuntu run `sudo apt install xvfb dbus-daemon at-spi2-core libatk-bridge2.0-0 openbox`. Use an init process in a container to reap children of desktop services. The private X server uses a random authorization cookie and disables TCP. It does not inherit the host display or session bus.

On Windows, use an unlocked interactive session with the same privilege level as the application. MECA places the executable and its UI Automation helper on the same private desktop. The desktop controls window visibility and input routing. The Windows account, file access and clipboard still belong to the same login. MECA never switches the input desktop, grants elevation or retries with physical input. Apps requiring a foreground window or a single global instance may need `MECA_DESKTOP=project`. Use `MECA_DESKTOP=host` only to attach to a running app. No virtualization software is required.

### macOS without a VM

The default runs the project app in your login session. No guest, template or virtualization setup is involved. MECA uses [Agent Desktop’s headless actions](https://agent-browser.dev/desktop/guides/headed-mode) on the observed process, window and element. It never switches to physical keyboard or mouse input. The app itself can show windows or activate on launch.

1. Install Agent Desktop, then open **Settings → Extensions** in the app. For the noninteractive CLI, use the `permissions --guide` command printed by the installer in the same terminal.
2. If Accessibility is missing, choose **Open system settings**. In **Privacy & Security → Accessibility**, allow only the launcher shown by the guide. A terminal and a separately launched MECA app can need separate grants.
3. Return to **Extensions** and choose **Check again**. Screen Recording is optional for window previews. The headless browser extension requires neither grant.

Independent instances can work in parallel. An app with one shared process remains under one worker’s control. [Other Spaces](https://agent-browser.dev/desktop/platforms/macos) can expose accessibility elements without switching desktops, but screenshots may require the active Space. Physical drag and global input are outside this mode. The [experimental guest](#macos-guest-setup) is an explicit option for separate OS state.

### macOS guest setup

This experimental extension requires Apple Silicon, macOS 13 or later, hardware virtualization and Xcode Command Line Tools. Use `xcode-select --install` if the Swift compiler is missing. For the normal [local app workflow](#macos-without-a-vm), install just Agent Desktop.

1. **Install the tools.** Select **macOS VM · Experimental** in the first-run offer or **Settings → Extensions**. Agent Desktop is included automatically. The CLI equivalents are below. MECA verifies the [pinned upstream provider](https://github.com/vercel-labs/agent-desktop/tree/433a9ca3624e44ebdd56827e9b5017fb19803a32/providers/macos) and builds and signs the two Swift helpers locally. Installation leaves routing unchanged and does not download macOS.
2. **Create the template.** Run `meca setup macos-vm` in an interactive terminal or continue in **Extensions**. Choose **Download macOS and create template** only when you are ready. This downloads several GB from Apple. The provider creates a sparse 64 GiB virtual disk and configures at least 8 GiB of RAM per running guest. The download can continue after closing the dialog. Use **Check progress** or return to setup to resume.
3. **Open the template window.** Complete macOS setup in the VM. Create a dedicated account without personal credentials. Turn on automatic login for that account under **System Settings → Users & Groups** so that future copies can start headlessly.
4. **Connect the guest.** In Terminal **inside the VM**, run `sh "/Volumes/My Shared Files/meca-setup.sh"`. It installs a fixed launcher for the selected project bundle and runs the upstream guest setup. In the guest’s **Privacy & Security → Accessibility**, allow **agent-desktop-guest**. Grant screen recording inside the guest only for previews. Host permissions are separate.
5. **Approve the guest.** Enter the 64 hexadecimal characters printed in that guest account into MECA on the host. Use the MECA setup prompt or the app’s verification field. The upstream command printed by the script applies to standalone Agent Desktop installations. MECA verifies the key with the guest before accepting it. Checking status never approves a key.
6. **Stop the template**, then select **Enable for new tasks**. Activation saves a preference. A new desktop workflow launches a private copy only when it needs one. Return to setup to turn this off for future tasks. Existing workflows keep their environment. Disabling preserves the template.

```sh
meca install --ext macos-vm
meca setup macos-vm
```

The provider and template live under `~/.meca/desktop-vm`. The template is `sandboxes/meca-base`. Each agent stages one project `.app` in its own clone’s read-only share. MECA checks for a single new process with that bundle ID, then stops and removes only the clone on exit. Guest failures never redirect work to the host. Keep credentials out of guest forms because the guest transport passes action values through process arguments.

#### Recover a macOS VM

- Return to **Extensions** or rerun `meca setup macos-vm` after closing the window. Setup reads the current phase. Closing the tutorial does not stop a running template. Use **Stop template** when finished. To adjust settings later, disable VM use and choose **Open template window** again.
- For an incomplete download, check `~/.meca/desktop-vm/sandboxes/meca-base/vm/install.log`. For startup errors, check `vmhost.log` in the same directory. If a failed installation must be recreated, ensure the download and VM have stopped, disable VM use and move the affected template aside before starting again. Preserve working templates and back them up before `meca uninstall`, which removes MECA state.
- If provider verification fails, close MECA and move only the affected provider revision directory aside, then reinstall the extension. The template lives separately.
- `MECA_DESKTOP` takes precedence over the saved choice. Clear it before using managed setup. Advanced users with a stopped external template may set `MECA_DESKTOP=macos:base` and optionally set `AGENT_DESKTOP_HOME` to its absolute home directory. Install the VM extension first. External templates require [explicit guest approval](https://agent-browser.dev/desktop/sandboxes/macos) and the [MECA Guest launcher](../internal/tools/desktop/vm/meca-setup.sh). Legacy first-contact keys are insufficient. MECA never modifies the external base.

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

The desktop app opens one **Monitoring Room** when an agent starts a browser or binds an application window. Browser and Desktop tiles identify the agent and show the last observed target when coordinates are available. The room combines active conversations and projects in that app instance. Installing an extension alone opens no window.

- Double-click a tile or use its **Expand** button to focus one screen. Double-click again, use **Grid view** or press **Esc** to return. Use the page arrows when more screens are available than will fit.
- Close the room to stop watching without interrupting work. It stays closed while the current group of screens remains active. Use **File → Monitoring Room**, the tray menu or the running task’s toolbar to reopen it. The room closes when the last screen disconnects.
- To change automatic opening, open **Settings → Execution** or **Settings → Extensions** in the desktop app. In that app, `!config` opens Execution. The terminal has no monitoring control. Changes save immediately. Turning it off closes the room and leaves manual opening available.
- The local WebUI keeps **Agent screens** in the workspace toolbar. It shows only the selected screen of the current conversation. **Esc** closes that viewer. Terminal, CLI and browser sessions do not open desktop windows.

Previews are temporary and read-only. **Visible content may include unmasked information from several projects.** Consider this before sharing your screen. Preview frames stay out of model input, history and saved diagnostics. A slow capture yields to the agent. Only visible tiles request images. Unchanged images are not transferred again while the tile stays mounted.

If an application preview is unavailable, check the screen recording permission in the environment running that app. A macOS guest needs its own permission. MECA never substitutes the host screen for a guest. Set `MECA_DESKTOP_CURSOR=off` to suppress native cursor overlays. The viewer still shows its own pointer label. Linux Wayland does not provide the helper's X11 cursor renderer.
