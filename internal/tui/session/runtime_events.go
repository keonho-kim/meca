// Purpose: Apply runtime notifications to active transcript, token and streaming display state.
// Pattern: Presentation state transition.
// Usage: The session event dispatcher invokes receiveRuntime on its event-loop thread.
// Related: internal/tui/session/events.go, internal/tui/transcript/events.go.
package session

import (
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tui/transcript"
)

func (a *app) liveFormatter() transcript.Formatter {
	return transcript.Formatter{
		Language: a.language, Redact: a.opts.Vault.Redact, RedactionVersion: a.opts.Vault.RedactionVersion,
	}
}

func (a *app) showInstruction(text string, team bool) {
	if drafts := a.compose.steeringDrafts; len(drafts) > 0 {
		clear(drafts[:1])
		a.compose.steeringDrafts = drafts[1:]
	}
	a.chat.output.AppendBlock((transcript.Formatter{Language: a.language}).User(a.opts.Vault.Redact(text), team))
	a.compose.rememberInput(text)
}

func (a *app) receiveRuntime(e *runrecord.Event) {
	if e.Kind == "stream" && (e.Text != "" || e.Thinking != "") && !a.sentAt.IsZero() {
		a.outputPaint = true
	}
	if e.Kind == "model_activity" {
		return
	}
	a.work.observeIndicator(e)
	if e.Kind == "tool_input_started" {
		return
	}
	a.updateRetryNotice(e)
	switch e.Kind {
	case "usage_progress", "usage", "generation_finished":
		return
	}
	if e.Agent != "" {
		a.receiveTeam(e)
		a.toolIndicator()
		return
	}
	switch e.Kind {
	case "image_input_unavailable":
		a.connection.rejectImages()
		a.status = a.language.Text("Image input is unavailable for this connection")
		return
	case "user_message":
		a.showInstruction(e.Text, false)
		return

	case "compaction_started", "compaction_finished", "compaction":
		return
	}
	if e.Kind == "tool_proposed" {
		return
	}
	formatter := transcript.Formatter{Language: a.language, Redact: a.opts.Vault.Redact}
	if e.Statistics != nil {
		a.chat.receiveTranscript(e, formatter)
		return
	}
	if e.Kind == "retry" {
		return
	}
	if e.Kind == "tool_started" {
		if e.Call != nil && !a.work.state.stopping() {
			a.chat.toolActivity.start(e, formatter)
		}
		a.toolIndicator()
		a.status = ""
		return
	}
	if runrecord.ToolReturned(e.Kind) {
		a.chat.toolActivity.finish(e)
		a.updateCommandActivity()
		a.toolIndicator()
		a.status = ""
		for _, block := range formatter.Event(*e) {
			a.chat.output.AppendBlock(block)
		}
		if !a.chat.toolActivity.hasDetails() {
			a.chat.output.EndLiveTools()
		}
		return
	}
	a.chat.receiveTranscript(e, formatter)
}
