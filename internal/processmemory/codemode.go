// Purpose: Admit JavaScript workers without waiting on retained context.
// Pattern: Atomic category and process reservations with cancellable wakeups.
// Usage: Charge one heap before launch and release after the process exits.
// Related: internal/processmemory/aggregate.go, internal/tools/codemode/workerd/process.go.
package processmemory

import (
	"context"
	"github.com/keonho-kim/meca/internal/runtime/admission"
	"os"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const CodeBytes int64 = 256 << 20
const IsolateBytes = 64 << 20

// Sample before user code runs. RSS includes shared pages, so use this as
// headroom for concurrency, never as a hard bound on a single worker.
func ObserveWorker(child *os.Process) {
	n, err := residentBytes(child.Pid)
	if err != nil || n == 0 {
		return
	}
	b := processBudget()
	b.mu.Lock()
	b.baseline = int64(n)
	b.mu.Unlock()
}

func (b *aggregateBudget) available() int64 {
	return min(b.limit-b.used, b.limit-b.limit/8-b.working)
}

// CodePressure is an admission hint, not a reservation. A lone child can
// always attempt to make progress even when extra concurrency would not fit.
func CodePressure() bool {
	b := processBudget()
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.heaps+IsolateBytes > CodeBytes || b.available() < IsolateBytes+b.baseline
}

// CodeCapacityChange wakes queued Swarm admissions when reserved bytes return.
// OS pressure has no corresponding lease and uses the scheduler's fallback timer.
func CodeCapacityChange() <-chan struct{} {
	b := processBudget()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.heaps+IsolateBytes <= CodeBytes && b.available() >= IsolateBytes+b.baseline {
		return nil
	}
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	return b.changed
}

func AcquireCode(ctx context.Context, heap int64) (func(), error) {
	return processBudget().acquireCode(ctx, heap)
}

func (b *aggregateBudget) acquireCode(ctx context.Context, heap int64) (func(), error) {
	limit := CodeBytes
	if admission.ReserveControl(ctx) {
		limit -= IsolateBytes
	}
	if heap < 1 || heap > limit {
		return nil, fault.New(diag.ResourceExhausted, diag.ProcessMemoryLimit)
	}
	notified := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b.mu.Lock()
		if b.err != nil {
			b.mu.Unlock()
			return nil, b.err
		}
		charge := heap + b.baseline
		if b.heaps == 0 && b.available() < charge {
			charge = heap
		}
		if b.heaps+heap <= limit && b.available() >= charge {
			b.heaps += heap
			b.inFlight += charge
			_ = b.adjust(charge, true)
			b.mu.Unlock()
			return sync.OnceFunc(func() {
				b.mu.Lock()
				b.heaps -= heap
				b.inFlight -= charge
				_ = b.adjust(-charge, true)
				b.mu.Unlock()
			}), nil
		}
		// Retained histories may belong to this very caller. Only wait for
		// independent, already executing work which can return enough bytes.
		if b.available()+b.inFlight < heap {
			b.mu.Unlock()
			return nil, fault.New(diag.ResourceExhausted, diag.ProcessMemoryLimit)
		}
		if b.changed == nil {
			b.changed = make(chan struct{})
		}
		wake := b.changed
		b.mu.Unlock()
		if !notified {
			notified = true
			admission.Waiting(ctx, "capacity")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-wake:
		}
	}
}
