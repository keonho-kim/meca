// Purpose: Verify parent decisions when child reports arrive during a reply.
// Pattern: Scripted parent with a real Swarm inbox and a controlled settlement.
// Usage: go test ./internal/commands/teamrequest -run TestSwarmParent
// Related: internal/agent/run/loop.go, internal/commands/teamrequest/reports.go.
package teamrequest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/storage/sqlite/sqlitetest"
)

type parentReplies struct {
	inputs []string
	want   int
	stall  bool
}

func (g *parentReplies) Generate(ctx context.Context, req model.Request, emit func(model.Event) error) error {
	var text strings.Builder
	for _, msg := range req.Messages {
		if msg.Role == "user" {
			text.WriteString(msg.Content)
		}
	}
	g.inputs = append(g.inputs, text.String())
	if n := len(g.inputs); n > g.want || n == g.want && !strings.Contains(text.String(), "final result") {
		return errors.New("parent called again before receiving the settlement")
	}
	if g.stall && len(g.inputs) == 1 {
		if err := emit(model.Event{Delta: "partial reply", Streaming: true}); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
	return emit(model.Event{Delta: "parent reply", Done: true})
}

func parentInbox(t *testing.T, ctx context.Context) (*sqlite.Store, *channel.Client, *channel.Client) {
	t.Helper()
	store := sqlitetest.NewStore(t, t.TempDir(), t.TempDir())
	client := channel.Client{Store: store, Group: &channel.Group{}, Actor: channel.Actor{Space: "Swarm"}}
	parent, err := client.Join(ctx, store.Session().ID, "Ren")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(parent.Close)
	client.Task, client.Session, client.Name = 1, "child", "Mina"
	return store, parent, &client
}

func TestSwarmParentReceivesReportsDuringReply(t *testing.T) {
	for _, tc := range []struct {
		wake  string
		early []string
	}{
		{wake: "settlement"},
		{"decision", []string{"Which API version?", "earlier result"}},
		{"steering", []string{"revised requirement"}},
		{"stream", []string{"partial reply", "revised requirement"}},
	} {
		t.Run(tc.wake, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			store, parent, child := parentInbox(t, ctx)
			// Advance the scheduler at the parent's progress boundary. Close can
			// drain the same completion if the parent exits unexpectedly.
			c := &coordinator{
				service:   &Service{assignments: []work.Assignment{{Status: "running"}}},
				activeIDs: []int{1},
				jobs:      map[int]*job{1: {mode: "single", handoff: handoff{task: 1, status: "running"}}},
				done:      make(chan completion, 1),
			}
			c.done <- completion{1, report{Task: 1, Status: "completed", Report: "final result"}}
			if tc.wake == "decision" {
				// An available report must not swallow another worker's request.
				c.completed = []report{{Task: 2, Status: "completed", Report: "earlier result"}}
			}
			ready := make(chan struct{}, 1)
			c.base.Board, c.base.SteeringReady = parent, ready
			g := &parentReplies{want: 2, stall: tc.wake == "stream"}
			if len(tc.early) != 0 {
				g.want++
			}
			r := run.Runner{Board: parent, Delegation: c, SteeringReady: ready, Generator: g, Tools: c, Journal: store, Session: parent.Session,
				Model: "test", Scope: policy.System, Redact: func(text string) string { return text }}
			var steering []string
			r.PollSteering = func() []string {
				messages := steering
				steering = nil
				return messages
			}
			_, err := r.Run(ctx, "review", func(e record.Event) error {
				if e.Kind == "generation_started" && len(g.inputs) == 0 {
					c.progress(0, child.Name, "ordinary progress", "")
					if tc.wake == "decision" {
						_, err := child.Send(ctx, "note", []string{"parent"}, "Which API version?")
						return err
					}
				}
				if e.Kind == "stream" && e.Text == "partial reply" {
					steering = []string{"revised requirement"}
					ready <- struct{}{}
				}
				if e.Kind == "progress" {
					if len(g.inputs) == g.want-1 {
						done := <-c.done
						c.completed = append(c.completed, c.finish(done.index, done.result))
					} else if tc.wake == "steering" {
						steering = []string{"revised requirement"}
						ready <- struct{}{}
					}
				}
				return nil
			})
			if err != nil || len(g.inputs) != g.want {
				t.Fatalf("parent decisions = %d, want %d, err = %v", len(g.inputs), g.want, err)
			}
			last := g.inputs[g.want-1]
			if strings.Count(last, "final result") != 1 || strings.Contains(last, "ordinary progress") {
				t.Fatal("expected only one final answer and no activity log", last)
			}
			for _, update := range tc.early {
				if !strings.Contains(g.inputs[1], update) || strings.Contains(g.inputs[1], "final result") || strings.Count(last, update) != 1 {
					t.Fatal("missing or repeated early update", update, g.inputs)
				}
			}
		})
	}
}
