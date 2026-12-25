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

func (c *coordinator) definition(resume bool) tool.Definition {
	free := c.free()
	fields := []tool.Parameter{
		{Name: "scope", Kind: tool.LiteralPath, MaxBytes: 4096, Description: "Exclusive relative working directory under root. Created automatically. Omit for shared work."},
		{Name: "objective", Description: "Use the user's language. Include the deliverable, exact user-specified names and values, constraints and observable outcome. The child does not see the parent chat.", Kind: tool.Text, Required: true, MaxBytes: tool.MaxArgumentsBytes},
		{Name: "team", Description: "Initial equal peers (2 or more). Omit for Single.", Kind: tool.Integer, Min: 2, Max: 200},
		{Name: "share", Description: "Swarm shell or report references to grant this child.", Kind: tool.TextList, Max: 32, MaxBytes: 32},
	}
	if resume {
		fields = append(fields, tool.Parameter{Name: "session", Description: "Resume only: copy a session ID and keep its mode. Omit from.", Kind: tool.SingleLineText, Max: 34})
	}
	if len(c.jobs) > len(c.activeSlots) {
		fields = append(fields, tool.Parameter{Name: "from", Kind: tool.Integer, Min: 1, Max: len(c.jobs), Description: "Finished board assignment number for a handoff. Omit session."})
	}
	if free > 1 {
		fields = append(fields, tool.Parameter{Name: "afterReport", Kind: tool.Integer, Min: 1, Max: free - 1, Description: "Start on a directed report from an earlier task in this call, or its successful completion. Omit after."})
		fields = append(fields, tool.Parameter{Name: "after", Kind: tool.Integer, Min: 1, Max: free - 1, Description: "Earlier task position in this call, starting at 1. Omit for independent work."})
	}
	description := "root and scope are relative directories. Omit both for the current workspace. Use paths relative to the child scope in all messages."
	if len(c.jobs) > len(c.activeSlots) {
		description += " Resume with session or hand off a settled task with from. Reuse checks."
	} else if resume {
		description += " Set the team size when resuming an older Team session."
	}
	return tool.Definition{Name: "delegate", Native: true, Effect: policy.Command,
		Description: description,
		ResultType:  `ToolResult<Record<number,{mode:"single"|"team";state:string}>>`,
		Parameters:  []tool.Parameter{{Name: "root", Kind: tool.LiteralPath, MaxBytes: 4096, Description: "Only for a user-requested NEW project directory. Omit when assigning work in existing directories. Never repeat the workspace name."}, {Name: "tasks", Kind: tool.ObjectList, Required: true, MinItems: 1, Max: free, Fields: fields}}}
}

type assignment struct {
	Members                             int
	Share                               []string
	shared                              bool
	Mode, Objective, Session, Directory string
	key                                 [32]byte
	After, AfterReport, From            int
	slot                                int
	input                               *handoff
	recipients                          []int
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
		if input, ok := task["afterReport"].(int); ok {
			if _, both := task["after"]; both || input > i {
				issues.Add(tool.ItemField("tasks", i)+".afterReport", "one earlier position, without after", "invalid dependency")
			}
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
	if call.Name == "swarm_wait" || call.Name == "stop" {
		return c.control(call)
	}
	if call.Name != "delegate" && call.Name != "resume_task" || c.service.Spawn == nil {
		return nil, fault.Errorf(diag.SwarmUnavailable)
	}
	if commands, ok := c.base.Tools.(tool.CommandExecutor); ok && commands.HasCommands() {
		return nil, fault.New(diag.FailedPrecondition, diag.SwarmCommandsActive)
	}
	if c.free() <= 0 {
		return nil, fault.New(diag.FailedPrecondition, diag.SwarmBusy)
	}
	if call.Name == "resume_task" {
		return c.resume(ctx, call)
	}
	values, err := tool.ValidateRelated(c.definition(true), call.Arguments, c.checkTasks)
	if err != nil {
		return nil, err
	}
	tasks := values["tasks"].([]tool.Values)
	op := &batch{owner: c, round: c.submitted, Tasks: make([]assignment, len(tasks))}
	var issues tool.ArgumentError
	for i, fields := range tasks {
		t := &op.Tasks[i]
		t.Objective = fields["objective"].(string)
		t.Session, _ = fields["session"].(string)
		t.From, _ = fields["from"].(int)
		t.After, _ = fields["after"].(int)
		t.AfterReport, _ = fields["afterReport"].(int)
		t.key = objectiveKey(t.Objective)
		t.slot = -1
		t.Share, _ = fields["share"].([]string)
		t.Members, _ = fields["team"].(int)
		if t.Members == 0 {
			t.Mode = c.defaultMode(t.Session)
		} else {
			t.Mode = "team"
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
				add("team", "preserve the original mode", "different mode on resume")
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
