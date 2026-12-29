// Purpose: Serialize copies from the current visible selection and report the delivery path.
// Pattern: Event-loop owner with one in-flight write and one replaceable pending selection.
// Usage: Both drag release and forwarded copy shortcuts enter copySelection.
// Related: internal/tui/session/text_selection.go, internal/tui/clipboard/image.go, internal/tui/session/events.go.
package session

import (
	"context"
	"errors"
	"runtime"
	"time"

	"github.com/keonho-kim/meca/internal/tui/clipboard"
)

func localMac() bool     { return runtime.GOOS == "darwin" && clipboard.LocalDesktop() }
func localWindows() bool { return runtime.GOOS == "windows" && clipboard.LocalPaste() }

type selectionClipboard struct {
	write           func(context.Context, string) error
	active, pending *copyRequest
	visible         *copyRequest
	feedback        string
}

// Identity ties a completion to the selection that requested it.
type copyRequest struct{ text string }

func (a *app) copySelection() {
	c := &a.clipboard
	if c.visible != nil {
		return
	}
	text := a.textSelection.Text()
	if text == "" {
		return
	}
	c.feedback = a.language.Text("Clipboard copy requested")
	if c.write == nil {
		// The terminal owns the user's clipboard on remote or multiplexed connections.
		// OSC 52 acknowledges neither support nor successful delivery.
		a.screen.SetClipboard([]byte(text))
		return
	}
	req := &copyRequest{text: text}
	c.visible = req
	if c.active != nil {
		c.pending = req
		return
	}
	a.startCopy(req)
}

func (a *app) startCopy(req *copyRequest) {
	c := &a.clipboard
	c.active = req
	write := c.write
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
		defer cancel()
		err := write(ctx, req.text)
		_ = a.post(a.ctx, notice{Clipboard: true, Err: err})
	}()
}

func (a *app) finishCopy(err error) {
	c := &a.clipboard
	completed := c.active
	c.active = nil
	if next := c.pending; next != nil {
		c.pending = nil
		a.startCopy(next)
		return
	}
	if completed == nil || completed != c.visible {
		return
	}
	c.visible = nil
	switch {
	case err == nil:
		c.feedback = a.language.Text("Copied")
	case a.screen.HasClipboard() || errors.Is(err, errors.ErrUnsupported):
		a.screen.SetClipboard([]byte(completed.text))
		c.feedback = a.language.Text("Clipboard copy requested")
	default:
		c.feedback = a.language.Text("Clipboard copy failed: ") + a.opts.Vault.Redact(err.Error())
	}
}
