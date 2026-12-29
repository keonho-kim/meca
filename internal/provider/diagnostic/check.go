// Purpose: Verify the selected provider, thinking setting and supported effort.
// Pattern: Explicit diagnostic request sequence.
// Usage: Terminal and headless diagnostics issue model probes without local tools.
// Related: internal/provider/diagnostic/chat.go, internal/provider/connection/reasoning_options.go.
package diagnostic

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
)

func Check(ctx context.Context, client modelapi.Generator, selected modelconn.Selection, settings *inference.Settings) (modelconn.Capabilities, error) {
	model, supported := selected.Model, selected.ThinkingSupported
	nativeOn := selected.Details != nil && selected.Details.Reasoning != nil && selected.Details.Reasoning.Enabled()
	caps := modelconn.Capabilities{}
	var thinking *bool
	parameters, err := inference.Resolve(settings, inference.Diagnostic)
	if err != nil {
		return caps, err
	}
	if supported {
		off := false
		thinking = &off
	}
	caps, err = checkChat(ctx, client, parameters, model, thinking)
	if err != nil {
		return caps, err
	}
	if supported || nativeOn {
		caps.Reasoning, err = probeThinking(ctx, client, model, "", true, settings)
		if err != nil {
			return caps, faults.Errorf(diagcatalog.DiagnosticThinkingONDiagnosticFailed, err)
		}
	}
	if supported && !caps.Reasoning {
		return caps, faults.Errorf(diagcatalog.DiagnosticThinkingONDiagnosticDidNotProduceSeparate)
	}
	if supported && caps.Reasoning {
		reasoning, err := probeThinking(ctx, client, model, "", false, settings)
		if err != nil {
			return caps, faults.Errorf(diagcatalog.DiagnosticThinkingOFFDiagnosticFailed, err)
		}
		if reasoning {
			return caps, faults.Errorf(diagcatalog.DiagnosticServerEmittedReasoningWithThinkingOFFOn)
		}
	}
	caps.Thinking = supported && caps.Reasoning
	return caps, nil
}

func probeThinking(ctx context.Context, c modelapi.Generator, model, effort string, on bool, settings *inference.Settings) (bool, error) {
	parameters, err := inference.Resolve(settings, inference.Diagnostic)
	if err != nil {
		return false, err
	}
	reasoning, answer, done := false, false, false
	probe := parameters.Apply(modelapi.Request{
		ModelID: model, Thinking: &on, ReasoningEffort: effort,
		Messages: []modelapi.Message{{Role: "user", Content: "Think briefly through 17 times 23, then answer with only the result."}},
	})
	err = c.Generate(ctx, probe, func(event modelapi.Event) error {
		if event.Retry != nil {
			reasoning, answer, done = false, false, false
			return ctx.Err()
		}
		if event.ReplaceOutput {
			reasoning, answer = false, false
		}
		reasoning = reasoning || event.Thinking != ""
		answer = answer || event.Delta != ""
		done = done || event.Done
		return ctx.Err()
	})
	if err == nil && (!answer || !done) {
		err = faults.Errorf(diagcatalog.DiagnosticThinkingDiagnosticDidNotProduceAComplete)
	}
	return reasoning, err
}

func Effort(ctx context.Context, c modelapi.Generator, model, effort string, settings *inference.Settings) error {
	if effort == "" {
		return ctx.Err()
	}
	supported, err := probeThinking(ctx, c, model, effort, true, settings)
	if err != nil {
		return err
	}
	if !supported {
		return faults.Errorf(diagcatalog.DiagnosticThinkingEffortDiagnosticDidNotProduceA)
	}
	return nil
}
