// Purpose: Resolve public work references and suspend peers until dependencies settle.
// Pattern: Request-owned transitions under Room.mu and one-shot completion signals.
// Usage: Work publication registers assignments. Code Mode waits after releasing its VM.
// Related: internal/agent/team/work.go, internal/agent/team/worker.go, internal/tools/team/coordination.go.
package team

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type WorkPlan struct {
	Domains   []source.WorkDomain
	DependsOn []int64
	Finish    string
}

type assignment struct {
	owner, status string
	depends       []int64
}

func (r *Room) validatePlanLocked(member string, paths []string, plan WorkPlan) error {
	live := r.active[member]
	if plan.Finish == "ready" && live.workID != 0 {
		if ref, status := r.blockedLocked(r.tasks[live.workID].depends); ref != 0 {
			return fault.Errorf(diag.TeamDependencyPending, ref, status)
		}
	}
	if plan.Finish != "" && (live.workID == 0 || len(paths) > 0 || len(plan.DependsOn) > 0 || (plan.Finish != "ready" && plan.Finish != "failed")) {
		return fault.Errorf(diag.TeamWorkFinish)
	}
	for _, ref := range plan.DependsOn {
		task := r.tasks[ref]
		if err := r.checkReferenceLocked(member, ref); err != nil {
			return err
		}
		if task.status == "failed" {
			return fault.Errorf(diag.TeamDependencyPending, ref, task.status)
		}
	}
	return nil
}

func (r *Room) samePlanLocked(live *participant, plan WorkPlan) bool {
	a := r.tasks[live.workID]
	return plan.Finish == "" && a != nil && slices.Equal(a.depends, plan.DependsOn)
}

func (r *Room) commitPlanLocked(scope contribution.Scope, seq int64, plan WorkPlan) {
	member := scope.Member
	live := r.active[member]
	// A progress update publishes a new sequence but keeps earlier waiters
	// attached to the same work while its ownership and inputs stay intact.
	if current := r.tasks[live.workID]; current != nil && plan.Finish == "" &&
		r.work.HasPaths(member, scope.Paths) && r.work.SameCoordination(scope) &&
		slices.Equal(current.depends, plan.DependsOn) {
		live.workID = seq
		r.tasks[seq] = current
		return
	}
	// A changed claim is not evidence that the previous one was delivered.
	status := plan.Finish
	if status == "" {
		status = "failed"
	}
	r.settleLocked(live, status)
	if plan.Finish != "" {
		r.tasks[seq] = &assignment{owner: member, status: plan.Finish}
		return
	}
	if r.tasks == nil {
		r.tasks = make(map[int64]*assignment)
	}
	r.tasks[seq] = &assignment{owner: member, status: "claimed", depends: slices.Clone(plan.DependsOn)}
	live.workID = seq
}

// A producer's successful handoff releases all readers. A replaced or abandoned
// claim fails its waiters instead of silently transferring them to another task.
func (r *Room) settleLocked(live *participant, status string) {
	a := r.tasks[live.workID]
	if a == nil && live.working() {
		return
	}
	// A peer without a claim can still have waiters for its final answer.
	if r.workChanged != nil {
		close(r.workChanged)
		r.workChanged = nil
	}
	if a == nil {
		return
	}
	if ref, _ := r.blockedLocked(a.depends); ref != 0 {
		status = "failed"
	}
	a.status = status
	a.depends = nil
	live.workID = 0
}

func (r *Room) checkReferenceLocked(member string, ref int64) error {
	item := r.tasks[ref]
	if item != nil && item.owner != member {
		if r.wouldCycleLocked(member, ref, nil) {
			return fault.Errorf(diag.TeamDependencyCycle, ref)
		}
		return nil
	}
	var available []string
	for name, peer := range r.active {
		if name != member && peer.workID != 0 {
			available = append(available, fmt.Sprintf("%s=%d", name, peer.workID))
		}
	}
	if len(available) == 0 {
		return fault.Errorf(diag.TeamNoDependency, ref)
	}
	slices.Sort(available)
	return fault.Errorf(diag.TeamInvalidDependency, ref, strings.Join(available, ", "))
}

// Active waits form a small graph over current participants, never session history.
func (r *Room) wouldCycleLocked(member string, ref int64, seen map[string]bool) bool {
	task := r.tasks[ref]
	if task == nil || task.status == "ready" || task.status == "failed" {
		return false
	}
	return r.wouldWaitOnLocked(member, task.owner, seen)
}

func (r *Room) wouldWaitOnLocked(member, owner string, seen map[string]bool) bool {
	if owner == member {
		return true
	}
	other := r.active[owner]
	if other == nil || seen[owner] {
		return false
	}
	if seen == nil {
		seen = make(map[string]bool)
	}
	seen[owner] = true
	if other.waitMember != "" && r.wouldWaitOnLocked(member, other.waitMember, seen) {
		return true
	}
	for _, next := range other.waiting {
		if r.wouldCycleLocked(member, next, seen) {
			return true
		}
	}
	task := r.tasks[other.workID]
	if task == nil {
		return false
	}
	for _, next := range task.depends {
		if r.wouldCycleLocked(member, next, seen) {
			return true
		}
	}
	return false
}

func (r *Room) blockedLocked(refs []int64) (int64, string) {
	var pending int64
	for _, ref := range refs {
		a := r.tasks[ref]
		if a == nil {
			return ref, "unknown"
		}
		if a.status == "failed" {
			return ref, a.status
		}
		if a.status != "ready" {
			pending = ref
		}
	}
	if pending != 0 {
		return pending, "waiting"
	}
	return 0, "ready"
}

// WaitFor records the wait before the caller releases its interpreter. No
// goroutine is started. A cycle returns control to the model for replanning.
func (p *Peer) WaitFor(refs []int64) (string, func(context.Context) (string, error), error) {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	return p.waitLocked(refs, "")
}

func (p *Peer) waitLocked(refs []int64, member string) (string, func(context.Context) (string, error), error) {
	r := p.room
	live := r.active[p.ID]
	if !live.working() {
		return "", nil, fault.Errorf(diag.TeamThisTeamMemberIsNoLongerActive)
	}
	if err := p.checkUserDecisionLocked(); err != nil {
		return "", nil, err
	}
	for _, ref := range refs {
		if err := r.checkReferenceLocked(p.ID, ref); err != nil {
			return "", nil, err
		}
	}
	if _, state := r.blockedLocked(refs); member == "" && state != "waiting" {
		return state, nil, nil
	}
	producer := r.active[member]
	live.waitMember = member
	live.waiting = slices.Clone(refs)
	r.invalidateWorkLocked()
	if r.userChanged == nil {
		r.userChanged = make(chan struct{})
	}
	changed := r.userChanged
	return "waiting", func(ctx context.Context) (string, error) {
		defer func() {
			r.mu.Lock()
			live.waiting = nil
			live.waitMember = ""
			r.invalidateWorkLocked()
			r.mu.Unlock()
		}()
		for {
			r.mu.Lock()
			_, state := r.blockedLocked(live.waiting)
			if producer != nil {
				state = "waiting"
				if !producer.working() || r.active[member] != producer || producer.publicNote > p.DecisionCursor {
					state = "notified"
				}
			}
			if state == "waiting" && live.feedback > p.DecisionCursor {
				state = "notified"
			}
			if r.latestUser > p.DecisionUserSequence {
				state = "superseded"
			}
			if state == "notified" && producer != nil {
				// A wait on a named peer is already a request for its next answer.
				p.mail.awaited = member
			}
			if state == "waiting" && r.workChanged == nil {
				r.workChanged = make(chan struct{})
			}
			done := r.workChanged
			r.mu.Unlock()
			if state != "waiting" {
				return state, nil
			}
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-r.ctx.Done():
				return "", r.ctx.Err()
			case <-p.Swarm.Notifications():
				return "notified", nil
			case <-changed:
				return "superseded", nil
			case <-live.wake:
				// Buffered signals may predate this decision. Check the cursor.
			case <-done:
			}
		}
	}, nil
}
