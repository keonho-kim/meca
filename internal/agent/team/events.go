// Purpose: Keep reasoning private and route completed progress, usage and tool observations outward.
// Pattern: Peer event adapter with explicit persistence decisions.
// Usage: Private runner callbacks forward through Peer.Emit.
// Related: internal/agent/team/publication.go, internal/agent/team/failure.go.
package team

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (p *Peer) Emit(event runrecord.Event) error {
	r := p.room
	if event.CodeStats != nil {
		p.mail.settle(event.Kind == "tool_succeeded")
	} else if event.Kind == "tool_started" && event.Call != nil && event.Call.Name == codemode.Name {
		p.mail.reading = true
	}
	if event.Kind == "generation_started" {
		p.presentation = event.Presentation
		r.mu.Lock()
		live := r.active[p.ID]
		if live != nil && live.invitationID != 0 {
			id, started := live.invitationID, live.inviteStarted
			live.invitationID = 0
			r.mu.Unlock()
			r.logInvitationPhase(r.ctx, id, "invite_first_model", started)
		} else {
			r.mu.Unlock()
		}
	}
	if event.Kind == "usage" || event.Kind == "generation_finished" {
		r.mu.Lock()
		r.modelCalls++
		r.mu.Unlock()
	}
	if event.Kind == "response" || event.Kind == "thinking" {
		return nil
	}
	if event.Kind == "stream" {
		if event.Text == "" && event.Thinking != "" {
			return nil
		}
		event.Thinking = ""
	}
	if event.Kind == "progress" && strings.TrimSpace(event.Text) != "" {
		r.mu.Lock()
		basedOn := p.DecisionCursor
		r.mu.Unlock()
		_, err := r.publish(channel.Message{Presentation: event.Presentation, From: p.ID, Text: event.Text, FromStream: true, Note: &runrecord.TeamNote{BasedOn: basedOn}})
		return err
	}
	if event.Statistics != nil {
		return nil
	}
	event.Agent = p.ID
	observed, err := p.observe(event)
	if err != nil {
		return err
	}
	return r.deliver(event, !observed && event.Reference != nil || event.Kind == "usage" || event.Kind == "generation_finished")
}
