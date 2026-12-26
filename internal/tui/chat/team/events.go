// Purpose: Project public peer events into stable transcript blocks without performing session I/O.
// Pattern: Deterministic event reducer.
// Usage: Session receiveTeam forwards display events and handles application side effects.
// Related: internal/tui/chat/team/state.go, internal/tui/chat/team/tools.go.
package team

import (
	"slices"
	"strings"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tui/transcript"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func (s *State) Apply(event runrecord.Event, f transcript.Formatter, output *viewport.View) {
	switch event.Kind {
	case "team_notice":
		peer := s.peer(event.Agent)
		joined := event.Text == runrecord.TeamWorking || event.Text == "joined"
		changed := peer.active != joined
		if joined && !peer.active {
			s.members = append(s.members, event.Agent)
		}
		if !joined && peer.active {
			if index := slices.Index(s.members, event.Agent); index >= 0 {
				s.members = slices.Delete(s.members, index, index+1)
			}
		}
		if changed {
			s.names = strings.Join(s.members, " ")
		}
		peer.active = joined
		for _, block := range f.Event(event) {
			appendBlock(output, block)
		}
		if !joined {
			output.FinishStream(peer.message.body)
			delete(s.peers, event.Agent)
		}
	case "generation_started":
		peer := s.peer(event.Agent)
		peer.message.discard(output)

	case "stream":
		peer := s.peer(event.Agent)
		if event.Text == "" {
			peer.message.discard(output)
			return
		}
		peer.message.show(event.Agent, false, viewport.Block{Text: event.Text, Markdown: true, Streaming: true}, f, output)
	case "team_progress":
		body := f.TeamBody(event.Text)
		if body.Text == "" {
			return
		}
		peer := s.peer(event.Agent)
		peer.message.show(event.Agent, event.Final, body, f, output)
		peer.message = messageDisplay{}
	case "team_message", "team_work", "team_discussion":
		blocks := f.Event(event)
		if len(blocks) != 2 {
			return
		}
		appendBlock(output, blocks[0])
		appendBlock(output, blocks[1])
	case "compaction_started":
		s.peer(event.Agent).compressing = true
	case "compaction_finished", "compaction":
		s.peer(event.Agent).compressing = false
	case "tool_started", "tool_waiting":
		s.startTool(event, f, output)
	case "tool_succeeded", "tool_failed", "tool_interrupted", "tool_skipped", "command_finished":
		s.finishTool(event, f, output)
	}
}
