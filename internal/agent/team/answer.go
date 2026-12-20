// Purpose: Publish one completed contribution per peer and one reviewed answer per team.
// Pattern: Serialized completion shared by plain answers and explicit handoffs.
// Usage: Peers finish with an answer or explicitly hand off their contribution via leave_team.
// Related: internal/agent/run/loop.go, internal/agent/team/worker.go.
package team

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// AfterAnswer requests another decision only for input the author has not reviewed.
func (p *Peer) AfterAnswer(ctx context.Context, text string) (bool, error) {
	p.releaseOverview()
	return p.complete(ctx, text, true)
}

// Leave supplies an early handoff. The last peer still owes a user answer.
func (p *Peer) Leave(ctx context.Context, text string) (bool, error) {
	again, err := p.complete(ctx, text, false)
	return !again && err == nil, err
}

func (p *Peer) complete(ctx context.Context, text string, answer bool) (again bool, resultErr error) {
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
	valid := live != nil && !live.closed && !live.leaving && !r.finished
	stale := p.checkUserDecisionLocked()
	pending := live != nil && live.attention > p.DecisionCursor
	r.mu.Unlock()
	if !valid {
		return false, fault.Errorf(diag.TeamThisPeerIsAlreadyLeaving)
	}
	if answer && (pending || stale != nil) {
		return true, nil
	}
	if stale != nil {
		return false, stale
	}
	if last && !answer {
		return true, nil
	}
	if pending {
		return false, &fault.Failure{Code: diag.TeamFeedbackPending, Detail: diag.Text(diag.TeamPublicFeedbackRequiringYourAttentionArrivedAfter), Next: diag.Text(diag.TeamReviewTheNewlyReceivedPublicConversationIn)}
	}
	if !p.Swarm.Seal() {
		if answer {
			return true, nil
		}
		return false, fault.NewInstructionChanged()
	}
	message := channel.Message{From: p.ID, Text: text}
	if answer {
		message = p.answerMessage(text, last)
	}
	saved, err := r.appendPublic(message)
	if err != nil {
		return false, err
	}
	if last {
		r.mu.Lock()
		r.result.Text, r.result.Agent, r.finished = text, p.ID, true
		if saved.Text == text {
			r.result.MessageRef = saved.MessageRef
		}
		r.mu.Unlock()
		r.notify()
		return false, nil
	}
	summary := text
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
	var reviewedThrough int64
	if answer && live.workID == 0 {
		scope := r.work.Scope(p.ID)
		if done := r.tasks[scope.Sequence]; done != nil && done.status == "ready" && scope.Summary == text {
			reviewedThrough = scope.Sequence
		}
	}
	r.work.Release(p.ID)
	r.settleLocked(live, "ready")
	live.leaving = true
	r.invalidateWorkLocked()
	// Streamed progress normally needs no reply. The remaining peer must
	// have seen the handoff before publishing a final answer.
	if answer && r.remainingLocked() == 1 {
		for _, other := range r.active {
			if !other.closed && !other.leaving && (reviewedThrough == 0 || other.reviewed < reviewedThrough) {
				other.attention = saved.Sequence
			}
		}
	}
	return false, nil
}

func (p *Peer) answerMessage(text string, final bool) channel.Message {
	p.room.mu.Lock()
	basedOn := p.DecisionCursor
	p.room.mu.Unlock()
	return channel.Message{Presentation: p.presentation, From: p.ID, Text: text, FromStream: true, Final: final, Note: &runrecord.TeamNote{BasedOn: basedOn}}
}
