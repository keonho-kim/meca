// Purpose: Resolve one dependency selector against the live room without guessing ownership.
// Pattern: Locked snapshot projection.
// Usage: The Team wait tool resolves and registers its dependency atomically.
// Related: internal/agent/team/dependencies.go, internal/tools/team/coordination.go.
package team

import (
	"context"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

type WaitTarget struct {
	Status     string  `json:"status,omitempty"`
	Sequence   int64   `json:"sequence,omitempty"`
	Candidates []int64 `json:"candidates,omitempty"`
	Next       string  `json:"next,omitempty"`
}

// Wait resolves available feedback and handoffs before a command can prevent suspension.
func (p *Peer) Wait(ref int64, member, path, commandID string) (WaitTarget, func(context.Context) (string, error), error) {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	if seq := p.mail.firstFrom(member); seq > 0 {
		p.mail.awaited = member
		return WaitTarget{Status: "notified"}, nil, nil
	}
	target := p.waitTargetLocked(ref, member, path)
	if target.Status != "" {
		return target, nil, nil
	}
	var refs []int64
	if target.Sequence != 0 {
		refs = []int64{target.Sequence}
	}
	state, resume, err := p.waitLocked(refs, member, commandID == "")
	target.Status = state
	if state == "blocked" {
		target.Next = diag.Text(diag.TeamCommandNext, commandID)
	}
	return target, resume, err
}

func (p *Peer) waitStateLocked(live, producer *participant, member string, refs []int64) string {
	r := p.room
	if r.latestUser > p.DecisionUserSequence {
		return "superseded"
	}
	_, state := r.blockedLocked(refs)
	// A named wait follows both the original claim and the producer's replies.
	// Settlement takes precedence over feedback delivered in the same interval.
	notify := live.feedback > p.DecisionCursor
	if producer != nil {
		if len(refs) == 0 {
			state = "waiting"
		}
		notify = notify || !producer.working() || r.active[member] != producer || producer.publicNote > p.DecisionCursor
		if notify {
			p.mail.awaited = member
		}
	}
	if state == "waiting" && notify {
		return "notified"
	}
	return state
}

func (p *Peer) waitTargetLocked(ref int64, member, path string) WaitTarget {
	r := p.room
	if path != "" {
		var refs []int64
		for _, scope := range r.work.Snapshot() {
			for _, held := range scope.Paths {
				if contribution.Overlaps(held, path) {
					refs = append(refs, scope.Sequence)
					break
				}
			}
		}
		if len(refs) > 1 {
			slices.Sort(refs)
			return WaitTarget{Status: "ambiguous", Candidates: refs, Next: "Select one peer work number with workRef."}
		}
		if len(refs) == 1 {
			ref = refs[0]
		}
	} else if member != "" {
		if live := r.active[member]; live.working() {
			ref = live.workID
			if ref == 0 {
				ref = r.work.Scope(member).Sequence
			}
			if ref == 0 {
				if r.wouldWaitOnLocked(p.ID, member, nil) {
					return blockedWait(0)
				}
				return WaitTarget{}
			}
		} else {
			for seq, task := range r.tasks {
				if task.owner == member && seq > ref {
					ref = seq
				}
			}
		}
	}
	task := r.tasks[ref]
	if task == nil {
		return WaitTarget{Status: "unassigned", Next: "Inspect current files or ask the producer for a handoff. Do not poll."}
	}
	if task.owner == p.ID || r.wouldCycleLocked(p.ID, ref, nil) {
		return blockedWait(ref)
	}
	return WaitTarget{Sequence: ref}
}

func blockedWait(ref int64) WaitTarget {
	return WaitTarget{Status: "blocked", Sequence: ref, Next: "This wait would create a cycle. Complete or release your own work before waiting."}
}
