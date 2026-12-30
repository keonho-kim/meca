// Purpose: Publish one completed contribution per peer and one reviewed answer per team.
// Pattern: Serialized completion for equal peers.
// Usage: An answer completes a contribution or the task.
// Related: internal/agent/run/loop.go, internal/agent/team/worker.go.
package team

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// AfterAnswer requests another decision only for input the author has not reviewed.
func (p *Peer) AfterAnswer(ctx context.Context, text string) (again bool, resultErr error) {
	p.receivedView, p.decisionView = decisionSnapshot{}, decisionSnapshot{}
	p.releaseContext()
	r := p.room
	if err := r.admitUser(); err != nil {
		return false, err
	}
	r.memberMu.Lock()
	defer r.memberMu.Unlock()
	r.logMu.Lock()
	defer func() { resultErr = errors.Join(resultErr, r.endPublication()) }()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r.mu.Lock()
	live := r.active[p.ID]
	last := r.remainingLocked() == 1
	valid := live.working() && !r.finished
	stale := p.checkUserDecisionLocked()
	pending := live != nil && live.attention > p.DecisionCursor
	r.mu.Unlock()
	if !valid {
		return false, fault.Errorf(diag.TeamThisPeerIsAlreadyLeaving)
	}
	if pending || stale != nil || !p.Swarm.Seal() {
		return true, nil
	}
	message := p.answerMessage(text, last)
	saved, err := r.appendPublic(message)
	if err != nil {
		return false, err
	}
	// The last contributor can be invited again too. Persist only the
	// publicly committed text, including any credential masking.
	summary := saved.Text
	if len(summary) > 2048 {
		summary = summary[:2048]
		for !utf8.ValidString(summary) {
			summary = summary[:len(summary)-1]
		}
		summary += "…"
	}
	if err := r.options.Store.SetTeamSummary(ctx, p.ID, summary); err != nil {
		r.fail(err)
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.work.Release(p.ID)
	live.leaving = true
	r.settleLocked(live, "ready")
	r.setCompletedLocked(p.ID, true)
	r.invalidateWorkLocked()
	if last {
		r.result.Text, r.result.Agent, r.finished = text, p.ID, true
		if saved.Text == text {
			r.result.MessageRef = saved.MessageRef
		}
		r.notify()
		return false, nil
	}
	// A successful command may finish and its owner depart between two
	// decisions. Keep only the room's latest result until the next observation.
	if live.status.sequence != 0 && live.status.sequence == r.latestStatus {
		r.handoff = live.status
	}
	// Streamed progress normally needs no reply. The remaining peer must
	// have seen the handoff before publishing a final answer.
	if r.remainingLocked() == 1 {
		for id, other := range r.active {
			if other.working() && !slices.Contains(message.Omit, id) {
				other.attention = saved.Sequence
			}
		}
	}
	return false, nil
}

func (p *Peer) answerMessage(text string, final bool) channel.Message {
	var digest [32]byte
	if !final {
		digest = progressPart(text)
	}
	r := p.room
	r.mu.Lock()
	defer r.mu.Unlock()
	message := channel.Message{Presentation: p.presentation, From: p.ID, Text: text, FromStream: true, Final: final, Note: &runrecord.TeamNote{BasedOn: p.DecisionCursor}}
	if final || r.active[p.ID].workID != 0 {
		return message
	}
	// Keep the full contribution in the public log. Skip a duplicate body
	// and another decision only for peers that already reviewed this handoff.
	scope := r.work.Scope(p.ID)
	done := r.tasks[scope.Sequence]
	ready := done != nil && done.status == "ready" && scope.Sequence > r.latestUser && scope.Summary == text
	for id, other := range r.active {
		if id == p.ID || !other.working() {
			continue
		}
		note := other.received
		repeated := note.from == p.ID && note.sequence > max(r.latestUser, scope.Sequence) && note.digest == digest && other.reviewed >= note.sequence
		if repeated || ready && other.reviewed >= scope.Sequence {
			message.Omit = append(message.Omit, id)
		}
	}
	return message
}
