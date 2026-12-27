// Purpose: Format public peer speech and membership using sparse IRC-style attribution.
// Pattern: Pure presentation projection.
// Usage: History and live team events share these blocks; transport metadata stays hidden.
// Related: internal/tui/transcript/events.go, internal/tui/session/team_events.go.
package transcript

import (
	"strings"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func (f Formatter) teamEvent(event runrecord.Event) []viewport.Block {
	if event.Kind == "team_notice" {
		label := "Joined"
		switch event.Text {
		case runrecord.TeamWorking:
			label = "Working"
		case runrecord.TeamComplete:
			label = "Complete"
		case "left":
			label = "Left"
		}
		return []viewport.Block{{Text: event.Agent + " · " + f.Language.Text(label), Thinking: true}}
	}
	text := event.Text
	if event.Team != nil && event.Team.Work != nil {
		work := event.Team.Work
		if len(work.Paths) > 0 {
			text += "\n\n" + f.Language.Text("Working paths") + ": " + strings.Join(work.Paths, ", ")
		}
		if work.Contract != "" {
			text += "\n\n" + f.Language.Text("Shared details") + ": " + work.Contract
		}
	}
	body := f.TeamBody(text)
	if body.Text == "" {
		return nil
	}
	header := f.TeamHeader(event.Agent, event.Final)
	if event.Kind == "team_discussion" {
		switch {
		case event.Team != nil && event.Team.ForwardAuthor != "":
			header.Text += " · ↪ " + f.Language.Text("Forwarded from") + " @" + f.Redact(event.Team.ForwardAuthor)
		case event.Team != nil && event.Team.ReplyAuthor != "":
			header.Text += " · ↩ " + f.Language.Text("Reply")
		default:
			header.Text += " · " + f.Language.Text("Discussion")
		}
	}
	recipients := event.Team.Recipients(event.Agent)
	for i, name := range recipients {
		if name == "user" {
			recipients[i] = f.Language.Text("You")
		}
	}
	if len(recipients) > 0 {
		header.Text += " → @" + f.Redact(strings.Join(recipients, ", @"))
	}
	return []viewport.Block{header, body}
}

// TeamBody shares source-preserving redaction and spacing across live and saved
// public speech without allocating an unused attribution block for live updates.
func (f Formatter) TeamBody(text string) viewport.Block {
	text = f.Redact(text)
	if strings.TrimSpace(text) == "" {
		return viewport.Block{}
	}
	return viewport.Block{Text: text, Markdown: true, SpaceAfter: 2}
}

// TeamHeader shares attribution between incremental streams and committed history.
func (f Formatter) TeamHeader(agent string, final bool) viewport.Block {
	header := "**" + agent + "**"
	if final {
		header += " · " + f.Language.Text("Work results")
	}
	return viewport.Block{Text: header, Markdown: true, KeepWithNext: true, SpaceAfter: 1}
}

// TeamCommandHeader updates only the small activity line, leaving result sources intact.
func (f Formatter) TeamCommandHeader(agent string, run toolapi.CommandRun) viewport.Block {
	header := f.TeamHeader(agent, false)
	header.Text += " · " + strings.TrimSpace(f.commandHeading(run))
	return header
}
