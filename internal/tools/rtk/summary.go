// Purpose: Reuse compact views of verified identical text within one user request.
// Pattern: Bounded request-scoped sharing without storing raw output or access handles.
// Usage: Call Summarize after checking access and masking the current tool result.
// Related: internal/agent/run/returned_text.go, internal/tools/rtk/pipe.go.
package rtk

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"sync"
)

type summaryKey struct{}
type summaries struct {
	mu        sync.Mutex
	views     map[[32]byte]Summary
	remaining int
}

// Summary.Sequence contains a complete JSON representation. Preview is lossy.
type Summary struct {
	Sequence string
	Preview  string
}

func WithSummaries(ctx context.Context) context.Context {
	if ctx.Value(summaryKey{}) != nil {
		return ctx
	}
	// Request-local reuse is optional and independent of model context.
	return context.WithValue(ctx, summaryKey{}, &summaries{remaining: 32 << 10})
}

// Reuse only the representation itself, never a previous participant's ref.
// The caller masks the representation again under its current redaction policy.
func Summarize(ctx context.Context, text string) Summary {
	if ctx.Err() != nil || len(text) < MinBytes || strings.IndexByte(text, 0) >= 0 || !strings.Contains(text, "\n") {
		return Summary{}
	}
	group, _ := ctx.Value(summaryKey{}).(*summaries)
	var key [32]byte
	if group != nil {
		key = sha256.Sum256([]byte(text))
		group.mu.Lock()
		view, found := group.views[key]
		group.mu.Unlock()
		if found {
			return view
		}
	}
	view := Summary{Sequence: Sequence(text)}
	if view.Sequence == "" {
		view.Preview = pipe(ctx, text)
	}
	if group != nil && view != (Summary{}) {
		group.mu.Lock()
		defer group.mu.Unlock()
		// Include the digest and map overhead in the request budget.
		cost := len(view.Sequence) + len(view.Preview) + 96
		if cost <= group.remaining {
			if group.views == nil {
				group.views = make(map[[32]byte]Summary)
			}
			if _, exists := group.views[key]; !exists {
				group.views[key] = view
				group.remaining -= cost
			}
		}
	}
	return view
}

// View distinguishes a verified representation from a lossy excerpt.
// Callers never infer completeness from fields inside user-controlled data.
type View struct {
	Body      []byte
	Truncated bool
}

func Text(ctx context.Context, lines, ref string) View {
	v := Summarize(ctx, lines)
	if v.Sequence == "" && v.Preview == "" {
		return View{}
	}
	if v.Preview == "" {
		ref = ""
	}
	out, err := json.Marshal(struct {
		Sequence  json.RawMessage `json:"sequence,omitempty"`
		Preview   string          `json:"preview,omitempty"`
		Truncated bool            `json:"truncated,omitempty"`
		Saved     string          `json:"saved_output,omitempty"`
	}{json.RawMessage(v.Sequence), v.Preview, v.Preview != "", ref})
	if err != nil || len(out) >= len(lines)*3/4 {
		return View{}
	}
	return View{out, v.Preview != ""}
}
