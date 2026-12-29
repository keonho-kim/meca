// Purpose: Render a spaced transcript and bottom-anchored composer without changing viewport state.
// Pattern: Terminal renderer.
// Usage: Session supplies ChatDisplay after calculating its read position.
// Related: internal/tui/session/render_chat.go, internal/tui/view/candidates.go, internal/tui/view/header.go.
package view

import (
	"strings"

	"github.com/gdamore/tcell/v3"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

type ChatDisplay struct {
	Mode, Project string
	Swarm         *SwarmHUD
	Notice        string
	Activity      Activity
	Usage         modelapi.TokenUsage
	Lines         []viewport.Line
	FocusedID     int
	Scrollbar     viewport.Scrollbar
	Input         input.Window
	References    []string
	Layout        ComposerLayout
	Candidates    Completions
}

// TranscriptWidth reserves a scrollbar cell and five blank cells before it.
// Keeping this width before overflow avoids rewrapping when the scrollbar appears.
func TranscriptWidth(width int) int { return max(1, width-1-5) }

// Keep a spare terminal cell after the track to avoid right-margin wrap.
func ScrollbarColumn(width int) int { return max(0, width-2) }

func Chat(screen tcell.Screen, display ChatDisplay, width int) {
	Header(screen, "", display.Usage, width, display.Activity)
	contentWidth := TranscriptWidth(width)
	layout := display.Layout
	display.Swarm.draw(screen, width, layout, display.Activity)
	y := layout.TranscriptY()
	if len(display.Lines) == 0 && !display.Activity.Running && !display.Candidates.Open && layout.SwarmRows == 0 && len(display.Input.Source) == display.Input.PrefixBytes && display.Input.PrefixBytes == 2 && len(display.References) == 0 && display.Notice == "" {
		welcome(screen, display.Activity.Language, width, layout.TranscriptRows)
	}
	for i := 0; i < len(display.Lines) && i < layout.TranscriptRows; i++ {
		style := tcell.StyleDefault
		if display.Lines[i].Thinking {
			style = style.Dim(true)
		}
		switch display.Lines[i].Role {
		case viewport.RequestLine:
			style = panelColor(1).Bold(true)
		case viewport.SpeakerLine:
			style = panelColor(0).Bold(true)
		case viewport.CommandLine:
			style = panelColor(2)
		case viewport.SummaryLine:
			style = panelColor(0).Dim(true)
		}
		if display.FocusedID != 0 && display.Lines[i].ID == display.FocusedID {
			style = panelColor(3).Bold(true)
		}
		if display.Lines[i].Change != 0 {
			style = ChangeStyle(display.Lines[i].Change)
			// Keep the tool indentation and the scrollbar gutter outside the diff.
			Text(screen, 4, y, contentWidth-4, strings.Repeat(" ", max(0, contentWidth-4)), style)
			Text(screen, 4, y, contentWidth-4, strings.TrimPrefix(display.Lines[i].Text, "    "), style)
		} else if len(display.Lines[i].Spans) > 0 {
			styledText(screen, 0, y, contentWidth, display.Lines[i].Spans, style)
		} else {
			Text(screen, 0, y, contentWidth, display.Lines[i].Text, style)
		}
		y++
	}
	Scrollbar(screen, ScrollbarColumn(width), layout.TranscriptY(), display.Scrollbar)
	composerHeading(screen, display, width)
	display.Candidates.draw(screen, layout.CandidateY, width, layout.CandidateEnd)
	drawReferences(screen, display.References, layout.ReferenceY, width, layout.ReferenceRows)
	if display.Notice != "" && layout.InputY > 1 {
		Text(screen, 0, layout.InputY-1, width, display.Notice, tcell.StyleDefault.Dim(true))
	}
	Input(screen, display.Input, layout.InputY, width)
	if display.Swarm != nil && display.Swarm.BoardFocused() {
		screen.HideCursor()
	}
}
