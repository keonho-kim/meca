// Purpose: Assemble the main agent's context from its request, constraints and observed facts.
// Pattern: Context preparation use case.
// Usage: The main loop supplies its direct tools and single conversation.
// Related: internal/agent/context/request.go, internal/agent/run/run.go.
package run

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/compact"
	contextbuild "github.com/keonho-kim/meca/internal/agent/context"
	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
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
		// Use the same capability snapshot for the model, TS7 and dispatch.
		var initial bool
		s.parentTools, initial = d.ParentTools(s.context.definitions)
		catalog := codemode.Catalog{Shared: s.channelRole(), Tools: s.parentTools, Assigning: initial}
		size := catalog.DefinitionBytes()
		if err := s.reserveCatalog(size); err != nil {
			return modelapi.Request{}, err
		}
		request.Tools[0] = catalog.SizedDefinition(size)
	}
	if !s.context.promptChecked {
		s.context.promptChecked = true
		if templates := s.runner.Prompts; templates != nil && prompt.Conflicts(templates.System, request.Tools[0].Description) {
			if err := s.emit(runrecord.Event{Kind: "progress", Text: diag.Text(diag.PromptContractMismatch)}); err != nil {
				return modelapi.Request{}, err
			}
		}
	}
	teamUpdates := s.runner.OnAnswer != nil
	observations := ""
	if s.runner.ContextObservations != nil {
		observations = s.runner.ContextObservations(s.context.messages)
	}
	if commands, ok := s.runner.Tools.(toolapi.CommandExecutor); ok && commands.HasCommands() {
		var ids []string
		for _, cmd := range commands.CommandActivity() {
			if !cmd.Service && toolapi.CommandActive(cmd.Status) {
				ids = append(ids, cmd.ID+" ("+cmd.Status+")")
			}
		}
		if len(ids) > 0 {
			teamUpdates = false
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
	stable := false
	if m := s.runner.Memory; m != nil {
		stable = m.CachedInput > 0 && m.CacheRate < m.InputRate && m.ContextWindow > 0 && m.ProjectedInput < int64(compact.Threshold(m.ContextWindow))
	}
	return contextbuild.Build(contextbuild.Input{PreservePrefix: stable, TeamUpdates: teamUpdates && stable,
		Request: request, ImageInput: s.runner.ImageInput,
		System: s.context.system, ProjectRoot: s.runner.ProjectRoot,
		Memory: s.context.memoryContext, Objective: s.checkpoint.Objective,
		Messages: s.context.messages, SkillReads: s.context.guidance.texts,
		SkillCatalog: s.context.skillCatalog,
		Observations: observations, ObservationContinuations: continuations,
		Redact: s.runner.Redact, RedactionVersion: s.runner.RedactionVersion,
		MaxBytes: s.limits.MaxContextBytes, Projection: &s.context.projection,
		RepresentToolResult: s.representToolResult(ctx),
	})
}
