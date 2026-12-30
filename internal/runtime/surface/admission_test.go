// Purpose: Exercise cancellation, fair resource handoff and workerd dependency cycles.
// Pattern: Observable resource behavior without timing assumptions.
// Usage: go test -race ./internal/runtime/surface.
// Related: internal/runtime/admission/graph.go, internal/runtime/surface/admission.go.
package surface

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/runtime/admission"
)

func TestDisplayHandoff(t *testing.T) {
	p := NewPool("display", 1)
	owner := admission.Participant(t.Context())
	give, err := p.Acquire(owner, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer give()
	queued := func(ctx context.Context) <-chan error {
		started := make(chan struct{})
		result := make(chan error, 1)
		go func() {
			release, err := p.Acquire(admission.Observe(ctx, func(string) { close(started) }), nil, true)
			if release != nil {
				release()
			}
			result <- err
		}()
		<-started
		return result
	}
	first, cancel := context.WithCancel(t.Context())
	cancelled := queued(first)
	second := queued(admission.Participant(t.Context()))
	cancel()
	if err := <-cancelled; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	give()
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if p.InUse() != 0 {
		t.Fatal("leaked display")
	}
}

func TestWaitingDisplayYieldsToItsController(t *testing.T) {
	p := NewPool("display", 1)
	owner := admission.Participant(t.Context())
	worker := admission.Participant(t.Context())
	give, err := p.Acquire(owner, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer give()
	edge := admission.CapacityWait(owner, admission.Current(worker))
	defer edge.Close()
	if _, err := p.Acquire(worker, nil, true); !errors.Is(err, Busy) {
		t.Fatal(err)
	}
	give()
	release, err := p.Acquire(worker, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestGateSkipsBusyPreviewsAndJoinsAfterCancellation(t *testing.T) {
	gate := NewGate()
	if err := gate.Enter(t.Context()); err != nil {
		t.Fatal(err)
	}
	if gate.TryEnter() {
		t.Fatal("preview interrupted an action")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := gate.Enter(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	gate.Leave()
	ran := false
	if err := gate.Shutdown(ctx, func(cleanup context.Context) error {
		ran = true
		return cleanup.Err()
	}); err != nil || !ran {
		t.Fatal("cleanup skipped", err)
	}
	if !gate.TryEnter() {
		t.Fatal("shutdown retained the session gate")
	}
	gate.Leave()
}

func TestActionPreemptsPreviewAndJoinsCleanup(t *testing.T) {
	gate := NewGate()
	started, cleaned := make(chan struct{}), make(chan struct{})
	preview := gate.Preview(func(ctx context.Context, _ *Source) (Frame, error) {
		close(started)
		<-ctx.Done()
		return Frame{Release: func() { close(cleaned) }}, ctx.Err()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := preview(ctx, nil); done <- err }()
	<-started
	if err := gate.Enter(ctx); err != nil {
		t.Fatal(err)
	}
	defer gate.Leave()
	select {
	case <-cleaned:
	default:
		t.Fatal("action overlapped preview cleanup")
	}
	if err := <-done; err != nil {
		t.Fatal("preemption must be a skipped frame", err)
	}
	if _, err := preview(ctx, nil); err != nil {
		t.Fatal(err)
	}
}
