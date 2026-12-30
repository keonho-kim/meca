// Purpose: Project peer-local notices and omit work details already visible in context.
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
			v.text = v.render(nil, "")
		}
	})
	return v.text
}

func (v *workProjection) render(covered []bool, notice string) model.WorkView {
	// Size the output from stable scopes without formatting a second copy.
	size := len(v.base.roster.text) + len(notice) + 128
	for i, cost := range v.base.sizes {
		if !coveredAt(covered, i) {
			size += cost
		}
	}
	for i, status := range v.statuses {
		if !coveredAt(covered, len(v.scopes)+i) {
			size += len(status.from) + len(status.text) + 32
		}
	}
	var out overviewBuffer
	out.body.Grow(min(size, teamOverviewBytes))
	out.WriteString(teamOverviewTitle)
	part := v.base.roster
	out.WriteString(part.text)
	out.shortened = out.shortened || part.shortened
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
	v.writeCommandStatuses(&out, covered)
	if notice == "" {
		out.WriteString("No unread chat.\n")
	} else {
		out.WriteString(notice)
	}
	end := out.body.Len()
	hasContributions := false
	for i, scope := range v.scopes {
		if out.shortened {
			break
		}
		if !coveredAt(covered, i) {
			if !hasContributions {
				out.WriteString("\nCurrent contributions:\n")
				hasContributions = true
			}
			contribution.WriteContext(&out, scope)
		}
	}
	if out.shortened {
		out.body.WriteString(teamOverviewNotice)
	}
	view := model.WorkView{Text: out.body.String()}
	if !out.shortened {
		view.ActivityStart, view.ActivityEnd = start, end
	}
	return view
}

func coveredAt(covered []bool, index int) bool {
	return index < len(covered) && covered[index]
}

func (p *Peer) releaseContext() {
	p.contextView, p.contextText, p.contextNotice = nil, model.WorkView{}, ""
}

func (p *Peer) ContextObservations(messages []model.Message) model.WorkView {
	snapshot := p.decisionView
	if snapshot.view == nil {
		snapshot = p.room.workSnapshot()
	}
	view := snapshot.view
	notice := p.mail.notice()
	if view.base == nil || notice == "" && (len(view.sources)+len(view.statuses) == 0 || len(messages) == 0) {
		p.releaseContext()
		return view.fullOverview()
	}
	count := len(view.scopes) + len(view.statuses)
	if cap(p.coverageScratch) < count {
		p.coverageScratch = make([]bool, count)
	}
	covered := p.coverageScratch[:count]
	clear(covered)
	anyCovered := false
	for i, status := range view.statuses {
		if status.from == p.ID && status.coveredBy(messages) {
			covered[len(view.scopes)+i] = true
			anyCovered = true
		}
	}
	remaining := len(view.sources)
	for i := len(messages) - 1; i >= 0 && remaining > 0; i-- {
		sequence, ok := channel.Sequence(messages[i])
		if !ok || messages[i].Source.Kind != "team_work" {
			continue
		}
		if index, ok := view.sources[sequence]; ok && !covered[index] && messages[i].Source.Author == view.scopes[index].Member {
			covered[index] = true
			remaining--
			anyCovered = true
		}
	}
	if !anyCovered && notice == "" {
		p.releaseContext()
		return view.fullOverview()
	}
	if p.contextView != view || p.contextNotice != notice || !slices.Equal(p.contextCovered, covered) {
		p.contextView = view
		p.contextCovered = append(p.contextCovered[:0], covered...)
		p.contextNotice = notice
		p.contextText = view.render(covered, notice)
	}
	return p.contextText
}
