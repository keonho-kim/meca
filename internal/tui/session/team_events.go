// Purpose: Route team application effects while the chat component owns stream and tool projection.
// Pattern: Event-loop application adapter.
// Usage: receiveRuntime dispatches attributed team events only on the terminal loop.
// Related: internal/tui/session/team_state.go, internal/tui/transcript/team.go.
package session

import (
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tui/transcript"
)

func (a *app) receiveTeam(event *runrecord.Event) {
	if event.Agent == "user" {
		if a.team.skipInitial {
			a.team.skipInitial = false
			return
		}
		a.compose.acknowledgeSteering()
		a.chat.output.AppendBlock((transcript.Formatter{Language: a.language}).User(a.opts.Vault.Redact(event.Text), true))
		a.compose.rememberInput(event.Text)
		return
	}
	f := transcript.Formatter{Language: a.language, Redact: a.opts.Vault.Redact, RedactionVersion: a.opts.Vault.RedactionVersion}
	a.team.view.Apply(*event, f, &a.chat.output)
	switch event.Kind {
	case "compaction_started":
		a.startCompression()
	case "compaction_finished", "compaction", "team_notice":
		if !a.team.view.Compressing() {
			a.stopCompression()
		}
	case "image_input_unavailable":
		a.connection.rejectImages()
	}
}

func (a *app) updateTeamCommands() {
	if a.opts.Team == nil {
		return
	}
	f := transcript.Formatter{Language: a.language, Redact: a.opts.Vault.Redact, RedactionVersion: a.opts.Vault.RedactionVersion}
	for agent, commands := range a.opts.Team.CommandActivity() {
		a.team.view.Commands(agent, commands, f, &a.chat.output)
	}
}
