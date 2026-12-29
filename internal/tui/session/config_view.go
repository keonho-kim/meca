// Purpose: Present session information and edit language, mode and Swarm limit.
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
	"github.com/keonho-kim/meca/internal/tools/browser/runtime"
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
	a.configPanel = &configPanel{details: &configDetails{language: -1, storage: storage, servers: servers, browser: runtime.Available(a.opts.State)}}
}

type configDetails struct {
	storage, servers    string
	browser             bool
	offset, page, total int
	language            int // -1 while the picker is collapsed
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
	if p := panel.usage; p != nil {
		p.offset, p.page = view.Usage(a.screen, a.language, p.report, p.all, p.failed, p.details, p.offset, width, height)
		return
	}
	lang := a.language.Text
	if info := panel.details; info != nil {
		rows := a.sessionRows(info)
		info.total = len(rows)
		selection := view.LanguagePicker{
			Choices: languageChoices, Current: languageIndex(a.opts.Config.Language),
			Draft: info.language, Message: panel.message,
		}
		info.offset, info.page = view.SessionPanel(a.screen, a.language, rows, selection, info.offset, width, height)
		return
	}
	title := lang("Mode")
	switch {
	case panel.saving:
		title = lang("Saving settings")
	case panel.failed:
		title = lang("Swarm save failed")
	case panel.message != "":
		title = panel.message
	}
	view.ModePanel(a.screen, a.language, title, a.team.mode, panel.mode, panel.limit, panel.value, width, height)
}

func (p *configPanel) shortcuts() []view.Shortcut {
	if p.details != nil {
		if p.saving {
			return []view.Shortcut{{Key: "Ctrl+C", Label: "Exit"}}
		}
		if p.details.language >= 0 {
			return []view.Shortcut{{Key: "←/→", Label: "language"}, {Key: "Enter", Label: "Save"}, {Key: "Esc", Label: "Cancel"}, {Key: "↑/↓", Label: "Scroll"}, {Key: "Home/End", Label: "Start/end"}, {Key: "Ctrl+C", Label: "Exit"}}
		}
		return []view.Shortcut{{Key: "←/→", Label: "language"}, {Key: "Esc/Enter", Label: "Close"}, {Key: "↑/↓", Label: "Scroll"}, {Key: "PgUp/PgDn", Label: "Page"}, {Key: "Home/End", Label: "Start/end"}, {Key: "Ctrl+C", Label: "Exit"}}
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
		if info.language >= 0 && key != tcell.KeyUp && key != tcell.KeyDown && key != tcell.KeyPgUp && key != tcell.KeyPgDn {
			a.languageKey(key)
			return
		}
		switch key {
		case tcell.KeyTab, tcell.KeyRight, tcell.KeyLeft, tcell.KeyBacktab:
			info.language = languageIndex(a.opts.Config.Language)
			panel.message = ""
			if key != tcell.KeyTab {
				a.languageKey(key)
			}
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
