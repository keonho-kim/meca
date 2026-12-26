// Purpose: Limit concurrent agent generations across all sessions in this process.
// Pattern: Cancellable admission at the model boundary.
// Usage: New supplies an acquisition function for each runner, including Team peers.
// Related: internal/agent/run/usage.go, internal/provider/connection/connection.go.
package agentrequest

import (
	"context"
	"net/netip"
	"net/url"
	"strings"

	"golang.org/x/sync/semaphore"

	"github.com/keonho-kim/meca/internal/provider/connection"
)

type generationSlots struct {
	all, local *semaphore.Weighted
}

var modelSlots = generationSlots{all: semaphore.NewWeighted(4), local: semaphore.NewWeighted(2)}

// Interactive Swarm children cannot occupy the last model permit. Headless
// work and standalone Teams retain the entire configured concurrency.
var interactiveChildren = generationSlots{all: semaphore.NewWeighted(3), local: semaphore.NewWeighted(1)}

func (s generationSlots) forRequest(c connection.Connection, o Options) func(context.Context) (func(), error) {
	acquire := s.forConnection(c, o.ModelWaiting)
	if !o.InteractiveChild {
		return acquire
	}
	enter := interactiveChildren.forConnection(c, o.ModelWaiting)
	return func(ctx context.Context) (func(), error) {
		leave, err := enter(ctx)
		if err != nil {
			return nil, err
		}
		release, err := acquire(ctx)
		if err != nil {
			leave()
			return nil, err
		}
		return func() { release(); leave() }, nil
	}
}

func localEndpoint(c connection.Connection) bool {
	if c.Kind == connection.Ollama || c.Kind == connection.LMStudio || c.Kind == connection.UnslothStudio {
		return true
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return false
	}
	host := u.Hostname()
	ip, _ := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || ip.IsLoopback()
}

func (s generationSlots) forConnection(c connection.Connection, waiting func()) func(context.Context) (func(), error) {
	local := localEndpoint(c)
	return func(ctx context.Context) (func(), error) {
		// Reserve local capacity first so a local queue cannot consume remote permits.
		notified := false
		acquire := func(limit *semaphore.Weighted) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if limit.TryAcquire(1) {
				return nil
			}
			if !notified && waiting != nil {
				waiting()
				notified = true
			}
			return limit.Acquire(ctx, 1)
		}
		if local {
			if err := acquire(s.local); err != nil {
				return nil, err
			}
		}
		if err := acquire(s.all); err != nil {
			if local {
				s.local.Release(1)
			}
			return nil, err
		}
		return func() {
			s.all.Release(1)
			if local {
				s.local.Release(1)
			}
		}, nil
	}
}
