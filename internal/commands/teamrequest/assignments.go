// Purpose: Own child lifetimes, resource leases and reports.
// Pattern: Immediate batch admission and isolated child execution.
// Usage: Only the Swarm parent exposes batch.Execute.
// Related: internal/commands/teamrequest/scheduler.go, internal/commands/teamrequest/schedule.go, cmd/meca/team.go.
package teamrequest

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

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

type report struct {
	Received map[string]string `json:"received_through,omitempty"`
	Task     int               `json:"task"`
	Session  string            `json:"-"`
	Saved    int               `json:"savedTask,omitempty"`
	Mode     string            `json:"mode"`
	Status   string            `json:"status"`
	Report   string            `json:"report,omitempty"`
	Failure  *failure          `json:"failure,omitempty"`
	Warning  string            `json:"warning,omitempty"`
	Issues   *issues           `json:"issues,omitempty"`

	settlement error
	ref        record.MessageReference
	evidence   failure
	Paths      []string `json:"changed_files,omitempty"`
	seenPaths  map[string]bool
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
		shareSkillPreview(ctx, &c.base)
		if c.requestCtx == nil {
			c.requestCtx = ctx
		}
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
		j := &c.jobs[t.slot]
		reports[i] = report{Task: t.slot + 1, Mode: j.mode, Status: j.status}
	}
	c.mu.Unlock()
	return encodeReports(reports)
}

func (c *coordinator) executeChild(ctx context.Context, o agentrequest.Options, i int, t assignment, inputs []handoff, out *report) (err error) {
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
			out.Status = work.InterruptedState(c.requestCtx == nil || c.requestCtx.Err() == nil)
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
	o.Text, err = c.service.withReports(ctx, t.Objective, inputs)
	if err != nil {
		return err
	}
	var scope string
	if t.Directory != "" {
		rel, cause := filepath.Rel(c.base.Session.ProjectRoot, t.Directory)
		if cause != nil {
			return cause
		}
		scope = filepath.ToSlash(rel)
		o.Session.ProjectRoot = t.Directory
		o.WorkDirectory = t.Directory
		o.Text = "Your working directory is the assigned scope " + scope + "/. Resolve input and output paths from here, including follow-up changes. Do not repeat the scope prefix.\n" + o.Text
	}
	o.Text = fmt.Sprintf("Assignment %d. %s", i+1, o.Text)
	if t.Session != "" {
		o.Text = "Continue the existing task. Check partial effects before retrying. " + o.Text
	}
	if len(t.Share) > 0 {
		o.Text += "\nShared history refs: " + strings.Join(t.Share, ", ")
	}
	if len(t.recipients) > 0 {
		o.Text += fmt.Sprintf("\nSend the requested input as soon as ready with tools.swarm({action:\"report\",task,message}). Recipient task numbers: %v. Continue your own work.", t.recipients)
	}
	o.Images, o.PollSteering, o.SteeringReady = images, nil, nil
	live := childActivity{owner: c, slot: i}
	ctx = admission.Observe(ctx, func(phase string) { live.update("", phase, "") })
	if o.Board != nil {
		client := *o.Board
		client.Branch = w.Session.ID
		client.Task = i + 1
		client.Delivered = c.delivered
		client.Scope = scope
		client.Inbox = nil
		client.Progress = func(author, title, notify string) { c.progress(i, author, title, notify) }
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
	o.ModelWaiting = func() { live.waiting() }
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
	if t.id > 0 {
		ctx = record.WithAssignment(ctx, c.base.Session.ID+"/"+work.TaskKey(t.id), max(1, t.attempt+1), mode)
	} else {
		ctx = record.WithAssignment(ctx, w.Session.ID, 1, mode)
	}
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
