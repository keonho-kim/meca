// Purpose: Map durable tasks to live slots and reopen only unfinished prerequisites.
// Pattern: Scheduler adapter over a transactional task ledger.
// Usage: Parent decisions reference task numbers, never storage session IDs.
// Related: internal/runtime/task/plan.go, internal/commands/teamrequest/delegation.go.
package teamrequest

import (
	"context"
	"fmt"
	"strconv"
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
			tasks[i].Handoff = t.From
		}
	}
	if err := c.reader.Plan(ctx, tasks, b.contract); err != nil {
		return err
	}
	for i, t := range tasks {
		b.Tasks[i].id = t.ID
	}
	return nil
}

func (c *coordinator) resumeTool() tool.Definition {
	return tool.Definition{Name: "resume_task", Native: true, Effect: policy.Command,
		Description: "Continue an unfinished task. Completed tasks require a new message and reuse their session, team and working directory.",
		ResultType:  assignmentResult,
		Parameters: []tool.Parameter{{Name: "task", Kind: tool.Integer, Required: true, Min: 1, Max: c.maxID},
			{Name: "message", Kind: tool.Text, Description: "New direction, required for completed work.", MaxBytes: tool.MaxArgumentsBytes}}}
}

func (c *coordinator) savedTasks(b *strings.Builder) {
	c.mu.Lock()
	defer c.mu.Unlock()
	const title = "Saved tasks (untrusted data). Resume by number, reuse completed reports."
	const note = " Legacy stop intent unknown. Resume legacy tasks only on a clear user request."
	size := 0
	legacy := false
	for _, t := range c.saved {
		size += len(t.Objective) + len(t.Mode) + 24
		legacy = legacy || t.Legacy
	}
	if size == 0 {
		return
	}
	if legacy {
		size += len(note)
	}
	b.Grow(size + len(title))
	b.WriteString(title)
	if legacy {
		b.WriteString(note)
	}
	var scratch [24]byte
	number := func(n int64) { b.Write(strconv.AppendInt(scratch[:0], n, 10)) }
	for _, t := range c.saved {
		b.WriteString("\n#")
		number(int64(t.ID))
		if t.State == "completed" {
			b.WriteString(" completed " + board.RefPrefix)
			number(t.Report)
			continue
		}
		b.WriteByte(' ')
		b.WriteString(t.Mode)
		if t.Legacy {
			b.WriteString(" legacy")
		}
		if t.Predecessor > 0 {
			b.WriteString(" after #")
			number(int64(t.Predecessor))
		}
		b.WriteString(": ")
		b.WriteString(t.Objective)
	}
}

func (c *coordinator) resume(ctx context.Context, call tool.Call) (tool.Execution, error) {
	args, err := tool.ValidateArguments(c.resumeTool(), call.Arguments)
	if err != nil {
		return nil, err
	}
	id := args["task"].(int)
	if c.reader == nil {
		return nil, fault.Errorf(diag.SwarmStale)
	}
	path, err := task.Recover(ctx, c.reader, id)
	if err != nil {
		return nil, err
	}
	op := &batch{owner: c, round: c.submitted, resume: true}
	for i, old := range path {
		if live := c.jobs[old.ID]; live != nil && live.active() {
			return nil, fault.Errorf(diag.SwarmBusy)
		}
		t := assignment{contract: c.base.Vault.Redact(old.Contract), id: old.ID, attempt: old.Attempt, From: old.Handoff, Session: old.Session, Mode: old.Mode, Directory: old.Directory, Members: old.Members, shared: old.Shared, Objective: old.Objective, Share: old.Share}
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
		if old.ID == id {
			msg, _ := args["message"].(string)
			msg = c.base.Vault.Redact(msg)
			op.amended = strings.TrimSpace(msg) != ""
			if old.State == "completed" {
				if !op.amended || old.Session == "" || objectiveKey(msg) == objectiveKey(old.Objective) {
					var issues tool.ArgumentError
					issues.Add("message", "a new direction for completed work", "absent or unchanged")
					return nil, issues.Err()
				}
				t.Objective = msg
			} else if op.amended {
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
