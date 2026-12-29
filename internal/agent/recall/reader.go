// Purpose: Serve scoped, redacted result pages to a script without executing any operation.
// Pattern: Read-only journal projection, scoped to the running session.
// Usage: The execution supplies the current journal and one continuation for sequential reads.
// Related: internal/storage/sqlite/tool_history.go, internal/tools/codemode/history.go.
package recall

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

// Reader borrows the journal, disclosure policy and optional collaboration scope of one agent.
type Reader struct {
	Journal          tool.HistoryReader
	Session          string
	Board            *channel.Client
	Redact           func(string) string
	RedactionVersion func() int
	NewChunkMask     func() func(string, bool) string
}

// Continuation belongs to one execution. It retains a verified position, never the original body.
type Continuation struct {
	cursor   string
	position tool.HistoryPosition
}

// Page carries provenance only for a complete structured observation.
type Page struct {
	Body   []byte
	Origin string
}

func (r Reader) Read(ctx context.Context, continuation *Continuation, ref, cursor string, budget int, q board.Query) (Page, error) {
	if r.Journal == nil || r.NewChunkMask == nil || r.Redact == nil {
		return Page{}, fault.Errorf(diag.HistoryUnavailable)
	}
	version := 0
	if r.RedactionVersion != nil {
		version = r.RedactionVersion()
	}
	var result Page
	var err error
	if ref == "" {
		result.Body, err = r.list(ctx, cursor, budget, q)
	} else {
		result, err = r.restore(ctx, continuation, ref, cursor, budget, version)
	}
	if err != nil {
		return Page{}, err
	}
	if r.RedactionVersion != nil && version != r.RedactionVersion() {
		*continuation = Continuation{}
		return Page{}, fault.Errorf(diag.HistoryCursor)
	}
	return result, nil
}

func (r Reader) list(ctx context.Context, cursor string, budget int, q board.Query) ([]byte, error) {
	var before int64
	if cursor != "" {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || n <= 0 {
			return nil, fault.Errorf(diag.HistoryCursor)
		}
		before = n
	}
	q.Operations = codemode.HistoryOperations(q.Text, r.Board != nil)
	var page tool.HistoryPage
	var err error
	if c := r.Board; c != nil {
		page, err = c.Store.BoardPage(ctx, c.Actor, q, before)
	} else {
		page, err = r.Journal.ListToolOutputs(ctx, r.Session, q, before)
	}
	if err != nil {
		return nil, fault.Errorf(diag.HistoryUnavailable)
	}
	if page.Items == nil {
		page.Items = []tool.HistoryItem{}
	}
	for i := range page.Items {
		item := &page.Items[i]
		item.Title = r.Redact(item.Title)
		item.Target = tool.Excerpt(r.Redact(item.Target), 256)
		item.Tool, item.Action = codemode.HistoryOperation(item.Tool, r.Board != nil)
		item.Tool = r.Redact(item.Tool)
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
			return data, nil
		}
		n := len(page.Items) / 2
		if n == 0 {
			return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
		}
		page.Items, page.Next = page.Items[:n], strings.TrimPrefix(page.Items[n-1].Ref, board.RefPrefix)
	}
}

func (r Reader) restore(ctx context.Context, continuation *Continuation, ref, cursor string, budget, version int) (Page, error) {
	key, shared := strings.CutPrefix(ref, board.RefPrefix)
	if !shared {
		key = strings.TrimPrefix(key, "r")
	}
	seq, err := strconv.ParseInt(key, 10, 64)
	if err != nil || seq <= 0 {
		return Page{}, fault.Errorf(diag.HistoryCursor)
	}
	prefix := ref + ":" + strconv.Itoa(version) + ":"
	// A full structured value keeps its live shape for calculations.
	// Text continuations share the decision's space and never alter the journal.
	framing := len(pagePrefix) + len(pageCursor) + len(pageEnd) + len(prefix) + len(strconv.Itoa(math.MaxInt))
	space := min(budget-framing, max(6, tool.OutputRoom(ctx, maxTextPage)-framing))
	if space < 6 {
		return Page{}, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
	}
	page := window{budget: budget, capacity: space, redact: r.Redact}
	if cursor != "" {
		raw, ok := strings.CutPrefix(cursor, prefix)
		offset, err := strconv.Atoi(raw)
		if !ok || err != nil || offset <= 0 {
			return Page{}, fault.Errorf(diag.HistoryCursor)
		}
		page.start = offset
		if continuation.cursor == cursor && r.RedactionVersion != nil {
			page.position = continuation.position
		}
	}
	*continuation = Continuation{}
	if c := r.Board; shared && c != nil {
		err = c.Store.ReadPost(ctx, c.Actor, seq, &page, r.NewChunkMask)
	} else if shared {
		return Page{}, fault.Errorf(diag.HistoryUnavailable)
	} else {
		err = r.Journal.StreamToolOutput(ctx, r.Session, seq, &page, r.NewChunkMask)
	}
	if err != nil {
		if errors.Is(err, io.ErrShortBuffer) {
			return Page{}, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
		}
		return Page{}, fault.Errorf(diag.HistoryUnavailable)
	}
	body, err := page.finish(prefix)
	if err != nil {
		return Page{}, err
	}
	if page.position.Offset > 0 && r.RedactionVersion != nil {
		*continuation = Continuation{cursor: page.next, position: page.position}
	}
	result := Page{Body: body}
	if !page.text && page.name != "" && cursor == "" {
		result.Origin = tool.HistoryCall(seq)
		if shared {
			result.Origin = "await tools.history({action:'read',ref:'" + board.RefPrefix + strconv.FormatInt(seq, 10) + "'})"
		}
	}
	return result, nil
}
