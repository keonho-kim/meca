// Purpose: Own the measurements and one durable settlement of a provider attempt.
// Pattern: Attempt lifecycle shared by generation and compaction.
// Usage: generate starts the next attempt only after committing the previous one.
// Related: internal/agent/run/usage.go, internal/agent/run/attempt_metrics.go, internal/agent/run/request_usage.go.
package run

import (
	"context"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/agent/inference"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/diagnostics"
)

type modelAttempt struct {
	counter                            *usage.Attempt
	tokens                             *model.TokenUsage
	metrics                            attemptMetrics
	budget                             model.InputBudget
	inputBytes, outputBytes            int64
	measured                           time.Duration
	lastUpdate                         time.Time
	received, completed, preparingTool bool
}

func (a *modelAttempt) begin(s *execution, role inference.Role, started time.Time) error {
	s.checkpoint.ModelCalls++
	activity := record.ModelActivity{Started: started, Role: role}
	*a = modelAttempt{counter: s.statistics.Begin(), metrics: attemptMetrics{activity: activity}, inputBytes: a.inputBytes, budget: a.budget}
	if err := s.emit(record.Event{Kind: "model_activity", Activity: &activity}); err != nil {
		a.counter.Finish(0)
		a.counter = nil
		return err
	}
	return nil
}

func (a *modelAttempt) observe(ctx context.Context, s *execution, number int, event model.Event) error {
	if event.Usage != nil {
		if err := event.Usage.Check(); err != nil {
			return err
		}
	}
	m := &a.metrics
	if event.ToolBytes > 0 && m.activity.Role == inference.Agent && !a.preparingTool {
		a.preparingTool = true
		if err := s.emit(record.Event{Kind: "tool_input_started"}); err != nil {
			return err
		}
	}
	var now time.Time
	n := event.ToolBytes + len(event.Delta) + len(event.Thinking)
	live := (s.runner.Delegated || s.runner.Delegation != nil) && n > 0
	if m.activity.FirstOutput.IsZero() || event.Usage != nil || live {
		now = time.Now()
		if live {
			m.activity.ReceivedBytes += int64(n)
		}
		first := m.observe(event, now)
		if first {
			diagnostics.Phase(ctx, "first_output", m.activity.Started)
		}
		if first || live && now.Sub(a.lastUpdate) >= time.Second {
			a.lastUpdate = now
			a.counter.Observe(nil, m.activity)
			activity := m.activity
			if err := s.emit(record.Event{Kind: "model_activity", Activity: &activity}); err != nil {
				return err
			}
		}
	}
	if event.ReplaceOutput {
		a.outputBytes = 0
	}
	a.received = a.received || event.HasOutput()
	a.completed = a.completed || event.Done
	a.outputBytes += int64(len(event.Delta) + len(event.Thinking))
	for _, call := range event.Calls {
		a.outputBytes += int64(len(call.ID) + len(call.Name) + len(call.Arguments))
	}
	if event.Usage == nil {
		return nil
	}

	owner := usage.Classification{Role: m.activity.Role, Number: number, Child: s.runner.Delegated}
	if board := s.runner.Board; board != nil {
		owner.Space = board.Space
	}
	snapshot := owner.Attribute(event.Usage, s.runner.Pricing)
	if a.tokens != nil && a.tokens.Equal(snapshot) {
		return nil
	}
	// Cost-only updates do not extend the observed output interval.
	if a.tokens == nil || a.tokens.Output != snapshot.Output {
		a.measured = now.Sub(m.activity.Started)
	}
	a.tokens = &snapshot
	a.counter.Observe(a.tokens, m.activity)
	activity := m.activity
	return s.emit(record.Event{Activity: &activity, Kind: "usage_progress", Usage: a.tokens, MeasuredDuration: a.measured})
}

func (a *modelAttempt) commit(ctx context.Context, s *execution, request model.Request, generation record.Generation) error {
	if a.counter == nil {
		return nil
	}
	a.counter.Finish(a.measured)
	a.counter = nil
	activity := a.metrics.activity
	activity.Finished = true
	generation.ElapsedMillis = time.Since(activity.Started).Milliseconds()
	generation.MeasuredMillis = a.measured.Milliseconds()
	if !activity.FirstOutput.IsZero() {
		generation.FirstOutputMillis = new(activity.FirstOutput.Sub(activity.Started).Milliseconds())
	}
	if activity.Speed.Source != "" {
		generation.Speed = new(activity.Speed)
	}
	agent := generation.Role == inference.Agent
	if agent {
		model.ObserveCache(ctx, a.tokens)
		if a.completed {
			s.context.projection.ObserveCache(a.tokens)
		}
		if s.runner.Memory != nil && a.budget.Window == 0 {
			a.budget.Window = s.runner.Memory.ContextWindow
		}
	}
	generation.Context = measuredContext(request, a.budget, a.inputBytes, a.tokens)
	if agent && a.completed {
		s.statistics.ObserveContext(*generation.Context)
	}

	// Preserve the final observation even if the caller has just cancelled.
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	final := record.Event{Kind: "generation_finished", Generation: &generation, RunID: s.checkpoint.ID, OccurredAt: time.Now().UTC().Format(time.RFC3339Nano)}
	if a.tokens != nil {
		final.Kind = "usage"
		final.Usage = a.tokens
	}
	err := s.runner.Journal.RecordEvent(flush, s.runner.Session, final)
	if err == nil {
		final.Activity = &activity
		final.MeasuredDuration = a.measured
		err = s.emit(final)
	} else {
		err = errors.Join(errRuntimeRecord, err)
	}
	if agent && (a.tokens != nil || a.received) {
		err = errors.Join(err, s.countRequest(flush, request, a.tokens, a.budget.InputTokens, a.inputBytes, a.outputBytes))
	}
	return err
}
