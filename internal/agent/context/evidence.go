// Purpose: Retire superseded observations while keeping native pairs and recovery handles.
// Pattern: Reverse scan of durable outcomes, with lazy projection per immutable message.
// Usage: Context assembly applies this only to provider input. The journal stays complete.
// Related: internal/agent/run/code_finish.go, internal/agent/context/projection.go.
package context

import (
	"encoding/json"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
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
		e := p.sources[i].Evidence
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

// A file observation is reusable across independent edits. Commands and
// restored selections have no verified file scope.
func unaffected(facts *model.Evidence, changes []model.Message) bool {
	if len(facts.Reads) == 0 || len(facts.Checks) > 0 {
		return false
	}
	for i := range changes {
		if e := changes[i].Evidence; e != nil && touches(facts.Reads, e.Writes) {
			return false
		}
	}
	return true
}

// Compare only completed observations in this active request. No file data is
// cached here. Replacement or compaction rebuilds the affected suffix from
// its actual messages, so a receipt cannot outlive the original it relies on.
func (p *Projection) linkRead(at, boundary int) {
	e := &p.entries[at]
	for j := at - 1; j >= boundary; j-- {
		prior := &p.entries[j]
		if p.sources[j].Role == "user" {
			return
		}
		facts := p.sources[j].Evidence
		if facts == nil {
			continue
		}
		if touches(p.sources[at].Evidence.Reads, facts.Writes) {
			return
		}
		if facts.ReadKey == nil || *facts.ReadKey != *p.sources[at].Evidence.ReadKey || p.sources[j].ResultSequence <= 0 {
			continue
		}
		if prior.repeatOf != 0 || prior.visibleBytes != prior.bytes || prior.message.Role != "tool" {
			continue
		}
		ref, _ := json.Marshal(struct {
			Same  string `json:"same_read_as"`
			Saved string `json:"saved_result"`
		}{tool.HistoryCall(p.sources[j].ResultSequence), tool.HistoryCall(p.sources[at].ResultSequence)})
		if len(ref) < len(e.message.Content) {
			e.repeatOf = j + 1
			e.condensed = string(ref)
		}
		return
	}
}

func touches(reads, writes []string) bool {
	for _, path := range writes {
		if len(reads) == 0 || slices.Contains(reads, path) {
			return true
		}
	}
	return false
}

// Delay a receipt for one decision when consecutive commands select distinct
// results that fit beside the active files. Both calls retain their own values.
// The receipt is already prepared, so it ages out with the next decision.
func (p *Projection) compareCommands(consumed, room int) int {
	previous := consumed - 2
	if previous < p.archived || !p.commandSelection(consumed) || !p.commandSelection(previous) {
		return consumed
	}
	if p.sources[previous].Evidence.Checks[0].Key == p.sources[consumed].Evidence.Checks[0].Key ||
		len(p.entries[previous].message.Content)+len(p.entries[consumed].message.Content) > room {
		return consumed
	}
	return previous
}

func (p *Projection) commandSelection(i int) bool {
	e := &p.entries[i]
	m := &p.sources[i]
	f := m.Evidence
	return e.paired && m.ResultSequence > 0 && m.AcknowledgesInput && len(e.message.Content) > tool.InlineEvidenceBytes &&
		f != nil && len(f.Checks) == 1 && f.Checks[0].Exit == 0 && len(f.Reads)+len(f.Writes)+len(f.Sources) == 0
}
