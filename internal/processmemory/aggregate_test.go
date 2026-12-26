// Purpose: Verify shared admission, completion headroom and error/cancellation release without allocating payloads.
// Pattern: Memory ownership contract tests.
// Usage: go test -race ./internal/processmemory.
// Related: internal/processmemory/aggregate.go, internal/processmemory/transient.go.
package processmemory

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/admission"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

func TestAggregateKeepsPayloadHeadroomAndNeverWaitsForGrowth(t *testing.T) {
	before := Reserved()
	lease := NewContextLease()
	defer lease.Close()
	working := before.Limit - before.CompletionHeadroom
	if err := lease.Resize(working); err != nil {
		t.Fatal(err)
	}
	reply := NewReplyLease()
	defer reply.Close()
	if err := reply.Resize(1); err == nil {
		t.Fatal("reply consumed completion headroom")
	}
	release, err := AcquirePayload(t.Context(), before.CompletionHeadroom)
	if err != nil {
		t.Fatal("completion could not make progress", err)
	}
	if err := lease.Resize(working + 1); err == nil {
		t.Fatal("growth waited or exceeded the total budget")
	}
	release()
	release()
	lease.Close()
	if got := Reserved(); got.Used != before.Used || got.Working != before.Working {
		t.Fatal("reservation leaked", got)
	}
}

func TestAggregateCancellationReturnsCharge(t *testing.T) {
	before := Reserved()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := AcquireCode(ctx, 1<<20); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if got := Reserved(); got.Used != before.Used {
		t.Fatal("canceled admission retained memory", got)
	}
}

func TestMemoryBudgetConfiguration(t *testing.T) {
	for _, value := range []string{"127", "0", "-1", "bad", "1048577", "999999999999999999999999"} {
		if _, err := memoryLimit(value); err == nil {
			t.Fatal("invalid budget accepted", value)
		}
	}
	for _, value := range []string{"", "128", "512", "2048"} {
		if _, err := memoryLimit(value); err != nil {
			t.Fatal(value, err)
		}
	}
}

func TestAggregateRejectsOversizedRequestBeforeWaiting(t *testing.T) {
	before := Reserved()
	if _, err := AcquirePayload(t.Context(), PayloadBytes+1); err == nil {
		t.Fatal("oversized request was silently undercharged")
	}
	if got := Reserved(); got.Used != before.Used {
		t.Fatal("rejected request retained capacity", got)
	}
}

// Reservation describes logical ownership, not the Go heap, native allocations or external processes.
type Reservation struct{ Used, Limit, Working, CompletionHeadroom int64 }

func Reserved() Reservation {
	b := processBudget()
	b.mu.Lock()
	defer b.mu.Unlock()
	return Reservation{Used: b.used, Limit: b.limit, Working: b.working, CompletionHeadroom: b.limit / 8}
}

func TestCodeWaitsForReleasableMemoryOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := aggregateBudget{limit: 128 << 20}
		release, err := b.acquireCode(t.Context(), IsolateBytes)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			closeWorker, err := b.acquireCode(t.Context(), IsolateBytes)
			if err == nil {
				closeWorker()
			}
			done <- err
		}()
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("second worker bypassed available memory")
		}
		release()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if err := b.resize(IsolateBytes, true); err != nil {
			t.Fatal(err)
		}
		if _, err := b.acquireCode(t.Context(), IsolateBytes); err == nil {
			t.Fatal("retained context would block forever")
		}
	})
}

func TestControlRecoversFromWorkspaceCapacityCycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g workspacegate.Gate
		b := aggregateBudget{limit: 128 << 20}
		owner, end := workspacegate.Bind(admission.Participant(t.Context()), &g)
		defer end()
		worker, done := workspacegate.Bind(admission.Participant(t.Context()), &g)
		defer done()
		stop, err := workspacegate.Acquire(owner)
		if err != nil {
			t.Fatal(err)
		}
		release, err := b.acquireCode(worker, IsolateBytes)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer release()
			var f *fault.Error
			if free, e := workspacegate.Acquire(worker); e == nil {
				free()
				t.Error("unexpected overlap")
			} else if !errors.As(e, &f) || f.ErrorCode() != diag.TeamWorkConflict {
				t.Error(e)
			}
		}()
		synctest.Wait()
		control, err := b.acquireCode(owner, IsolateBytes)
		if err != nil {
			t.Fatal(err)
		}
		stop()
		control()
		retry, err := workspacegate.Acquire(worker)
		if err != nil {
			t.Fatal(err)
		}
		retry()
		if b.used != 0 {
			t.Fatal(b.used)
		}
	})
}

func TestQueuedChildCancellationLeavesControlAndNextAdmissionLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := aggregateBudget{limit: 256 << 20, baseline: 24 << 20}
		ctx := admission.OrdinaryChild(t.Context())
		release, err := b.acquireCode(ctx, IsolateBytes)
		if err != nil {
			t.Fatal(err)
		}
		first, cancel := context.WithCancel(ctx)
		defer cancel()
		queued := make(chan struct{}, 2)
		results := make(chan error, 2)
		for _, child := range []context.Context{first, ctx} {
			go func() {
				observed := admission.Observe(child, func(_ string) { queued <- struct{}{} })
				done, err := b.acquireCode(observed, IsolateBytes)
				if err == nil {
					done()
				}
				results <- err
			}()
			<-queued
		}
		control, err := b.acquireCode(t.Context(), IsolateBytes)
		if err != nil {
			t.Fatal(err)
		}
		control()
		cancel()
		if err := <-results; err != context.Canceled {
			t.Fatal(err)
		}
		release()
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	})
}
