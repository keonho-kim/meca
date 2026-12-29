// Purpose: Bound each restored window separately from the script's final result.
// Pattern: Single-pass UTF-8 window, with a separate path for complete JSON.
// Usage: Only publish results after the journal and mask revision checks.
// Related: internal/agent/run/code_history.go, internal/storage/content/evidence.go.
package run

import (
	"bytes"
	"encoding/json/jsontext"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

const (
	pagePrefix = `{"status":"ok","value":{"text":"`
	pageCursor = `","nextCursor":"`
	pageEnd    = `"}}`
	// Keep scratch space and escaped text bounded while restoring large originals.
	maxTextPage = codemode.MaxResultBytes / 2
)

type historyWindow struct {
	name              string
	position          tool.HistoryPosition
	redact            func(string) string
	next              string
	capacity          int
	start, size, sent int
	budget, space     int
	data              bytes.Buffer
	scratch           []byte
	text, full        bool
}

func (w *historyWindow) Position() *tool.HistoryPosition { return &w.position }
func (w *historyWindow) ResumeText()                     { w.size = w.start }
func (w *historyWindow) Ready() bool                     { return !w.full && w.sent > 0 && w.space < max(1, w.capacity/8) }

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
	if w.start > 0 || len(b) > w.budget {
		return io.ErrShortBuffer
	}
	visible, err := codemode.SavedOutput(name, b)
	if err != nil {
		return err
	}
	data, err := redaction.RedactJSON(visible, w.redact)
	if err != nil {
		return err
	}
	if len(data) > w.budget {
		return io.ErrShortBuffer
	}
	w.name = name
	w.data = *bytes.NewBuffer(data)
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

func (w *historyWindow) finish(prefix string) ([]byte, error) {
	if !w.text {
		if w.start != 0 || w.data.Len() == 0 {
			return nil, fault.Errorf(diag.HistoryCursor)
		}
		return w.data.Bytes(), nil
	}
	if w.start != 0 && w.start >= w.size {
		return nil, fault.Errorf(diag.HistoryCursor)
	}
	w.data.WriteString(pageCursor)
	if w.start+w.sent < w.size || w.position.Offset > 0 {
		if w.sent == 0 {
			return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "history")
		}
		w.next = prefix + strconv.Itoa(w.start+w.sent)
		w.data.WriteString(w.next)
	}
	w.data.WriteString(pageEnd)
	return w.data.Bytes(), nil
}
