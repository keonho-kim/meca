// Purpose: Retire superseded observations while keeping native pairs and recovery handles.
// Pattern: Reverse scan of durable outcomes, with lazy projection per immutable message.
// Usage: Context assembly applies this only to provider input. The journal stays complete.
// Related: internal/agent/run/code_finish.go, internal/agent/context/projection.go.
package context

import (
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func (p *Projection) retireEvidence(messages []model.Message, redact func(string) string) int {
	var writes, passed map[string]bool
	changed := false
	saved := 0
	position := len(messages)
	for i := len(p.entries) - 1; i >= 0; i-- {
		if p.entries[i].message.Role == "" {
			continue
		}
		position--
		m := &messages[position]
		if m.Role != "tool" || m.ToolName != "codemode" || !p.entries[i].paired || len(m.Images) > 0 {
			continue
		}
		e := p.entries[i].source.Evidence
		reason := ""
		if e == nil {
			continue
		}
		// A batch is one message. Do not discard unrelated results by
		// retiring a whole batch when only one of its sources is stale.
		if len(e.Reads) > 0 && len(e.Sources) == len(e.Reads) && len(e.Checks)+len(e.Writes) == 0 {
			stale := true
			for _, path := range e.Reads {
				stale = stale && writes[path]
			}
			if stale {
				reason = "superseded"
			}
		}
		if len(e.Checks) > 0 && len(e.Sources) == len(e.Checks) && len(e.Reads)+len(e.Writes) == 0 {
			resolved := true
			for _, c := range e.Checks {
				resolved = resolved && passed[c.Key]
			}
			if resolved {
				reason = "rechecked"
			} else if changed && successful(e.Checks) {
				reason = "workspace changed since check"
			}
			if successful(e.Checks) {
				if passed == nil {
					passed = make(map[string]bool)
				}
				for _, c := range e.Checks {
					passed[c.Key] = true
				}
			}
		}
		if len(e.Writes) > 0 {
			if writes == nil {
				writes = make(map[string]bool)
			}
			changed = true
			for _, path := range e.Writes {
				writes[path] = true
			}
		}
		if reason != "" && len(e.Sources) > 0 {
			entry := &p.entries[i]
			if entry.reason != reason {
				var exits []int
				for _, check := range e.Checks {
					exits = append(exits, check.Exit)
				}
				receipt, _ := json.Marshal(struct {
					Status string   `json:"evidence"`
					Refs   []string `json:"saved_outputs"`
					Checks []int    `json:"exit_codes,omitempty"`
					Files  []string `json:"written_files,omitempty"`
				}{reason, e.Sources, exits, e.Writes})
				entry.reason = reason
				entry.retired = redact(string(receipt))
			}
			entry.visibleBytes += len(entry.retired) - len(m.Content)
			saved += len(m.Content) - len(entry.retired)
			m.Content = entry.retired
		}
	}
	return saved
}

func successful(checks []model.CheckResult) bool {
	for _, c := range checks {
		if c.Exit != 0 {
			return false
		}
	}
	return true
}
