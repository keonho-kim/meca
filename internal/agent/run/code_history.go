// Purpose: Serve scoped, redacted result pages to a script without executing any operation.
// Pattern: Read-only journal projection, scoped to the running session.
// Usage: executeCode supplies this callback to the isolated history binding.
// Related: internal/storage/sqlite/tool_history.go, internal/tools/codemode/history.go.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) history(ctx context.Context, ref, cursor string, budget int, q board.Query) ([]byte, error) {
	reader, ok := s.runner.Journal.(tool.HistoryReader)
	if !ok || s.runner.NewChunkMask == nil || s.runner.Redact == nil {
		return nil, fault.Errorf(diag.HistoryUnavailable)
	}
	version := 0
	if s.runner.RedactionVersion != nil {
		version = s.runner.RedactionVersion()
	}
	var body []byte
	var origin string
	var page historyWindow
	if ref == "" {
		var before int64
		if cursor != "" {
			n, err := strconv.ParseInt(cursor, 10, 64)
			if err != nil || n <= 0 {
				return nil, fault.Errorf(diag.HistoryCursor)
			}
			before = n
		}
		q.Operations = codemode.HistoryOperations(q.Text, s.runner.Board != nil)
		var page tool.HistoryPage
		var err error
		if c := s.runner.Board; c != nil {
			page, err = c.Store.BoardPage(ctx, c.Actor, q, before)
		} else {
			page, err = reader.ListToolOutputs(ctx, s.runner.Session, q, before)
		}
		if err != nil {
			return nil, fault.Errorf(diag.HistoryUnavailable)
		}
		if page.Items == nil {
			page.Items = []tool.HistoryItem{}
		}
		for i := range page.Items {
			item := &page.Items[i]
			item.Title = s.runner.Redact(item.Title)
			item.Target = excerpt(s.runner.Redact(item.Target), 256)
			item.Tool, item.Action = codemode.HistoryOperation(item.Tool, s.runner.Board != nil)
			item.Tool = s.runner.Redact(item.Tool)
		}
		for {
			data, err := json.Marshal(codemode.OK(struct {
				Entries []tool.HistoryItem `json:"entries"`
				Next    string             `json:"nextCursor,omitempty"`
			}{page.Items, page.Next}))
			if err != nil {
				return nil, err
			}
			if len(data) <= budget {
				body = data
				break
			}
			n := len(page.Items) / 2
			if n == 0 {
				return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
			}
			page.Items, page.Next = page.Items[:n], strings.TrimPrefix(page.Items[n-1].Ref, board.RefPrefix)
		}
	} else {
		key, shared := strings.CutPrefix(ref, board.RefPrefix)
		if !shared {
			key = strings.TrimPrefix(key, "r")
		}
		seq, err := strconv.ParseInt(key, 10, 64)
		if err != nil || seq <= 0 {
			return nil, fault.Errorf(diag.HistoryCursor)
		}
		origin = tool.HistoryCall(seq)
		if shared {
			origin = "await tools.history({action:'read',ref:'" + board.RefPrefix + strconv.FormatInt(seq, 10) + "'})"
		}
		prefix := ref + ":" + strconv.Itoa(version) + ":"
		// A full structured value keeps its live shape for calculations.
		// Text continuations share the decision's space and never alter the journal.
		framing := len(pagePrefix) + len(pageCursor) + len(pageEnd) + len(prefix) + len(strconv.Itoa(math.MaxInt))
		space := min(budget-framing, max(6, tool.OutputRoom(ctx, maxTextPage)-framing))
		if space < 6 {
			return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
		}
		page = historyWindow{budget: budget, capacity: space, redact: s.runner.Redact}
		if cursor != "" {
			raw, ok := strings.CutPrefix(cursor, prefix)
			offset, err := strconv.Atoi(raw)
			if !ok || err != nil || offset <= 0 {
				return nil, fault.Errorf(diag.HistoryCursor)
			}
			page.start = offset
			if s.historyCursor == cursor && s.runner.RedactionVersion != nil {
				page.position = s.historyPosition
			}
		}
		s.historyCursor, s.historyPosition = "", tool.HistoryPosition{}
		if c := s.runner.Board; shared && c != nil {
			err = c.Store.ReadPost(ctx, c.Actor, seq, &page, s.runner.NewChunkMask)
		} else if shared {
			return nil, fault.Errorf(diag.HistoryUnavailable)
		} else {
			err = reader.StreamToolOutput(ctx, s.runner.Session, seq, &page, s.runner.NewChunkMask)
		}
		if err != nil {
			if errors.Is(err, io.ErrShortBuffer) {
				return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
			}
			return nil, fault.Errorf(diag.HistoryUnavailable)
		}
		body, err = page.finish(prefix)
		if err == nil && page.position.Offset > 0 && s.runner.RedactionVersion != nil && s.runner.RedactionVersion() == version {
			s.historyCursor, s.historyPosition = page.next, page.position
		}
		if err != nil {
			return nil, err
		}
	}
	if s.runner.RedactionVersion != nil && version != s.runner.RedactionVersion() {
		return nil, fault.Errorf(diag.HistoryCursor)
	}
	// Record only validated pages, in the order the script read them.
	if c := s.code; c != nil && ref != "" {
		// Project only after scope, integrity and current redaction have been checked.
		// A partial window cannot stand in for a complete observation.
		if !page.text && page.name != "" && cursor == "" {
			c.remember(body, origin, nil)
		}
		if c.recall == nil {
			c.recall = new([32]byte)
		}
		*c.recall = callSignature(ref, []byte(cursor), c.recall[:])
	}
	return body, nil
}
