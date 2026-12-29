// Purpose: Verify an expired launch cannot be used and a concurrent handoff has one winner.
// Pattern: Deterministic clock and concurrent consumers.
// Usage: go test -race ./internal/runtime/launch
// Related: internal/runtime/launch/tickets.go.
package launch

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestLaunchLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var tickets Tickets
		const origin = "http://127.0.0.1:9999"
		issue := func() string { _, key, _ := strings.Cut(tickets.URL(origin, false), "#launch="); return key }
		old := issue()
		time.Sleep(time.Minute)
		if _, ok := tickets.Claim(origin, old); ok {
			t.Fatal("expired ticket")
		}
		key := issue()
		if _, ok := tickets.Claim("http://127.0.0.1:9998", key); ok {
			t.Fatal("different listener")
		}
		results := make(chan bool, 2)
		for range 2 {
			go func() { _, ok := tickets.Claim(origin, key); results <- ok }()
		}
		first, second := <-results, <-results
		if first == second {
			t.Fatal("expected exactly one claim")
		}
	})
}
