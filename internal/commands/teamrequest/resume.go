// Purpose: Map durable tasks to live slots and reopen only unfinished prerequisites.
// Pattern: Scheduler adapter over a transactional task ledger.
// Usage: Parent decisions reference task numbers, never storage session IDs.
// Related: internal/runtime/task/plan.go, internal/commands/teamrequest/delegation.go.
package teamrequest

import (
	"context"
	"fmt"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/runtime/task"
)

func (b *batch) plan(ctx context.Context) error {
	c := b.owner
	if b.amended {
		t := b.Tasks[len(b.Tasks)-1]
		return c.reader.AmendTask(ctx, t.id, t.attempt, c.base.Vault.Redact(t.Objective))
	}
	if c.reader == nil || b.resume {
		return nil
	}
	tasks := make([]work.Task, len(b.Tasks))
	for i, t := range b.Tasks {
		tasks[i] = work.Task{ID: t.id, Mode: t.Mode, Members: t.Members, Directory: t.Directory, Shared: t.shared,
			Objective: c.base.Vault.Redact(t.Objective), Share: t.Share,
			Predecessor: max(t.After, t.AfterReport), AfterReport: t.AfterReport != 0}
		if t.From > 0 {
			tasks[i].Handoff = c.jobs[t.From-1].id
		}
	}
	if err := c.reader.Plan(ctx, tasks); err != nil {
		return err
	}
	for i, t := range tasks {
		b.Tasks[i].id = t.ID
	}
	return nil
}

func (c *coordinator) resumeTool() tool.Definition {
	maxID := 0
	for _, t := range c.saved {
		if t.State != "completed" {
			maxID = max(maxID, t.ID)
		}
	}
	return tool.Definition{Name: "resume_task", Native: true, Effect: policy.Command,
		Description: "Resume a saved task with its unfinished prerequisites.",
		ResultType:  assignmentResult,
		Parameters: []tool.Parameter{{Name: "task", Kind: tool.Integer, Required: true, Min: 1, Max: maxID},
			{Name: "message", Kind: tool.Text, Description: "New direction, if any.", MaxBytes: tool.MaxArgumentsBytes}}}
}

func (c *coordinator) savedTasks(b *strings.Builder) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range c.saved {
		if t.State == "completed" {
			fmt.Fprintf(b, "\nRecovered completed task %d. Its final report is %s%d. Reuse it.", t.ID, board.RefPrefix, t.Report)
			continue
		}
		if t.State == "reported" {
			continue
		}
		if t.Legacy {
			fmt.Fprintf(b, "\nLegacy task %d (%s), earlier stop intent unknown. Resume only on a clear user request. Objective (untrusted): %s", t.ID, t.Mode, board.Title(t.Objective))
			continue
		}
		fmt.Fprintf(b, "\nUnfinished saved task %d (%s). Objective (untrusted): %s", t.ID, t.Mode, board.Title(t.Objective))
		if t.Predecessor > 0 {
			fmt.Fprintf(b, " (after saved task %d)", t.Predecessor)
		}
	}
}

func (c *coordinator) resume(ctx context.Context, call tool.Call) (tool.Execution, error) {
	args, err := tool.ValidateArguments(c.resumeTool(), call.Arguments)
	if err != nil {
		return nil, err
	}
	id := args["task"].(int)
	if c.reader == nil || !c.canResume(id) {
		return nil, fault.Errorf(diag.SwarmStale)
	}
	path, err := task.Recover(ctx, c.reader, id)
	if err != nil {
		return nil, err
	}
	op := &batch{owner: c, round: c.submitted, resume: true}
	for i, old := range path {
		if !c.canResume(old.ID) {
			return nil, fault.Errorf(diag.SwarmBusy)
		}
		t := assignment{id: old.ID, attempt: old.Attempt, Session: old.Session, Mode: old.Mode, Directory: old.Directory, Members: old.Members, shared: old.Shared, slot: -1, Objective: old.Objective, Share: old.Share}
		if old.Legacy && t.Directory == "" {
			t.Directory = c.base.Session.ProjectRoot
		}
		if i > 0 {
			if old.AfterReport {
				t.AfterReport = i
			} else {
				t.After = i
			}
		}
		if old.Session == "" {
			for _, source := range []int{old.Predecessor, old.Handoff} {
				if source == 0 || i > 0 && source == path[i-1].ID {
					continue
				}
				parent, err := c.reader.LoadTask(ctx, source)
				if err != nil {
					return nil, err
				}
				if parent.Report > 0 {
					t.Share = append(t.Share, fmt.Sprintf("%s%d", board.RefPrefix, parent.Report))
				}
			}
		}
		for j := range c.jobs {
			if c.jobs[j].id == old.ID {
				t.slot = j
				break
			}
		}
		if old.ID == id {
			if msg, _ := args["message"].(string); msg != "" {
				op.amended = true
				t.Objective += "\nUpdated direction: " + msg
			}
		}
		t.key = objectiveKey(t.Objective)
		if t.Directory != "" {
			if c.service.Workspace == nil {
				return nil, fault.Errorf(diag.SwarmProjectUnavailable)
			}
			if op.workspace == nil {
				op.workspace, err = c.service.Workspace()
				if err != nil {
					return nil, err
				}
			}
			if err = op.checkDirectory(t.Directory); err != nil {
				return nil, err
			}
		}
		op.Tasks = append(op.Tasks, t)
	}
	return op, nil
}

func (c *coordinator) canResume(id int) bool {
	for _, t := range c.saved {
		if t.ID == id && t.State != "completed" {
			return true
		}
	}
	return false
}
