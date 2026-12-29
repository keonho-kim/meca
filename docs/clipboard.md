# Clipboard dependency

MECA vendors [golang.design/x/clipboard](../third_party/clipboard/) v0.11.0 at `d95c7941706e35d9bf1d7a7560b0d8976c034712` under the [MIT license](../third_party/clipboard/LICENSE). The vendored code is a separate dependency module.

## Copying text

MECA tracks the mouse for scrolling, tools, cursor placement and task navigation. It copies a completed text selection on release, so a terminal that consumes the copy shortcut does not need to forward it. The [selection handler](../internal/tui/session/text_selection.go) distinguishes a click from a drag. Soft wraps preserve original text, hard line breaks and grapheme clusters. A second drag replaces a queued copy without changing the result of a newer selection.

| Local session | Usual shortcut | Transfer |
| --- | --- | --- |
| macOS | Cmd+C | The AppKit worker publishes UTF-8 text once. `pbcopy` is the fallback. |
| Linux | Ctrl+Shift+C | Wayland uses `wl-copy`. X11 uses `xclip` or `xsel`. MECA includes a native Wayland data-control and X11 fallback. |
| Windows | Ctrl+C or Ctrl+Shift+C | Win32 receives Unicode text. Ctrl+Insert also works when forwarded. |
| WSL | Ctrl+Shift+C in Windows Terminal | Windows PowerShell receives literal UTF-8 on standard input and writes the Windows clipboard. |

The footer shows **Copied** when the local clipboard accepts the write. **Clipboard copy requested** means the request is still in progress or the terminal must handle it. Headless Linux, SSH, tmux and screen use OSC 52. A remote session never writes the server desktop clipboard. Support depends on the terminal and any intermediaries. A failed desktop write can also use OSC 52 if the terminal reports support. An OSC 52 request has no success acknowledgement.

If Terminal.app sounds an alert on Cmd+C, check the footer and paste after a successful drag. Terminal.app can handle the key itself while MECA owns the highlight. MECA does not remap system shortcuts or change terminal preferences. If a local copy fails, keep the selection and retry with a forwarded shortcut. For WSL, check Windows interop. On a minimal Linux desktop, clipboard ownership can end with MECA. For large X11 selections above the display's single-request size, use a clipboard utility with incremental transfer support.

## Image paste

Alt+V requests a clipboard image on every supported platform. The local macOS composer also accepts Ctrl+V. MECA checks the current Option modifier when macOS delivers the keyboard layout’s `√` character. Bracketed paste bypasses shortcut handling. Leave normal paste shortcuts to the terminal. Classify the delivered content and check the local clipboard implicitly only on an empty bracketed paste.

On macOS and native Linux the terminal uses the read-only `ReadImage` extension for [image input](usage.md#files-and-images). Each request owns its connection, cancellation and byte budget. The adapter returns original raster bytes or one local file URL. MECA validates the snapshot before admission and [prepares the model image](usage.md#what-the-model-receives) when converting a new provider message. The text and image paths reuse the same native platform bindings. Only image input uses the bounded raster decoder.

| Platform | Behavior to preserve |
| --- | --- |
| macOS | Lazy framework initialization, typed NSString conversion through purego and private pasteboard access |
| Linux | X11 INCR support, bounded authority and metadata reads, rejection of nonregular authority files and release of Wayland descriptors |
| Windows | Terminal paste first. For forwarded keys, Win32 handles Unicode copy and paste. Alt+V reads a local file drop, PNG or bitmap directly. Clipboard work runs off the event loop. A stale read cannot overwrite a changed draft. |
| WSL | Windows host bridge for captured pixels, even with a Linux display connected. Only pasted drive paths use `wslpath`. |

## Updating the dependency

Keep upstream protocol files and copyright headers recognizable when updating the vendored module. The two large upstream X11 and Wayland source files retain their upstream organization. The local change splits publication from connection setup so text and images can use the same bounded display connections. Keep MECA-specific behavior in the smaller platform adapters.

Review the upstream diff and license. Preserve the platform source split and copyright headers. Test both modules. Check private pasteboard access on macOS, Wayland descriptor transfers and large X11 transfers on Linux, and the host bridge under WSL on Windows. For local display checks, use a disposable clipboard. The Linux integration fixture replaces its test selection and reads the result in a separate program.
