// Purpose: Admit model generation and retries, releasing the permit before each journal commit.
// Pattern: Model I/O boundary.
// Usage: Agent and compaction share execution.generate accounting.
// Related: internal/agent/run/generate.go, internal/agent/run/model_attempt.go, internal/agent/usage/request.go, internal/storage/sqlite/usage.go.
package run

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/presentation"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/admission"
)

func (s *execution) generate(ctx context.Context, d *decisionRequest, role inference.Role, consume func(modelapi.Event) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.acquireModel(ctx); err != nil {
		return err
	}
	defer s.releaseModel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.order == nil {
		_, s.order = presentation.Scope(ctx)
	}
	request, send := d.request, d.prepared.Send
	if send == nil {
		request.IdleTimeout = s.modelIdleTimeout()
		send = func(ctx context.Context, emit func(modelapi.Event) error) error {
			return s.runner.Generator.Generate(ctx, request, emit)
		}
	}
	started := time.Now()
	generation := runrecord.Generation{ID: "generation_" + rand.Text(), Role: role, Attempt: 1}
	// Open one presentation block per model decision. Usage still records
	// each attempt, including retries and compaction, under its own identity.
	if role == inference.Agent && s.presentation == "" {
		s.presentation = s.order.Next()
		copy := generation
		if err := s.emit(runrecord.Event{Kind: "generation_started", Generation: &copy}); err != nil {
			return err
		}
		if err := s.emit(runrecord.Event{Kind: "stream"}); err != nil {
			return err
		}
	}
	var current modelAttempt
	if err := current.begin(s, role, started); err != nil {
		return err
	}
	defer func() {
		if current.counter != nil {
			current.counter.Finish(current.measured)
		}
	}()
	if role == inference.Agent {
		generation.BeforeCompaction = s.beforeCompaction
		s.beforeCompaction = nil
	}
	sendCtx := ctx
	if s.releaseSlot != nil {
		sendCtx = admission.WithModel(ctx, s.releaseModel, s.acquireModel)
	}
	err := s.observeModelIO(sendCtx, &d.input, send, func(event modelapi.Event) error {
		// Request sizing survives a retry with no new wire measurement.
		if event.InputBytes > 0 {
			current.inputBytes = event.InputBytes
		}
		if event.InputBudget != nil {
			current.budget = *event.InputBudget
		}
		if retry := event.Retry; retry != nil {
			reason := s.runner.Redact(retry.Reason)
			if current.completed {
				return faults.Errorf(diagcatalog.RunProviderRetryAfterCompletion, reason)
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			s.releaseModel()
			if err := current.commit(ctx, s, request, generation); err != nil {
				return err
			}
			message := fmt.Sprintf("Provider retry %d/%d: %s", retry.Attempt, retry.MaxAttempts, reason)
			if err := s.emit(runrecord.Event{Kind: "retry", Text: message, ErrorCode: diagcatalog.Text(diagcatalog.RunProviderRetry)}); err != nil {
				return err
			}
			if err := s.acquireModel(ctx); err != nil {
				return err
			}
			generation.Attempt++
			if err := current.begin(s, role, time.Now()); err != nil {
				return err
			}
		} else {
			if event.Done {
				// Stop the interval before provider cleanup, even if delivery fails.
				defer func() { current.counter.Finish(current.measured) }()
			}
			if err := current.observe(ctx, s, generation.Attempt, event); err != nil {
				return err
			}
		}
		return consume(event)
	})
	s.releaseModel()
	return errors.Join(err, current.commit(ctx, s, request, generation))
}
