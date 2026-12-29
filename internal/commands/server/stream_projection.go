// Purpose: Convert serialized runtime snapshots into generation-bound draft state and ordered deltas.
// Pattern: Request-owned stream state machine with I/O outside the service mutex.
// Usage: Service.emit owns draft lifecycle; replay retains the bounded pure projections.
// Related: internal/commands/server/projection.go, internal/commands/server/draft_original.go.
package server

import (
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/textlimit"
)

type draftState struct {
	maskVersion int
	runID       string
	Draft
	textBytes, thinkingBytes int
	text, thinking           draftPreview
}

func (s *Service) emit(r *request, value record.Event) {
	if value.Kind == "usage_progress" {
		s.progress(r, value, false)
		return
	}
	if value.Kind == "model_activity" {
		if value.Activity != nil && (value.Activity.FirstOutput.IsZero() || value.Activity.ReceivedBytes > 0) {
			s.progress(r, eventKind("usage_progress"), value.Activity.FirstOutput.IsZero())
		}
		return
	}
	r.outputMu.Lock()
	defer r.outputMu.Unlock()
	streaming := value.Kind == "stream" || value.Kind == "generation_started"
	var generation uint64
	maskVersion := 0
	if streaming {
		hasVault := r.conversation != nil && r.conversation.Runtime.Vault != nil
		if hasVault {
			maskVersion = r.conversation.Runtime.Vault.RedactionVersion()
		}
		s.mu.Lock()
		previous := r.drafts[value.Agent]
		changed := previous != nil && previous.maskVersion != maskVersion
		if previous == nil || changed || value.Kind == "generation_started" || previous.runID != value.RunID ||
			len(value.Text) < previous.textBytes || len(value.Thinking) < previous.thinkingBytes {
			r.draftGeneration++
			generation = r.draftGeneration
		} else {
			generation = previous.Generation
		}
		s.mu.Unlock()
		if changed && hasVault {
			value.Text = r.conversation.Runtime.Vault.NewStreamMask()(value.Text, false)
			value.Thinking = r.conversation.Runtime.Vault.NewStreamMask()(value.Thinking, false)
		}
	}
	r.retainDraft(value, generation)
	s.mu.Lock()
	defer s.mu.Unlock()
	r.observe(value)
	r.reclaimStoredText(value)
	if value.Usage != nil || value.Kind == "generation_finished" {
		stats := r.statistics()
		value.Statistics = &stats
	}
	if !streaming {
		s.publish(Event{Task: r.task.ID, Record: value})
		if value.TeamEnded() {
			if draft := r.drafts[value.Agent]; draft != nil {
				draft.clearPreviews()
			}
			delete(r.drafts, value.Agent)
		}
		return
	}
	draft := r.drafts[value.Agent]
	if draft == nil {
		// Each live source gets a byte-bounded preview until its departure or task completion.
		draft = &draftState{Draft: Draft{Agent: value.Agent}}
		r.drafts[value.Agent] = draft
	}
	reset := draft.Generation != generation
	if reset {
		draft.Presentation = value.Presentation
		draft.StartSequence = r.sequence + 1
		draft.Generation = generation
		draft.textBytes, draft.thinkingBytes = 0, 0
		draft.Text, draft.Thinking, draft.Truncated = "", "", false
		draft.Committed = false
		draft.HistorySequence = 0
		draft.clearPreviews()
		s.publish(Event{Task: r.task.ID, Generation: draft.Generation, Reset: true, Record: record.Event{Generation: value.Generation, Presentation: draft.Presentation, Kind: "draft_reset", Agent: value.Agent, RunID: value.RunID}})
	}
	draft.maskVersion, draft.runID = maskVersion, value.RunID
	if value.Kind == "generation_started" {
		return
	}
	// The core guarantees append-only snapshots between generation_started
	// events. Credential revision changes also reset the draft before applying offsets.
	text, thinking := value.Text[draft.textBytes:], value.Thinking[draft.thinkingBytes:]
	draft.textBytes, draft.thinkingBytes = len(value.Text), len(value.Thinking)
	if text != "" || thinking != "" {
		draft.Committed = false
		draft.HistorySequence = 0
		draft.Text, draft.Thinking = draft.text.update(value.Text), draft.thinking.update(value.Thinking)
	}
	draft.Truncated = draft.textBytes > len(draft.Text) || draft.thinkingBytes > len(draft.Thinking)
	for text != "" || thinking != "" {
		// publish makes the one detached copy retained by the replay log.
		t, h := textlimit.Prefix(text, maxTextBytes), textlimit.Prefix(thinking, maxTextBytes)
		text, thinking = text[len(t):], thinking[len(h):]
		s.publish(Event{Task: r.task.ID, Generation: draft.Generation, Record: record.Event{Presentation: draft.Presentation, Kind: "assistant_delta", Agent: value.Agent, RunID: value.RunID, Text: t, Thinking: h}})
	}
}

func (d *draftState) clearPreviews() {
	d.Text, d.Thinking = "", ""
	d.text.clear()
	d.thinking.clear()
}
