// Purpose: Keep past participants reachable without resuming them or publishing cancelled feedback.
// Pattern: Discussion behavior test.
// Usage: go test -race ./internal/agent/team -run TestDiscussionWithFormerMember.
// Related: internal/agent/team/discussion.go, internal/agent/team/membership.go.
package team

import (
	"context"
	"errors"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/identity"
)

func TestDiscussionWithFormerMemberAndCancellation(t *testing.T) {
	r := testRoom(t)
	store := r.options.Store.(*memoryRoom)
	p := &Peer{ID: "Hana", room: r}
	store.members = append(store.members, identity.Member{ID: "Arjun", Session: "session_closed"})
	if _, err := p.Discuss(r.ctx, "This may help a later review.", 0, []string{"Arjun", "Arjun"}); err != nil {
		t.Fatal(err)
	}
	if r.active["Arjun"] != nil {
		t.Fatal("feedback restarted a former member")
	}
	through := r.latestPublic
	ctx, cancel := context.WithCancel(r.ctx)
	cancel()
	if _, err := p.Discuss(ctx, "A cancelled opinion", 0, []string{"Ren"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if r.latestPublic != through {
		t.Fatal("cancelled feedback was published")
	}
}

// Inspect durable public records without marking them read in a live peer's inbox.
func (p *Peer) ReadMessages(ctx context.Context, after int64) ([]channel.Message, string, error) {
	r := p.room
	r.mu.Lock()
	through := r.latestPublic
	r.mu.Unlock()
	rows, err := r.options.Store.TeamMessages(ctx, after, through, channel.PublicPage(100))
	return rows, "", err
}
