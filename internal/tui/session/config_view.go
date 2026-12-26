// Purpose: Show read-only session information or edit the execution mode and Swarm limit.
// Pattern: Event-loop draft with a joined settings writer.
// Usage: The command dispatcher opens this information with !config or !mode.
// Related: internal/tui/session/commands.go, internal/tui/session/render.go.
package session

import (
	"context"
	"fmt"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/browser/runtime"
	"github.com/keonho-kim/meca/internal/tui/textlayout"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) showConfig() {
	servers := "—"
	if a.opts.MCP != nil {
		servers = a.opts.MCP.EnabledNames()
	}
	storage := "—"
	if store, ok := a.opts.Store.(interface{ StorageBytes() (int64, int64, error) }); ok {
		if size, capacity, err := store.StorageBytes(); err == nil {
			storage = fmt.Sprintf("%.1f / %d MiB", float64(size)/(1<<20), capacity>>20)
		}
	}
	a.configPanel = &configPanel{details: &configDetails{storage: storage, servers: servers, browser: runtime.Available(a.opts.State)}}
}

type configDetails struct {
	storage, servers    string
	browser             bool
	offset, page, total int
}

func (a *app) configLines(info *configDetails) []string {
	tokens := a.chat.displayTokens()
	stats := a.chat.measurements
	showRate := func(v *float64) string {
		if v == nil {
			return "—"
		}
		return fmt.Sprintf("%.1f", *v)
	}
	rate := "TPS      " + showRate(stats.TPS)
	if stats.TPS == nil && stats.AverageTPS != nil {
		rate += " · " + a.language.Text("Average") + " " + showRate(stats.AverageTPS)
	}
	if stats.FirstOutputMillis != nil {
		rate += fmt.Sprintf("  ·  TTFT %d ms", *stats.FirstOutputMillis)
	}
	cache := a.language.Text("Cache hit") + "  —"
	if tokens.Input > 0 && tokens.Breakdown.MeasuredInput == tokens.Input {
		cache = fmt.Sprintf("%s  %.1f%%  ·  ↓ %d  ↑ %d", a.language.Text("Cache hit"), 100*float64(tokens.CacheRead)/float64(tokens.Input), tokens.CacheRead, tokens.CacheWrite)
	}
	used, limit := processmemory.Reservations()
	return []string{
		"Session  ·  " + a.opts.Session.ID,
		"Model    " + a.connection.selection.Model + "  ·  " + a.connection.selection.Connection.ID,
		fmt.Sprintf("Tokens   %d  ·  %d in  ·  %d out", tokens.Input+tokens.Output, tokens.Input, tokens.Output),
		cache,
		rate,
		fmt.Sprintf("%s %d ms  ·  %s %d ms", a.language.Text("Model queue"), stats.ModelWaitMillis, a.language.Text("Request prep"), stats.PreparationMillis),
		a.language.Text("Throughput") + "  " + showRate(stats.ThroughputTPS) + " tok/s",
		a.language.Text("Session TPS") + "  " + showRate(tokens.SessionTPS()),
		fmt.Sprintf("%s  %d  ·  %s %d", a.language.Text("Active calls"), stats.ActiveCalls, a.language.Text("Pending usage"), stats.PendingUsage),
		a.language.Charge(tokens),
		fmt.Sprintf("Memory   %s  ·  reserved %d / %d MiB", a.memory.label, used>>20, limit>>20),
		"Session DB    " + info.storage,
		fmt.Sprintf("Browser  %t", info.browser),
		"MCP      " + info.servers,
	}
}

type configPanel struct {
	usage          *usagePanel
	mode           work.Mode
	limit          bool
	message        string
	details        *configDetails
	value          int
	saving, failed bool
}

type configSaveResult struct {
	value int
	err   error
}

func (a *app) renderConfig(width, height int) {
	panel := a.configPanel
	if panel.usage != nil {
		panel.usage.render(a, width, height)
		return
	}
	lang := a.language.Text
	normal := tcell.StyleDefault
	if panel.details != nil {
		lines := a.configLines(panel.details)
		info := panel.details
		info.total, info.page = len(lines), height
		info.offset = max(0, min(info.offset, len(lines)-height))
		for i, line := range lines[info.offset:min(info.offset+height, len(lines))] {
			view.Text(a.screen, 0, i, width, line, normal)
		}
		return
	}
	row := 0
	if height >= 4 {
		title := lang("Mode")
		if panel.saving {
			title = lang("Saving settings")
		} else if panel.failed {
			title = lang("Swarm save failed")
		} else if panel.message != "" {
			title = panel.message
		}
		view.Text(a.screen, 0, row, width, title, normal.Bold(true))
		row++
	}
	for mode := work.Single; mode <= work.Swarm; mode++ {
		selected := panel.mode == mode
		view.Text(a.screen, 0, row, width, mode.String(), normal.Reverse(selected && !panel.limit).Bold(selected))
		row++
	}

	if panel.mode == work.Swarm {
		limit := lang("Swarm limit")
		label := fmt.Sprintf("↕ %d", panel.value)
		if width >= 7+textlayout.Width(limit)+2+4 {
			label = limit + "  " + label
		}
		view.Text(a.screen, 7, row-1, width-7, label, normal.Reverse(panel.limit))
	}
}

func (p *configPanel) shortcuts() []view.Shortcut {
	if p.usage != nil {
		return usageShortcuts()
	}
	if p.details != nil {
		return []view.Shortcut{{Key: "Esc/Enter", Label: "Close"}, {Key: "↑/↓", Label: "Scroll"}, {Key: "PgUp/PgDn", Label: "Page"}, {Key: "Home/End", Label: "Start/end"}}
	}
	if p.saving {
		return nil
	}
	keys := []view.Shortcut{{Key: "↑/↓", Label: "Mode"}, {Key: "Enter", Label: "Save"}, {Key: "Esc", Label: "Cancel"}}
	if p.mode == work.Swarm {
		if p.limit {
			keys[0].Label = "Swarm limit"
			keys = append(keys, view.Shortcut{Key: "Tab/←", Label: "Mode"})
		} else {
			keys = append(keys, view.Shortcut{Key: "Tab/→", Label: "Swarm limit"})
		}
	}
	return keys
}

func (a *app) configKey(key tcell.Key) {
	panel := a.configPanel
	if panel.usage != nil {
		a.usageKey(key)
		return
	}
	if panel.saving {
		return
	}
	if info := panel.details; info != nil {
		switch key {
		case tcell.KeyEscape, tcell.KeyEnter:
			a.configPanel = nil
		case tcell.KeyUp:
			info.offset--
		case tcell.KeyDown:
			info.offset++
		case tcell.KeyPgUp:
			info.offset -= info.page
		case tcell.KeyPgDn:
			info.offset += info.page
		case tcell.KeyHome:
			info.offset = 0
		case tcell.KeyEnd:
			info.offset = info.total
		}
		info.offset = max(0, min(info.offset, info.total-info.page))
		return
	}
	panel.failed = false
	panel.message = ""
	switch key {
	case tcell.KeyEscape:
		a.configPanel = nil
	case tcell.KeyTab:
		if panel.mode == work.Swarm {
			panel.limit = !panel.limit
		}
	case tcell.KeyRight:
		panel.limit = panel.mode == work.Swarm
	case tcell.KeyLeft, tcell.KeyBacktab:
		panel.limit = false
	case tcell.KeyUp, tcell.KeyDown:
		step := 1
		if key == tcell.KeyUp {
			step = -1
		}
		if panel.limit {
			panel.value = max(1, min(config.MaxSwarmConcurrency, panel.value-step))
		} else {
			panel.mode = work.Mode((int(panel.mode) + step + 3) % 3)
		}
	case tcell.KeyEnter:
		if panel.mode != a.team.mode {
			if !a.selectMode(panel) {
				return
			}
		}
		if panel.mode != work.Swarm || panel.value == a.opts.Config.SwarmConcurrency {
			a.configPanel = nil
			return
		}
		panel.saving, panel.failed = true, false
		value, update := panel.value, a.opts.UpdateConfig
		a.workers.Add(1)
		go func() {
			defer a.workers.Done()
			ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
			defer cancel()
			_, err := update(ctx, func(cfg *config.Config) { cfg.SwarmConcurrency = value })
			_ = a.post(a.ctx, notice{ConfigSave: &configSaveResult{value: value, err: err}})
		}()
	}
}

func (a *app) receiveConfigSave(result *configSaveResult) {
	if result.err != nil {
		a.configPanel.saving, a.configPanel.failed = false, true
		return
	}
	a.opts.Config.SwarmConcurrency = result.value
	a.configPanel = nil
}

func (a *app) selectMode(panel *configPanel) bool {
	if a.work.state.active() && (panel.mode == work.Swarm || a.team.mode == work.Swarm) {
		panel.message = a.language.Text("Stop before switching Swarm")
		return false
	}
	if panel.mode == work.Swarm && (a.opts.Team == nil || a.opts.Team.Spawn == nil) {
		panel.message = a.language.Text("Swarm unavailable")
		return false
	}
	if panel.mode == work.Team && a.opts.Team == nil {
		panel.message = a.language.Text("Team execution is unavailable")
		return false
	}
	if err := a.opts.Store.SetExecutionMode(a.ctx, panel.mode); err != nil {
		panel.failed = true
		return false
	}
	if a.team.mode == work.Swarm && a.opts.Team != nil {
		a.opts.Team.ClearAssignments()
	}
	a.team.mode = panel.mode
	a.team.hud = view.SwarmHUD{}
	a.stopNotice = a.language.Text("Mode") + " · " + panel.mode.String()
	if a.work.state.agent() {
		a.stopNotice += a.language.Text(" · Applies to the next request")
	}
	return true
}
