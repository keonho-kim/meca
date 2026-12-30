// Purpose: Own child lifetimes, resource leases and reports.
// Pattern: Immediate batch admission and isolated child execution.
// Usage: Only the Swarm parent exposes batch.Execute.
// Related: internal/commands/teamrequest/scheduler.go, internal/commands/teamrequest/schedule.go, internal/runtime/workspace/team.go.
package teamrequest

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/runtime/admission"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type Worker struct {
	Store   Store
	Session sessionstate.Session
	Service *Service
	Finish  func(string) error
}

// Only settlement fields cross into the parent model. UI and handoff data
// belong to their respective consumers even on early waits and failures.
type report struct {
	Task      int      `json:"task"`
	Mode      string   `json:"mode"`
	Status    string   `json:"status"`
	Report    string   `json:"report,omitempty"`
	Resumable bool     `json:"resumable,omitempty"`
	Failure   *failure `json:"failure,omitempty"`

	Received   map[string]string `json:"-"`
	Session    string            `json:"-"`
	Warning    string            `json:"-"`
	Paths      []string          `json:"-"`
	seenPaths  map[string]bool
	settlement error
	ref        record.MessageReference
}

// A saved path has only one initially runnable root. A lower setting may
// serialize its descendants without making the saved outcome unreachable.
func (b *batch) stale() bool {
	slots := len(b.Tasks)
	if b.resume {
		slots = 1
	}
	return b.round != b.owner.submitted || slots > b.owner.free()
}

func (b *batch) Execute(ctx context.Context) (tool.Result, error) {
	if err := ctx.Err(); err != nil {
		return tool.Result{}, err
	}
	// Swarm controls run serially. Reject a stale operation even if it was prepared twice.
	c := b.owner
	c.mu.Lock()
	stale := b.stale()
	c.mu.Unlock()
	if stale {
		return tool.Result{}, fault.New(diag.FailedPrecondition, diag.SwarmBusy)
	}
	if b.workspace != nil {
		if err := b.prepareDirectories(ctx); err != nil {
			return tool.Result{}, err
		}
	}
	c.mu.Lock()
	if b.stale() {
		c.mu.Unlock()
		return tool.Result{}, fault.New(diag.FailedPrecondition, diag.SwarmBusy)
	}
	if err := b.plan(ctx); err != nil {
		c.mu.Unlock()
		return tool.Result{}, err
	}
	if c.done == nil {
		if c.requestCtx == nil {
			c.requestCtx = ctx
		}
		// Discovery runs lazily, after the delegate call may have returned.
		shareSkillPreview(c.requestCtx, &c.base)
		c.start(c.requestCtx)
	}
	c.submitted += len(b.Tasks)
	b.publishBatch()
	c.schedule(c.requestCtx)
	signal(c.admitted)
	// Return identifiers in submission order. A script may discard this
	// value. Completions belong to the next wait or parent decision.
	reports := make([]report, len(b.Tasks))
	for i, t := range b.Tasks {
		j := c.jobs[t.id]
		reports[i] = report{Task: t.id, Mode: j.mode, Status: j.status}
	}
	c.mu.Unlock()
	result, err := encodeReports(reports)
	if b.resume {
		// A resume may also admit prerequisites. Only the selected task is the target.
		result.Effect = &tool.Effect{Kind: "resumed", Target: "#" + strconv.Itoa(b.Tasks[len(b.Tasks)-1].id)}
	} else {
		result.Effect = &tool.Effect{Kind: "delegated", Count: uint32(len(reports))}
	}
	return result, err
}

func (c *coordinator) executeChild(ctx context.Context, o agentrequest.Options, row int, t assignment, out *report) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, release := workspacegate.Fork(ctx, &c.gate)
	defer release()
	if t.Directory != "" {
		var closeFiles func()
		ctx, closeFiles = workspacegate.BindDirectory(ctx, t.Directory)
		defer closeFiles()
	}
	images, err := c.attachments(ctx, &t)
	if err != nil {
		return err
	}
	o.Delegated = true
	o.InteractiveChild = c.base.SteeringReady != nil
	o.TeamSize = t.Members
	o.RestoreTeam = t.Session != ""
	w, err := c.service.Spawn(ctx, work.Task{ID: t.id, Attempt: t.attempt, Session: t.Session, Mode: t.Mode, Objective: o.Vault.Redact(t.Objective), Directory: t.Directory, Members: t.Members, Share: t.Share})
	if err != nil {
		return err
	}
	defer func() {
		if ctx.Err() != nil && out.Status != "completed" {
			out.Status = interruptedState(ctx)
		} else if err != nil {
			out.Status = "failed"
		}
		status := out.Status
		if finishErr := w.Finish(status); finishErr != nil {
			out.settlement = fault.New(diag.CompletionNotSaved, diag.SwarmNotSettled, finishErr)
			err = errors.Join(out.settlement, err)
			out.Status = "failed"
		}
	}()
	o.Meter = c.base.Meter.Child()
	out.Session = w.Session.ID
	ctx = host.PeerScope(ctx, w.Session.ID, w.Session.ID)
	o.Session, o.Store = w.Session, w.Store
	var scope string
	if t.Directory != "" {
		rel, cause := filepath.Rel(c.base.Session.ProjectRoot, t.Directory)
		if cause != nil {
			return cause
		}
		scope = filepath.ToSlash(rel)
		o.Session.ProjectRoot = t.Directory
		o.WorkDirectory = t.Directory
	}
	o.Images, o.PollSteering, o.SteeringReady = images, nil, nil
	live := childActivity{owner: c, slot: row}
	ctx = admission.Observe(ctx, func(phase string) { live.update("", phase, "") })
	if o.Board != nil {
		client := *o.Board
		client.Branch = w.Session.ID
		client.Status = c.workerStatus
		client.Task = t.id
		client.Delivered = c.delivered
		client.Scope = scope
		client.Inbox = nil
		client.Progress = func(author, title, notify string) { c.progress(row, author, title, notify) }
		o.Board = &client
		if t.Mode == "single" {
			o.Board, err = client.Join(ctx, w.Session.ID, "")
			if err != nil {
				return err
			}
			defer o.Board.Close()
			o.Board.ReportTitle = board.Title(o.Vault.Redact(t.Objective))
			live.author = o.Board.Name
			client.Progress(o.Board.Name, "", "")
		}
	}
	o.Text, err = c.service.childInput(ctx, t, scope, live.author)
	if err != nil {
		return err
	}
	o.ModelWaiting = func() {
		live.mu.Lock()
		defer live.mu.Unlock()
		if len(live.peers) == 0 {
			live.owner.phase(live.slot, "waiting", "")
		}
	}
	emit := func(e record.Event) error {
		out.observe(e, c)
		live.observe(e)
		return ctx.Err()
	}
	mode := work.Team
	if t.Mode == "single" {
		mode = work.Single
		local, cause := w.Service.NewTools(LocalOptions{Directory: t.Directory, Host: o.Host, Skills: o.Skills, Images: make(chan struct{}, 1)})
		if cause != nil {
			return cause
		}
		defer func() {
			if closeErr := local.Close(); closeErr != nil {
				out.Warning = "Tool cleanup: " + fault.PublicMessage(closeErr, o.Vault.Redact)
			}
		}()
		c.service.track(w.Session.ID, local)
		defer c.service.track(w.Session.ID, nil)
		o.Tools = local
	}
	ctx = record.WithAssignment(ctx, c.base.Session.ID+"/"+work.TaskKey(t.id), t.attempt+1, mode)
	res, err := executeMode(ctx, w.Service, mode, o, emit, func(peer string, source commandSource) { c.service.track(w.Session.ID+"/"+peer, source) })
	text, status := res.Text, res.Status
	out.ref = res.MessageRef
	if status == record.Answered && err == nil {
		out.Status = "completed"
	}
	out.Report = o.Vault.Redact(text)
	if out.Status != "completed" || out.Report != text || out.ref.Session != out.Session {
		out.ref = record.MessageReference{}
	}
	return err
}
