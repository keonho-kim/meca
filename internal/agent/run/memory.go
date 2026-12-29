// Purpose: Compact conversation memory at a decision boundary and reload the committed context.
// Pattern: Compaction integration use case.
// Usage: Called by the execution loop; compaction uses the same request context.
// Related: internal/agent/compact/controller.go, internal/agent/run/generate.go, internal/agent/run/context.go.
package run

import (
	"context"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/processmemory"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *execution) compactMemory(ctx context.Context, budget modelapi.InputBudget, capacity *modelapi.ContextLimitError, discard func()) (resultErr error) {
	memory := s.runner.Memory
	if memory == nil {
		if capacity != nil {
			return faults.Errorf(diagcatalog.RunContextLimitReachedWithoutAnAvailableCompaction)
		}
		return nil
	}
	compressing := false
	var before modelapi.ContextMeasurement
	defer func() {
		if compressing {
			resultErr = errors.Join(resultErr, s.emit(runrecord.Event{Kind: "compaction_finished"}))
		}
	}()
	memory.ActiveRequest = s.checkpoint.Objective
	memory.ProjectedSpan = func(count int) (int64, bool) {
		if s.context.insertedPin {
			count++
		}
		return s.context.projection.PrefixBytes(count, memory.ActiveRequest)
	}
	memory.ProjectedTail = s.context.projection.TailBytes
	defer func() { memory.ProjectedSpan, memory.ProjectedTail = nil, nil }()
	started := func(input modelapi.ContextMeasurement) error {
		before = input
		if discard != nil {
			discard()
		}
		if err := s.emit(runrecord.Event{Kind: "compaction_started"}); err != nil {
			return err
		}
		compressing = true
		return nil
	}
	var changed bool
	var err error
	if capacity != nil {
		changed, err = memory.Compact(ctx, *capacity, started, s.generateCompaction)
	} else {
		changed, err = memory.Refresh(ctx, budget, started, s.generateCompaction)
	}
	if err != nil {
		return err
	}
	if !changed {
		if capacity != nil {
			return faults.Errorf(diagcatalog.RunContextLimitReachedButNoOlderHistory)
		}
		return nil
	}
	var through int64
	s.context.memoryContext, through = memory.Context()
	if err := s.loadContext(ctx, through); err != nil {
		return err
	}
	s.context.historyLoaded = true
	// Restore after a committed compaction. A pressure retry can drop
	// the preview again without a discovery loop.
	if s.context.skillCatalog == "" && s.runner.DiscoverSkills != nil {
		s.context.skillCatalog = s.runner.DiscoverSkills(ctx)
	}
	s.beforeCompaction = &before
	event := runrecord.Event{Kind: "compaction", Text: "Compacted conversation memory; original records retained"}
	if err := s.record(ctx, event); err != nil {
		return err
	}
	return s.emit(event)
}

func (s *execution) generateCompaction(ctx context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	request.Thinking = s.runner.Thinking
	request.ReasoningEffort = s.runner.ReasoningEffort
	parameters, err := inference.Resolve(s.runner.Inference, inference.Compaction)
	if err != nil {
		return err
	}
	request = parameters.ApplyThinking(request, s.runner.ThinkingSupported)
	request.IdleTimeout = s.modelIdleTimeout()
	if err = s.acquireModel(ctx); err != nil {
		return err
	}
	defer s.releaseModel()
	prepared := decisionRequest{request: request, wire: processmemory.NewContextLease()}
	defer prepared.close()
	if err = prepared.wire.Resize(contextMessageBytes(request.Messages)); err != nil {
		return err
	}
	started := time.Now()
	err = s.prepareWire(ctx, &prepared)
	s.statistics.AddTiming(0, time.Since(started))
	if err != nil {
		return err
	}
	b := prepared.prepared.Budget
	if b.InputTokens > 0 && b.Window > 0 && request.MaxOutput > b.Window-b.InputTokens {
		return &modelapi.ContextLimitError{Input: b.InputTokens, Capacity: b.Window, RequestedOutput: request.MaxOutput, Tokenized: true}
	}
	return s.generate(ctx, request, inference.Compaction, prepared.prepared.Send, emit)
}
