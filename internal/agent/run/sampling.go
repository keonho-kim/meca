// Purpose: Charge delegated generation to the owning execution without giving it tools or history.
// Pattern: Serial dispatcher action.
// Usage: Code dispatch handles requests from an active MCP operation.
// Related: internal/agent/model/sampling.go, internal/agent/run/usage.go.
package run

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/inference"
	"github.com/keonho-kim/meca/internal/agent/model"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *execution) sample(job model.Sample) {
	ctx, req := job.Context, job.Request
	if err := ctx.Err(); err != nil {
		job.Reply <- model.SampleResult{Err: err}
		return
	}
	req.ModelID = s.runner.Model
	if settings := s.runner.Inference; settings != nil && settings.Agent.MaxOutputTokens > 0 {
		req.MaxOutput = min(req.MaxOutput, settings.Agent.MaxOutputTokens)
	}
	var text strings.Builder
	err := s.generate(ctx, &decisionRequest{request: req}, inference.Agent, func(e model.Event) error {
		if e.Retry != nil || e.ReplaceOutput {
			text.Reset()
		}
		if len(e.Calls) != 0 || text.Len()+len(e.Delta) > 256<<10 {
			return fault.New(diag.ResourceExhausted, diag.MCPBudget)
		}
		text.WriteString(e.Delta)
		return nil
	})
	job.Reply <- model.SampleResult{Model: req.ModelID, Text: s.runner.Redact(text.String()), Err: err}
}
