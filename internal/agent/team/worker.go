// Purpose: Own each private participant lifetime and join its resources before releasing the room slot.
// Pattern: Joined worker lifecycle.
// Usage: Initial admission and invitations reserve and launch under memberMu.
// Related: internal/agent/team/room.go, internal/agent/team/answer.go.
package team

import (
	"errors"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/identity"
	"github.com/keonho-kim/meca/internal/agent/record"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (r *Room) reserve(member identity.Member, ticket *invitationReservation) *participant {
	live := &participant{member: member, wake: make(chan struct{}, 1)}

	r.mu.Lock()
	if ticket != nil {
		delete(r.pendingInvitations, ticket)
		live.invited = ticket.work
		live.invitationID = ticket.id
		live.inviteStarted = ticket.started
	}
	r.setCompletedLocked(member.ID, false)
	r.active[member.ID] = live
	r.invalidateWorkLocked()
	r.mu.Unlock()
	return live
}
func (r *Room) launch(live *participant) error {
	member := live.member
	if err := r.notice(member.ID, record.TeamWorking); err != nil {
		r.mu.Lock()
		live.closed = true
		r.settleLocked(live, "failed")
		delete(r.active, member.ID)
		r.invalidateWorkLocked()
		r.mu.Unlock()
		return err
	}
	r.workers.Add(1)
	go r.worker(live)
	return nil
}
func (r *Room) worker(live *participant) {
	defer r.workers.Done()
	peer := &Peer{ID: live.member.ID, room: r}
	defer func() {
		r.memberMu.Lock()
		r.mu.Lock()
		live.closed = true
		r.settleLocked(live, "failed")
		r.work.Release(peer.ID)
		r.invalidateWorkLocked()
		if r.active[peer.ID] == live {
			delete(r.active, peer.ID)
		}
		r.pruneChangesLocked()
		state := "left"
		if r.completedPeers[peer.ID] {
			state = record.TeamComplete
		}
		r.mu.Unlock()
		_ = r.notice(peer.ID, state)
		r.memberMu.Unlock()
		r.notify()
	}()
	r.mu.Lock()
	input := r.input
	r.mu.Unlock()
	result, err := r.options.Execute(r.ctx, live.member, input, peer)
	if err == nil && result.Status != "" && result.Status != "answered" {
		err = faults.Errorf(diagcatalog.TeamPeerStopped, result.End.Reason)
	}
	if err == nil {
		r.mu.Lock()
		settled := r.finished || live.leaving
		r.mu.Unlock()
		if !settled {
			again, answerErr := peer.AfterAnswer(r.ctx, result.Text)
			err = answerErr
			if again && err == nil {
				err = faults.Errorf(diagcatalog.TeamPeerExecutionReturnedBeforeAdmittingPendingPublic)
			}
		}
	}
	if err != nil {
		// Order failures against final publication. A later cleanup error must
		// fail completion; an earlier one must reach the final peer's inbox.
		r.logMu.Lock()
		r.mu.Lock()
		r.setCompletedLocked(peer.ID, false)
		r.failures = errors.Join(r.failures, faults.Errorf(diagcatalog.TeamWrappedCause, peer.ID, err))
		finished := r.finished
		r.mu.Unlock()
		if finished {
			r.logMu.Unlock()
			r.fail(err)
			return
		}
		if r.ctx.Err() == nil {
			_, _ = r.appendPublic(channel.Message{From: peer.ID, Text: "Session stopped: " + err.Error()})
		}
		_ = r.endPublication()
	}
}
