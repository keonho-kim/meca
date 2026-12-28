// Purpose: Record execution transitions as small diagnostics without logging model or tool bodies.
// Pattern: Runtime observation adapter.
// Usage: The serial emit boundary calls logEvent only after successful event delivery.
// Related: internal/agent/run/emitter.go, internal/diagnostics/logger.go.
package run

import (
	"context"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/inference"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func logEvent(ctx context.Context, e runrecord.Event, session string) {
	event, registered := diagcatalog.RuntimeEvent(e.PublicKind())
	if !registered || !diagnostics.Enabled(ctx, event) {
		return
	}
	fields := []any{"component", "agent", "session_id", session, "run_id", e.RunID, "call_id", e.CallID, "error_code", e.ErrorCode}
	if e.Usage != nil {
		fields = append(fields, "output_tokens", e.Usage.Output, "cache_read", e.Usage.CacheRead, "cache_write", e.Usage.CacheWrite, "reasoning_tokens", e.Usage.Breakdown.Reasoning)
	}
	if g := e.Generation; g != nil {
		fields = append(fields, "generation", g.ID, "attempt", g.Attempt, "duration_ms", g.ElapsedMillis, "role", string(g.Role))
		if c := g.Context; c != nil {
			fields = append(fields, "input_tokens", c.Input, "input_source", c.Source, "output_budget", c.OutputBudget)
			if c.Window > 0 {
				fields = append(fields, "context_window", c.Window)
			}
			if c.OutputBudget > 0 {
				fields = append(fields, "output_limit_omitted", c.OutputLimitOmitted)
			}
			if g.Role == inference.Agent && c.CompactThreshold > 0 {
				fields = append(fields, "compact_threshold", c.CompactThreshold)
			}
		}
		if g.BeforeCompaction != nil {
			fields = append(fields, "before_compact_tokens", g.BeforeCompaction.Input, "before_compact_source", g.BeforeCompaction.Source)
		}
		if g.FirstOutputMillis != nil {
			fields = append(fields, "first_output_ms", *g.FirstOutputMillis)
		}
		if g.Speed != nil {
			fields = append(fields, "rate_source", g.Speed.Source, "timed_tokens", g.Speed.Output, "timed_ns", g.Speed.Duration.Nanoseconds())
		}
	}
	if e.Call != nil {
		fields = append(fields, "operation", e.Call.Name)
		fields = appendOutcome(fields, e)
	}
	if e.Skill != nil {
		fields = append(fields, "skill_id", e.Skill.ID, "skill", e.Skill.Name)
	}
	diagnostics.Log(ctx, event, fields...)
}

// Only fixed categories, counts and positions enter telemetry. Never log
// submitted code, arguments, output bodies or arbitrary exception names.
func appendOutcome(fields []any, e runrecord.Event) []any {
	switch e.Kind {
	case "tool_skipped":
		return append(fields, "outcome", "skipped")
	case "tool_interrupted":
		if diagcatalog.IsCoordination(e.ErrorCode) {
			return append(fields, "outcome", e.ErrorCode)
		}
		return append(fields, "outcome", "interrupted")
	case "command_finished", "tool_succeeded":
		if op := e.Operation; op != nil && op.Process != nil && op.Process.Status == "exited" && op.Process.ExitCode != 0 {
			return append(fields, "outcome", "process_nonzero", "exit_code", op.Process.ExitCode)
		}
	}
	if e.Kind == "tool_failed" && e.Call.Name == codemode.Name {
		var report struct {
			Problem   *codemode.Problem
			Completed int `json:"completed_calls"`
		}
		if json.Unmarshal(e.Output, &report) == nil && report.Problem != nil {
			p := report.Problem
			return append(fields, "outcome", p.Kind, "phase", p.Phase, "line", p.Line, "column", p.Column, "generated_line", p.GeneratedLine, "generated_column", p.GeneratedColumn, "completed_calls", report.Completed)
		}
	}
	if e.Kind == "tool_failed" {
		kind := e.ErrorCode
		if kind == "" {
			kind = "invalid_argument"
		}
		return append(fields, "outcome", kind)
	}
	if e.Kind != "tool_succeeded" {
		return fields
	}
	switch e.Call.Name {
	case "read_file", "list_directory", "set_work", "finish_work", "wait":
		var body struct {
			Status string
		}
		if json.Unmarshal(e.Output, &body) != nil {
			return fields
		}
		switch body.Status {
		case "failed":
			return append(fields, "outcome", "dependency_failed")
		case "conflict", "pending", "waiting", "missing", "binary", "changed", "not_file", "acquired", "ready":
			return append(fields, "outcome", body.Status)
		}
	}
	return fields
}

// traceSwarm joins coordination boundaries to the existing model and tool log.
// Only control metadata is permitted, never prompts, instructions or results.
func (s *execution) traceSwarm(ctx context.Context, phase string, fields ...any) {
	if s.runner.Board.Shared() && diagnostics.Enabled(ctx, diagcatalog.SwarmPhase) {
		diagnostics.Log(ctx, diagcatalog.SwarmPhase, append(fields, "phase", phase)...)
	}
}
