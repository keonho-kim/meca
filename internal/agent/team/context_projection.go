// Purpose: Avoid repeating public bodies already present in one peer's uncompacted conversation.
// Pattern: Peer-owned projection cached by immutable snapshot and coverage mask.
// Usage: The team runner supplies current history when assembling each model request.
// Related: internal/agent/team/work_context.go, internal/agent/team/contribution/context.go.
package team

import (
	"slices"

	"github.com/keonho-kim/meca/internal/agent/channel"
	model "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/team/contribution"
)

func (v *workProjection) fullOverview() model.WorkView {
	v.renderOnce.Do(func() {
		if v.base != nil {
			v.text = v.render(nil)
		}
	})
	return v.text
}

func (v *workProjection) render(covered []bool) model.WorkView {
	var coveredScopes, coveredDiscussion []bool
	if covered != nil {
		coveredScopes, coveredDiscussion = covered[:len(v.scopes)], covered[len(v.scopes):]
	}
	// Size the output from stable scopes without formatting a second copy.
	size := len(v.base.roster.text) + 128
	for i, cost := range v.base.sizes {
		if !coveredAt(coveredScopes, i) {
			size += cost
		}
	}
	for _, status := range v.statuses {
		size += len(status.from) + len(status.text) + 32
	}
	for i, item := range v.discussions {
		if !coveredAt(coveredDiscussion, i) {
			size += len(item.from) + len(item.text) + 64
		}
	}
	var out overviewBuffer
	out.body.Grow(min(size, teamOverviewBytes))
	out.WriteString(teamOverviewTitle)
	out.add(v.base.roster)
	// A peer waiting for a handoff changes activity, not ownership.
	start := out.body.Len()
	for _, member := range v.base.members {
		if member.status != "" {
			out.WriteString(member.name)
			out.WriteString(": ")
			out.WriteString(member.status)
			out.WriteByte('\n')
		}
	}
	writeCommandStatuses(&out, v.statuses)
	writeDiscussions(&out, v.discussions, coveredDiscussion)
	end := out.body.Len()
	hasContributions := false
	for i, scope := range v.scopes {
		if out.shortened {
			break
		}
		if !coveredAt(coveredScopes, i) {
			if !hasContributions {
				out.WriteString("\nCurrent contributions:\n")
				hasContributions = true
			}
			contribution.WriteContext(&out, scope)
		}
	}
	view := model.WorkView{Text: out.finish()}
	if !out.shortened {
		view.ActivityStart, view.ActivityEnd = start, end
	}
	return view
}

func coveredAt(covered []bool, index int) bool {
	return index < len(covered) && covered[index]
}

func (p *Peer) releaseContext() { p.contextView, p.contextText = nil, model.WorkView{} }

func (p *Peer) releaseOverview() {
	p.receivedView, p.decisionView = decisionSnapshot{}, decisionSnapshot{}
	p.releaseContext()
}

func (p *Peer) ContextObservations(messages []model.Message) model.WorkView {
	snapshot := p.decisionView
	if snapshot.view == nil {
		snapshot = p.room.workSnapshot()
	}
	view := snapshot.view
	if len(view.sources) == 0 || len(messages) == 0 {
		p.releaseContext()
		return view.fullOverview()
	}
	count := len(view.scopes) + len(view.discussions)
	if cap(p.coverageScratch) < count {
		p.coverageScratch = make([]bool, count)
	}
	covered := p.coverageScratch[:count]
	clear(covered)
	anyCovered := false
	for i := len(messages) - 1; i >= 0; i-- {
		sequence, _ := channel.Sequence(messages[i])

		if sequence == 0 {
			continue
		}
		if i, ok := view.sources[sequence]; ok {
			covered[i] = true
			anyCovered = true
		}
	}
	if !anyCovered {
		p.releaseContext()
		return view.fullOverview()
	}
	if p.contextView != view || !slices.Equal(p.contextCovered, covered) {
		p.contextView = view
		p.contextCovered = append(p.contextCovered[:0], covered...)
		p.contextText = view.render(covered)
	}
	return p.contextText
}
