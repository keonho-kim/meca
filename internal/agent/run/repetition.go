// Purpose: Detect repeated observations and compiler corrections across model turns.
// Pattern: Fixed-size request-local signatures.
// Usage: acceptCodeResult observes nested calls and finishCode delivers bounded corrective feedback.
// Related: internal/agent/run/code_result.go, internal/agent/run/codemode.go.
package run

import (
	"crypto/sha256"
	"encoding/json"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const repeatLimit = 6

type repetition struct {
	previous [32]byte
	repeats  int
	revision uint64
}

func (s *execution) observeRepetition(v validatedCall, content []byte, failure *fault.Failure) {
	state := s.code
	if state == nil {
		return
	}
	state.observed++
	name := v.call.Name
	// Polling, team coordination and arbitrary side effects may legitimately have identical replies.
	switch name {
	case "mcp":
		var op struct{ Action string }
		if json.Unmarshal(v.call.Arguments, &op) != nil {
			return
		}
		switch op.Action {
		case "list", "tools/list", "tools/search", "resources/list", "prompts/list":
		default:
			return
		}
	case "search_skills", "load_skill", "read_skill_file", "web_fetch":
	default:
		if failure == nil {
			return
		}
		// Each deferral means new public feedback arrived after this peer's decision.
		if name == "leave_team" && failure.Code == diag.TeamFeedbackPending {
			return
		}
	}
	if len(content) > 1<<20 {
		return
	}
	state.signature = callSignature(name, v.call.Arguments, content)
}

// IDs vary on every attempt. Only compare the operation and its outcome.
func callSignature(name string, args, outcome []byte) [32]byte {
	var sum [32]byte
	h := sha256.New()
	h.Write([]byte(name))
	h.Write([]byte{0})
	h.Write(args)
	h.Write([]byte{0})
	h.Write(outcome)
	h.Sum(sum[:0])
	return sum
}

func (s *execution) repeated(signature [32]byte) int {
	r := &s.repetition
	if signature == [32]byte{} {
		*r = repetition{}
		return 0
	}
	if signature != r.previous || r.revision != s.instructionRevision {
		*r = repetition{previous: signature, revision: s.instructionRevision}
	}
	r.repeats++
	return r.repeats
}
