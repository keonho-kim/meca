// Purpose: Parse team-only native arguments against the private immutable schemas.
// Pattern: Input boundary.
// Usage: The cooperative executor dispatches validated Arguments to membership and history operations.
// Related: internal/tools/team/catalog/catalog.go, internal/tools/team/coordination.go.
package catalog

import (
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/team/source"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Arguments struct {
	WaitMember string              `json:"member"`
	Path       string              `json:"path"`
	DependsOn  []int64             `json:"depends_on"`
	Finish     string              `json:"status"`
	Message    string              `json:"message"`
	Member     string              `json:"member_name"`
	Domain     string              `json:"domain"`
	WorkRef    int64               `json:"work_ref"`
	Domains    []source.WorkDomain `json:"domains"`
	Cursor     string              `json:"cursor"`
	Summary    string              `json:"summary"`
	Contract   string              `json:"contract"`
	Mentions   []string            `json:"mentions"`
	ReplyTo    int64               `json:"reply_to"`
	Paths      []string            `json:"paths"`
	Thread     int64               `json:"thread"`
	Forward    int64               `json:"forward"`
	Sequence   int64               `json:"sequence"`
	Index      bool                `json:"index"`
}

// Validate checks selectors before any peer operation, without unmarshalling
// message bodies into a second copy during pre-execution checks.
func Validate(call toolapi.Call) error {
	spec, ok := definition(call.Name)
	if !ok {
		return faults.Errorf(diagcatalog.CatalogUnknownCooperativeTool)
	}
	values, err := toolapi.ValidateRelated(spec, call.Arguments, func(values toolapi.Values) toolapi.ArgumentError {
		var issues toolapi.ArgumentError
		switch call.Name {
		case "read_team_messages":
			_, single := values["sequence"]
			_, thread := values["thread"]
			_, index := values["index"]
			if single && len(values) > 1 {
				issues.Add("sequence", "a single message without other selectors or cursor", "multiple selectors")
			} else if thread && index {
				issues.Add("thread", "a thread without index", "multiple selectors")
			}
		case "discuss":
			_, message := values["message"]
			_, forward := values["forward"]
			if message == forward {
				issues.Add("message", "either message or forward", "missing or conflicting content")
			}
			if to, _ := values["mentions"].([]string); forward && len(to) == 0 {
				issues.Add("mentions", "one or more teammates for a forward", "missing")
			}
		}
		return issues
	})
	if err == nil && call.Name == "wait" && len(values) != 1 {
		return faults.Errorf(diagcatalog.InvalidWaitSelector)
	}
	return err
}

func Parse(call toolapi.Call) (Arguments, error) {
	if err := Validate(call); err != nil {
		return Arguments{}, err
	}
	var input Arguments
	err := json.Unmarshal(call.Arguments, &input)
	return input, err
}
