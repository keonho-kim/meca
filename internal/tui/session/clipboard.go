// Purpose: Deliver selected visible text to the terminal clipboard using local desktop or terminal APIs.
// Pattern: Clipboard I/O adapter with owned cancellable worker.
// Usage: Selection copy calls copySelection; receive handles its asynchronous completion.
// Related: internal/tui/session/text_selection.go, internal/tui/session/events.go, internal/tui/session/app.go.
package session

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/tui/clipboard"
)

func localMac() bool {
	return runtime.GOOS == "darwin" && os.Getenv("SSH_CONNECTION") == "" && os.Getenv("SSH_TTY") == "" && os.Getenv("SSH_CLIENT") == ""
}

func localWindows() bool { return runtime.GOOS == "windows" && clipboard.LocalPaste() }

func (a *app) copySelection(text string) {
	a.stopNotice = a.language.Text("Clipboard copy requested")
	// OSC 52 targets the user's terminal even over SSH. Do not modify a remote
	// host's desktop clipboard when the terminal is on another machine.
	if !localWindows() && (!localMac() || a.screen.HasClipboard() && !a.copyOnSelect) {
		a.screen.SetClipboard([]byte(text))
		return
	}
	if a.clipboardBusy {
		a.clipboardNext = text
		return
	}
	a.clipboardBusy = true
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
		defer cancel()
		if localWindows() {
			a.post(a.ctx, notice{Clipboard: true, Err: windowsCopy(ctx, text)})
			return
		}
		command := exec.CommandContext(ctx, "/usr/bin/pbcopy")
		command.Stdin = strings.NewReader(text)
		err := command.Run()
		a.post(a.ctx, notice{Clipboard: true, Err: err})
	}()
}
