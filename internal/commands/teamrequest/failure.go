// Purpose: Collect redacted handoff and failure evidence for the parent without copying child transcripts.
// Pattern: Per-child event reduction.
// Usage: The scheduler attaches evidence to reports before releasing the child.
// Related: internal/commands/teamrequest/assignments.go, internal/commands/teamrequest/schedule.go.
package teamrequest

import (
	"fmt"

	"github.com/keonho-kim/meca/internal/agent/record"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

type issues struct {
	Contention   int `json:"conflicts,omitempty"`
	ToolFailures int `json:"tool_failures,omitempty"`
	CommandExits int `json:"nonzero_exits,omitempty"`

	Last string `json:"last_issue,omitempty"`
}

type failure struct {
	Code            string `json:"code"`
	Message         string `json:"message"`
	Tool            string `json:"last_failed_tool,omitempty"`
	ToolCode        string `json:"last_tool_code,omitempty"`
	LastIssue       string `json:"last_tool_error,omitempty"`
	Failures        int    `json:"tool_failures,omitempty"`
	ExitCode        *int   `json:"last_exit_code,omitempty"`
	EffectsPossible bool   `json:"effects_possible"`
}

func (r *report) observe(e record.Event, c *coordinator) {
	f := &r.evidence
	if op := e.Operation; op != nil {
		for _, change := range op.Changes {
			for _, path := range []string{change.Path, change.Destination} {
				if path == "" {
					continue
				}
				path = c.base.Vault.Redact(path)
				if r.seenPaths[path] {
					continue
				}
				if r.seenPaths == nil {
					r.seenPaths = make(map[string]bool)
				}
				r.seenPaths[path] = true
				r.Paths = append(r.Paths, path)
			}
		}
		if process := op.Process; process != nil && process.Status == "exited" {
			f.ExitCode = new(process.ExitCode)
		}
		if op.Started || len(op.Changes) > 0 {
			f.EffectsPossible = true
		}
	}
	if diag.IsCoordination(e.ErrorCode) {
		if r.Issues == nil {
			r.Issues = &issues{}
		}
		r.Issues.Contention++
		return
	}
	if e.ErrorCode == diag.BatchNotExecuted {
		return
	}
	name := ""
	if e.Call != nil {
		name = e.Call.Name
	}
	if e.Kind == "command_finished" {
		name = "execute_command"
	}
	failed := e.ToolPhase() == record.ToolFailed
	exited := e.Operation != nil && e.Operation.Process != nil && e.Operation.Process.Status == "exited" && e.Operation.Process.ExitCode != 0
	if failed || exited {
		if r.Issues == nil {
			r.Issues = &issues{}
		}
		if exited {
			r.Issues.CommandExits++
			r.Issues.Last = fmt.Sprintf("command exited %d", e.Operation.Process.ExitCode)
		} else {
			r.Issues.ToolFailures++
			r.Issues.Last = c.base.Vault.Redact(name + " " + e.ErrorCode)
		}
	}
	if e.Call == nil || !failed {
		return
	}
	f.Failures++
	f.Tool = c.base.Vault.Redact(e.Call.Name)
	f.ToolCode = e.ErrorCode
	f.LastIssue = c.base.Vault.Redact(e.Text)
	if op := e.Operation; op != nil && op.Failure != nil && e.Kind == "command_finished" {
		f.ToolCode = op.Failure.Code
		f.LastIssue = c.base.Vault.Redact(op.Failure.Error())
	}
}
