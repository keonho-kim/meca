// Purpose: Inspect, wait and cancel commands through their existing registry ownership.
// Pattern: Joined command lifecycle.
// Usage: Tool calls observe job snapshots and never launch another waiter.
// Related: internal/tools/local/process/registry.go, internal/tools/local/process/state.go.
package process

import (
	"context"
	"sort"
	"time"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (r *Registry) Updates() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.updates == nil {
		r.updates = make(chan struct{}, 1)
	}
	return r.updates
}

func (r *Registry) notify() {
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case r.updates <- struct{}{}:
	default:
	}
}

func (r *Registry) lookup(id string) (*job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j := r.jobs[id]
	if j == nil {
		return nil, faults.Errorf(diagcatalog.ProcessUnknownOwnedCommandIdUseListCommand, id)
	}
	return j, nil
}

// Done closes after process exit, output archival and capture cleanup.
func (r *Registry) Done(id string) (<-chan struct{}, error) {
	j, err := r.lookup(id)
	if err != nil {
		return nil, err
	}
	return j.done, nil
}

func (r *Registry) Wait(ctx context.Context, id string, duration time.Duration) (State, error) {
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	j, err := r.lookup(id)
	if err != nil {
		return State{}, err
	}
	wake := tool.ObservationWake(ctx)
	// Finite observation windows, monitoring and stop must retain their normal
	// semantics. Only an explicit open-ended wait yields on contention.
	if duration < 0 && j.blocked != nil {
		select {
		case <-j.done:
		case <-ctx.Done():
			return State{}, ctx.Err()
		case <-wake:
		case <-j.blocked.Blocked():
			state := j.snapshot()
			state.Blocking = state.Status == "running"
			return state, ctx.Err()
		}
		return j.snapshot(), ctx.Err()
	}
	return j.snapshotAfter(ctx, duration, wake)
}

func (j *job) snapshotAfter(ctx context.Context, duration time.Duration, wake <-chan struct{}) (State, error) {
	err := waitDone(ctx, j.done, duration, wake)
	return j.snapshot(), err
}

func waitDone(ctx context.Context, done <-chan struct{}, duration time.Duration, wake <-chan struct{}) error {
	if duration == 0 {
		return ctx.Err()
	}
	select {
	case <-done:
		return nil
	default:
	}
	var timeout <-chan time.Time
	if duration > 0 {
		timer := time.NewTimer(duration)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-done:
		return nil
	case <-wake:
		return ctx.Err()
	case <-timeout:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Registry) Cancel(ctx context.Context, id string) (State, error) {
	j, err := r.lookup(id)
	if err != nil {
		return State{}, err
	}
	j.cancel()
	return j.snapshotAfter(ctx, DefaultWait, nil)
}

func (r *Registry) List() []State { return r.AppendStates(nil) }

// AppendStates snapshots references under the lock, then formats outside it.
func (r *Registry) AppendStates(states []State) []State {
	r.mu.Lock()
	var storage [MaxActive]*job
	jobs := storage[:0]
	for _, j := range r.jobs {
		jobs = append(jobs, j)
	}
	r.mu.Unlock()
	from := len(states)
	for _, j := range jobs {
		states = append(states, j.snapshot())
	}
	sort.Slice(states[from:], func(i, j int) bool { return states[from+i].ID < states[from+j].ID })
	return states
}

// ActiveID checks actual owned completion without allocating or reading output metadata.
func (r *Registry) ActiveID() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, j := range r.jobs {
		if j.service {
			continue
		}
		select {
		case <-j.done:
		default:
			return id
		}
	}
	return ""
}

func (r *Registry) Acknowledge(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j := r.jobs[id]; j != nil {
		select {
		case <-j.done:
			delete(r.jobs, id)
		default:
		}
	}
}
