// Purpose: Index private reads and share only selected committed observations.
// Pattern: Journal adapter with writer-owned publication and shared receipts.
// Usage: All runtime outcome groups cross commitBoard once.
// Related: internal/storage/sqlite/board.go, internal/agent/run/action_result.go.
package run

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
)

func (s *execution) commitBoard(ctx context.Context, records []record.Entry) error {
	c := s.runner.Board
	if c == nil {
		return s.runner.Journal.Commit(ctx, s.runner.Session, records)
	}
	shared := c.Branch != "" || c.Space == work.Team.String()
	for i := range records {
		e := records[i].Event
		if e != nil && e.Operation != nil && e.Call != nil {
			records[i].Board = s.evidence(e, c)
		} else if c.ReportTitle != "" && records[i].MessageReceipt != nil {
			records[i].Board = &board.Post{Actor: c.Actor, Title: c.ReportTitle, Tool: "report", Key: c.Session + "/report/" + s.checkpoint.ID}
		}
	}
	if err := s.runner.Journal.Commit(ctx, s.runner.Session, records); err != nil {
		return err
	}
	if !shared {
		return nil
	}
	for _, r := range records {
		p := r.Board
		if p == nil || p.Source <= 0 {
			continue
		}
		if p.Published > 0 && p.Tool == "shell" && r.Event != nil {
			ref := r.Receipt
			if ref == nil {
				ref = &record.EventReference{Session: c.Session, Sequence: p.Source}
			}
			ref.Shared = board.RefPrefix + strconv.FormatInt(p.Published, 10)
			r.Event.Reference = ref
		}
	}
	return nil
}

func (s *execution) evidence(e *record.Event, c *channel.Client) *board.Post {
	op := e.Operation
	p := board.Post{Actor: c.Actor, Tool: e.Call.Name, Key: c.Session + "/" + e.Call.ExecutionID}
	if proc := op.Process; proc != nil {
		if proc.CommandID == "" || tool.CommandActive(proc.Status) {
			return nil
		}
		p.Key = c.Session + "/cmd/" + proc.CommandID
		p.Tool = "shell"
		p.Title = board.Title(s.runner.Redact(proc.Command))
		if p.Title == "" {
			p.Title = board.Title(s.runner.Redact(op.Command))
		}
		if proc.ExitCode != 0 || proc.Status != "exited" {
			p.Status = "failed"
		}
	} else if e.Call.Name == "read_file" && e.Kind == "tool_succeeded" {
		var in struct{ Path string }
		var result struct{ Status string }
		if json.Unmarshal(e.Call.Arguments, &in) != nil || in.Path == "" || json.Unmarshal(e.Output, &result) != nil || result.Status == "missing" {
			return nil
		}
		p.Tool = "read"
		p.Title = board.Title(s.runner.Redact(in.Path))
	} else if e.Call.Name == tool.WebFetch && e.Kind == "tool_succeeded" {
		var header struct{ URL, Title string }
		if json.Unmarshal(e.Output, &header) != nil || header.URL == "" {
			return nil
		}
		u, err := url.Parse(header.URL)
		if err != nil {
			return nil
		}
		u.User = nil
		u.RawQuery = ""
		u.Fragment = ""
		p.Title = board.Title(s.runner.Redact(u.String() + " " + header.Title))
	} else if e.Call.Name == "mcp" && c.Space == work.Single.String() && e.Kind == "tool_succeeded" {
		var input struct {
			Server, Action string
			Params         struct{ Name string }
		}
		if json.Unmarshal(e.Call.Arguments, &input) != nil || (input.Action != "tools/call" && input.Action != "resources/read") {
			return nil
		}
		p.Title = board.Title(s.runner.Redact(input.Server + " " + input.Action + " " + input.Params.Name))
	} else {
		return nil
	}
	if p.Title == "" {
		p.Title = p.Tool
	}
	return &p
}
