# Clipboard dependency

MECA vendors [golang.design/x/clipboard](../third_party/clipboard/) v0.11.0 at `d95c7941706e35d9bf1d7a7560b0d8976c034712` under the [MIT license](../third_party/clipboard/LICENSE). The vendored code is a separate dependency module.

## Image paste

Alt+V requests a clipboard image on every supported platform. The local macOS composer also accepts Ctrl+V. MECA checks the current Option modifier when macOS delivers the keyboard layout’s `√` character. Bracketed paste bypasses shortcut handling. Leave normal paste shortcuts to the terminal. Classify the delivered content and check the local clipboard implicitly only on an empty bracketed paste.

On macOS and native Linux the terminal uses the read-only `ReadImage` extension for [image input](usage.md#files-and-images). Each request owns its connection, cancellation and byte budget. The adapter returns original raster bytes or one local file URL. MECA validates the snapshot before admission and [prepares the model image](usage.md#what-the-model-receives) when converting a new provider message. Keep the upstream API for provenance and use only the bounded adapter in MECA.

| Platform | Behavior to preserve |
| --- | --- |
| macOS | Lazy framework initialization, typed NSString conversion through purego and private pasteboard access |
| Linux | X11 INCR support, bounded authority and metadata reads, rejection of nonregular authority files and release of Wayland descriptors |
| Windows | Terminal paste first. For forwarded keys, Win32 handles Unicode copy and paste. Alt+V reads a local file drop, PNG or bitmap directly. Clipboard work runs off the event loop. A stale read cannot overwrite a changed draft. |
| WSL | Windows host bridge for captured pixels, even with a Linux display connected. Only pasted drive paths use `wslpath`. |

## Updating the dependency

Review the upstream diff and license. Preserve the platform source split and copyright headers. Test both modules. Check private pasteboard access on macOS, Wayland descriptor transfers and large X11 transfers on Linux, and the host bridge under WSL on Windows.
