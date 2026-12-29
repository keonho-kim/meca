// Purpose: Route team application effects while the chat component owns stream and tool projection.
// Pattern: Event-loop application adapter.
// Usage: receiveRuntime dispatches attributed team events only on the terminal loop.
// Related: internal/tui/session/team_state.go, internal/tui/transcript/team.go.
package session

import (
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func (a *app) receiveTeam(event *runrecord.Event) {
	if event.Agent == "user" {
		if a.team.skipInitial {
			a.team.skipInitial = false
			return
		}
		a.showInstruction(event.Text, true)
		return
	}
	f := a.liveFormatter()
	a.team.view.Apply(*event, f, &a.chat.output)
	if event.Kind == "image_input_unavailable" {
		a.connection.rejectImages()
	}
}

func (a *app) updateTeamCommands() {
	if a.opts.Team == nil {
		return
	}
	f := a.liveFormatter()
	for agent, commands := range a.opts.Team.CommandActivity() {
		a.team.view.Commands(agent, commands, f, &a.chat.output)
	}
}
