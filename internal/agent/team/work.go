// Purpose: Register atomic public contributions and expose current work to private model decisions.
// Pattern: Room-owned state with serialized public publication.
// Usage: Team-only tools and executor admission call Peer work methods.
// Related: internal/agent/team/contribution/state.go, internal/commands/teamrequest/peer.go.
package team

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (p *Peer) SetWork(summary string, paths []string, contract string, replyTo int64, plans ...WorkPlan) (result contribution.Scope, resultErr error) {
	var plan WorkPlan
	if len(plans) > 0 {
		plan = plans[0]
	}
	r := p.room
	if err := r.admitUser(); err != nil {
		return contribution.Scope{}, err
	}
	note, err := p.note(r.ctx, replyTo, nil)
	if err != nil {
		return contribution.Scope{}, err
	}
	if r.options.Redact != nil {
		summary, contract = r.options.Redact(summary), r.options.Redact(contract)
	}
	if plan.Finish != "" {
		plan.Domains = []source.WorkDomain{}
	}
	domains, err := r.parseWorkDomains(plan.Domains)
	if err != nil {
		return contribution.Scope{}, err
	}
	requested := contribution.Describe(contribution.Scope{Member: p.ID, Summary: summary, Paths: paths, Contract: contract, ReplyTo: replyTo, Domains: domains})
	r.logMu.Lock()
	defer func() { resultErr = errors.Join(resultErr, r.endPublication()) }()
	if err := r.ctx.Err(); err != nil {
		return contribution.Scope{}, err
	}
	r.mu.Lock()
	live := r.active[p.ID]
	if !live.working() {
		r.mu.Unlock()
		return contribution.Scope{}, faults.Errorf(diagcatalog.TeamThisTeamMemberIsNoLongerActive)
	}
	if err := p.checkUserDecisionLocked(); err != nil {
		r.mu.Unlock()
		return contribution.Scope{}, err
	}
	if plan.Finish != "" && live.workID == 0 && len(paths) == 0 {
		previous := r.work.Scope(p.ID)
		if previous.Sequence == 0 && len(plan.DependsOn) == 0 && (plan.Finish == "ready" || plan.Finish == "failed") {
			r.mu.Unlock()
			return previous, nil
		}
		if done := r.tasks[previous.Sequence]; done != nil && done.status == plan.Finish {
			r.mu.Unlock()
			return previous, nil
		}
	}
	if err := r.validatePlanLocked(p.ID, paths, plan); err != nil {
		r.mu.Unlock()
		return contribution.Scope{}, err
	}
	candidate, err := r.work.Prepare(requested)
	if err == nil {
		for _, domain := range candidate.Domains {
			if owner := r.domainOwnerLocked(domain, p.ID); owner != "" {
				candidate = r.work.Scope(owner)
				candidate.Member = owner
				err = faults.Errorf(diagcatalog.TeamWorkDomainAlreadyHeld, owner, domain)
				break
			}
		}
	}
	if err == nil && r.work.Matches(candidate) && r.samePlanLocked(live, plan) {
		value := r.work.Scope(p.ID)
		r.mu.Unlock()
		return value, nil
	}
	if err != nil {
		r.mu.Unlock()
		return candidate, &faults.Failure{Code: diagcatalog.TeamWorkConflict, Detail: err.Error(), Next: diagcatalog.Text(diagcatalog.TeamReadTheNamedTeammateSWorkAgree)}
	}
	r.mu.Unlock()
	note.Work = &runrecord.TeamWork{Paths: candidate.Paths, Contract: contract, Revision: candidate.Revision, Domains: candidate.Domains}
	value, err := r.storePublic(channel.Message{From: p.ID, Text: summary, Declaration: true, Note: note})
	if err != nil {
		return contribution.Scope{}, err
	}
	if _, err := r.acceptPublic(value, publicEffect{work: &candidate, plan: &plan}); err != nil {
		return contribution.Scope{}, err
	}
	r.mu.Lock()
	current := r.work.Scope(p.ID)
	r.mu.Unlock()
	return current, nil
}

func (r *Room) parseWorkDomains(domains []source.WorkDomain) ([]source.WorkDomain, error) {
	if len(domains) > source.MaxWorkDomains {
		return nil, faults.Errorf(diagcatalog.ToolRequiresToObjects, "domains", 0, source.MaxWorkDomains)
	}
	values := slices.Clone(domains)
	for i, domain := range values {
		value, _, err := r.parseWorkDomain(r.ctx, domain)
		if err != nil {
			return nil, err
		}
		for _, previous := range values[:i] {
			if previous.Matches(value) {
				return nil, faults.Errorf(diagcatalog.TeamWorkDomainsMustBeDistinct)
			}
		}
		values[i] = value
	}
	slices.SortFunc(values, func(a, b source.WorkDomain) int { return cmp.Compare(a.Domain, b.Domain) })
	return values, nil
}

func (r *Room) parseWorkDomain(ctx context.Context, value source.WorkDomain) (source.WorkDomain, channel.Metadata, error) {
	if r.options.Redact != nil {
		value.Domain = r.options.Redact(value.Domain)
	}
	value, err := source.ParseWorkDomain(value)
	if err != nil {
		return source.WorkDomain{}, channel.Metadata{}, err
	}
	reference, err := r.workReference(ctx, value.WorkRef)
	return value, reference, err
}

// BeginDecision captures the last conversation actually admitted to this model call.
func (p *Peer) BeginDecision() (<-chan struct{}, bool) {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	p.DecisionCursor = p.Cursor
	p.DecisionUserSequence = p.UserSequence
	p.decisionView = p.receivedView
	if live := r.active[p.ID]; live != nil {
		live.reviewed = p.Cursor
		if p.mail.review.sequence > 0 {
			live.received = p.mail.review
			p.mail.review = discussionReceipt{}
		}
	}
	if p.contextView != p.decisionView.view {
		p.releaseContext()
	}
	r.pruneChangesLocked()
	// Subscribe under the same lock as the snapshot. Only a newer user
	// instruction supersedes an answer, never ordinary teammate activity.
	if r.options.SteeringReady == nil {
		return nil, true
	}
	return r.userChangesLocked(), p.DecisionUserSequence >= r.latestUser
}

// Retain changes until all active peers have reviewed them.
func (r *Room) pruneChangesLocked() {
	through := r.latestPublic
	for _, live := range r.active {
		if live.working() {
			through = min(through, live.reviewed)
		}
	}
	r.work.Prune(through)
}

// BeginWrite serializes admission with publication. A file lease never replaces
// a declared contribution or settles its dependants.
func (p *Peer) BeginWrite(path string) error {
	r := p.room
	r.logMu.Lock()
	defer r.logMu.Unlock()
	return p.checkWork(func(s *contribution.State) error {
		return s.BeginWrite(p.ID, path, p.DecisionCursor)
	})
}

func (p *Peer) EndWrite(path string) {
	r := p.room
	r.mu.Lock()
	r.work.EndWrite(path)
	r.mu.Unlock()
}

func (p *Peer) CheckWork(paths []string) error {
	return p.checkWork(func(s *contribution.State) error {
		return s.Check(p.ID, paths, p.DecisionCursor)
	})
}

func (p *Peer) CheckDirectory(path string) error {
	return p.checkWork(func(s *contribution.State) error {
		return s.CheckDirectory(p.ID, path, p.DecisionCursor)
	})
}

func (p *Peer) checkWork(validate func(*contribution.State) error) error {
	r := p.room
	r.mu.Lock()
	if live := r.active[p.ID]; live != nil {
		if item := r.tasks[live.workID]; item != nil {
			if ref, state := r.blockedLocked(item.depends); ref != 0 {
				r.mu.Unlock()
				return faults.New(diagcatalog.FailedPrecondition, diagcatalog.TeamDependencyPending, ref, state)
			}
		}
	}
	err := validate(&r.work)
	r.mu.Unlock()
	if err == nil {
		return nil
	}
	return &faults.Failure{Code: diagcatalog.TeamWorkConflict, Detail: diagcatalog.Text(diagcatalog.TeamNothingExecutedS, err.Error()), Next: diagcatalog.Text(diagcatalog.TeamReadTheCurrentTeamWorkAndActual)}
}

func (p *Peer) HasWorkPaths(paths []string) bool {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.work.HasPaths(p.ID, paths)
}

// WorkPaths snapshots the declared contribution used to reserve opaque shell effects.
func (p *Peer) WorkPaths() []string {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.work.Paths(p.ID)
}

func (p *Peer) WorkSequence() int64 {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	if live := r.active[p.ID]; live != nil {
		return live.workID
	}
	return 0
}

func (p *Peer) PendingFile(path string) (string, int64) {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	member, seq := r.work.Owner(path)
	if member == p.ID {
		return "", 0
	}
	return member, seq
}
