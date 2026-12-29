// Purpose: Describe read-only access to committed tool results for the current session.
// Pattern: Consumer-owned journal capability.
// Usage: The runner binds only its own store to the Code Mode history namespace.
// Related: internal/storage/sqlite/tool_history.go, internal/agent/run/code_history.go.
package tool

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/textlimit"
)

// Excerpt marks recoverable omissions in a tool result or its history metadata.
func Excerpt(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return textlimit.Prefix(text, limit) + "\n[excerpt; full record retained]"
}

// HistoryUsage counts host lookups and encoded response bytes without recording their contents.
type HistoryUsage struct {
	Lists  int `json:"lists,omitempty"`
	Reads  int `json:"reads,omitempty"`
	Failed int `json:"failed,omitempty"`
	Bytes  int `json:"bytes,omitempty"`
}

// HistoryRef identifies a committed local observation without suggesting an action.
func HistoryRef(sequence int64) string { return "r" + strconv.FormatInt(sequence, 10) }

// HistoryCall supplies a runnable receipt when the original is no longer visible.
func HistoryCall(sequence int64) string {
	return "await tools.history({action:'read',ref:'" + HistoryRef(sequence) + "'})"
}

// RestoreCall only promotes a validated local ID when its data leaves context.
func RestoreCall(id string) string {
	digits, ok := strings.CutPrefix(id, "r")
	n, err := strconv.ParseInt(digits, 10, 64)
	if !ok || err != nil || n <= 0 {
		return ""
	}
	return HistoryCall(n)
}

type HistoryItem struct {
	Task   int    `json:"task,omitempty"`
	Title  string `json:"title,omitempty"`
	Author string `json:"author,omitempty"`
	Reply  bool   `json:"isReply,omitempty"`
	Ref    string `json:"ref"`
	Tool   string `json:"tool"`
	Action string `json:"action,omitempty"`
	Target string `json:"target,omitempty"`
	Status string `json:"status,omitempty"`
}

// HistoryQuery keeps user search text separate from resolved operation names.
type HistoryQuery struct {
	Text       string   `json:"query"`
	Author     string   `json:"author"`
	Operations []string `json:"-"`
}

type HistoryPage struct {
	Items []HistoryItem `json:"items"`
	Next  string        `json:"next_cursor"`
}

// HistoryOutput accepts complete JSON or a bounded text projection of an oversized original.
type HistoryOutput interface {
	io.Writer
	WriteJSON(string, []byte) error
	ResetText()
	Ready() bool
	ResumeText()
	Position() *HistoryPosition
}

// HistoryPosition is valid only for the very next page of one verified result.
// It holds the decoder position and unfinished credential matching state, never a page.
type HistoryPosition struct {
	Index  [32]byte
	Offset int64
	Mask   func(string, bool) string
}

type HistoryReader interface {
	ListToolOutputs(ctx context.Context, session string, q HistoryQuery, before int64) (HistoryPage, error)
	StreamToolOutput(ctx context.Context, session string, sequence int64, out HistoryOutput, mask func() func(string, bool) string) error
}
