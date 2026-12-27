// Purpose: Load and navigate a usage snapshot without blocking chat or model execution.
// Pattern: Focused panel with a cancellable request and event-loop delivery.
// Usage: !usage opens the all-session view. Each scope owns only its latest result.
// Related: internal/tui/view/usage.go, internal/storage/sqlite/report.go.
package session

import (
	"context"
	"math"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/tui/view"
)

type usagePanel struct {
	all, details                 bool
	cancel                       context.CancelFunc
	report                       *model.UsageReport
	failed                       bool
	offset, page, inactiveOffset int
}

type usageResult struct {
	owner  *usagePanel
	report model.UsageReport
	err    error
}

func (a *app) showUsage(all bool) {
	details := false
	if a.configPanel != nil && a.configPanel.usage != nil {
		details = a.configPanel.usage.details
		a.configPanel.usage.cancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	panel := &usagePanel{all: all, details: details, cancel: cancel}
	a.configPanel = &configPanel{usage: panel}
	read := a.opts.UsageReport
	if read == nil {
		panel.failed = true
		return
	}
	project, id := "", ""
	if !all {
		project, id = a.opts.Session.ProjectRoot, a.opts.Session.ID
	}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		report, err := read(ctx, project, id)
		if ctx.Err() != nil {
			return
		}
		_ = a.post(ctx, notice{UsageReport: &usageResult{panel, report, err}})
	}()
}

func (a *app) receiveUsage(r *usageResult) {
	if a.configPanel == nil || a.configPanel.usage != r.owner {
		return
	}
	r.owner.cancel()
	r.owner.failed = r.err != nil
	r.owner.report = &r.report
}

func (p *usagePanel) render(a *app, w, h int) {
	p.offset, p.page = view.Usage(a.screen, a.language, p.report, p.all, p.failed, p.details, p.offset, w, h)
}

func (a *app) usageKey(k tcell.Key) {
	p := a.configPanel.usage
	switch k {
	case tcell.KeySpace:
		p.details = !p.details
		p.offset, p.inactiveOffset = p.inactiveOffset, p.offset
	case tcell.KeyEscape:
		p.cancel()
		a.configPanel = nil
	case tcell.KeyRight, tcell.KeyLeft, tcell.KeyTab, tcell.KeyBacktab:
		a.showUsage(!p.all)
	case tcell.KeyEnter:
		if p.report != nil || p.failed {
			a.showUsage(p.all)
		}
	case tcell.KeyUp:
		p.offset--
	case tcell.KeyDown:
		if p.offset < math.MaxInt {
			p.offset++
		}
	case tcell.KeyPgUp:
		p.offset -= p.page
	case tcell.KeyPgDn:
		if p.offset <= math.MaxInt-p.page {
			p.offset += p.page
		}
	case tcell.KeyHome:
		p.offset = 0
	case tcell.KeyEnd:
		p.offset = math.MaxInt
	}
}

func usageShortcuts(details bool, width int) []view.Shortcut {
	toggle := "Usage details"
	if details {
		toggle = "Charts"
	}
	keys := []view.Shortcut{{Key: "Esc", Label: "Back"}, {Key: "Space", Label: toggle}}
	if width >= 24 {
		keys = append(keys, view.Shortcut{Key: "←/→", Label: "Scope"})
	}
	if width >= 32 {
		keys = append(keys, view.Shortcut{Key: "↑/↓", Label: "Scroll"})
	}
	if width >= 36 {
		keys = append(keys, view.Shortcut{Key: "Enter", Label: "Refresh"})
	}
	return keys
}
