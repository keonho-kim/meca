//go:build !windows

// Purpose: Publish selected text to a local desktop without passing it in command arguments.
// Pattern: Platform adapter with a terminal fallback owned by the event loop.
// Usage: The session calls WriteText off the event loop, once per selection.
// Related: internal/tui/clipboard/worker.go, internal/tui/clipboard/text_windows.go.
package clipboard

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/host/wsl"
	native "golang.design/x/clipboard"
)

// WriteText sends plain text only. A failed native write is never reported as a success.
func WriteText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !LocalPaste() {
		return os.ErrPermission
	}
	if text == "" {
		return os.ErrInvalid
	}
	if runtime.GOOS == "darwin" {
		// Reuse the short-lived image worker to isolate synchronous AppKit calls.
		if exe, err := os.Executable(); err == nil {
			cmd := clipboardWorker(ctx, exe)
			cmd.Args = append(cmd.Args, "copy")
			cmd.Stdin = strings.NewReader(text)
			if err := cmd.Run(); err == nil || ctx.Err() != nil {
				return err
			}
		}
		return sendText(ctx, text, "/usr/bin/pbcopy")
	}
	if wsl.Available() {
		path, err := wsl.PowerShell()
		if err != nil {
			return err
		}
		// Decode the byte stream without a pipeline, implicit newline or script interpolation.
		const script = `$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Windows.Forms
$inputText=[IO.StreamReader]::new([Console]::OpenStandardInput(),[Text.UTF8Encoding]::new($false,$true))
[Windows.Forms.Clipboard]::SetText($inputText.ReadToEnd())`
		return sendText(ctx, text, path, "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	}
	return writeDesktopText(ctx, text)
}

func sendText(ctx context.Context, text, path string, args ...string) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = strings.NewReader(text)
	cmd.WaitDelay = time.Second
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	return cmd.Run()
}

func writeDesktopText(ctx context.Context, text string) error {
	// Desktop helpers can retain ownership even after MECA exits. Use the
	// bundled Wayland/X11 owner when the desktop has no working helper.
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if err := sendText(ctx, text, "wl-copy", "--type", "text/plain;charset=utf-8"); err == nil || ctx.Err() != nil {
			return err
		}
	}
	if os.Getenv("DISPLAY") != "" {
		if err := sendText(ctx, text, "xclip", "-selection", "clipboard", "-in"); err == nil || ctx.Err() != nil {
			return err
		}
		if err := sendText(ctx, text, "xsel", "--clipboard", "--input"); err == nil || ctx.Err() != nil {
			return err
		}
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		// Keep the terminal path on headless Linux even without capability negotiation.
		return errors.ErrUnsupported
	}
	return native.PublishText(ctx, []byte(text))
}

func copyFromInput(ctx context.Context) int {
	body, err := io.ReadAll(io.LimitReader(os.Stdin, media.MaxBytes+1))
	if err != nil || len(body) == 0 || len(body) > media.MaxBytes || native.PublishText(ctx, body) != nil {
		return workerFailed
	}
	return 0
}
