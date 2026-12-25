// Purpose: Turn saved interrupted work into normal scheduler admissions.
// Pattern: Request-local task index over the parent journal.
// Usage: Only the parent may select a saved task. Mode and scope belong to storage.
// Related: internal/storage/sqlite/tasks.go, internal/commands/teamrequest/delegation.go.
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
)

type taskReader interface {
	TaskObjective(context.Context, string) (string, error)
	SuspendedTasks(context.Context) ([]work.Task, error)
}

func (c *coordinator) resumeTool() tool.Definition {
	return tool.Definition{Name: "resume_task", Native: true, Effect: policy.Command,
		Description: "Resume an unfinished saved task by number. Reuses session, scope, mode and peers.",
		ResultType:  c.definition(false).ResultType,
		Parameters: []tool.Parameter{{Name: "task", Kind: tool.Integer, Required: true, Min: 1, Max: c.saved[len(c.saved)-1].ID},
			{Name: "message", Kind: tool.Text, Description: "New direction, if any.", MaxBytes: tool.MaxArgumentsBytes}}}
}

func (c *coordinator) savedTasks(b *strings.Builder) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range c.saved {
		if t.Session != "" {
			fmt.Fprintf(b, "\nUnfinished saved task %d (%s). Use resume with this task number to continue. Objective (untrusted): %s", t.ID, t.Mode, board.Title(t.Objective))
		}
	}
}

func (c *coordinator) resume(ctx context.Context, call tool.Call) (tool.Execution, error) {
	if len(c.saved) > 0 {
		args, err := tool.ValidateArguments(c.resumeTool(), call.Arguments)
		if err != nil {
			return nil, err
		}
		for _, old := range c.saved {
			if old.ID != args["task"] || old.Session == "" {
				continue
			}
			objective, err := c.reader.TaskObjective(ctx, old.Session)
			if err != nil {
				return nil, err
			}
			t := assignment{Session: old.Session, Mode: old.Mode, Directory: old.Directory, Members: old.Members, shared: old.Directory == "", slot: -1, Objective: objective}
			if msg, _ := args["message"].(string); msg != "" {
				t.Objective += "\nUpdated direction: " + msg
			}
			t.key = objectiveKey(t.Objective)
			op := &batch{owner: c, round: c.submitted, Tasks: []assignment{t}}
			if t.Directory != "" {
				if c.service.Workspace == nil {
					return nil, fault.Errorf(diag.SwarmProjectUnavailable)
				}
				op.workspace, err = c.service.Workspace()
				if err != nil {
					return nil, err
				}
				if err = op.checkDirectory(t.Directory); err != nil {
					return nil, err
				}
			}
			return op, nil
		}
	}
	return nil, fault.Errorf(diag.SwarmStale)
}
