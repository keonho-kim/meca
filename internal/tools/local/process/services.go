// Purpose: Retain explicitly requested processes until their conversation closes.
// Pattern: Transfer the existing process waiter, never restart a command or signal a supplied PID.
// Usage: A root executor shares Services with its own Team and Swarm workers.
// Related: internal/tools/local/process/command_start.go, internal/tools/local/command_control.go.
package process

import (
	"context"
	"errors"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"os/exec"
	"sync"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// Services belongs to one open conversation. Only explicit handoffs enter this map.
type Services struct {
	mu     sync.Mutex
	jobs   map[string]*service
	closed bool
}

type service struct {
	cancel  context.CancelCauseFunc
	unlink  func() bool
	done    chan struct{}
	err     error
	label   string
	started time.Time
}

func newService(owner context.Context) (context.Context, *service) {
	// A retained process must not pin the caller's context, model or journal.
	ctx, cancel := context.WithCancelCause(context.Background())
	stop := context.AfterFunc(owner, func() { cancel(context.Cause(owner)) })
	return ctx, &service{cancel: cancel, unlink: stop, done: make(chan struct{})}
}

type handoff struct {
	label  string
	result chan error
}

func (s *service) reap(ctx context.Context, wait func() error) {
	s.err = wait()
	if ctx.Err() != nil && s.err != nil {
		s.err = context.Cause(ctx)
	}
	close(s.done)
}

// Keep the same OS waiter. Completing the foreground job releases the
// workspace, peer reservations and request-scoped capture storage.
func (r *Registry) transfer(owner, processCtx context.Context, j *job, s *service, wait func() error) bool {
	go s.reap(processCtx, wait)
	for {
		select {
		case <-s.done:
			s.unlink()
			s.cancel(nil)
			return false
		case request := <-j.keep:
			if !r.Services.adopt(owner, j, s, request.label) {
				request.result <- fault.Errorf(diag.CommandKeepUnavailable)
				continue
			}
			err := errors.Join(j.stdout.release(), j.stderr.release())
			r.mu.Lock()
			delete(r.jobs, j.state.ID)
			r.mu.Unlock()
			if err != nil {
				s.cancel(nil)
				<-s.done
			}
			request.result <- err
			return true
		}
	}
}

func (pool *Services) adopt(ctx context.Context, j *job, s *service, label string) bool {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	pool.prune()
	select {
	case <-s.done:
		return false
	default:
	}
	if pool.closed || len(pool.jobs) >= MaxActive || ctx.Err() != nil || !s.unlink() {
		return false
	}
	s.unlink = nil
	s.label, s.started = label, j.started
	if pool.jobs == nil {
		pool.jobs = make(map[string]*service)
	}
	pool.jobs[j.state.ID] = s
	return true
}

func (r *Registry) Keep(ctx context.Context, id, label string) error {
	j, err := r.lookup(id)
	if err != nil {
		return err
	}
	j.mu.Lock()
	running := j.state.Status == "running" && j.keep != nil
	j.mu.Unlock()
	if !running {
		return fault.Errorf(diag.CommandKeepUnavailable)
	}
	transfer := handoff{label: label, result: make(chan error)}
	select {
	case j.keep <- transfer:
		if err := <-transfer.result; err != nil {
			return err
		}
		<-j.done
		return nil
	case <-j.done:
		return fault.Errorf(diag.CommandKeepUnavailable)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Services) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		select {
		case <-j.done:
		default:
			return true
		}
	}
	return false
}

func (s *Services) prune() {
	for id, job := range s.jobs {
		select {
		case <-job.done:
			delete(s.jobs, id)
		default:
		}
	}
}

func (s *Services) Close() {
	s.mu.Lock()
	jobs := s.jobs
	s.closed = true
	s.jobs = nil
	s.mu.Unlock()
	for _, j := range jobs {
		j.cancel(nil)
	}
	for _, j := range jobs {
		<-j.done
	}
}

func (s *Services) List() []State {
	s.mu.Lock()
	defer s.mu.Unlock()
	var states []State
	for id, j := range s.jobs {
		state := j.snapshot(id)
		if state.Status == "running" {
			states = append(states, state)
		}
	}
	return states
}

func (s *service) snapshot(id string) State {
	state := State{ID: id, Status: "running", Command: s.label, ElapsedMillis: time.Since(s.started).Milliseconds()}
	select {
	case <-s.done:
		state.Status = "exited"
		if s.err != nil {
			var exit *exec.ExitError
			if errors.Is(s.err, context.Canceled) {
				state.Status = "interrupted"
				state.ExitCode = -1
			} else if errors.As(s.err, &exit) {
				state.ExitCode = exit.ExitCode()
			} else {
				state.Status = "execution_failed"
				state.ExitCode = -1
			}
		}
	default:
	}
	return state
}

// Control never holds the pool lock during a wait.
func (s *Services) Control(ctx context.Context, id string, stop bool, duration time.Duration) (State, bool, error) {
	s.mu.Lock()
	j := s.jobs[id]
	s.mu.Unlock()
	if j == nil {
		return State{}, false, nil
	}
	wake := tool.ObservationWake(ctx)
	if stop {
		wake = nil
		j.cancel(nil)
		duration = DefaultWait
	}
	if err := waitDone(ctx, j.done, duration, wake); err != nil {
		return State{}, true, err
	}
	return j.snapshot(id), true, nil
}
