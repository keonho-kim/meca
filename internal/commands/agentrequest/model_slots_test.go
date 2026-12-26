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

func TestGenerationQueue(t *testing.T) {
	local := connection.Connection{Kind: connection.LMStudio}
	remote := connection.Connection{Kind: connection.OpenRouter}
	take := func(c connection.Connection) func() {
		release, err := modelSlots.forRequest(c, Options{ModelWaiting: func() { t.Fatal("unexpected wait") }})(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return release
	}
	queued := func(c connection.Connection) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		release, err := modelSlots.forRequest(c, Options{ModelWaiting: cancel})(ctx)
		if release != nil {
			release()
		}
		if err != context.Canceled {
			t.Fatalf("expected cancellable queue, got %v", err)
		}
	}
	first := take(local)
	defer take(local)()
	queued(local)
	defer take(remote)()
	defer take(remote)()
	queued(remote)
	first()
	defer take(local)()
}

func TestInteractiveParentAdmission(t *testing.T) {
	for _, c := range []connection.Connection{{Kind: connection.OpenRouter}, {Kind: connection.LMStudio}} {
		t.Run(string(c.Kind), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			child := modelSlots.forRequest(c, Options{InteractiveChild: true, ModelWaiting: cancel})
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
			release, err := modelSlots.forRequest(c, Options{ModelWaiting: func() { t.Fatal("parent queued behind children") }})(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			release()
		})
	}
}

func TestSaturatedParentGetsNextTurnWithoutStarvingPeers(t *testing.T) {
	var slots generationSlots
	c := connection.Connection{Kind: connection.OpenRouter}
	acquire := slots.forRequest(c, Options{})
	var free func()
	for i := range allSlots {
		release, err := acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			free = release
		} else {
			defer release()
		}
	}
	type grant struct {
		who     string
		release func()
	}
	granted := make(chan grant, 3)
	for _, who := range []string{"peer", "parent", "another parent"} {
		queued := make(chan struct{})
		o := Options{ModelWaiting: func() { close(queued) }}
		if who != "peer" {
			o.Board = &channel.Client{Group: &channel.Group{}}
			o.SteeringReady = make(chan struct{})
		}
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
