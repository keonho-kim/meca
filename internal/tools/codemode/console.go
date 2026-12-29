// Purpose: Bound console output and preserve a usable preview on overflow.
// Pattern: Script-owned collector shared by console and process streams.
// Usage: The workerd bridge supplies bounded windows; Run encodes the result once.
// Related: internal/tools/codemode/host.go, internal/agent/run/code_projection.go.
package codemode

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/rtk"
)

const maxConsoleBytes = MaxResultBytes

// StdoutSegment identifies a complete argument in the bounded stdout stream.
type StdoutSegment struct{ Start, End int }

type output struct {
	segments       []StdoutSegment
	redact         func(string) string
	stdout, stderr strings.Builder
	truncated      bool
}

func (o *output) write(args []any) (any, error) {
	if len(args) != 2 && len(args) != 3 {
		return nil, fault.New(diag.InvalidArgument, diag.CodeInvalidBridge)
	}
	if o.truncated {
		return false, nil
	}
	message, ok := args[1].(string)
	if !ok {
		return nil, fault.New(diag.InvalidArgument, diag.CodeInvalidBridge)
	}
	free := maxConsoleBytes - o.stdout.Len() - o.stderr.Len()
	if len(args) == 3 || len(message) > free {
		o.truncated = true
		tail := message
		if len(args) == 3 {
			tail, ok = args[2].(string)
			if !ok {
				return nil, fault.New(diag.InvalidArgument, diag.CodeInvalidBridge)
			}
		}
		// Mask while the caller's windows still contain the surrounding text.
		if o.redact != nil {
			message, tail = o.redact(message), o.redact(tail)
		}
		message = PreviewEdges(message, tail, min(maxConsoleBytes/8, (free-len(omission))/2))
	}
	if args[0] == true {
		o.stderr.WriteString(message)
	} else {
		start := o.stdout.Len()
		o.stdout.WriteString(message)
		if !o.truncated && len(message) >= rtk.MinBytes {
			o.segments = append(o.segments, StdoutSegment{start, o.stdout.Len()})
		}
	}
	return !o.truncated, nil
}

func (o *output) encode(remaining int) json.RawMessage {
	if o.stdout.Len()+o.stderr.Len() == 0 && !o.truncated {
		return nil
	}
	value, _ := json.Marshal(struct {
		Stdout    string `json:"stdout,omitempty"`
		Stderr    string `json:"stderr,omitempty"`
		Truncated bool   `json:"truncated,omitempty"`
	}{o.stdout.String(), o.stderr.String(), o.truncated})
	if len(value) > remaining {
		return json.RawMessage(`{"truncated":true}`)
	}
	return value
}

const omission = "\n…\n"

// PreviewEdges selects at most edge bytes per side without splitting UTF-8.
func PreviewEdges[T ~[]byte | ~string](head, tail T, edge int) string {
	if edge <= 0 {
		return ""
	}
	left, right := min(len(head), edge), max(0, len(tail)-edge)
	for left > 0 && left < len(head) && !utf8.RuneStart(head[left]) {
		left--
	}
	for right < len(tail) && !utf8.RuneStart(tail[right]) {
		right++
	}
	return string(head[:left]) + omission + string(tail[right:])
}
