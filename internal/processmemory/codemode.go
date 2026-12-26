// Purpose: Admit JavaScript workers without waiting on retained context.
// Pattern: Atomic category and process reservations with cancellable wakeups.
// Usage: Charge one heap before launch and release after the process exits.
// Related: internal/processmemory/aggregate.go, internal/tools/codemode/workerd/process.go.
package processmemory

import (
	"context"
	"os"
	"slices"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/admission"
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

// Plan against the same footprint for scheduling and reservation. Leave
// space for process control including the engine's native baseline. With no
// active isolate, let one caller make progress within the process budget.
func (b *aggregateBudget) codeCharge(heap int64, ordinary bool) (int64, bool) {
	available := b.available()
	charge := heap + b.baseline
	if b.heaps == 0 && available < charge {
		charge = heap
	}
	if available < charge || b.heaps+heap > CodeBytes {
		return 0, false
	}
	if ordinary && b.heaps > 0 {
		workers := b.heaps / IsolateBytes
		native := (workers + 2) * b.baseline // live workers, candidate, control
		if b.heaps+heap+IsolateBytes+native > CodeBytes {
			return 0, false
		}
	}
	return charge, true
}

// CodePressure is an admission hint, not a reservation. A lone child can
// always attempt to make progress even when extra concurrency would not fit.
func CodePressure() bool {
	b := processBudget()
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.codeCharge(IsolateBytes, true)
	return !ok
}

// CodeCapacityChange wakes queued Swarm admissions when reserved bytes return.
// OS pressure has no corresponding lease and uses the scheduler's fallback timer.
func CodeCapacityChange() <-chan struct{} {
	b := processBudget()
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.codeCharge(IsolateBytes, true); ok {
		return nil
	}
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	return b.changed
}

// Waiting ordinary children chain behind one another. Only the head watches
// the byte ledger. Controls can enter directly to release blocking processes.
type codeWait struct {
	actor *admission.Actor
	done  chan struct{}
}

func AcquireCode(ctx context.Context, heap int64) (func(), error) {
	return processBudget().acquireCode(ctx, heap)
}

func (b *aggregateBudget) acquireCode(ctx context.Context, heap int64) (func(), error) {
	limit := CodeBytes
	ordinary := admission.ReserveControl(ctx)
	if ordinary {
		limit -= IsolateBytes
	}
	if heap < 1 || heap > limit {
		return nil, fault.New(diag.ResourceExhausted, diag.ProcessMemoryLimit)
	}
	var pending *codeWait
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
		charge, ok := b.codeCharge(heap, ordinary)
		if ok && (!ordinary || len(b.children) == 0 || pending == b.children[0]) {
			actor := admission.Current(ctx)
			if actor != nil {
				if b.activeCode == nil {
					b.activeCode = make(map[*admission.Actor]int)
				}
				b.activeCode[actor]++
			}
			b.heaps += heap
			b.inFlight += charge
			_ = b.adjust(charge, true)
			b.mu.Unlock()
			return sync.OnceFunc(func() {
				b.mu.Lock()
				if actor != nil {
					b.activeCode[actor]--
					if b.activeCode[actor] == 0 {
						delete(b.activeCode, actor)
					}
				}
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
		if ordinary && pending == nil {
			pending = &codeWait{actor: admission.Current(ctx), done: make(chan struct{})}
			b.children = append(b.children, pending)
			defer func() {
				b.mu.Lock()
				i := slices.Index(b.children, pending)
				b.children = slices.Delete(b.children, i, i+1)
				close(pending.done)
				b.mu.Unlock()
			}()
		}
		var wake <-chan struct{}
		var small [CodeBytes / IsolateBytes]*admission.Wait
		waits := small[:0]
		if ordinary && b.children[0] != pending {
			prev := b.children[slices.Index(b.children, pending)-1]
			wake = prev.done
			waits = append(waits, admission.CapacityWait(ctx, prev.actor))
		} else {
			if b.changed == nil {
				b.changed = make(chan struct{})
			}
			wake = b.changed
			for actor := range b.activeCode {
				waits = append(waits, admission.CapacityWait(ctx, actor))
			}
		}
		b.mu.Unlock()
		if !notified {
			notified = true
			admission.Waiting(ctx, "capacity")
		}
		select {
		case <-ctx.Done():
		case <-wake:
		}
		for _, w := range waits {
			w.Close()
		}
	}
}
