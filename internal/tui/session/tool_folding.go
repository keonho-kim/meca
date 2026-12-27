// Purpose: Keep live and saved tool disclosures scoped to the visible conversation.
// Pattern: Event-loop presentation state transition.
// Usage: Ctrl+O and keyboard hints share the actual available fold targets.
// Related: internal/tui/session/tool_activity.go, internal/tui/session/keys.go, internal/tui/viewport/details.go.
package session

import (
	"github.com/keonho-kim/meca/internal/tui/transcript"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) hasToolDetails() bool {
	return a.chat.output.HasDetails() || a.chat.toolActivity.hasDetails() || a.team.view.HasPendingTools()
}

func (a *app) toggleToolDetails() {
	if !a.hasToolDetails() {
		a.stopNotice = a.language.Text("No tool results to fold or expand")
		return
	}
	a.toggleToolsAt(nil)
}

func (a *app) toggleToolsAt(id *int) {
	w, h := a.screen.Size()
	height := a.chatHeight(w, a.bodyHeight(h))
	layout := a.chatLayout(view.TranscriptWidth(w))
	layout.Window(layout.Start(&a.chat.output, height), height)
	changed, opening := layout.ToggleWindow(&a.chat.chatProjection.tools, id)
	if !changed {
		return
	}

	a.team.view.RefreshPending(transcript.Formatter{Language: a.language, Redact: a.opts.Vault.Redact, RedactionVersion: a.opts.Vault.RedactionVersion}, &a.chat.output)
	// Live activity is outside history, so its anchor needs the same reset as a
	// historical detail block when explicit folding changes the source rows.
	if tools := &a.chat.chatProjection.tools; tools.Text != "" && a.chat.output.AnchorID == tools.ID {
		a.chat.output.AnchorRow = 0
	}

	if !opening {
		a.cancelToolDetail()
		a.releaseOriginalDocument()
		if id == nil {
			a.stopNotice = a.language.Text("Tool results folded · Ctrl+O to expand")
		}
	} else if id == nil {
		a.stopNotice = a.language.Text("Tool results expanded · PgUp/PgDn to scroll")
	}
}
