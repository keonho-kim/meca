// Purpose: Resolve one dependency selector against the live room without guessing ownership.
// Pattern: Locked snapshot projection.
// Usage: The Team wait tool resolves a target before WaitFor rechecks it at suspension.
// Related: internal/agent/team/dependencies.go, internal/tools/team/coordination.go.
package team

import (
	"slices"

	"github.com/keonho-kim/meca/internal/agent/team/contribution"
)

type WaitTarget struct {
	Status     string  `json:"status,omitempty"`
	Sequence   int64   `json:"sequence,omitempty"`
	Candidates []int64 `json:"candidates,omitempty"`
	Next       string  `json:"next,omitempty"`
}

func (p *Peer) WaitTarget(ref int64, member, path string) WaitTarget {
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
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
		if live := r.active[member]; live != nil {
			ref = live.workID
		}
		if ref == 0 {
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
		return WaitTarget{Status: "blocked", Sequence: ref, Next: "This wait would create a cycle. Complete or release your own work before waiting."}
	}
	return WaitTarget{Sequence: ref}
}
