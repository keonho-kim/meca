// Purpose: Exercise cancellation, fair resource handoff and workerd dependency cycles.
// Pattern: Observable resource behavior without timing assumptions.
// Usage: go test -race ./internal/runtime/surface.
// Related: internal/runtime/admission/graph.go, internal/runtime/surface/admission.go.
package surface

import (
	"context"
	"errors"
	"testing"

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
