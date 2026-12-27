// Purpose: Expose concurrency-controlled delegation to the parent model only.
// Pattern: Request-scoped tool adapter.
// Usage: TUI, server and one-shot entry points choose Swarm for an enabled session.
// Related: internal/commands/teamrequest/delegation.go, cmd/meca/team.go.
package teamrequest

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/agent/run"
	session "github.com/keonho-kim/meca/internal/agent/session"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/runtime/task"
	"github.com/keonho-kim/meca/internal/skills/instruction"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type coordinator struct {
	// mu protects assignments, admission and undelivered reports. publishing
	// serializes public progress, including events coming directly from peers.
	mu           sync.Mutex
	completed    []report
	changed      chan struct{}
	admitted     chan struct{}
	requestCtx   context.Context
	shutdown     context.CancelFunc
	stopped      chan struct{}
	settlement   error
	pressureWait bool
	publishing   sync.Mutex
	receiving    map[int]time.Time
	submitted    int
	activeIDs    []int
	done         chan completion
	children     sync.WaitGroup
	pressure     func() (bool, error)
	jobs         map[int]*job
	byObjective  map[[8]byte]*job
	maxID        int
	saved        []work.Task
	reader       task.Ledger
	service      *Service
	base         agentrequest.Options
	gate         workspacegate.Gate
}

func (s *Service) Swarm(ctx context.Context, o agentrequest.Options) (session.Request, error) {
	if o.Meter == nil {
		o.Meter = usage.New(time.Now())
	}
	limit := o.Config.SwarmConcurrency
	if limit < 1 || limit > config.MaxSwarmConcurrency {
		limit = config.DefaultSwarmConcurrency
	}
	o.Config.SwarmConcurrency = limit
	parent := &coordinator{service: s}
	if repo, ok := o.Store.(task.Ledger); ok {
		tasks, err := repo.SuspendedTasks(ctx)
		if err != nil {
			return session.Request{}, err
		}
		// Resume loads the full objective through the ledger only after selection.
		for i := range tasks {
			tasks[i].Objective = board.Title(tasks[i].Objective)
		}
		parent.maxID, err = repo.LastTaskID(ctx)
		if err != nil {
			return session.Request{}, err
		}
		parent.saved = tasks
		parent.reader = repo
	}
	o.EncodingBudget = run.NewEncodingBudget()
	req := agentrequest.New(o)
	parent.base = o
	if o.Board.Shared() {
		o.Board.Status = parent.channelStatus
		o.Board.Sent = parent.sent
		req.Runner.ContextObservations = func(messages []model.Message) model.WorkView {
			return model.WorkView{Text: parent.observations(messages)}
		}
	}

	req.Runner.Delegation = parent
	req.Runner.DiscoverSkills = nil
	req.Runner.SkillReads = nil
	req.LoadPrompts = func() (prompt.Templates, error) {
		p := prompt.DefaultsFor(prompt.Swarm)
		var err error
		if s.LoadSwarm != nil {
			p, err = s.LoadSwarm()
		}
		p.System += fmt.Sprintf("\nConcurrent assignments: %d.", limit)
		return p, err
	}
	return req, nil
}

type job struct {
	handoff
	mode, directory           string
	row, predecessor          int
	stopping, shared, started bool
	key                       [32]byte
	same                      *job
	batchIDs                  []int
	queued                    *assignment
	cancel                    context.CancelCauseFunc
}

func (c *coordinator) Ready() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settlement != nil || len(c.activeIDs) == 0 && len(c.completed) > 0
}

func (c *coordinator) BindParent(ctx context.Context) (context.Context, func()) {
	c.requestCtx = ctx
	return workspacegate.Fork(ctx, &c.gate)
}

func (c *coordinator) Pending() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.activeIDs) > 0 || len(c.completed) > 0
}
func (c *coordinator) free() int {
	return c.base.Config.SwarmConcurrency - len(c.activeIDs)
}

// Definitions is the complete parent capability set, including after all
// children finish. Status and messages share the separate channel binding.
func (c *coordinator) Definitions() []tool.Definition {
	c.mu.Lock()
	defer c.mu.Unlock()
	tools := make([]tool.Definition, 0, 4)
	if c.free() > 0 {
		tools = append(tools, c.definition())
		if c.reader != nil && c.maxID > 0 {
			tools = append(tools, c.resumeTool())
		}
	}
	// A script can create work before its final wait. Check the live state
	// when executing the wait, not when describing the initial script.
	tools = append(tools, tool.Definition{Name: "swarm_wait", Native: true, ResultType: "never", Effect: policy.Command, Description: "End the script and request the next completion before the whole batch settles."})
	if len(c.activeIDs) > 0 || len(c.completed) > 0 {
		tools = append(tools, tool.Definition{Name: "stop", Native: true, ResultType: "never", Effect: policy.Command, Description: "Stop one pending assignment and await resource release. Existing changes remain.", Parameters: []tool.Parameter{{Name: "task", Required: true, Kind: tool.Integer, Min: 1, Max: c.maxID, Description: "The original task number, including after resume."}}})
	}
	return tools
}

func (c *coordinator) ForwardSkill(doc instruction.Document) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !slices.ContainsFunc(c.base.SkillReads, func(v instruction.Document) bool { return v.ID == doc.ID }) {
		c.base.SkillReads = append(c.base.SkillReads, doc)
	}
}
