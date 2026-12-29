// Purpose: Keep repeated team summaries within their UTF-8 byte budget.
// Pattern: Bounded presentation buffer with an explicit history lookup hint.
// Usage: Team context projections share bounded cached summary sections.
// Related: internal/agent/team/work_context.go, internal/agent/team/context_projection.go, internal/agent/team/answer.go.
package team

import (
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

const teamOverviewBytes = 256 * 1024
const teamOverviewTitle = "Team\n"

var teamOverviewNotice = "\nTeam overview shortened. Full scopes via " + tool.NativeCall("list_team_members", "") + ", older message numbers via " + tool.NativeCall("read_team_messages", "index:true") + ".\n"
var overviewBodyBytes = teamOverviewBytes - len(teamOverviewNotice)

type overviewPart struct {
	text      string
	shortened bool
}

type overviewBuffer struct {
	body      strings.Builder
	shortened bool
}

// Writers can finish their current row after clipping without retaining its tail.
func (b *overviewBuffer) WriteString(text string) (int, error) {
	n := len(text)
	if b.shortened {
		return n, nil
	}
	if limit := overviewBodyBytes - b.body.Len(); n > limit {
		for limit > 0 && !utf8.RuneStart(text[limit]) {
			limit--
		}
		text = text[:limit]
		b.shortened = true
	}
	b.body.WriteString(text)
	return n, nil
}

func (b *overviewBuffer) Write(value []byte) (int, error) {
	return b.WriteString(string(value))
}

func (b *overviewBuffer) WriteByte(value byte) error {
	if b.body.Len() == overviewBodyBytes {
		b.shortened = true
	}
	if !b.shortened {
		b.body.WriteByte(value)
	}
	return nil
}

func (b *overviewBuffer) add(part overviewPart) {
	b.WriteString(part.text)
	b.shortened = b.shortened || part.shortened
}

func (b *overviewBuffer) finish() string {
	if b.shortened {
		b.body.WriteString(teamOverviewNotice)
	}
	return b.body.String()
}
