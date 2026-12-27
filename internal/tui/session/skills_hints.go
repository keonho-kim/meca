// Purpose: Discover path and skill completions asynchronously while preserving the current composer draft.
// Pattern: Single-read latest-query presentation adapter.
// Usage: refreshHints requests metadata suggestions and the event loop applies matching results.
// Related: internal/tui/session/hints.go, internal/tui/session/skills.go.
package session

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/commands"
)

func (a *app) requestMentionHints(query string) {
	if a.skills.hintBusy {
		return
	}
	reader := a.skillReader()
	if query[0] == '$' && reader == nil || query[0] == '@' && a.opts.Files == nil {
		return
	}
	a.skills.hintBusy = true
	files := a.opts.Files
	a.skills.hintJob++
	job := a.skills.hintJob
	ctx, cancel := context.WithCancel(a.ctx)
	a.workers.Add(1)
	lookup := func() {
		defer a.workers.Done()
		if ctx.Err() != nil {
			return
		}
		n := &skillNotice{query: query, job: job}
		if query[0] == '@' {
			start := time.Now()
			n.paths, n.err = files.Suggestions(ctx, query[1:])
			n.pathLatency = time.Since(start)
		} else {
			n.suggestions, n.err = reader.Suggestions(ctx, query[1:])
		}
		_ = a.post(ctx, notice{Skills: n})
	}
	if query[0] != '@' {
		a.skills.hintCancel = cancel
		go lookup()
		return
	}
	// Wait until typing pauses before starting a worker. Either Stop or
	// the callback owns the outstanding worker, never both.
	// Batch a frame of input on a fast tree and back off on slow storage.
	delay := min(90*time.Millisecond, max(16*time.Millisecond, a.skills.pathLatency))
	timer := time.AfterFunc(delay, lookup)
	a.skills.hintCancel = func() {
		cancel()
		if timer.Stop() {
			a.workers.Done()
		}
	}
}

func (a *app) receiveMentionHints(n *skillNotice) {
	query := a.compose.editor.Trigger()
	if a.page != "chat" || query == "" || a.paste || a.compose.queued.Edit != nil || query != n.query {
		a.closeCommandHints()
		return
	}
	if n.err != nil {
		a.closeCommandHints()
		if errors.Is(n.err, context.Canceled) {
			return
		}
		a.fail(n.err)
		return
	}
	if query[0] == '@' {
		a.skills.pathLatency = n.pathLatency
	}
	a.compose.commandHints = nil
	a.compose.paths = n.paths
	for _, entry := range n.paths {
		label := entry.Name
		if entry.Directory {
			label += "/"
		}
		a.compose.commandHints = append(a.compose.commandHints, commands.Suggestion{Name: "@" + label})
	}
	for _, m := range n.suggestions {
		name := m.Name
		if strings.Contains(query, ":") {
			name = m.ID
		}
		a.compose.commandHints = append(a.compose.commandHints, commands.Suggestion{Name: "$" + name, Description: m.Description + " [" + m.Source + "]"})
	}
	a.compose.commandIndex = 0
	a.compose.commandOpen = len(a.compose.commandHints) > 0
}
