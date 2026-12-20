// Purpose: Validate Swarm task lists and resolve handoffs before launching any child.
// Pattern: Request-scoped tool admission.
// Usage: The parent invokes Prepare with the available assignments and current slot budget.
// Related: internal/commands/teamrequest/swarm.go, internal/commands/teamrequest/assignments.go.
package teamrequest

import (
	"context"
	"fmt"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
)

func (c *coordinator) definition() tool.Definition {
	free := c.free()
	fields := []tool.Parameter{
		{Name: "scope", Kind: tool.LiteralPath, MaxBytes: 4096, Description: "Exclusive relative working directory under root. Created automatically. Omit for shared work."},
		{Name: "objective", Description: "Use the user's language. Include the deliverable, exact user-specified names and values, constraints and observable outcome. The child does not see the parent chat.", Kind: tool.Text, Required: true, MaxBytes: tool.MaxArgumentsBytes},
		{Name: "mode", Description: "Defaults to single for new work or the original mode on this board.", Kind: tool.Text, Values: []string{"single", "team"}, MaxBytes: 6},
		{Name: "session", Description: "Resume only: copy a session ID and keep its mode. Omit from.", Kind: tool.SingleLineText, Max: 34},
	}
	if len(c.jobs) > 0 {
		fields = append(fields, tool.Parameter{Name: "from", Kind: tool.Integer, Min: 1, Max: len(c.jobs), Description: "Finished board assignment number for a handoff. Omit session."})
	}
	if free > 1 {
		fields = append(fields, tool.Parameter{Name: "after", Kind: tool.Integer, Min: 1, Max: free - 1, Description: "Earlier task position in this call, starting at 1. Omit for independent work."})
	}
	description := "Only for requested work requiring action or inspection. Start independent tasks together. Returns immediately with assignment numbers. Give each writer a separate scope. Use codemode for shared files and wait for results."
	if c.Submitted() {
		description = "For new work omit session and from. Resume with session OR hand off with from. Assign only missing deliverables or proven defects. Prefer the existing owner for fixes. Reuse checks. Integrate shared files yourself."
	}
	return tool.Definition{Name: "delegate", Native: true, Effect: policy.Command,
		Description: description,
		ResultType:  "{task:number,session?:string, mode:string, status:string, report?:string, changed_files?:string[], failure?:object, issues?:object, warning?:string}[]",
		Parameters:  []tool.Parameter{{Name: "root", Kind: tool.LiteralPath, MaxBytes: 4096, Description: "Only for a user-requested NEW project directory. Omit when assigning work in existing directories. Never repeat the workspace name."}, {Name: "tasks", Kind: tool.ObjectList, Required: true, MinItems: 1, Max: free, Fields: fields}}}
}

type assignment struct {
	shared                              bool
	Mode, Objective, Session, Directory string
	key                                 [32]byte
	After, From                         int
	slot                                int
}

type batch struct {
	owner     *coordinator
	workspace *filesystem.Boundary
	round     int
	Tasks     []assignment
}

func (c *coordinator) ValidateCallArguments(call tool.Call, def tool.Definition) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if call.Name == "delegate" {
		_, err := tool.ValidateRelated(def, call.Arguments, c.checkTasks)
		return err
	}
	_, err := tool.ValidateArguments(def, call.Arguments)
	return err
}

func (c *coordinator) checkTasks(values tool.Values) tool.ArgumentError {
	var issues tool.ArgumentError
	if root, _ := values["root"].(string); !relativeDirectory(root) {
		issues.Add("root", "relative project name without leading spaces, e.g. my-project. Omit for current workspace", "invalid directory")
	}
	tasks, _ := values["tasks"].([]tool.Values)
	for i, task := range tasks {
		if scope, _ := task["scope"].(string); !relativeDirectory(scope) {
			issues.Add(tool.ItemField("tasks", i)+".scope", "a directory relative to root, without .. or surrounding spaces", "invalid directory")
		}
		if after, ok := task["after"].(int); ok && after > i {
			issues.Add(tool.ItemField("tasks", i)+".after", "an earlier task in this call or omit", "self or later task")
		}
		session, _ := task["session"].(string)
		if session != "" && !sessionstate.ValidID(session) {
			issues.Add(tool.ItemField("tasks", i)+".session", "a returned session ID", "invalid ID")
		}
		if from, ok := task["from"].(int); ok {
			if session != "" {
				issues.Add(tool.ItemField("tasks", i)+".session", "omit for a handoff", "present")
			}
			if from < 1 || from > len(c.jobs) {
				issues.Add(tool.ItemField("tasks", i)+".from", "an existing board assignment", "unknown task")
				continue
			}
			source := &c.jobs[from-1]
			if source.active() || source.status == "blocked" {
				issues.Add(tool.ItemField("tasks", i)+".from", "a finished board task", source.status)
			}
		}
	}
	return issues
}

func (c *coordinator) Prepare(ctx context.Context, _ policy.Scope, call tool.Call) (tool.Execution, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if call.Name == "wait" || call.Name == "stop" {
		return c.control(call)
	}
	if call.Name != "delegate" || c.service.Spawn == nil {
		return nil, fault.Errorf(diag.SwarmUnavailable)
	}
	if commands, ok := c.base.Tools.(tool.CommandExecutor); ok && commands.HasCommands() {
		return nil, fault.New(diag.FailedPrecondition, diag.SwarmCommandsActive)
	}
	if c.free() <= 0 {
		return nil, fault.New(diag.FailedPrecondition, diag.SwarmBusy)
	}
	values, err := tool.ValidateRelated(c.definition(), call.Arguments, c.checkTasks)
	if err != nil {
		return nil, err
	}
	tasks := values["tasks"].([]tool.Values)
	op := &batch{owner: c, round: c.submitted, Tasks: make([]assignment, len(tasks))}
	var issues tool.ArgumentError
	for i, fields := range tasks {
		t := &op.Tasks[i]
		t.Objective = fields["objective"].(string)
		t.Mode, _ = fields["mode"].(string)
		t.Session, _ = fields["session"].(string)
		t.From, _ = fields["from"].(int)
		t.After, _ = fields["after"].(int)
		t.key = objectiveKey(t.Objective)
		t.slot = -1
		if t.Mode == "" {
			t.Mode = c.defaultMode(t.Session)
		}

	}
	if err := op.planDirectories(values, tasks); err != nil {
		return nil, err
	}
	for i := range op.Tasks {
		t := &op.Tasks[i]
		add := func(field, expected, actual string) {
			issues.Add(tool.ItemField("tasks", i)+"."+field, expected, actual)
		}
		c.resolveSlot(t, add)
		// At most 16 tasks. Compare against the prepared prefix without copying objectives.
		for j := 0; j < i; j++ {
			other := &op.Tasks[j]
			switch {
			case t.matches(other.key, other.Directory):
				add("objective", "distinct work", fmt.Sprintf("same as task %d", j+1))
			case t.Session != "" && t.Session == other.Session:
				add("session", "one use per batch", fmt.Sprintf("also used by task %d", j+1))
			case t.slot >= 0 && t.slot == other.slot || t.From > 0 && t.From == other.slot+1 || other.From > 0 && other.From == t.slot+1:
				add("objective", "separate retries and handoffs", fmt.Sprintf("conflict with task %d", j+1))
			default:
				continue
			}
			break
		}
	}
	if err := issues.Err(); err != nil {
		return nil, err
	}
	return op, ctx.Err()
}

func (c *coordinator) defaultMode(session string) string {
	if session != "" {
		for i := range c.jobs {
			if c.jobs[i].session == session {
				return c.jobs[i].mode
			}
		}
	}
	return "single"
}

func (c *coordinator) resolveSlot(t *assignment, add func(string, string, string)) {
	for j := range c.jobs {
		old := &c.jobs[j]
		same := t.matches(old.key, old.directory)
		if t.Session != "" && old.session == t.Session {
			switch {
			case old.mode != t.Mode:
				add("mode", old.mode, "different mode on resume")
			case old.active():
				add("session", "a settled task", "active session")
			case old.status == "completed" && same:
				add("objective", "a new objective", "completed work")
			case old.status != "completed":
				t.slot = j
			}
		} else if same && (t.From != j+1 || old.mode == t.Mode) {
			if old.active() || old.session != "" || t.Session != "" || old.mode != t.Mode {
				add("objective", "distinct work or resume the original session", fmt.Sprintf("already assigned on board as task %d", j+1))
				return
			}
			t.slot = j
		}
	}
}

func (b *batch) Preparation() tool.Preparation {
	return tool.Preparation{Name: "delegate", Target: "Swarm"}
}
