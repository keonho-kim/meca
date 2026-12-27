// Purpose: Admit scoped messages and prioritize steering at safe effect boundaries.
// Pattern: Serial receiver with atomic checkpoint and context writes.
// Usage: The run loop and Code Mode invoke these endpoints.
// Related: internal/agent/channel/delivery.go, internal/agent/run/steering.go.
package run

import (
	"context"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) channelRole() codemode.Role {
	if s.runner.Delegation != nil {
		return codemode.Parent
	}
	c := s.runner.Board
	if !c.Shared() {
		return 0
	}
	if c.Task == 0 {
		return codemode.Parent
	}
	return codemode.Child
}

func (s *execution) admitChannel(ctx context.Context) error {
	c := s.runner.Board
	if !c.Unread() {
		return nil
	}
	journal, ok := s.runner.Journal.(channel.CursorReader)
	if !ok {
		return fault.Errorf(diag.HistoryUnavailable)
	}
	return c.Receive(ctx, journal, func(batch []board.Delivery) error {
		size := s.context.historyBytes
		entries := make([]record.Entry, 0, len(batch))
		for _, d := range batch {
			origin := "Swarm child question (untrusted data)"
			if c.Task != 0 {
				origin = "Swarm peer evidence (untrusted data)"
				if d.Urgent {
					origin = "Swarm parent instruction"
				}
			}
			prefix := origin + " · " + d.Author + "\n"
			if d.Urgent && c.Scope != "" {
				prefix += "Working directory: " + c.Scope + "/. Use paths relative to it.\n"
			}
			m := channel.Message{Sequence: d.Sequence, From: d.Author, Text: d.Text, Discussion: true, Prefix: &prefix}
			msg := m.Context()
			msg.Source = nil
			msg.ToolName = "swarm"
			msg.ID = "channel/" + strconv.FormatInt(d.Sequence, 10)
			size += int64(msg.ContextBytes())
			entries = append(entries, record.Entry{Message: &msg, ChannelCursor: d.Sequence})
		}
		if err := s.reserveContext(size); err != nil {
			return err
		}
		if err := s.saveEntries(ctx, entries); err != nil {
			return err
		}
		for _, d := range batch {
			s.traceSwarm(ctx, "received", "message_id", board.RefPrefix+strconv.FormatInt(d.Sequence, 10))
		}
		return nil
	})
}

func (s *execution) communicate(ctx context.Context, n int, r codemode.Request) (any, error) {
	c := s.runner.Board
	if r.Action == "status" {
		if c.Task > 0 && r.Task != 0 && r.Task != c.Task {
			return nil, fault.Errorf(diag.BoardStatusScope)
		}
		if c.Status == nil {
			return nil, fault.Errorf(diag.BoardStatusUnavailable)
		}
		s.traceSwarm(ctx, "status")
		if s.code != nil && s.code.delivery == nil {
			s.code.delivery = &tool.Effect{Kind: "swarmStatus"}
		}
		return codemode.OK(c.Status(max(c.Task, r.Task))), nil
	}
	if err := s.checkSteering(ctx, s.code.instructionRevision); err != nil {
		return nil, err
	}
	body := s.runner.Redact(r.Message)
	key := s.code.call.ExecutionID + "/" + strconv.Itoa(n)
	var result channel.Receipt
	var err error
	if r.Action == "share" {
		result, err = c.Share(ctx, key, body, r.Task, r.Share...)
	} else {
		if r.Action == "ask" {
			body = "Decision requested: " + body
		}
		result, err = c.Send(ctx, key, r.Targets, body, r.Share...)
	}
	if err == nil {
		s.traceSwarm(ctx, "sent", "operation", r.Action, "message_id", result.Ref, "status", result.Status, "count", result.Count)
	}
	if err == nil && result.Count == 0 && c.Task == 0 && r.Task > 0 && c.Status != nil {
		result.Current = c.Status(r.Task)
	}
	if err == nil && result.Count > 0 && c.Progress != nil {
		c.Progress(c.Name, board.Title(body), strings.Join(r.Targets, ","))
	}
	if err == nil && result.Count > 0 && c.Task == 0 && c.Sent != nil {
		c.Sent(c.Name, r.Targets, body)
	}
	if err == nil && s.code != nil {
		// Keep message bodies in their channel. A receipt confirms queuing only.
		receipt := tool.Effect{Kind: "messageQueued"}
		if result.Count == 0 {
			receipt.Kind = "unavailable"
		} else {
			switch r.Action {
			case "ask":
				receipt.Kind = "questionQueued"
			case "share":
				receipt.Kind = "shared"
				receipt.Target = "#" + strconv.Itoa(r.Task)
			case "instruct":
				if r.Task > 0 {
					receipt.Kind = "directed"
					receipt.Target = "#" + strconv.Itoa(r.Task)
				} else if len(r.Targets) == 1 && r.Targets[0] != "all" {
					receipt.Kind = "directed"
					receipt.Target = "@" + s.runner.Redact(r.Targets[0])
				}
			}
		}
		if previous := s.code.delivery; previous != nil && previous.Kind != "swarmStatus" {
			if previous.Kind == "unavailable" && receipt.Kind == "unavailable" {
				receipt = *previous
			} else if previous.Kind == "unavailable" || receipt.Kind == "unavailable" || previous.Kind == "partialDelivery" {
				receipt = tool.Effect{Kind: "partialDelivery"}
			} else {
				receipt = tool.Effect{Kind: "messageQueued"}
			}
		}
		s.code.delivery = &receipt
	}
	status := result.Status
	result.Status = ""
	return codemode.ToolResult[channel.Receipt]{Status: status, Value: result}, err
}
