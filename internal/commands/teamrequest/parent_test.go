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
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

type parentReplies struct {
	*coordinator
	inputs []string
	want   int
}

func (*parentReplies) Definitions() []tool.Definition { return nil }

func (g *parentReplies) Generate(_ context.Context, req model.Request, emit func(model.Event) error) error {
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
	return emit(model.Event{Delta: "parent reply", Done: true})
}

func parentInbox(t *testing.T, ctx context.Context) (*sqlite.Store, *channel.Client, *channel.Client) {
	t.Helper()
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	store, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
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
	for _, wake := range []string{"settlement", "decision", "steering"} {
		t.Run(wake, func(t *testing.T) {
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
			if wake == "decision" {
				// An available report must not swallow another worker's request.
				c.completed = []report{{Task: 2, Status: "completed", Report: "earlier result"}}
			}
			ready := make(chan struct{}, 1)
			c.base.Board, c.base.SteeringReady = parent, ready
			g := &parentReplies{coordinator: c, want: 2}
			if wake != "settlement" {
				g.want++
			}
			r := run.Runner{Board: parent, Delegation: c, Generator: g, Tools: g, Journal: store, Session: parent.Session,
				Model: "test", Scope: policy.System, Redact: func(text string) string { return text }}
			var steering []string
			r.PollSteering = func() []string {
				messages := steering
				steering = nil
				return messages
			}
			_, err := r.Run(ctx, "review", func(e record.Event) error {
				if e.Kind == "generation_started" && len(g.inputs) == 0 {
					_, err := child.Report(ctx, "note", "child evidence", wake == "decision")
					return err
				}
				if e.Kind == "progress" {
					if len(g.inputs) == g.want-1 {
						done := <-c.done
						c.completed = append(c.completed, c.finish(done.index, done.result))
					} else if wake == "steering" {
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
			if strings.Count(last, "child evidence") != 1 || strings.Count(last, "final result") != 1 {
				t.Fatal("lost or duplicated child report", last)
			}
			if strings.Index(last, "child evidence") > strings.Index(last, "final result") {
				t.Fatal("intermediate evidence appeared after the same child's final answer", last)
			}
			if g.want == 3 && (!strings.Contains(g.inputs[1], "child evidence") || strings.Contains(g.inputs[1], "final result") ||
				wake == "decision" && !strings.Contains(g.inputs[1], "earlier result") ||
				wake == "steering" && !strings.Contains(g.inputs[1], "revised requirement")) {
				t.Fatal("missing early update", g.inputs[1])
			}
		})
	}
}
