// Purpose: Recover one confirmed, unexecuted raw TypeScript response at an exact seam.
// Pattern: Request-local continuation. Never infer edits from partial JSON or transport errors.
// Usage: Recovery requests the missing suffix. The normal checker and TS7 still gate execution.
// Related: internal/agent/run/text_continuation.go, internal/provider/protocol/responses/complete.go.
package run

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) resumeCode(limit *model.OutputLimitError, cause error) *textContinuation {
	prefix := limit.UnfinishedCode
	if prefix == "" || len(prefix) >= codemode.MaxCodeBytes || !utf8.ValidString(prefix) || s.runner.Redact(prefix) != prefix {
		return nil
	}
	// Require a unique complete line plus the unfinished tail. If no such
	// boundary exists, nothing can be joined without guessing.
	last := strings.LastIndexByte(prefix, '\n')
	if last < 1 {
		return nil
	}
	start := strings.LastIndexByte(prefix[:last], '\n') + 1
	if start == 0 || strings.TrimSpace(prefix[start:last]) == "" || strings.Index(prefix, prefix[start:]) != start {
		return nil
	}
	return &textContinuation{text: prefix, anchor: prefix[start:], revision: s.instructionRevision, cause: cause}
}

func (s *execution) joinCode(c *textContinuation, calls []tool.Call, offered []tool.Definition) error {
	if len(calls) != 1 || calls[0].Name != codemode.Name || s.instructionRevision != c.revision || s.runner.Redact(c.text) != c.text {
		return c.cause
	}
	if err := calls[0].Check(); err != nil {
		return err
	}
	def := toolDefinition(offered, codemode.Name)
	if def == nil {
		return c.cause
	}
	fields, err := tool.ValidateArguments(*def, calls[0].Arguments)
	if err != nil {
		return err
	}
	code, ok := fields["code"].(string)
	if !ok {
		return c.cause
	}
	tail, ok := strings.CutPrefix(code, c.anchor)
	if !ok || tail == "" || strings.HasPrefix(tail, c.anchor) || len(c.text)+len(tail) > codemode.MaxCodeBytes {
		return c.cause
	}
	arg := struct {
		Code string `json:"code"`
	}{c.text + tail}
	if s.runner.Redact(arg.Code) != arg.Code {
		return c.cause
	}
	body, err := json.Marshal(arg)
	if err != nil {
		return err
	}
	calls[0].Arguments = body
	return s.checkReply("", nil, calls)
}
