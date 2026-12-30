// Purpose: Coordinate preparation, conversation admission, decision work and cleanup for one request.
// Pattern: State Machine / Use Case.
// Usage: Invoked once per submitted user request; cancellation never replays effects.
// Related: internal/agent/run/start.go, internal/agent/run/conversation.go, internal/agent/run/loop.go.
package run

import (
	"context"
	"crypto/rand"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/presentation"
	"github.com/keonho-kim/meca/internal/agent/recall"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/admission"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/tools/rtk"
)

type execution struct {
	continuation        recall.Continuation
	releaseSlot         func()
	repetition          repetition
	context             contextState
	output              modelapi.ResponseBudget
	code                *codeExecution
	beforeCompaction    *modelapi.ContextMeasurement
	order               *presentation.Sequence
	presentation        string
	draft               replyDraft
	replyMemory         *processmemory.ReplyLease
	runner              Runner
	limits              Limits
	result              Result
	checkpoint          runrecord.Checkpoint
	emit                func(runrecord.Event) error
	statistics          *usage.Request
	commandRevision     uint64
	commandPreviewFrom  int
	joinBatch           bool
	commandReview       string
	userSequence        int64
	instructionRevision uint64
}

func (r Runner) Run(ctx context.Context, input string, emit func(runrecord.Event) error) (result Result, err error) {
	ctx, _ = presentation.Scope(rtk.WithSummaries(ctx))
	started := time.Now()
	if r.Board != nil {
		ctx = surface.WithName(ctx, r.Board.Name)
	}
	ctx = modelapi.TraceRequests(admission.Participant(ctx))
	ctx = tool.WithSession(diagnostics.WithRedactor(ctx, r.Redact), r.Session)
	if emit == nil {
		return result, faults.Errorf(diagcatalog.RunExecutionDependenciesAreRequired)
	}
	if diagnostics.Enabled(ctx, diagcatalog.SwarmPhase) {
		if r.Delegation != nil {
			ctx = diagnostics.WithFields(ctx, "swarm_id", rand.Text())
		}
		if r.Board.Shared() {
			ctx = diagnostics.WithFields(ctx, "assignment", r.Board.Task)
		}
	}
	s, release, err := r.start(ctx, input, emit, started)
	if err != nil {
		return result, err
	}
	defer release()
	if d := r.Delegation; d != nil {
		// The request owns the scheduler and the workspace gate shared by its children.
		var releaseParent func()
		ctx, releaseParent = d.BindParent(ctx)
		defer releaseParent()
	}
	ctx = diagnostics.WithFields(ctx, "component", "agent", "session_id", r.Session, "run_id", s.checkpoint.ID)
	diagnostics.Log(ctx, diagcatalog.RunStarted)
	defer func() {
		if recover() != nil {
			err = faults.Panic()
		}
		err = s.close(ctx, err)
		result = s.result
		diagnostics.Log(ctx, diagcatalog.RunFinished, "status", string(result.Status), "duration_ms", time.Since(started).Milliseconds(), "error_code", diagnostics.Code(err))
	}()
	if err := s.startConversation(ctx, input); err != nil {
		return s.result, err
	}
	return s.result, s.drive(ctx)
}
