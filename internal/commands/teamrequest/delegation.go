// Purpose: Validate Swarm task lists and resolve handoffs before launching any child.
// Pattern: Request-scoped tool admission.
// Usage: The parent invokes Prepare with the available assignments and current slot budget.
// Related: internal/commands/teamrequest/swarm.go, internal/commands/teamrequest/assignments.go.
package teamrequest

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
)

const assignmentResult = `ToolResult<Record<number,{mode:"single"|"team";state:string}>>`

func (c *coordinator) definition() tool.Definition {
	free := c.free()
	fields := []tool.Parameter{
		{Name: "directory", Kind: tool.LiteralPath, MaxBytes: 4096, Description: "Optional child working directory under root. Created automatically. For files in the shared directory omit this and name them in objective."},
		{Name: "objective", Description: "Use the user's language. Include the deliverable, exact user-specified names and values, constraints and observable outcome. The child does not see the parent chat.", Kind: tool.Text, Required: true, MaxBytes: tool.MaxArgumentsBytes},
		{Name: "team", Description: "Initial equal peers (2 or more). Omit for Single.", Kind: tool.Integer, Min: 2, Max: 200},
		{Name: "share", Description: "Swarm shell or report references to grant this child.", Kind: tool.TextList, Max: 32, MaxBytes: 32},
	}
	if len(c.jobs) > len(c.activeIDs) {
		fields = append(fields, tool.Parameter{Name: "from", Kind: tool.Integer, Min: 1, Max: c.maxID, Description: "Settled task number for a handoff."})
	}
	if free > 1 {
		fields = append(fields, tool.Parameter{Name: "afterReport", Kind: tool.Integer, Min: 1, Max: free - 1, Description: "Start on a directed report from an earlier task in this call, or its successful completion. Omit after."})
		fields = append(fields, tool.Parameter{Name: "after", Kind: tool.Integer, Min: 1, Max: free - 1, Description: "Earlier task position in this call, starting at 1. Omit for independent work."})
	}
	description := "Children see contract and their own objective, not the chat. Put common requirements in contract once and exact specs and relative paths in each objective. Omit directory unless reserving a separate subtree. Set root only for a new project."
	if n := len(c.base.Images); n > 0 {
		description += fmt.Sprintf(" Forward selected attachments with share:[\"image:1\"] using image numbers 1–%d. Children receive only selected images.", n)
	}
	if len(c.jobs) > len(c.activeIDs) {
		description += " from starts a new session with the settled report."
	}
	return tool.Definition{Name: "delegate", Native: true, Effect: policy.Command,
		Description: description,
		ResultType:  assignmentResult,
		Parameters: []tool.Parameter{
			{Name: "contract", Kind: tool.Text, MaxBytes: tool.MaxArgumentsBytes, Description: "Shared names, formats or constraints for every task in this batch."},
			{Name: "root", Kind: tool.LiteralPath, MaxBytes: 4096, Description: "Only for a user-requested NEW project directory. Omit when assigning work in existing directories. Never repeat the workspace name."},
			{Name: "tasks", Kind: tool.ObjectList, Required: true, MinItems: 1, Max: free, Fields: fields}}}
}

type assignment struct {
	id, attempt                         int
	Members                             int
	Share                               []string
	shared                              bool
	Mode, Objective, Session, Directory string
	key                                 [32]byte
	After, AfterReport, From            int
	inputs                              []handoff
	recipients                          []int
	contract                            string
}

type batch struct {
	resume    bool
	amended   bool
	owner     *coordinator
	workspace *filesystem.Boundary
	round     int
	Tasks     []assignment
	contract  string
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
	root, valid := bindDirectory(values, "root", c.base.Session.ProjectRoot)
	if !valid {
		issues.Add("root", "relative project name without leading spaces, e.g. my-project. Omit for current workspace", "invalid directory")
	}
	tasks, _ := values["tasks"].([]tool.Values)
	for i, task := range tasks {
		selected, _ := task["share"].([]string)
		for _, ref := range selected {
			if imageIndex(ref, len(c.base.Images)) == -2 {
				issues.Add(tool.ItemField("tasks", i)+".share", "an available image number", "unknown image")
			}
		}

		if _, valid := bindDirectory(task, "directory", filepath.Join(c.base.Session.ProjectRoot, root)); !valid {
			issues.Add(tool.ItemField("tasks", i)+".directory", "a directory relative to root, without .. or surrounding spaces", "invalid directory")
		}
		if input, ok := task["afterReport"].(int); ok {
			if _, both := task["after"]; both || input > i {
				issues.Add(tool.ItemField("tasks", i)+".afterReport", "one earlier position, without after", "invalid dependency")
			}
		}
		if after, ok := task["after"].(int); ok && after > i {
			issues.Add(tool.ItemField("tasks", i)+".after", "an earlier task in this call or omit", "self or later task")
		}
		if from, ok := task["from"].(int); ok {
			source := c.jobs[from]
			if source == nil {
				issues.Add(tool.ItemField("tasks", i)+".from", "an existing board assignment", "unknown task")
				continue
			}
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
	values, err := tool.ValidateRelated(c.definition(), call.Arguments, c.checkTasks)
	if err != nil {
		return nil, err
	}
	tasks := values["tasks"].([]tool.Values)
	op := &batch{owner: c, round: c.submitted, Tasks: make([]assignment, len(tasks))}
	if contract, _ := values["contract"].(string); contract != "" {
		op.contract = c.base.Vault.Redact(contract)
	}
	var issues tool.ArgumentError
	for i, fields := range tasks {
		t := &op.Tasks[i]
		t.Objective = fields["objective"].(string)
		t.contract = op.contract
		t.From, _ = fields["from"].(int)
		t.After, _ = fields["after"].(int)
		t.AfterReport, _ = fields["afterReport"].(int)
		t.key = objectiveKey(t.Objective)
		t.Share, _ = fields["share"].([]string)
		for k, ref := range t.Share {
			if n := imageIndex(ref, len(c.base.Images)); n >= 0 {
				t.Share[k] = "image:" + c.base.Images[n].Digest
			}
		}
		t.Members, _ = fields["team"].(int)
		if t.Members == 0 {
			t.Mode = "single"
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
		c.resolveRetry(t, add)
		// At most 16 tasks. Compare against the prepared prefix without copying objectives.
		for j := 0; j < i; j++ {
			other := &op.Tasks[j]
			switch {
			case t.matches(other.key, other.Directory):
				add("objective", "distinct work", fmt.Sprintf("same as task %d", j+1))
			case t.id > 0 && (t.id == other.id || t.id == other.From) || other.id > 0 && other.id == t.From:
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

func (c *coordinator) resolveRetry(t *assignment, add func(string, string, string)) {
	for old := c.byObjective[bucket(t.key)]; old != nil; old = old.same {
		id := old.task
		same := t.matches(old.key, old.directory)
		if same && (t.From != id || old.mode == t.Mode) {
			if old.active() || c.reader != nil || old.started || old.mode != t.Mode {
				add("objective", "distinct work or use resume", fmt.Sprintf("already assigned on board as task %d", id))
				return
			}
			t.id = id
		}
	}
}

func (b *batch) Preparation() tool.Preparation {
	return tool.Preparation{Name: "delegate", Target: "Swarm"}
}
