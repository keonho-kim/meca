// Purpose: Run the terminal event loop and join workers and clients during shutdown.
// Pattern: Event Loop.
// Usage: cmd/meca supplies initialized adapters and calls Run on a tcell screen.
// Related: internal/tui/session/keys.go, internal/tui/session/tasks.go, internal/tui/session/render.go, internal/tui/session/events.go.
package session

import (
	"context"
	"errors"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tui/clipboard"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

type Action uint8

const (
	Exit Action = iota
	NewSession
)

func Run(ctx context.Context, screen tcell.Screen, opts Options) (action Action, err error) {
	app := &app{opts: opts, language: locale.Resolve(ctx, opts.Config.Language), screen: screen, events: make(chan notice, 64), page: "chat", chat: chatState{output: viewport.View{Follow: true, Collapsed: true}}}
	app.chat.output.AutoCollapseThinking = opts.Config.UI.AutoCollapseThinking
	app.ctx, app.cancel = context.WithCancel(ctx)
	if opts.MCP != nil {
		opts.MCP.SetInputHandler(func() { _ = app.post(app.ctx, notice{MCPInput: true}) })
		defer opts.MCP.SetInputHandler(nil)
	}
	defer app.shutdown()
	started := time.Now()
	if err = app.restore(); err != nil {
		return Exit, err
	}
	diagnostics.Phase(ctx, "session_restore", started)
	if clipboard.LocalPaste() {
		app.clipboard.write = clipboard.WriteText
	}
	if localMac() {
		app.modifiers = desktopModifiers
	}
	screen.EnableMouse(tcell.MouseDragEvents)
	screen.EnablePaste()
	if err = app.loop(); err != nil {
		return Exit, err
	}
	if app.newSession && ctx.Err() == nil {
		return NewSession, nil
	}
	return Exit, nil
}
func (a *app) fail(err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		diagnostics.Log(a.ctx, diagcatalog.UIOperationFailed, "component", "tui", "operation", a.page, "error_code", diagnostics.Code(err))
		a.status = a.opts.Vault.Redact(fault.Display(err, a.language.Text))
	}
}

func (a *app) requestExit() {
	a.releaseOriginalDocument()
	a.closeSkills()
	a.stopFileWatch()
	a.compose.fileSubmission = nil
	a.files.fileSelectionQueue = nil
	a.closeModelForm()
	a.files.cancelDirectory()
	a.closeFilePreview()
	a.stopElapsed()
	a.resetIndicators()
	a.exit = true
	a.closePendingEdit()
	if a.work.cancel != nil {
		a.work.cancel()
	}
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *app) shutdown() {
	a.requestExit()
	for a.thinkingSave.done != nil {
		a.receiveThinkingSave(<-a.thinkingSave.done)
	}
	a.workers.Wait()
	a.fail(a.files.reads.Close())
	// A connection worker may have transferred a client to a notice just before
	// cancellation. The stopped event loop must release that queued ownership.
	for {
		select {
		case notice := <-a.events:
			if notice.Detail != nil {
				notice.Detail.close()
			}
			if notice.FileWatch != nil && notice.FileWatch.Watcher != nil {
				_ = notice.FileWatch.Watcher.Close()
			}
			if notice.Stream != nil {
				notice.Stream.take()
			}
			if notice.Client != nil && notice.Client != a.connection.client {
				notice.Client.Close()
			}
		default:
			a.connection.close()
			return
		}
	}
}
