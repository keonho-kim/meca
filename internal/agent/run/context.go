// Purpose: Assemble the main agent's context from its request, constraints and observed facts.
// Pattern: Context preparation use case.
// Usage: The main loop supplies its direct tools and single conversation.
// Related: internal/agent/context/request.go, internal/agent/run/run.go.
package run

import (
	"context"
	"strings"
	"unicode/utf8"

	contextbuild "github.com/keonho-kim/meca/internal/agent/context"
	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func excerpt(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "\n[excerpt; full record retained]"
}
func (s *execution) request(ctx context.Context) (modelapi.Request, error) {
	retained := s.context.historyBytes
	if err := s.reserveContext(retained); err != nil {
		return modelapi.Request{}, err
	}
	parameters, err := inference.Resolve(s.runner.Inference, inference.Agent)
	if err != nil {
		return modelapi.Request{}, err
	}
	request := parameters.Apply(modelapi.Request{ModelID: s.runner.Model, Thinking: s.runner.Thinking, ReasoningEffort: s.runner.ReasoningEffort, Tools: []toolapi.Definition{s.context.codeDefinition}})
	request = parameters.ApplyThinking(request, s.runner.ThinkingSupported)
	if d := s.runner.Delegation; d != nil {
		request.Tools = d.Definitions()
		if d.CanInvestigate() {
			request.Tools = append(request.Tools, s.context.codeDefinition)
		} else if d.Submitted() && s.runner.Board.Shared() {
			catalog := codemode.Catalog{Shared: true}
			request.Tools = append(request.Tools, catalog.SizedDefinition(catalog.DefinitionBytes()))
		}
	}
	observations := ""
	if s.runner.ContextObservations != nil {
		observations = s.runner.ContextObservations(s.context.messages)
	}
	if commands, ok := s.runner.Tools.(toolapi.CommandExecutor); ok && commands.HasCommands() {
		var ids []string
		for _, cmd := range commands.CommandActivity() {
			if toolapi.CommandActive(cmd.Status) {
				ids = append(ids, cmd.ID+" ("+cmd.Status+")")
			}
		}
		if len(ids) > 0 {
			active := strings.Join(ids, ", ")
			if s.commandReview != "" {
				observations += "\n" + diag.Text(diag.CommandReview, active, toolapi.CommandManagementHint)
			} else {
				observations += "\nOutstanding commands: " + active + ". Settle by ID before answering."
			}
		}
	}
	continuations, err := s.observationContinuations(ctx)
	if err != nil {
		return modelapi.Request{}, err
	}
	if err := s.reserveContext(retained + int64(len(observations)+len(continuations))); err != nil {
		return modelapi.Request{}, err
	}
	return contextbuild.Build(contextbuild.Input{
		Request: request, ImageInput: s.runner.ImageInput,
		System: s.context.system, ProjectRoot: s.runner.ProjectRoot,
		Memory: s.context.memoryContext, Objective: s.checkpoint.Objective,
		Messages: s.context.messages, SkillReads: s.context.guidance.messages,
		SkillCatalog: s.context.skillCatalog,
		Observations: observations, ObservationContinuations: continuations,
		Redact: s.runner.Redact, RedactionVersion: s.runner.RedactionVersion,
		MaxBytes: s.limits.MaxContextBytes, Projection: &s.context.projection,
		RepresentToolResult: s.representToolResult(ctx),
	})
}
