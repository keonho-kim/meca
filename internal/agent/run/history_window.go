// Purpose: Bound saved results by the remaining encoded script budget.
// Pattern: Single-pass UTF-8 window, with a separate path for complete JSON.
// Usage: Only publish results after the journal and mask revision checks.
// Related: internal/agent/run/code_history.go, internal/storage/content/evidence.go.
package run

import (
	"encoding/json/jsontext"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

const (
	fullPrefix = `{"result":`
	pagePrefix = `{"page":{"content":"`
	pageCursor = `","next_cursor":"`
	pageEnd    = `"}}`
	// Leave room for a continuation within the same script.
	maxTextPage = codemode.MaxResultBytes / 2
)

type historyWindow struct {
	position          tool.HistoryPosition
	redact            func(string) string
	next              string
	capacity          int
	start, size, sent int
	budget, space     int
	data              strings.Builder
	scratch           []byte
	text, full        bool
}

func (w *historyWindow) Position() *tool.HistoryPosition { return &w.position }
func (w *historyWindow) ResumeText()                     { w.size = w.start }
func (w *historyWindow) Ready() bool                     { return !w.full && w.sent > 0 && w.space < maxTextPage/8 }

func (w *historyWindow) ResetText() {
	w.space = w.capacity
	w.size, w.sent = 0, 0
	w.data.Reset()
	w.text, w.full = true, false
	w.data.WriteString(pagePrefix)
}

// Whole values use the same JSON redaction as the live tool. If a
// continuation was requested, stay in text mode even with a larger budget.
func (w *historyWindow) WriteJSON(name string, b []byte) error {
	if w.start > 0 || len(fullPrefix)+len(b)+1 > w.budget {
		return io.ErrShortBuffer
	}
	visible, err := codemode.ModelOutput(name, b)
	if err != nil {
		return err
	}
	data, err := redaction.RedactJSON(visible, w.redact)
	if err != nil {
		return err
	}
	if len(fullPrefix)+len(data)+1 > w.budget {
		return io.ErrShortBuffer
	}
	w.data.Grow(len(fullPrefix) + len(data) + 1)
	w.data.WriteString(fullPrefix)
	w.data.Write(data)
	return nil
}

func (w *historyWindow) Write(b []byte) (int, error) { return w.WriteString(string(b)) }

func (w *historyWindow) WriteString(b string) (int, error) {
	n := len(b)
	skip := min(n, max(0, w.start-w.size))
	w.size += n
	b = b[skip:]
	if len(b) == 0 || w.full {
		return n, nil
	}
	if !utf8.RuneStart(b[0]) {
		return 0, fault.Errorf(diag.HistoryCursor)
	}
	// The projector emits bounded, decoded scalar pieces. Quote each once,
	// keeping only the encoded page and one reusable piece of scratch.
	quoted, err := jsontext.AppendQuote(w.scratch[:0], b)
	if err != nil {
		return 0, err
	}
	w.scratch = quoted
	if len(quoted)-2 > w.space {
		w.full = true
		end := jsonStringPrefix([]byte(b), w.space)
		if end == 0 {
			return n, nil
		}
		b = b[:end]
		quoted, err = jsontext.AppendQuote(quoted[:0], b)
		if err != nil {
			return 0, err
		}
	}
	w.data.Write(quoted[1 : len(quoted)-1])
	w.space -= len(quoted) - 2
	w.sent += len(b)
	return n, nil
}

func (w *historyWindow) finish(prefix string) (string, error) {
	if !w.text {
		if w.start != 0 || w.data.Len() <= len(fullPrefix) {
			return "", fault.Errorf(diag.HistoryCursor)
		}
		w.data.WriteByte('}')
		return w.data.String(), nil
	}
	if w.start != 0 && w.start >= w.size {
		return "", fault.Errorf(diag.HistoryCursor)
	}
	w.data.WriteString(pageCursor)
	if w.start+w.sent < w.size || w.position.Offset > 0 {
		if w.sent == 0 {
			return "", fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
		}
		w.next = prefix + strconv.Itoa(w.start+w.sent)
		w.data.WriteString(w.next)
	}
	w.data.WriteString(pageEnd)
	return w.data.String(), nil
}
