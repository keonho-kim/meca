// Purpose: Drive external model and tool requests through a real host registry.
// Pattern: Test-owned event loop with ordered replies and joined cleanup.
// Usage: Adapter tests supply only the host behavior exercised by a scenario.
// Related: internal/host/delivery.go, internal/host/responses.go.
package hosttest

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/keonho-kim/meca/internal/host"
)

type Reply func(kind string, payload any)

func Serve(t *testing.T, r *host.Registry, id string, handle func(host.Envelope, Reply)) {
	t.Helper()
	ctx := t.Context()
	done := make(chan struct{})
	t.Cleanup(func() { <-done })
	go func() {
		defer close(done)
		var cursor uint64
		for {
			events, err := r.Events(ctx, id, cursor)
			if err != nil {
				if ctx.Err() == nil {
					t.Error(err)
				}
				return
			}
			for _, event := range events {
				cursor = event.Cursor
				var seq uint64
				handle(event, func(kind string, payload any) {
					seq++
					body, err := json.Marshal(payload)
					if err == nil {
						err = r.Submit(host.Response{Connection: id, Call: event.Call, Sequence: seq, Kind: kind, Payload: body})
					}
					if err != nil {
						t.Error(err)
						r.Close()
					}
				})
			}
		}
	}()
}

// RejectedPreparation checks release after an invalid response carrying a
// recognizable ticket. A cancelled read inspects only already queued events.
func RejectedPreparation(t *testing.T, r *host.Registry, id, payload string, prepare func() error) {
	t.Helper()
	finished := make(chan error, 1)
	go func() { defer close(finished); finished <- prepare() }()
	defer func() { r.Close(); <-finished }()
	events, err := r.Events(t.Context(), id, 0)
	if err != nil || len(events) != 1 {
		t.Fatal(events, err)
	}
	if err := r.Submit(host.Response{Connection: id, Call: events[0].Call, Sequence: 1, Kind: "done", Payload: []byte(payload)}); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err == nil {
		t.Fatal("accepted invalid preparation")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cleanup, _ := r.Events(ctx, id, events[0].Cursor)
	if len(cleanup) != 1 || cleanup[0].Kind != "release" || cleanup[0].Call != "ticket" {
		t.Fatal("rejected preparation leaked its ticket", cleanup)
	}
}
