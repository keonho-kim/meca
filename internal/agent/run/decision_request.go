// Purpose: Prepare the next agent request against the admitted conversation and provider limits.
// Pattern: Execution-owned preparation boundary.
// Usage: The decision loop discards stale or compacted preparations before starting generation.
// Related: internal/agent/run/loop.go, internal/agent/run/context.go, internal/provider/httpclient/run_generator.go.
package run

import (
	"context"
	"time"

	contextbuild "github.com/keonho-kim/meca/internal/agent/context"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/processmemory"
)

type requestPreparer interface {
	Prepare(context.Context, modelapi.Request) (modelapi.PreparedGeneration, error)
}

type decisionRequest struct {
	input                                decisionInput
	owner                                *contextbuild.Projection
	wire                                 *processmemory.ContextLease
	request                              modelapi.Request
	prepared                             modelapi.PreparedGeneration
	commandRevision, instructionRevision uint64
	supplied                             int
}

func (s *execution) prepareAgentRequest(ctx context.Context, tail *textContinuation, d *decisionRequest) error {
	s.previewCompletions(ctx)
	if err := s.restoreHistory(ctx); err != nil {
		return err
	}
	d.input.ready = s.runner.SteeringReady
	if s.runner.BeforeDecision != nil {
		var current bool
		d.input.ready, current = s.runner.BeforeDecision()
		if !current {
			d.input.interrupted = true
			return nil
		}
	}
	return s.prepareProjection(ctx, tail, d)
}

func (s *execution) prepareProjection(ctx context.Context, tail *textContinuation, d *decisionRequest) error {
	started := time.Now()
	request, err := s.request(ctx)
	if diagnostics.Enabled(ctx, diagcatalog.RuntimePhase) {
		diagnostics.Log(ctx, diagcatalog.RuntimePhase, "phase", "project_context", "duration_ms", time.Since(started).Milliseconds(), "count", s.context.projection.UnchangedMessages, "bytes", s.context.historyBytes)
	}
	if err != nil {
		return err
	}
	if tail != nil {
		if err := tail.prepare(s, &request); err != nil {
			return err
		}
	}
	request.IdleTimeout = s.modelIdleTimeout()
	if tail != nil && tail.priorInput > 0 {
		request.EstimatedInput = tail.priorInput + 256
	}
	*d = decisionRequest{
		input: d.input, owner: &s.context.projection, request: request, supplied: len(s.context.messages),
		commandRevision: s.commandRevision, instructionRevision: s.instructionRevision,
	}
	d.wire = processmemory.NewContextLease()
	size := contextMessageBytes(request.Messages) + s.context.catalogBytes
	if memory := s.runner.Memory; memory != nil {
		projected := memory.Project(request.Messages, size)
		if d.request.EstimatedInput == 0 {
			d.request.EstimatedInput = projected
		}
	}
	if err = d.wire.Resize(size); err != nil {
		d.close()
		if s.reclaimReceipts() > 0 {
			return s.prepareProjection(ctx, tail, d)
		}
		if s.context.skillCatalog != "" {
			s.context.skillCatalog = ""
			return s.prepareProjection(ctx, tail, d)
		}
		return err
	}
	return s.prepareWire(ctx, d)
}

// Count a model call only after a prepared request can actually be sent.
// Agent decisions and summaries share tokenization and command observation.
func (s *execution) prepareWire(ctx context.Context, d *decisionRequest) error {
	if provider, ok := s.runner.Generator.(requestPreparer); ok {
		return s.observeModelIO(ctx, &d.input, func(ctx context.Context, _ func(modelapi.Event) error) error {
			prepared, err := provider.Prepare(ctx, d.request)
			d.prepared = prepared
			return err
		}, nil)
	}
	return nil
}

func (s *execution) modelIdleTimeout() time.Duration {
	return time.Duration(s.limits.MaxModelSeconds) * time.Second
}

func (s *execution) decisionUpdate() bool {
	b := s.runner.Board
	// A sibling report is evidence, not a replacement for a prepared instruction.
	return b.Urgent() || b.Shared() && b.Task == 0 && b.Unread() || s.runner.Delegation != nil && s.runner.Delegation.Ready()
}

func (s *execution) preparedCurrent(ctx context.Context, decision decisionRequest) (bool, error) {
	// Fold reports that arrived while waiting for a slot into this decision.
	// Once generation begins, only a child instruction supersedes effects.
	if s.decisionUpdate() {
		return false, nil
	}
	if decision.prepared.Send == nil && s.runner.AcquireModel == nil {
		return true, nil
	}
	// Queuing and tokenization can outlast commands and steering. A prepared
	// request describes exactly the conversation it was measured against.
	if _, err := s.collectCommands(ctx); err != nil {
		return false, err
	}
	changed, err := s.admitInstructions(ctx)
	if err != nil || changed {
		return false, err
	}
	return decision.commandRevision == s.commandRevision &&
		decision.instructionRevision == s.instructionRevision &&
		decision.supplied == len(s.context.messages), nil
}

// Leave only decision metadata used by recovery, steering and tool validation.
func (d *decisionRequest) close() {
	d.prepared.Send = nil
	if d.prepared.BorrowedMessages && d.owner != nil {
		d.owner.Reclaim(d.request.Messages)
	}
	d.owner = nil
	d.request.Messages = nil
	if d.wire != nil {
		d.wire.Close()
		d.wire = nil
	}
}

func (s *execution) nextDecision(ctx context.Context, d *decisionRequest, retry *decisionRecovery) (reply modelapi.Response, again bool, err error) {
	if err = s.acquireModel(ctx); err != nil {
		return
	}
	// A queued generation may have missed new instructions or the last
	// settlement. Avoid building a request that cannot be sent.
	if s.decisionUpdate() {
		s.releaseModel()
		return reply, true, nil
	}
	release := func() { d.close(); s.releaseModel() }
	defer release()
	started := time.Now()
	err = s.prepareAgentRequest(ctx, s.draft.continuation, d)
	diagnostics.Phase(ctx, "request_prepare", started)
	s.statistics.AddTiming(0, time.Since(started))
	s.traceSwarm(ctx, "request_prepared", "duration_ms", time.Since(started).Milliseconds())
	if err == nil && !d.input.interrupted {
		current, cause := s.preparedCurrent(ctx, *d)
		budget := d.prepared.Budget
		// Avoid rebuilding the catalog prefix on an ordinary compaction.
		overflow := budget.Window > 0 && budget.InputTokens > 0 && budget.OutputTokens > budget.Window-budget.InputTokens
		if cause != nil || !current || (overflow && s.shedOptionalContext()) {
			return reply, true, cause
		}
		if !retry.compacted && !retry.refitted {
			err = s.compactMemory(ctx, budget, nil, func() { retry.compacted = true; release() })
			if err != nil || retry.compacted {
				return reply, true, err
			}
		}
		if retry.growFrom > 0 && budget.OutputTokens <= retry.growFrom {
			return reply, false, retry.limit
		}
		if tail := s.draft.continuation; tail != nil {
			if !tail.fits(d.prepared.Budget, s.instructionRevision) {
				return reply, false, tail.cause
			}
			if err = s.emit(runrecord.Event{Kind: "retry", Text: diagcatalog.Text(diagcatalog.RunContinueAnswer)}); err != nil {
				return
			}
		}
		reply, err = s.askResponse(ctx, d)
		retry.compacted = false
	}
	if err != nil {
		release()
		return reply, true, s.recoverDecision(ctx, d, retry, err)
	}
	*retry = decisionRecovery{}
	if d.input.interrupted {
		release()
		return reply, true, s.applyInstructions(ctx, d.input.messages)
	}
	return reply, false, nil
}
