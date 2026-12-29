// Purpose: Assemble the main agent's context from its request, constraints and observed facts.
// Pattern: Context preparation use case.
// Usage: The main loop supplies its direct tools and single conversation.
// Related: internal/agent/context/request.go, internal/agent/run/run.go.
package run

import (
	"context"
	"unicode/utf8"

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
	if err := s.reserveContext(s.context.historyBytes); err != nil {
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
		s.context.definitions = d.Definitions()
		catalog := codemode.Catalog{Shared: s.channelRole(), Tools: s.context.definitions}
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
	var peer string
	if teamUpdates && s.runner.Board != nil {
		peer = s.runner.Board.Name
	}
	var observations modelapi.WorkView
	if s.runner.ContextObservations != nil {
		observations = s.runner.ContextObservations(s.context.messages)
	}
	continuations, err := s.observationContinuations(ctx)
	if err != nil {
		return modelapi.Request{}, err
	}
	status := s.commandStatus()
	if err := s.reserveContext(s.context.historyBytes + int64(len(observations.Text)+len(continuations)+len(status))); err != nil {
		return modelapi.Request{}, err
	}
	price := s.runner.Pricing
	stable := price.Input > 0 && price.Cached < price.Input
	root := s.runner.ProjectRoot
	if s.runner.Delegation != nil {
		root = ""
	} else if root != "" && s.runner.Delegated {
		// Each worker already resolves tools against its own root. Keep the
		// physical path available to scripts via process.cwd(), not in handoffs.
		root = "."
	}
	request.AutoOutput = s.output
	var historyBytes int
	if memory := s.runner.Memory; memory != nil && memory.ContextWindow > 0 {
		output, err := request.OutputBudget(memory.ContextWindow, 0, 0)
		if err != nil {
			return modelapi.Request{}, err
		}
		historyBytes = max(1, memory.Occupancy.TextBytes(memory.ContextWindow-output)-int(s.context.catalogBytes))
	}
	return contextbuild.BuildJournal(contextbuild.Input{HistoryBytes: historyBytes, PreservePrefix: stable, Pricing: price, TeamUpdates: teamUpdates, Peer: peer,
		Request: request, ImageInput: s.runner.ImageInput,
		System: s.context.system, ProjectRoot: root,
		Memory: s.context.memoryContext, Objective: s.checkpoint.Objective,
		Messages: s.context.messages, SkillReads: s.context.guidance.texts,
		SkillCatalog: s.context.skillCatalog,
		Observations: observations, ObservationContinuations: continuations, CommandStatus: status,
		Redact: s.runner.Redact, RedactionVersion: s.runner.RedactionVersion,
		MaxBytes: s.limits.MaxContextBytes, Projection: &s.context.projection,
		RepresentToolResult: s.representToolResult(ctx),
	})
}
