// Purpose: Verify generation queue limits and permit recovery on cancellation.
// Pattern: Synchronous admission test with a controlled cancellation callback.
// Usage: go test ./internal/commands/agentrequest.
// Related: internal/commands/agentrequest/model_slots.go.
package agentrequest

import (
	"context"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func immediateSlot(t *testing.T, slots *generationSlots, c connection.Connection, o Options) func() {
	t.Helper()
	o.ModelWaiting = func() { t.Fatal("unexpected wait") }
	release, err := slots.forRequest(c, o)(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return release
}

func interactiveParent() Options {
	return Options{Board: &channel.Client{Group: &channel.Group{}}, SteeringReady: make(chan struct{})}
}

func TestGenerationQueue(t *testing.T) {
	var slots generationSlots
	local := connection.Connection{Kind: connection.LMStudio}
	remote := connection.Connection{Kind: connection.OpenRouter}
	queued := func(c connection.Connection) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		release, err := slots.forRequest(c, Options{ModelWaiting: cancel})(ctx)
		if release != nil {
			release()
		}
		if err != context.Canceled {
			t.Fatalf("expected cancellable queue, got %v", err)
		}
	}
	first := immediateSlot(t, &slots, local, Options{})
	defer immediateSlot(t, &slots, local, Options{})()
	queued(local)
	defer immediateSlot(t, &slots, remote, Options{})()
	defer immediateSlot(t, &slots, remote, Options{})()
	queued(remote)
	first()
	defer immediateSlot(t, &slots, local, Options{})()
}

func TestInteractiveParentAdmission(t *testing.T) {
	for _, c := range []connection.Connection{{Kind: connection.OpenRouter}, {Kind: connection.LMStudio}} {
		t.Run(string(c.Kind), func(t *testing.T) {
			var slots generationSlots
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			child := slots.forRequest(c, Options{InteractiveChild: true, ModelWaiting: cancel})
			for {
				release, err := child(ctx)
				if err == context.Canceled {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			immediateSlot(t, &slots, c, interactiveParent())()
		})
	}
}

func TestSaturatedParentGetsNextTurnWithoutStarvingPeers(t *testing.T) {
	var slots generationSlots
	c := connection.Connection{Kind: connection.OpenRouter}
	free := immediateSlot(t, &slots, c, Options{})
	for range allSlots - 1 {
		defer immediateSlot(t, &slots, c, Options{})()
	}
	type grant struct {
		who     string
		release func()
	}
	granted := make(chan grant, 3)
	for _, who := range []string{"peer", "parent", "another parent"} {
		queued := make(chan struct{})
		var o Options
		if who != "peer" {
			o = interactiveParent()
		}
		o.ModelWaiting = func() { close(queued) }
		go func() {
			release, err := slots.forRequest(c, o)(t.Context())
			if err != nil {
				t.Error(err)
				return
			}
			granted <- grant{who, release}
		}()
		<-queued
	}
	free()
	for _, want := range []string{"parent", "peer", "another parent"} {
		turn := <-granted
		turn.release()
		if turn.who != want {
			t.Errorf("granted %s, expected %s", turn.who, want)
		}
	}
}
