// Purpose: Execute native tasks under a process-owned lifetime and confirm their terminal persistence.
// Pattern: Joined request lifecycle with one durable completion boundary.
// Usage: Start launches one request; observer disconnect never cancels engine work.
// Related: internal/commands/server/tasks.go, internal/commands/server/completion.go.
package server

import (
	"context"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

func (s *Service) launch(c *Conversation, task receipt.Task, submission input.Request, release func(), hostContext *host.Context) (receipt.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctx.Err() != nil {
		return receipt.Task{}, faults.New(diagcatalog.Unavailable, diagcatalog.ServerServerShutDownAfterAdmissionQueryThe)
	}
	model, err := c.Model.Borrow()
	if err != nil {
		return receipt.Task{}, err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	mode := submission.ExecutionMode(c.Mode)
	r := &request{releaseCapacity: release, mode: mode, compactOnly: submission.CompactOnly, originals: make(map[string]*draftOriginal), started: time.Now(), task: task, cancel: cancel, steeringReady: make(chan struct{}, 1), drafts: map[string]*draftState{}, model: model, conversation: c}
	r.meter = usage.New(r.started)
	r.task.Status = "running"
	r.task.Persistence = receipt.PersistencePending
	s.requests.register(r)
	options := agentrequest.Options{Meter: r.meter, Host: hostContext, Runtime: c.Runtime, Generator: model.Generator()}
	options.BindInput(ctx, submission, nil)
	options.Config = s.currentConfig()
	options.PollSteering = func() []string { return s.pollSteering(r) }
	options.SteeringReady = r.steeringReady
	s.publish(Event{Task: task.ID, Record: eventKind("request_started")})
	s.workers.Add(1)
	go s.execute(ctx, r, c, options)
	return r.task, nil
}

func (s *Service) execute(ctx context.Context, r *request, c *Conversation, options agentrequest.Options) {
	defer s.workers.Done()
	defer r.releaseCapacity()
	defer func() {
		if err := r.closeDrafts(); err != nil {
			s.mu.Lock()
			s.closeErr = errors.Join(s.closeErr, err)
			s.mu.Unlock()
		}
	}()
	gate := s.options.Effects
	if gate == nil {
		gate = &s.workspace
	}
	ctx, releaseWorkspace := workspacegate.Bind(ctx, gate)
	defer releaseWorkspace()
	defer r.cancel()
	defer r.model.Close()
	ctx = diagnostics.WithRedactor(ctx, options.Vault.Redact)
	ctx = diagnostics.WithFields(ctx, "component", "server", "task_id", r.task.ID, "session_id", r.task.Session)
	ctx = host.WithScope(ctx, host.Scope{Workspace: s.options.WorkspaceID, Session: r.task.Session, Task: r.task.ID})
	diagnostics.Log(ctx, diagcatalog.RequestStarted)
	emit := func(e record.Event) error { s.emit(r, e); return nil }
	var result run.Result
	err := faults.Guard(func() error {
		if reader, ok := c.History.(usageReader); ok {
			baseline, err := reader.TokenUsage(ctx, r.task.Session)
			if err != nil {
				return err
			}
			s.mu.Lock()
			r.baseline = &baseline
			s.mu.Unlock()
		}
		if options.Host != nil && options.Host.ToolVersion != "" {
			if s.options.BindTools == nil {
				return faults.New(diagcatalog.Unavailable, diagcatalog.HostUnavailable)
			}
			var err error
			options.Tools, err = s.options.BindTools(ctx, *options.Host, options.Tools)
			if err != nil {
				return err
			}
		}
		if r.mode == work.Swarm {
			options.ChildUsageChanged = func(final bool) { s.progress(r, eventKind("usage_progress"), final) }
			options.AssignmentsChanged = func(update work.AssignmentUpdate) {
				s.mu.Lock()
				defer s.mu.Unlock()
				if !s.closed {
					s.publish(Event{Session: options.Session.ID, Task: r.task.ID, Record: eventKind("swarm_changed"), Assignments: &update})
				}
			}
		}
		var err error
		result, err = teamrequest.Execute(ctx, c.Team, r.mode, options, emit)
		return err
	})
	task, retired := s.completeRequest(ctx, r, result, err, options.Vault.Redact)
	if s.options.OnFinished != nil {
		s.options.OnFinished(task)
	}
	for _, old := range retired {
		if err := s.closeReadersAndConversation(old); err != nil {
			s.mu.Lock()
			s.closeErr = errors.Join(s.closeErr, err)
			s.mu.Unlock()
		}
	}
}
