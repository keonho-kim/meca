// Purpose: Page current and historical team membership.
// Pattern: Separate contribution state from the lifetime of the private worker.
// Usage: The list_team_members tool reads the roster through Peer.Members.
// Related: internal/agent/team/types.go, internal/tools/team/coordination.go.
package team

import (
	"context"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/record"
)

func (p *participant) working() bool { return p != nil && !p.closed && !p.leaving }

func (r *Room) remainingLocked() int {
	n := 0
	for _, p := range r.active {
		if p.working() {
			n++
		}
	}
	return n
}

func (r *Room) setCompletedLocked(id string, complete bool) {
	if r.completedPeers == nil {
		r.completedPeers = make(map[string]bool)
	}
	r.completedPeers[id] = complete
}

// A failed or interrupted attempt supersedes any earlier contribution.
// Restore only completed peers, keeping their session identity available.
func (r *Room) completedNames() []string {
	var names []string
	for name, complete := range r.completedPeers {
		if complete {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (p *Peer) Members(ctx context.Context, after string) (MemberPage, error) {
	members, err := p.room.options.Store.TeamMembers(ctx, after, 33)
	if err != nil {
		return MemberPage{}, err
	}
	page := MemberPage{Members: make([]MemberStatus, 0, min(32, len(members)))}
	if len(members) > 32 {
		members = members[:32]
		page.Next = members[31].ID
	}
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, member := range members {
		live := r.active[member.ID]
		value := MemberStatus{ID: member.ID, Summary: member.Summary}
		if live.working() {
			value.State = record.TeamWorking
			value.Domain, value.WorkRef = live.invited.Domain, live.invited.WorkRef
		} else if done, attempted := r.completedPeers[member.ID]; done || !attempted && member.Summary != "" {
			value.State = record.TeamComplete
		}
		if scope := r.work.Scope(member.ID); scope.Revision > 0 {
			value.Work = &scope
		}
		page.Members = append(page.Members, value)
	}
	return page, nil
}
