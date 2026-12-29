// Purpose: Keep bounded decision-local Team updates outside the permanent journal.
// Pattern: Execution-owned bounded immutable projection.
// Usage: Build invalidates this view with the same credential revision barrier as other context.
// Related: internal/agent/context/projection.go, internal/agent/team/work_context.go.
package context

import (
	"slices"

	"github.com/keonho-kim/meca/internal/agent/model"
)

type cacheObservation uint8

const (
	_ cacheObservation = iota
	cacheMiss
	cacheUsed
)

// ObserveCache distinguishes an explicit miss on reusable history from a cold
// start or missing telemetry. Once the provider reuses a prefix, preserve it
// for this projection even if a later call occasionally misses.
func (p *Projection) ObserveCache(u *model.TokenUsage) {
	if u == nil || p.cache == cacheUsed {
		return
	}
	if u.CacheRead > 0 || u.CacheWrite > 0 {
		p.cache = cacheUsed
	} else if p.cache != cacheMiss && p.UnchangedMessages > 0 && u.Breakdown.MeasuredInput > 0 {
		p.cache = cacheMiss
		// Reprice only decisions that kept the full body for prefix savings.
		// A missing reading is not a measured zero.
		for i := p.archived; i < len(p.entries); i++ {
			e := &p.entries[i]
			if e.condensed != "" && e.condensed == e.message.Content {
				e.condensed = ""
			}
		}
	}
}

// Only the current view retains its complete source. Frozen updates own
// their exact displayed bytes, independent of the original snapshot size.
type workSnapshot struct {
	source     model.WorkView
	full, text string
}

type workStep struct {
	at   int
	text string
}

// Changes stay at the decision where they were observed. The current
// snapshot is authoritative. All prior steps are disposable under pressure.
func (p *Projection) appendWork(input Input, messages []model.Message, prefix, available int) ([]model.Message, int) {
	if input.Observations.Text == "" {
		if p.workThrough != 0 || p.work.text != "" {
			p.ReleaseObservations()
		}
		return messages, 0
	}
	end := len(messages) - prefix
	changed := input.Observations != p.work.source
	// Never pin through a changed boundary, an unfinished pair or a new request.
	reusable := input.TeamUpdates && p.cache != cacheMiss && p.workThrough <= p.UnchangedMessages && p.workThrough <= len(input.Messages)-p.omitted
	if !reusable || (changed && p.workThrough == end) {
		p.dropSteps()
	}
	if changed || p.workThrough > p.UnchangedMessages || p.workThrough > end {
		if reusable && p.work.text != "" && p.workThrough > 0 && p.workThrough < end {
			p.updates = append(p.updates, workStep{p.workThrough, p.work.text})
			p.updateBytes += len(p.work.text)
		}
		p.workThrough = end
	}
	text := p.observations(input)
	if p.updateBytes+len(text) > available {
		p.dropSteps()
		text = p.work.full
	}
	if len(text) > available {
		p.work = workSnapshot{}
	}
	// Move each interval once. A frozen step may reuse its verified wire
	// encoding. Only the current observation can change in place.
	n := len(p.updates) + 1
	messages = slices.Grow(messages, n)[:len(messages)+n]
	for i := n - 1; i >= 0; i-- {
		step := workStep{p.workThrough, text}
		if i < len(p.updates) {
			step = p.updates[i]
		}
		left := prefix + step.at
		copy(messages[left+i+1:], messages[left:prefix+end])
		messages[left+i] = model.Message{Role: "user", Content: step.text, TransientObservation: i == len(p.updates)}
		end = step.at
	}
	return messages, p.updateBytes + len(text)
}

func (p *Projection) observations(input Input) string {
	view := input.Observations
	if p.work.text != "" && p.work.source == view {
		return p.work.text
	}
	full := input.Redact(view.Text)
	next := workSnapshot{source: view, full: full, text: full}
	// Boundaries apply to the original rendering only. Never redact a
	// fragment in isolation or reuse offsets after a masking replacement.
	if len(p.updates) > 0 && full == view.Text && p.work.full == p.work.source.Text {
		next.text = activityUpdate(p.work.source, view)
	}
	p.work = next
	return next.text
}

func activityUpdate(old, current model.WorkView) string {
	if current.ActivityStart <= 0 || old.ActivityStart != current.ActivityStart ||
		old.ActivityEnd < old.ActivityStart || old.ActivityEnd > len(old.Text) || current.ActivityEnd < current.ActivityStart || current.ActivityEnd > len(current.Text) ||
		old.Text[:old.ActivityStart] != current.Text[:current.ActivityStart] ||
		old.Text[old.ActivityEnd:] != current.Text[current.ActivityEnd:] {
		return current.Text
	}
	const header = "Team activity now:\n"
	body := current.Text[current.ActivityStart:current.ActivityEnd]
	if body == "" {
		body = "None."
	}
	if len(header)+len(body) >= len(current.Text) {
		return current.Text
	}
	// The nonempty header gives each retained update independent storage.
	return header + body
}

// ReleaseObservations discards derived views on history replacement or memory pressure.
func (p *Projection) ReleaseObservations() {
	p.work = workSnapshot{}
	p.workThrough = 0
	p.dropSteps()
}

func (p *Projection) dropSteps() {
	p.work.text = p.work.full
	p.updates = nil
	p.updateBytes = 0
}
