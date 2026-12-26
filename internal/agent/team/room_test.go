// Purpose: Verify autonomous session lifecycle, bounded invitations and restoration without real inference.
// Pattern: Deterministic concurrent application tests.
// Usage: go test -race ./internal/agent/team.
// Related: internal/agent/team/room.go, internal/agent/team/membership.go.
package team

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/identity"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
)

type memoryRoom struct {
	mu       sync.Mutex
	members  []identity.Member
	messages []channel.Message
}

func (s *memoryRoom) TeamMembers(_ context.Context, after string, limit int) ([]identity.Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := 0
	for i, m := range s.members {
		if m.ID == after {
			start = i + 1
			break
		}
	}
	return append([]identity.Member(nil), s.members[start:min(start+limit, len(s.members))]...), nil
}
func (s *memoryRoom) TeamMember(_ context.Context, id string) (identity.Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.members {
		if m.ID == id {
			return m, nil
		}
	}
	return identity.Member{}, fmt.Errorf("unknown peer")
}
func (s *memoryRoom) SetTeamSummary(_ context.Context, id, summary string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, m := range s.members {
		if m.ID == id {
			s.members[i].Summary = summary
			return nil
		}
	}
	return fmt.Errorf("unknown peer")
}
func (s *memoryRoom) CreateTeamAgent(context.Context) (identity.Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := identity.Member{ID: identity.Name(len(s.members)), Session: "session_" + rand.Text()}
	s.members = append(s.members, m)
	return m, nil
}
func (s *memoryRoom) DiscardTeamAgent(_ context.Context, member identity.Member) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, current := range s.members {
		if current.ID == member.ID && current.Session == member.Session {
			s.members = slices.Delete(s.members, i, i+1)
			return nil
		}
	}
	return fmt.Errorf("unknown unstarted peer")
}
func (s *memoryRoom) AppendTeamMessage(_ context.Context, m channel.Message) (channel.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m.Sequence = int64(len(s.messages) + 1)
	s.messages = append(s.messages, m)
	return m, nil
}
func (s *memoryRoom) TeamMessages(_ context.Context, after, through int64, budget channel.PageBudget) ([]channel.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if through == 0 {
		through = int64(len(s.messages))
	}
	end := min(int(after)+budget.Entries, len(s.messages), int(through))
	if after >= int64(end) {
		return nil, nil
	}
	var page []channel.Message
	used := 0
	for _, message := range s.messages[after:end] {
		cost := message.ContextBytes()
		if !budget.Fits(len(page), used, cost) {
			break
		}
		page = append(page, message)
		used += cost
	}
	return page, nil
}
func (s *memoryRoom) TeamMessageMetadata(ctx context.Context, sequence int64) (channel.Metadata, error) {
	values, err := s.TeamMessages(ctx, sequence-1, sequence, channel.PublicPage(1))
	if err != nil {
		return channel.Metadata{}, err
	}
	if len(values) != 1 {
		return channel.Metadata{}, fmt.Errorf("unknown public record")
	}
	m := values[0]
	return channel.Metadata{Sequence: sequence, From: m.From, Kind: m.Kind(), Bytes: len(m.Context().Content)}, nil
}
func quiet(runrecord.Event) error { return nil }

func TestRoomRestoresInitialPairAndInvitedPeer(t *testing.T) {
	store := &memoryRoom{}
	var first []identity.Member
	for request := range 2 {
		invited := make(chan struct{})
		firstLeft := make(chan struct{})
		departed := make(chan struct{}, 2)
		execute := func(ctx context.Context, member identity.Member, _ string, peer *Peer) (run.Result, error) {
			if _, err := peer.Inbox(ctx); err != nil {
				return run.Result{}, err
			}
			peer.BeginDecision()
			if member.ID == "Hana" {
				id := ""
				if request > 0 {
					id = "Arjun"
				}
				if _, err := peer.AddMember(ctx, Invitation{Member: id, Domain: "implementation-check", Message: "Check the implementation"}); err != nil {
					return run.Result{}, err
				}
				close(invited)
			}
			if member.ID == "Ren" {
				<-invited
				<-firstLeft
			}
			if member.ID != "Arjun" {
				if _, err := peer.Inbox(ctx); err != nil {
					return run.Result{}, err
				}
				peer.BeginDecision()
				_, err := peer.AfterAnswer(ctx, "Contribution finished")
				if member.ID == "Hana" {
					close(firstLeft)
				}
				departed <- struct{}{}
				return run.Result{}, err
			}
			<-departed
			<-departed
			if _, err := peer.Inbox(ctx); err != nil {
				return run.Result{}, err
			}
			peer.BeginDecision()
			return run.Result{Text: "Implemented and checked"}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		result, err := Run(ctx, Options{Store: store, Execute: execute, Emit: quiet}, "Build the requested feature")
		cancel()
		if err != nil || result.Agent != "Arjun" || result.Text == "" {
			t.Fatalf("result=%+v err=%v", result, err)
		}
		members, _ := store.TeamMembers(context.Background(), "", 100)
		if len(members) != 3 {
			t.Fatalf("unexpected members %+v", members)
		}
		if request == 0 {
			first = members
		} else {
			for i := range first {
				if first[i].Session != members[i].Session {
					t.Fatal("restoration replaced a session")
				}
			}
		}
	}
}

func (p *Peer) Inbox(ctx context.Context) (run.ContextBatch, error) { return p.PollContext(ctx, "") }

func testRoom(t *testing.T) *Room {
	t.Helper()
	ctx, cancel := context.WithCancelCause(context.Background())
	r := &Room{ctx: ctx, cancel: cancel, active: map[string]*participant{}, changed: make(chan struct{}, 1)}
	r.options = Options{Store: &memoryRoom{}, Emit: quiet, Execute: func(ctx context.Context, _ identity.Member, _ string, _ *Peer) (run.Result, error) {
		<-ctx.Done()
		return run.Result{}, ctx.Err()
	}}
	for i := range 2 {
		member := identity.Member{ID: identity.Name(i), Session: "session_" + rand.Text()}
		r.options.Store.(*memoryRoom).members = append(r.options.Store.(*memoryRoom).members, member)
		r.active[member.ID] = &participant{member: member, wake: make(chan struct{}, 1)}
	}
	t.Cleanup(func() { cancel(nil); r.workers.Wait() })
	return r
}
func TestConcurrentInvitationsStartIndependentWorkers(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	var workers sync.WaitGroup
	for i := range 20 {
		workers.Go(func() {
			invitation := Invitation{Domain: fmt.Sprintf("component-%d", i), Message: "Review the component"}
			if _, err := p.AddMember(r.ctx, invitation); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.countLocked() != 22 || len(r.options.Store.(*memoryRoom).members) != 22 {
		t.Fatalf("active=%d members=%d", r.countLocked(), len(r.options.Store.(*memoryRoom).members))
	}
}
func TestConcurrentGoodbyesLeaveExactlyOneReporter(t *testing.T) {
	r := testRoom(t)
	values := make(chan bool, 2)
	var workers sync.WaitGroup
	for _, id := range []string{"Hana", "Ren"} {
		workers.Go(func() {
			left, err := (&Peer{ID: id, room: r}).AfterAnswer(r.ctx, "Done")
			if err != nil {
				t.Error(err)
			}
			values <- left
		})
	}
	workers.Wait()
	close(values)
	departures := 0
	for left := range values {
		if left {
			departures++
		}
	}
	if departures != 1 {
		t.Fatalf("departures=%d", departures)
	}
}
func TestPublicProgressReachesPeersWithUnknownScope(t *testing.T) {
	r := testRoom(t)
	a := &Peer{ID: "Hana", room: r}
	if err := a.Emit(runrecord.Event{Kind: "progress", Text: "I will update api/handler.go using the existing interface."}); err != nil {
		t.Fatal(err)
	}
	c := &Peer{ID: "Arjun", room: r}
	batch, err := c.Inbox(r.ctx)
	if err != nil || len(batch.Messages) != 1 {
		t.Fatalf("batch=%+v error=%v", batch, err)
	}
	if next, err := c.Inbox(r.ctx); err != nil || len(next.Messages) != 0 {
		t.Fatal(fmt.Sprint(next, err))
	}
}

func TestIndependentProgressStaysAvailableWithoutInterruptingPeers(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	if _, err := a.SetWork("API", []string{"/p/api"}, "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SetWork("Docs", []string{"/p/docs"}, "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Inbox(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.BeginDecision()
	if err := a.Emit(runrecord.Event{Kind: "progress", Text: "Inspecting middleware"}); err != nil {
		t.Fatal(err)
	}
	batch, err := b.Inbox(t.Context())
	if err != nil || len(batch.Messages) > 0 || batch.Reconsider {
		t.Fatal(batch, err)
	}
	notes, _, err := b.ReadMessages(t.Context(), b.DecisionCursor)
	if err != nil || len(notes) != 1 || notes[0].Text != "Inspecting middleware" {
		t.Fatal(notes, err)
	}
}
