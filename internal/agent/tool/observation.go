// Purpose: Share the transient observation and continuation contract across execution and storage.
// Pattern: Simple Module.
// Usage: Tool sessions own active cursors; the journal retains delivered observations.
// Related: internal/agent/run/observation_pages.go, internal/tools/browser/paging.go.
package tool

import "context"

const (
	Desktop         = "desktop"
	BrowserAction   = "browser_action"
	BrowserInspect  = "browser_inspect"
	BrowserMore     = "more"
	WebFetch        = "web_fetch"
	ObservationRead = `{"read":true}`
)

func IsPagedObservation(name string) bool { return name == BrowserInspect || name == WebFetch }
func IsSurfaceTool(name string) bool {
	return name == Desktop || name == BrowserAction || IsPagedObservation(name)
}

type ObservationCursor struct {
	Tool   string `json:"tool"`
	Action string `json:"action,omitempty"`
	Cursor string `json:"cursor"`
}

type ObservationCursorSource interface {
	ObservationCursors(context.Context) ([]ObservationCursor, error)
}

type toolDecisionKey struct{}

type toolDecision struct {
	bytes     int
	userInput string
}

// WithDecision binds the page budget and the current user-authored
// instruction to the tool calls of one model decision.
func WithDecision(ctx context.Context, bytes int, userInput string) context.Context {
	return context.WithValue(ctx, toolDecisionKey{}, toolDecision{bytes: bytes, userInput: userInput})
}

func OutputAllowance(ctx context.Context) (int, bool) {
	decision, ok := ctx.Value(toolDecisionKey{}).(toolDecision)
	return decision.bytes, ok
}

// TextPage reserves JSON framing and metadata before selecting UTF-8 text.
// Never advance a cursor when even one complete code point cannot fit.
func TextPage(ctx context.Context, ceiling, metadata int) int {
	if n, ok := OutputAllowance(ctx); ok {
		return min(ceiling, max(0, (n-256-6*metadata)/2))
	}
	return ceiling
}

// OutputRoom limits the model-facing projection, never the operation itself.
// A caller outside inference has only the transport's safety ceiling.
func OutputRoom(ctx context.Context, ceiling int) int {
	if n, ok := OutputAllowance(ctx); ok {
		return max(0, min(n, ceiling))
	}
	return ceiling
}

func WebFetchUserInput(ctx context.Context) string {
	decision, _ := ctx.Value(toolDecisionKey{}).(toolDecision)
	return decision.userInput
}
