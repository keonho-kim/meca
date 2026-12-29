// Purpose: Own task interruption and the compaction indicator timer.
// Pattern: Event-loop state transitions.
// Usage: Esc and runtime phase notices update Activity; shutdown disposes the timer.
// Related: internal/tui/session/app.go, internal/tui/session/tasks.go, internal/tui/view/activity.go.
package session

import (
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) activity() view.Activity {
	m := &a.chat.measurements
	return view.Activity{
		Swarm:    a.team.mode == work.Swarm && a.team.hud.Visible() && a.page == "chat",
		Language: a.language, MemoryUsage: a.memory.label, Elapsed: a.work.elapsed,
		LastContext: m.LastContext, ReceivedBytes: m.ReceivedBytes, TPS: m.TPS, AverageTPS: m.AverageTPS,
		PendingUsage: m.PendingUsage, Measuring: a.chat.meter != nil, WaitingSince: m.WaitingSince,
		Running: a.work.state.active(), Compressing: a.work.hasIndicator("compaction_started"),
		PreparingTool: a.work.hasIndicator("tool_input_started"), Executing: a.work.executing, Dots: a.work.indicatorDots,
	}
}

func (a *app) drawCompaction(width int) {
	if a.page == "chat" && a.work.hasIndicator("compaction_started") && a.configPanel == nil && a.question == nil {
		view.CompactionOverlay(a.screen, width, a.scrollbar.y, a.scrollbar.bar.Height, a.language, a.work.indicatorDots)
	}
}

func (a *app) interruptTask() {
	if !a.work.state.agent() || !a.work.state.active() || a.work.cancel == nil {
		return
	}
	a.restorePending()
	a.files.cancelDirectory()
	a.work.state.stop()
	a.stopElapsed()
	a.work.cancel()
	a.resetIndicators()
	a.page = "chat"
	a.choices = nil
	a.closeCommandHints()
	a.status = ""
	a.clearToolActivity()
	a.stopNotice = a.language.Text("Stopping and cleaning up")
}

func (a *app) resetIndicators() {
	a.work.indicators = nil
	a.work.executing = false
	a.work.refreshIndicator()
}

func (a *app) toolIndicator() {
	a.work.executing = !a.work.state.stopping() && (len(a.chat.toolActivity.pending) > 0 || a.team.view.HasPendingTools())
	a.work.refreshIndicator()
}
