// Purpose: Prioritize terminal input and coalesce adaptive status samples with pending screen updates.
// Pattern: Input-prioritized event loop with an adaptive one-shot render timer.
// Usage: Run invokes loop after restoration; shutdown joins workers and releases timers.
// Related: internal/tui/session/app.go, internal/tui/session/frame_pacer.go, internal/tui/session/paste.go, internal/tui/session/render.go.
package session

import (
	"github.com/keonho-kim/meca/internal/diagnostics"
	"time"

	"github.com/gdamore/tcell/v3"
)

const frameInterval = time.Second / 60

func (a *app) loop() error {
	input := a.screen.EventQ()
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	statusInterval := memoryInterval(a.work.state.active())
	statusClock := time.NewTicker(statusInterval)
	defer statusClock.Stop()
	var frame <-chan time.Time
	a.syncFileWatch()
	a.memory.sample(a.language)
	started := time.Now()
	a.render()
	diagnostics.Phase(a.ctx, "first_paint", started)
	var pacer framePacer
	pacer.painted(started, time.Now(), false)
	inputPending := false
	fullPending := false
	preferInput := true
	for !a.exit && a.ctx.Err() == nil {
		var terminal tcell.Event
		fullUpdate := true
		// Give ready input the first turn, then fairly service runtime notices
		// before allowing another priority batch. Continuous input cannot starve them.
		if preferInput {
			select {
			case terminal = <-input:
			default:
			}
		}
		if terminal == nil {
			select {
			case <-a.ctx.Done():
				a.exit = true
			case terminal = <-input:
			case <-statusClock.C:
				changed := a.memory.sample(a.language)
				fullUpdate = a.updateElapsed(time.Now())
				if !fullUpdate && !changed {
					continue
				}
			case <-a.work.indicatorTicks:
				a.work.advanceIndicator()
				fullUpdate = false
			case n := <-a.events:
				// Retain the latest assignment revisions without drawing an unrelated
				// surface. A scheduled parent frame stays armed while the board is hidden.
				if n.SwarmChanged != nil && (a.page != "chat" || !a.team.hud.Visible()) {
					a.receive(n)
					preferInput = true
					continue
				}
				fullUpdate = a.receiveFrame(n)
			case result := <-a.thinkingSave.done:
				a.receiveThinkingSave(result)
			case event, ok := <-a.files.reads.Watch.Events:
				if ok {
					a.observeFileChange(event)
				} else {
					a.fileWatchFailed(nil)
				}
			case err, ok := <-a.files.reads.Watch.Errors:
				if ok {
					a.fileWatchFailed(err)
				} else {
					a.fileWatchFailed(nil)
				}
			case <-a.files.reads.Watch.Ticks:
				a.refreshWatchedFiles()
			case <-frame:
				frame = nil
				fullUpdate = false
			}
		}
		if terminal != nil {
			preferInput = false
			inputPending = true
			if err := a.terminalBatch(terminal, input); err != nil {
				return err
			}
		} else {
			preferInput = true
		}
		fullPending = fullPending || fullUpdate
		if interval := memoryInterval(a.work.state.active()); interval != statusInterval {
			statusInterval = interval
			statusClock.Reset(interval)
		}
		a.syncFileWatch()
		if a.exit || a.paste {
			continue
		}
		remaining := pacer.delay(time.Now(), inputPending)
		if remaining <= 0 {
			timer.Stop()
			frame = nil
			started := time.Now()
			if fullPending {
				a.render()
			} else {
				a.renderHeader()
			}
			pacer.painted(started, time.Now(), inputPending)
			inputPending = false
			fullPending = false
		} else if frame == nil || inputPending {
			timer.Reset(remaining)
			frame = timer.C
		}
	}
	return nil
}

func (a *app) terminalBatch(first tcell.Event, input <-chan tcell.Event) error {
	event := first
	for count := 0; count < 32; count++ {
		if err := a.terminalEvent(event); err != nil {
			return err
		}
		if count == 31 || a.exit || a.ctx.Err() != nil {
			return nil
		}
		select {
		case event = <-input:
		default:
			return nil
		}
	}
	return nil
}

func (a *app) terminalEvent(event tcell.Event) error {
	switch e := event.(type) {
	case *tcell.EventKey:
		a.keyEvent(e)
	case *tcell.EventResize:
		a.clearSelection()
		if a.compose.queued.Edit != nil {
			a.compose.queued.Edit.Reveal = true
		}
		a.screen.Sync()
	case *tcell.EventMouse:
		a.mouse(e)
	case *tcell.EventPaste:
		a.pasteBoundary(e.Start())
	case *tcell.EventError:
		return e
	}
	return nil
}
