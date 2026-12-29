// Purpose: Register bounded command ownership before admission and OS launch outside the registry lock.
// Pattern: Joined command lifecycle.
// Usage: Registry.Start reserves capacity and installs one completion worker.
// Related: internal/tools/local/process/registry.go, internal/tools/local/process/command_finish.go.
package process

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/admission"
	"github.com/keonho-kim/meca/internal/tools/searchbin"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

// Command holds launch inputs. Only the command text and directory enter job state.
type Command struct {
	ViewBytes              int
	Service                bool
	Search                 bool
	Directory, Text, Stdin string
	Env                    []string
}

// Start assigns an observable ID before acquiring any resource. A peer
// reservation or contested workspace may still be pending when Start returns.
func (r *Registry) Start(ctx context.Context, command Command, identity CallIdentity, admit func(context.Context) (func(), error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	r.mu.Lock()
	if r.availableLocked() == 0 {
		r.mu.Unlock()
		return "", faults.Errorf(diagcatalog.ProcessCommandCapacityReachedActiveUseListCommand, MaxActive)
	}
	owner := r.owner
	if owner == nil {
		owner = ctx
	}
	if err := owner.Err(); err != nil {
		r.mu.Unlock()
		return "", err
	}
	child, cancelCause := context.WithCancelCause(owner)
	cancel := func() { cancelCause(context.Cause(owner)) }
	id := "cmd_" + rand.Text()
	j := &job{service: command.Service, state: State{Service: command.Service, ID: id, CallID: identity.CallID, ExecutionID: identity.ExecutionID, ParentExecutionID: identity.ParentExecutionID, BatchID: identity.BatchID, Command: command.Text, Directory: command.Directory, Status: "waiting"}, started: time.Now(), done: make(chan struct{}), cancel: cancel}
	if !command.Service && (admit != nil || workspacegate.Bound(child)) {
		child, j.blocked = admission.Watch(child)
	}
	if admit == nil && !command.Search {
		j.launched = make(chan struct{})
	}
	j.stdout = &cappedOutput{directory: r.CaptureDirectory}
	j.stderr = &cappedOutput{directory: r.CaptureDirectory}
	if r.Services != nil {
		j.keep = make(chan handoff)
	}
	if r.jobs == nil {
		r.jobs = make(map[string]*job)
	}
	r.jobs[id] = j
	save := r.Save
	r.mu.Unlock()
	go r.launch(child, id, j, command, admit, save)
	if j.launched == nil {
		return id, nil
	}
	<-j.launched
	j.mu.Lock()
	defer j.mu.Unlock()
	return id, j.state.Failure
}

func (r *Registry) launch(ctx context.Context, id string, j *job, command Command, admit func(context.Context) (func(), error), save func(string, string, Output, error) error) {
	signaled := false
	launched := func() {
		if j.launched != nil && !signaled {
			close(j.launched)
			signaled = true
		}
	}
	defer launched()
	if j.launched != nil {
		parent := ctx
		ctx = admission.Observe(ctx, func(reason string) {
			launched()
			admission.Waiting(parent, reason)
		})
	}
	var release func()
	defer func() {
		if release != nil {
			release()
		}
		j.cancel()
		close(j.done)
		r.notify()
	}()
	var err error
	if command.Search {
		var releaseSearch func()
		releaseSearch, err = searchbin.Acquire(ctx)
		if err == nil {
			defer releaseSearch()
		}
	}
	var workspaceRelease func()
	if err == nil {
		workspaceRelease, err = workspacegate.Acquire(ctx)
		if err == nil {
			defer workspaceRelease()
		}
	}
	if err == nil && admit != nil {
		err = faults.Guard(func() error {
			var cause error
			release, cause = admit(ctx)
			return cause
		})
	}
	if err == nil {
		err = ctx.Err()
	}
	var pending startedCommand
	var service *service
	commandCtx := ctx
	if err == nil {
		if j.keep != nil {
			commandCtx, service = newService(ctx)
		}
		if err = ctx.Err(); err == nil {
			pending, err = start(commandCtx, command, j.stdout, j.stderr)
		}
		if err != nil && service != nil {
			service.unlink()
			service.cancel(err)
		}
	}
	if err != nil {
		output := Output{Status: diagcatalog.ExecutionFailed, ExitCode: -1}
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			output.Status = diagcatalog.Interrupted
			if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
				output.Status = diagcatalog.Timeout
			}
		}
		var archiveErr error
		if save != nil {
			archiveErr = faults.Guard(func() error { return save(id, j.state.Command, output, err) })
		}
		j.mu.Lock()
		j.finished = time.Now()
		j.state.Status = output.Status
		j.state.ExitCode = -1
		j.state.Failure = err
		if archiveErr != nil {
			j.state.Error = archiveErr.Error()
		}
		j.mu.Unlock()
		return
	}
	j.mu.Lock()
	j.state.Status = "running"
	j.mu.Unlock()
	// A declared read-only service owns its process until stopped but has
	// no workspace effects after launch. Unknown shell effects stay exclusive.
	releaseEffects := func() {
		workspaceRelease()
		if release != nil {
			release()
			release = nil
		}
	}
	if command.Service {
		releaseEffects()
	}
	launched()
	if service != nil {
		if r.transfer(ctx, commandCtx, j, service, pending.wait) {
			return
		}
		pending.wait = func() error { return service.err }
	}
	// The process has stopped mutating files before capture archival starts.
	wait := pending.wait
	pending.wait = func() error { err := wait(); releaseEffects(); return err }
	r.finish(ctx, id, j, pending, save)
}

func (r *Registry) availableLocked() int {
	active := 0
	for _, j := range r.jobs {
		select {
		case <-j.done:
		default:
			active++
		}
	}
	return max(0, MaxActive-active)
}

// Available is a planning hint; Start performs authoritative admission.
func (r *Registry) Available() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.availableLocked()
}
