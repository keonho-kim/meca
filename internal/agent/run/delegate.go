// Purpose: Run a native Swarm decision and pair the reports with its native model call.
// Pattern: Serial execution sharing host-tool admission and recording.
// Usage: The decision loop dispatches a validated delegate call without a script.
// Related: internal/agent/run/batch_wave.go, internal/agent/run/action_result.go.
package run

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/redaction"
)

func (s *execution) delegate(ctx context.Context, calls []validatedCall) error {
	s.checkpoint.Iteration++
	ready, err := s.prepareWave(ctx, nil, calls, 1)
	if err != nil || len(ready) == 0 {
		return err
	}
	defer releaseReady(ready)
	if err := s.startExecutions(ctx, ready, s.emit); err != nil {
		return errors.Join(err, errRuntimeRecord, s.skipCalls(ctx, calls, skipForContext, err.Error()))
	}
	s.statistics.CountTools(0, 1)
	result, cause := executePrepared(ctx, ready[0])
	_, err = s.recordExecution(ctx, calls[0], ready[0], result, cause, s.emit)
	return fatalBatchError(ctx, err)
}

func (s *execution) saveReport(ctx context.Context, call tool.Call, outcome tool.Result, events []record.Event) error {
	body := outcome.Content
	if outcome.Failure != nil && len(body) == 0 {
		body, _ = json.Marshal(map[string]string{"error": outcome.Failure.Error()})
	}
	body, err := redaction.RedactJSON(body, s.runner.Redact)
	if err != nil {
		return err
	}
	return s.save(ctx, model.Message{Role: "tool", ToolName: call.Name, ToolCallID: call.ID, Content: string(body)}, events...)
}

func (s *execution) awaitChildren(ctx context.Context) error {
	body, err := s.runner.Delegation.Await(ctx)
	if err != nil {
		return err
	}
	// The context projection treats system observations as untrusted evidence.
	return s.save(ctx, model.Message{Role: "system", ToolName: "wait", Content: body})
}
