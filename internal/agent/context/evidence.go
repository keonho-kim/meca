// Purpose: Retire superseded observations while keeping native pairs and recovery handles.
// Pattern: Reverse scan of durable outcomes, with lazy projection per immutable message.
// Usage: Context assembly applies this only to provider input. The journal stays complete.
// Related: internal/agent/run/code_finish.go, internal/agent/context/projection.go.
package context

import (
	"encoding/json"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func (p *Projection) retireEvidence(messages []model.Message, redact func(string) string, stable bool) int {
	var writes, passed map[string]bool
	archived, answered, changed := false, false, false
	saved := 0
	for i := len(messages) - 1; i >= 0; i-- {
		m := &messages[i]
		if m.Role == "user" && p.entries[i].source.Role == "user" && p.entries[i].source.Source == nil && !m.TransientObservation {
			answered = true
		}
		if answered && m.Role == "assistant" && len(m.Calls) == 0 && !p.entries[i].source.Incomplete && !p.entries[i].source.PreserveObservations {
			archived = true
		}
		if stable && !archived {
			continue
		}
		if m.Role != "tool" || m.ToolName != "codemode" || !p.entries[i].paired || len(m.Images) > 0 {
			continue
		}
		e := p.entries[i].source.Evidence
		reason := ""
		if e != nil {
			if len(e.Reads) > 0 && len(e.Writes) == 0 && len(e.Checks) == 0 {
				stale := true
				for _, path := range e.Reads {
					stale = stale && writes[path]
				}
				if stale {
					reason = "superseded"
				}
			}
			if len(e.Checks) > 0 {
				resolved := true
				for _, c := range e.Checks {
					resolved = resolved && passed[c.Key]
				}
				if resolved {
					reason = "rechecked"
				} else if changed && successful(e.Checks) {
					reason = "workspace changed since check"
				}
				if passed == nil {
					passed = make(map[string]bool)
				}
				for _, c := range e.Checks {
					passed[c.Key] = c.Exit == 0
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
		}
		// Keep a cacheable active turn intact. Later writes already carry
		// the changed paths. Retire old results together at the next task boundary.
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
			saved += len(m.Content) - len(entry.retired)
			m.Content = entry.retired
		} else if archived && len(m.Content) > 1024 {
			item := &p.entries[i]
			if item.reason != "" || !item.classified {
				item.reason = ""
				item.classified = true
				item.retired = archivedReceipt(m.Content)
			}
			if item.retired != "" {
				saved += len(m.Content) - len(item.retired)
				m.Content = item.retired
			}
		}
	}
	return saved
}

// Older journals lack typed evidence. Only the runtime envelope proves
// that its inputs are recoverable. Never infer success from arbitrary text.
func archivedReceipt(body string) string {
	var v struct {
		Refs     []string `json:"saved_outputs"`
		Fallback struct {
			Outputs []struct {
				Saved string `json:"saved_output"`
				Tool  string `json:"tool"`
			} `json:"outputs"`
			Truncated bool `json:"truncated"`
		} `json:"fallback"`
		Console json.RawMessage `json:"console"`
		Files   []string        `json:"written_files"`
		Result  json.RawMessage `json:"result"`
		Status  string          `json:"status"`
		Error   string          `json:"error"`
		Failure json.RawMessage `json:"last_tool_failure"`
		Events  json.RawMessage `json:"observations"`
	}
	if json.Unmarshal([]byte(body), &v) != nil || v.Error != "" || v.Status != "" || len(v.Failure)+len(v.Events) > 0 {
		return ""
	}
	if len(v.Console) > 0 || v.Fallback.Truncated {
		return ""
	}
	if len(v.Result) == 0 && len(v.Refs) == 0 {
		for _, o := range v.Fallback.Outputs {
			if o.Saved == "" || (o.Tool != "io.read" && o.Tool != "read") {
				return ""
			}
			v.Refs = append(v.Refs, o.Saved)
		}
	}
	if len(v.Refs) == 0 {
		return ""
	}
	for _, ref := range v.Refs {
		if strings.TrimSpace(ref) == "" {
			return ""
		}
	}
	small, _ := json.Marshal(struct {
		Refs    []string `json:"saved_outputs"`
		Files   []string `json:"written_files,omitempty"`
		Preview string   `json:"earlier_result_excerpt,omitempty"`
	}{v.Refs, v.Files, excerptJSON(v.Result)})
	if len(small) >= len(body) {
		return ""
	}
	return string(small)
}

func excerptJSON(data []byte) string {
	if len(data) < 512 {
		return string(data)
	}
	return string(data[:256]) + "…" + string(data[len(data)-256:])
}

func successful(checks []model.CheckResult) bool {
	for _, c := range checks {
		if c.Exit != 0 {
			return false
		}
	}
	return true
}
