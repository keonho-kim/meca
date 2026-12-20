// Purpose: Publish selected evidence and deliver unread notes at safe decision boundaries.
// Pattern: Journal adapter with root-local writes and post-commit child references.
// Usage: All runtime outcome groups cross commitBoard once.
// Related: internal/storage/sqlite/board.go, internal/agent/run/action_result.go.
package run

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/identity"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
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
	if shared {
		for _, r := range records {
			if p := r.Board; p != nil && p.Source > 0 {
				if _, err := c.Store.PublishPost(ctx, *p); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *execution) evidence(e *record.Event, c *board.Client) *board.Post {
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
	} else if e.Call.Name == "mcp" && !c.Shared() && e.Kind == "tool_succeeded" {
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

func (s *execution) admitBoard(ctx context.Context) (bool, error) {
	if !s.runner.Board.Unread() {
		return false, nil
	}
	return true, s.save(ctx, model.Message{Role: "system", ToolName: "history", Content: s.runner.Board.Take()})
}

func (s *execution) publishNote(ctx context.Context, n int, title, text, notify string, parent int64) (tool.HistoryItem, error) {
	c := s.runner.Board
	if !c.Shared() || strings.TrimSpace(title) == "" || strings.TrimSpace(text) == "" || notify != "" && notify != "parent" && !identity.ValidName(notify) {
		return tool.HistoryItem{}, fault.Errorf(diag.BoardInvalidPost)
	}
	if err := s.checkSteering(ctx, s.instructionRevision); err != nil {
		return tool.HistoryItem{}, err
	}
	p := board.Post{Actor: c.Actor, Tool: "post", Title: board.Title(s.runner.Redact(title)), Body: s.runner.Redact(text), Parent: parent, Key: c.Session + "/note/" + s.code.call.ExecutionID + "/" + strconv.Itoa(n)}
	id, err := c.Store.PublishPost(ctx, p)
	if err == nil {
		if c.Progress != nil {
			c.Progress(c.Name, p.Title, s.runner.Redact(notify))
		}
		c.Notify(notify, p.Title)
	}
	return tool.HistoryItem{Ref: board.RefPrefix + strconv.FormatInt(id, 10), Author: c.Name, Task: c.Task, Tool: p.Tool, Title: p.Title, Reply: parent != 0}, err
}
