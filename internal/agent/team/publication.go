// Purpose: Commit and announce ordered public messages without holding room state during I/O.
// Pattern: Serialized append boundary with short state updates.
// Usage: User input, progress and contribution transitions publish through Room.
// Related: internal/agent/team/inbox.go, internal/agent/team/events.go.
package team

import (
	"context"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/agent/presentation"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

// publicEffect carries transient state transitions, never additional persisted metadata.
type publicEffect struct {
	progress bool
	mkdir    bool
	command  *toolapi.ProcessOutcome
	work     *contribution.Scope
	plan     *WorkPlan
	evidence *[32]byte
}

func (r *Room) publish(message channel.Message) (result channel.Message, resultErr error) {
	r.logMu.Lock()
	defer func() { resultErr = errors.Join(resultErr, r.endPublication()) }()
	return r.publishMessage(message, message.FromStream)
}

// appendPublic requires logMu, never mu. Presentation is drained after this
// ordered durable boundary has been released.
func (r *Room) appendPublic(message channel.Message) (channel.Message, error) {
	return r.publishMessage(message, false)
}
func (r *Room) publishMessage(message channel.Message, progress bool) (channel.Message, error) {
	value, err := r.storePublic(message)
	if err != nil {
		return value, err
	}
	return r.acceptPublic(value, publicEffect{progress: progress})
}

// storePublic requires logMu and freezes caller-owned metadata before durable publication.
func (r *Room) storePublic(message channel.Message) (channel.Message, error) {
	if message.Presentation == "" {
		_, order := presentation.Scope(r.ctx)
		message.Presentation = order.Next()
	}
	message.Task = r.options.Task
	message.Note = message.Note.Clone()
	if r.options.Redact != nil {
		message.Text = r.options.Redact(message.Text)
		if message.Note != nil && message.Note.Work != nil {
			message.Note.Work.Contract = r.options.Redact(message.Note.Work.Contract)
		}
	}
	ctx := r.ctx
	if message.Reference != nil {
		// An already committed private result must remain reachable after cancellation.
		flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		ctx = flush
	}
	value, err := r.options.Store.AppendTeamMessage(ctx, message)
	if err != nil {
		r.fail(err)
		return value, err
	}
	return value, nil
}

// acceptPublic makes the log cursor and related work visible at the same state boundary.
func (r *Room) acceptPublic(value channel.Message, effect publicEffect) (channel.Message, error) {
	work := effect.work
	var discussion discussionPreview
	if value.Discussion && value.Note != nil && len(value.Note.Mentions) == 0 {
		discussion = previewDiscussion(value)
	}
	r.mu.Lock()
	previous := r.latestPublic
	r.mu.Unlock()
	fact := value
	fact.ChangedPaths, fact.Reference = nil, nil
	// A transient audience hint may be evicted. History still exposes all
	// public notes and falls back to full delivery when relevance is unknown.
	if value.Observation && len(value.ChangedPaths) > 0 && value.Reference != nil && effect.command == nil || effect.progress {
		r.mu.Lock()
		for id, live := range r.active {
			if id == value.From || live.closed || live.leaving || live.waitMember != "" || len(live.waiting) != 0 {
				continue
			}
			if task := r.tasks[live.workID]; task != nil && len(task.depends) != 0 {
				continue
			}
			if !r.work.Related(id, value.From, value.ChangedPaths) {
				fact.Omit = append(fact.Omit, id)
			}
		}
		r.mu.Unlock()
	}
	r.public.Append(fact, previous)
	r.mu.Lock()
	notifyEvidence := true
	if effect.evidence != nil {
		fresh := r.recordProgress(*effect.evidence)
		// Actual or uncertain file effects still require fresh inspection, even
		// when an earlier operation produced the same resulting fingerprint.
		notifyEvidence = fresh || len(value.ChangedPaths) > 0
	}
	for id, live := range r.active {
		if notifyEvidence && !live.closed && !live.leaving && r.needsAttentionLocked(value, id, effect) {
			live.attention = value.Sequence
			if value.Discussion && (live.waitMember == value.From || value.Note != nil && (len(value.Note.Mentions) != 0 || value.Note.ReplyAuthor == id)) {
				live.feedback = value.Sequence
			}
			wake(live)
		}
		if live.waitMember == value.From && effect.plan != nil && effect.plan.Finish != "" {
			live.feedback = value.Sequence
		}
	}
	if work != nil {
		work.Paths = value.Note.Work.Paths
		if effect.plan != nil {
			r.commitPlanLocked(*work, value.Sequence, *effect.plan)
		}
		r.work.Commit(*work, value.Sequence)
		r.workView = nil
	}
	if discussion.sequence > 0 {
		if live := r.active[value.From]; live != nil {
			live.discussion = discussion
			r.latestDiscussion = value.Sequence
		}
	}
	r.updateCommandStatus(value, effect.command)

	if value.Observation {
		// Creating a missing parent does not change the contents of a
		// sibling's claimed files. Their own frozen path checks still apply.
		if !effect.mkdir {
			r.work.Record(value.From, value.ChangedPaths, value.Sequence)
		}
		if live := r.active[value.From]; live != nil {
			if item := r.tasks[live.workID]; item != nil && item.status == "claimed" {
				item.status = "in_progress"
				r.invalidateWorkLocked()
			}
		}
	}
	r.latestPublic = value.Sequence
	if value.From == "user" {
		r.latestUser = value.Sequence
		if r.userChanged != nil {
			close(r.userChanged)
			r.userChanged = nil
		}
	}
	r.mu.Unlock()
	event := runrecord.Event{Presentation: value.Presentation, HistorySequence: value.Sequence, Kind: value.Kind(), Agent: value.From, Final: value.Final, Text: value.Text, Team: value.Note}
	r.queuePublic(event)
	return value, nil
}
func wake(live *participant) {
	select {
	case live.wake <- struct{}{}:
	default:
	}
}
