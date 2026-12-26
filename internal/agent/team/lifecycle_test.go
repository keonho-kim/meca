// Purpose: Verify cancellation, fatal delivery, request budgets and concurrent restoration.
// Pattern: Deterministic cooperative lifecycle tests.
// Usage: go test -race ./internal/agent/team.
// Related: internal/agent/team/room.go, internal/agent/team/failure.go.
package team

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/identity"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
	"github.com/keonho-kim/meca/internal/agent/work"
)

func TestCancellationJoinsEveryPeerWithoutRestarting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 2)
	var calls, closed atomic.Int32
	notices := make(map[string]int)
	finished := make(chan error, 1)
	go func() {
		_, err := Run(ctx, Options{Store: &memoryRoom{}, Emit: func(e runrecord.Event) error {
			if e.Kind == "team_notice" {
				notices[e.Text]++
			}
			return nil
		},
			Execute: func(ctx context.Context, _ identity.Member, _ string, _ *Peer) (run.Result, error) {
				calls.Add(1)
				started <- struct{}{}
				<-ctx.Done()
				closed.Add(1)
				return run.Result{}, ctx.Err()
			}}, "Work on the request")
		finished <- err
	}()
	<-started
	<-started
	cancel()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if calls.Load() != 2 || closed.Load() != 2 {
		t.Fatalf("started=%d closed=%d", calls.Load(), closed.Load())
	}
	if notices["working"] != 2 || notices["left"] != 2 || notices["complete"] != 0 {
		t.Fatal("interruption confused with completion", notices)
	}
}

func TestSharedDeliveryFailureStopsTheWholeRequest(t *testing.T) {
	want := errors.New("public observation could not be delivered")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result, err := Run(ctx, Options{Store: &memoryRoom{},
		Emit: func(event runrecord.Event) error {
			if event.Kind == "team_notice" {
				return want
			}
			return nil
		}, Execute: func(context.Context, identity.Member, string, *Peer) (run.Result, error) {
			t.Error("a peer started after its join notification failed")
			return run.Result{}, nil
		}}, "Build the requested change")
	if !errors.Is(err, want) || result.Status != runrecord.Stopped || result.End.Status != work.Failed {
		t.Fatalf("result=%+v error=%v", result, err)
	}
}

func TestConcurrentRestorationStartsOnePrivateSession(t *testing.T) {
	r := testRoom(t)
	store := r.options.Store.(*memoryRoom)
	store.members = append(store.members, identity.Member{ID: "Arjun", Session: "session_abc", Summary: "Prior finding"},
		identity.Member{ID: "Mei", Session: "session_xyz"})
	p := &Peer{ID: "Hana", room: r}
	before, err := p.Members(r.ctx, "")
	if err != nil || len(before.Members) != 4 || before.Members[2].State != "complete" || before.Members[3].State != "" {
		t.Fatal("historical completion needs evidence", before, err)
	}
	var workers sync.WaitGroup
	for range 20 {
		workers.Go(func() {
			if _, err := p.AddMember(r.ctx, Invitation{Member: "Arjun", Domain: "remaining-work", Message: "Check the remaining work"}); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	after, err := p.Members(r.ctx, "")
	if err != nil || len(after.Members) != 4 || after.Members[2].State != "working" || after.Members[2].Summary != "Prior finding" {
		t.Fatal("reinvitation lost the prior contribution", after, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.countLocked() != 3 || r.active["Arjun"].member.Session != "session_abc" {
		t.Fatal("restoration replaced the original participant")
	}
}

func TestNewUserInstructionPrecedesGoodbye(t *testing.T) {
	r := testRoom(t)
	pending := []string{"Only inspect the files; keep them unchanged."}
	r.options.PollSteering = func() []string {
		out := pending
		pending = nil
		return out
	}
	p := &Peer{ID: "Hana", room: r}
	if again, err := p.AfterAnswer(r.ctx, "The previous request is complete"); !again || err != nil {
		t.Fatal("peer left without reading the newest instruction")
	}
	if r.active[p.ID].leaving {
		t.Fatal("failed goodbye changed membership")
	}
	batch, err := p.Inbox(r.ctx)
	if err != nil || batch.Objective != "Only inspect the files; keep them unchanged." {
		t.Fatalf("new instruction missing: %+v %v", batch, err)
	}
	p.BeginDecision()
	if departed, err := p.AfterAnswer(r.ctx, "I inspected the files without changing them."); err != nil || departed {
		t.Fatalf("contribution could not close after reading the instruction: %t %v", departed, err)
	}
}

type failedPublicStore struct{ *memoryRoom }

var errPublicWrite = errors.New("public message transaction failed")

func (s failedPublicStore) AppendTeamMessage(ctx context.Context, message channel.Message) (channel.Message, error) {
	if message.From == "Hana" {
		return message, errPublicWrite
	}
	return s.memoryRoom.AppendTeamMessage(ctx, message)
}

func TestFailedPublicWriteCancelsAndJoinsRunningPeers(t *testing.T) {
	ready := make(chan struct{})
	var joined, closed atomic.Int32
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := Run(ctx, Options{Store: failedPublicStore{&memoryRoom{}}, Emit: quiet,
		Execute: func(ctx context.Context, member identity.Member, _ string, peer *Peer) (run.Result, error) {
			defer closed.Add(1)
			if joined.Add(1) == 2 {
				close(ready)
			}
			<-ready
			if member.ID == "Hana" {
				err := peer.Emit(runrecord.Event{Kind: "progress", Text: "A result that must be recorded"})
				return run.Result{}, err
			}
			<-ctx.Done()
			return run.Result{}, ctx.Err()
		}}, "Complete the requested contribution")
	if !errors.Is(err, errPublicWrite) || closed.Load() != 2 {
		t.Fatalf("write failure was hidden or workers retained: closed=%d error=%v", closed.Load(), err)
	}
}

func TestFinalPeerCleanupFailureIsReturnedAfterJoining(t *testing.T) {
	want := errors.New("final private session flush failed")
	goodbye := make(chan struct{})
	result, err := Run(context.Background(), Options{Store: &memoryRoom{}, Emit: quiet,
		Execute: func(ctx context.Context, member identity.Member, _ string, peer *Peer) (run.Result, error) {
			if member.ID == "Ren" {
				if _, err := peer.Inbox(ctx); err != nil {
					return run.Result{}, err
				}
				peer.BeginDecision()
				_, err := peer.AfterAnswer(ctx, "I finished the requested contribution.")
				close(goodbye)
				return run.Result{}, err
			}
			<-goodbye
			if _, err := peer.Inbox(ctx); err != nil {
				return run.Result{}, err
			}
			peer.BeginDecision()
			if _, err := peer.AfterAnswer(ctx, "Completed changes; checks described above."); err != nil {
				return run.Result{}, err
			}
			return run.Result{Text: "Completed changes; checks described above."}, want
		}}, "Complete the request")
	if !errors.Is(err, want) || result.Status != runrecord.Stopped {
		t.Fatalf("cleanup failure hidden: %+v %v", result, err)
	}
}

func TestInterruptedTeamResumesUnfinishedPeersWithMinimumPair(t *testing.T) {
	store := &memoryRoom{}
	var completed []string
	for attempt := range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		var started, finished atomic.Int32
		var unfinished atomic.Bool
		_, err := Run(ctx, Options{Store: store, InitialSize: 4, Restore: attempt > 0, CompletedPeers: completed,
			Emit: func(e runrecord.Event) error {
				if e.Kind == "team_notice" && e.Text == "complete" && finished.Add(1) == 3 {
					cancel()
				}
				if e.Checkpoint != nil {
					completed = e.Checkpoint.CompletedPeers
				}
				return nil
			},
			Execute: func(ctx context.Context, m identity.Member, _ string, p *Peer) (run.Result, error) {
				count := started.Add(1)
				if m.ID == identity.Name(3) {
					unfinished.Store(true)
				} else if attempt == 0 {
					if _, err := p.Inbox(ctx); err != nil {
						return run.Result{}, err
					}
					p.BeginDecision()
					return run.Result{Text: "Done"}, nil
				}
				if attempt == 1 && count == 2 {
					cancel()
				}
				<-ctx.Done()
				return run.Result{}, ctx.Err()
			},
		}, "Work together")
		cancel()
		if !errors.Is(err, context.Canceled) || !unfinished.Load() {
			t.Fatal(err, completed)
		}
		if attempt == 0 && len(completed) != 3 {
			t.Fatal(completed)
		}
		if attempt == 1 && started.Load() != 2 {
			t.Fatal("restored extra workers", started.Load())
		}
	}
}
