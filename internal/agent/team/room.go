// Purpose: Own one cooperative request, its membership and joined worker lifetimes.
// Pattern: Serialized state transitions with independent session workers.
// Usage: Request composition calls Run with a persistent room and per-session executor.
// Related: internal/agent/team/membership.go, internal/agent/team/worker.go.
package team

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/identity"
	"github.com/keonho-kim/meca/internal/agent/presentation"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	"github.com/keonho-kim/meca/internal/agent/work"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type participant struct {
	waiting         []int64
	waitMember      string
	workID          int64
	member          identity.Member
	invited         source.WorkDomain
	invitationID    uint64
	inviteStarted   time.Time
	wake            chan struct{}
	leaving, closed bool
	reviewed        int64
	attention       int64
	feedback        int64
	discussion      discussionPreview
	received        discussionReceipt
	status          commandStatus
	statuses        map[string]commandStatus
}
type Room struct {
	workChanged                         chan struct{}
	tasks                               map[int64]*assignment
	mu                                  sync.Mutex
	workViewMu                          sync.Mutex
	memberMu                            sync.Mutex
	logMu                               sync.Mutex
	eventMu                             sync.Mutex
	publicEmitMu                        sync.Mutex
	pendingPublic                       []runrecord.Event
	publicHead                          int
	inputMu                             sync.Mutex
	options                             Options
	ctx                                 context.Context
	cancel                              context.CancelCauseFunc
	workers                             sync.WaitGroup
	changed                             chan struct{}
	active                              map[string]*participant
	pendingInvitations                  map[*invitationReservation]struct{}
	nextInvitationID                    uint64
	membershipRevision                  uint64
	result                              Result
	input                               string
	firstMessage                        int64
	latestPublic                        int64
	latestStatus                        int64
	latestDiscussion                    int64
	public                              channel.History
	work                                contribution.State
	workView                            *workProjection
	workBase                            *workBase
	latestUser                          int64
	userChanged                         chan struct{}
	modelCalls                          int
	finished                            bool
	progressFacts                       [64][32]byte
	progressFactCount, progressFactNext int
	failures                            error

	completedPeers map[string]bool
	runID          string
}

func Run(ctx context.Context, options Options, text string) (Result, error) {
	ctx, _ = presentation.Scope(ctx)
	if options.Store == nil || options.Execute == nil || options.Emit == nil {
		return Result{}, faults.Errorf(diagcatalog.TeamDependenciesRequired)
	}
	if options.PollSteering != nil && options.SteeringReady == nil {
		return Result{}, faults.Errorf(diagcatalog.TeamTeamSteeringRequiresAnInputNotificationChannel)
	}
	if options.Redact != nil {
		text = options.Redact(text)
	}
	started := time.Now()
	ctx = runrecord.BeginTask(ctx, work.Team, nil)
	ctx, cancel := context.WithCancelCause(ctx)
	r := &Room{options: options, ctx: ctx, cancel: cancel, changed: make(chan struct{}, 1), active: map[string]*participant{}, input: text, runID: "run_" + rand.Text()}
	r.result.Started = started
	cause := r.wait()
	return r.complete(cause)
}

func (r *Room) wait() (cause error) {
	// Join every admitted peer before reading the final result, including
	// on failed initialization, cancellation and panic unwinding.
	settled := false
	defer func() {
		if !settled {
			r.cancel(cause)
		}
		r.workers.Wait()
		if cause == nil {
			cause = context.Cause(r.ctx)
		}
		r.cancel(nil)
	}()
	if err := r.initialize(); err != nil {
		return err
	}
	inputReady := r.options.SteeringReady
	for {
		select {
		case <-r.ctx.Done():
			return context.Cause(r.ctx)
		case _, open := <-inputReady:
			if !open {
				inputReady = nil
			}
			if err := r.admitUser(); err != nil {
				return err
			}
		case <-r.changed:
		}
		r.mu.Lock()
		done := r.countLocked() == 0
		r.mu.Unlock()
		if done {
			settled = true
			return nil
		}
	}
}

func (r *Room) initialize() error {
	r.memberMu.Lock()
	defer r.memberMu.Unlock()
	size := max(2, r.options.InitialSize)
	limit := size
	if r.options.Restore {
		limit = 200
	}
	members, err := r.options.Store.TeamMembers(r.ctx, "", limit)
	if err != nil {
		return err
	}
	for r.options.Restore && len(members) > 0 && len(members)%limit == 0 {
		page, err := r.options.Store.TeamMembers(r.ctx, members[len(members)-1].ID, limit)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			break
		}
		members = append(members, page...)
	}
	for len(members) < size {
		member, err := r.options.Store.CreateTeamAgent(r.ctx)
		if err != nil {
			return err
		}
		members = append(members, member)
	}
	// Completed peers keep their identity and can be invited back. Keep
	// every unfinished participant and a minimum of two active equals.
	if r.options.Restore && len(r.options.CompletedPeers) > 0 && len(members) > 2 {
		r.completedPeers = make(map[string]bool, len(r.options.CompletedPeers))
		for _, name := range r.options.CompletedPeers {
			r.completedPeers[name] = true
		}
		spare := len(members) - 2
		members = slices.DeleteFunc(members, func(m identity.Member) bool {
			if spare > 0 && r.completedPeers[m.ID] {
				spare--
				return true
			}
			return false
		})
	}
	message, err := r.publish(channel.Message{From: "user", Text: r.input, Images: r.options.Images})
	if err != nil {
		return err
	}
	r.firstMessage = message.Sequence
	initial := make([]*participant, 0, len(members))
	for _, member := range members {
		initial = append(initial, r.reserve(member, nil))
	}
	for _, live := range initial {
		if err := r.launch(live); err != nil {
			return err
		}
	}
	return nil
}

func (r *Room) countLocked() int {
	n := 0
	for _, p := range r.active {
		if !p.closed {
			n++
		}
	}
	return n
}

func (r *Room) remainingLocked() int {
	n := 0
	for _, p := range r.active {
		if !p.closed && !p.leaving {
			n++
		}
	}
	return n
}

func (r *Room) notify() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

func (r *Room) complete(cause error) (Result, error) {
	// Run joins all workers before this final snapshot and delivery.
	if cause == nil && r.result.Text == "" {
		cause = errors.Join(faults.Errorf(diagcatalog.TeamAllTeamSessionsStoppedBeforeAFinal), r.failures)
	}
	status, end := runrecord.Answered, work.Completed
	if cause != nil {
		status, end = runrecord.Stopped, work.Failed

	}
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		status, end = runrecord.Interrupted, work.Interrupted

	}
	r.result.Status = status
	cp := runrecord.Checkpoint{Task: runrecord.CurrentTask(r.ctx), ID: r.runID, Objective: r.input, Status: status, Phase: "finished", ModelCalls: r.modelCalls, End: &work.End{Status: end}}
	if status == runrecord.Interrupted {
		cp.CompletedPeers = slices.Sorted(maps.Keys(r.completedPeers))
	}
	if cause != nil {
		cp.End.Reason = cause.Error()
	}
	statistics := r.options.Meter.Snapshot(true)
	statistics.Concurrent = true
	event := runrecord.Event{Kind: "run_checkpoint", RunID: cp.ID, Checkpoint: &cp, Statistics: &statistics}
	if r.options.Record != nil {
		flush, cancel := context.WithTimeout(context.WithoutCancel(r.ctx), 5*time.Second)
		defer cancel()
		if err := r.options.Record(flush, event); err != nil {
			cause = errors.Join(cause, err)
			cp.Status, r.result.Status = runrecord.Stopped, runrecord.Stopped
			cp.End = &work.End{Status: work.Failed, Reason: cause.Error()}
		}
	}
	cause = errors.Join(cause, r.options.Emit(event))
	if cause != nil && r.result.Status == runrecord.Answered {
		r.result.Status = runrecord.Stopped
	}
	r.result.End = *cp.End
	if cause != nil && r.result.End.Status == work.Completed {
		r.result.End = work.End{Status: work.Failed, Reason: cause.Error()}
	}
	return r.result, cause
}
