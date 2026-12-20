// Purpose: Prepare command originals and preserve a failed capture as a durable observation.
// Pattern: Journal capability adapter and failure projection.
// Usage: Immediate and background command completion paths record this result before acknowledgement.
// Related: internal/agent/run/commands.go, internal/agent/run/execution_result.go, internal/storage/sqlite/capture.go.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *execution) failedCommandCapture(result tool.Result, id string, cause error) (tool.Result, error) {
	result.Failed = true
	result.Capture = nil
	result.Failure = &fault.Failure{Code: diag.PersistenceFailed, Detail: diag.Text(diag.CommandCaptureFailed, id, s.runner.Redact(cause.Error())), Next: diag.Text(diag.CommandCaptureUnavailable), Cause: cause}
	result.Summary = result.Failure.Detail
	if result.Process != nil {
		process := *result.Process
		process.Truncated, process.Diagnostic = true, result.Failure.Detail
		result.Process = &process
	}
	// Keep the existing excerpt and observed fields inside an explicit failure
	// envelope; a missing original must never look like successful empty output.
	body, err := json.Marshal(struct {
		Failure *fault.Failure
		Output  json.RawMessage
	}{result.Failure, result.Content})
	if err != nil {
		return result, err
	}
	result.Content = body
	return result, nil
}

// A journal with a block encoder can consume the original without materializing it.
func (s *execution) captureCommand(ctx context.Context, commands tool.CommandExecutor, id string, event *record.Event) error {
	write := func(dst io.Writer) error { return commands.CommandCapture(ctx, id, dst) }
	if journal, ok := s.runner.Journal.(interface {
		PrepareCapture(context.Context, func(io.Writer) error) (io.Closer, error)
	}); ok {
		attachment, err := journal.PrepareCapture(ctx, write)
		if err == nil {
			event.PreparedCapture = attachment
		}
		return err
	}
	var b bytes.Buffer
	if err := write(&b); err != nil {
		return err
	}
	event.Capture = b.Bytes()
	return nil
}
