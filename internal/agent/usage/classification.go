// Purpose: Classify one provider snapshot before it reaches any meter or journal.
// Pattern: Pure projection of an individual attempt, never a sum of stream updates.
// Usage: Call for each provider usage event with the current attempt and owner.
// Related: internal/agent/run/usage.go, internal/agent/model/breakdown.go.
package usage

import (
	"github.com/keonho-kim/meca/internal/agent/inference"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/work"
)

type Classification struct {
	Role   inference.Role
	Space  string
	Child  bool
	Number int
}

func (a Classification) Attribute(raw *model.TokenUsage, pricing model.Pricing) model.TokenUsage {
	u := raw.Clone()
	pricing.Attribute(&u)
	d := &u.Breakdown
	tokens := u.Input + u.Output
	switch a.Space {
	case work.Single.String():
		d.SingleTokens = tokens
	case work.Team.String():
		d.TeamTokens = tokens
	case work.Swarm.String():
		d.SwarmTokens = tokens
	}
	var usd float64
	if u.Cost != nil {
		usd = *u.Cost
	}
	if a.Role == inference.Compaction {
		d.CompactCalls, d.CompactUSD = 1, usd
	} else {
		d.InferenceCalls, d.InferenceUSD = 1, usd
	}
	// Child and retry are independent subsets. Neither adds a second charge.
	if a.Child {
		d.ChildCalls, d.ChildUSD = 1, usd
	}
	if a.Number > 1 {
		d.RetryCalls, d.RetryUSD = 1, usd
	}
	return u
}
