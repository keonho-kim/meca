// Purpose: Reduce a committed script result to recoverable evidence for a later decision.
// Pattern: Stateless projection of a verified journal envelope.
// Usage: Both active and archived context can replace large successful observations.
// Related: internal/agent/context/archive.go, internal/agent/run/code_finish.go.
package context

import (
	"strings"

	json "github.com/goccy/go-json"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

// Trust only the runtime envelope, never keys in a script's returned JSON.
func archivedReceipt(body string, source *model.Message) []byte {
	e := source.Evidence
	if e != nil && !successful(e.Checks) {
		return nil
	}
	var v struct {
		Refs     []string `json:"saved_outputs"`
		Sources  []string `json:"sources"`
		Fallback struct {
			Outputs []struct {
				Saved  string `json:"saved_output"`
				Ref    string `json:"ref"`
				Tool   string `json:"tool"`
				Action string `json:"action"`
			} `json:"outputs"`
			Truncated bool `json:"truncated"`
		} `json:"fallback"`
		Preview string
		Console json.RawMessage `json:"console"`
		Files   []string        `json:"written_files"`
		Result  json.RawMessage `json:"result"`
		Status  string          `json:"status"`
		Error   string          `json:"error"`
		Failure json.RawMessage `json:"last_tool_failure"`
		Events  json.RawMessage `json:"observations"`
	}
	if json.Unmarshal([]byte(body), &v) != nil || v.Error != "" || v.Status != "" || len(v.Failure)+len(v.Events) > 0 || v.Fallback.Truncated {
		return nil
	}
	sequence := source.ResultSequence
	if sequence == 0 && (v.Preview != "" || len(v.Console) > 0) {
		return nil
	}
	var exits []int
	if len(v.Result)+len(v.Console)+len(v.Refs)+len(v.Sources) == 0 {
		// Only a complete batch of successful, journaled commands can
		// stand on its exit codes. Pending processes have no check.
		if e != nil && len(e.Checks) > 0 {
			if sequence <= 0 || len(body) <= tool.InlineEvidenceBytes || len(e.Checks) != len(e.Sources) || len(e.Checks) != len(v.Fallback.Outputs) {
				return nil
			}
			exits = make([]int, len(e.Checks)) // All exits verified zero above.
		}
		for i, o := range v.Fallback.Outputs {
			if o.Ref != "" {
				o.Saved = tool.RestoreCall(o.Ref)
			}
			// Older journals stored the operation in one field.
			read := o.Tool == "io" && o.Action == "read" || o.Tool == "io.read" || o.Tool == "read"
			if !read && (len(exits) == 0 || o.Saved != e.Sources[i]) {
				return nil
			}
			v.Refs = append(v.Refs, o.Saved)
		}
	}
	if len(v.Refs)+len(v.Sources) == 0 && (sequence == 0 || len(v.Result)+len(v.Console) == 0) {
		return nil
	}
	for _, ref := range v.Refs {
		if strings.TrimSpace(ref) == "" {
			return nil
		}
	}
	// The inner tool references do not restore a computed return value.
	// Keep the value intact unless its own committed event is reachable.
	var restore string
	if (len(v.Result) > tool.InlineEvidenceBytes || len(v.Console) > tool.InlineEvidenceBytes || v.Preview != "") && sequence > 0 {
		restore = tool.HistoryCall(sequence)
		// The enclosing event restores both channels. Preserve small
		// selected findings even alongside a verbose console log.
		v.Refs = nil
		// The whole script and the individual file selections have distinct
		// identities. An agent can recover a single file without the whole batch.
		if e == nil || len(e.Reads) < 2 || len(e.Reads) != len(v.Sources) || len(e.Writes)+len(e.Checks) != 0 {
			v.Sources = nil
		}
		if len(v.Result) > tool.InlineEvidenceBytes {
			v.Result = nil
		}
		if len(v.Console) > tool.InlineEvidenceBytes {
			v.Console = nil
		}
	}
	small, _ := json.Marshal(struct {
		Refs    []string        `json:"saved_outputs,omitempty"`
		Exits   []int           `json:"exit_codes,omitempty"`
		Files   []string        `json:"written_files,omitempty"`
		Result  json.RawMessage `json:"result,omitempty"`
		Console json.RawMessage `json:"console,omitempty"`
		Restore string          `json:"saved_result,omitempty"`
		Sources []string        `json:"sources,omitempty"`
	}{v.Refs, exits, v.Files, v.Result, v.Console, restore, v.Sources})
	return small
}
