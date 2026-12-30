// Purpose: Verify pending-command completion, in-flight observations and cancellation durability.
// Pattern: Runtime resource lifecycle regression tests.
// Usage: go test -race ./internal/agent/run -run TestCommandLifecycle.
// Related: internal/agent/run/commands.go, internal/agent/run/command_generation.go.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/testfs"
)

type commandFixture struct {
	*executor
	mu        sync.Mutex
	active    bool
	completed bool
	stopped   bool
	updates   chan struct{}
}

func (e *commandFixture) BeginCommands(context.Context) {
	e.mu.Lock()
	e.updates = make(chan struct{}, 1)
	e.active = true
	e.mu.Unlock()
}
func (e *commandFixture) StopCommands() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopped = true
	if e.active {
		e.active = false
		e.completed = true
	}
}
func (e *commandFixture) CommandActivity() []toolapi.CommandRun {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active {
		return []toolapi.CommandRun{{ID: "cmd_owned", Command: "test", Status: "running"}}
	}
	return nil
}
func (e *commandFixture) HasCommands() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.active || e.completed
}
func (e *commandFixture) CollectCommands() ([]toolapi.CommandCompletion, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.completed {
		return nil, nil
	}
	return []toolapi.CommandCompletion{{ID: "cmd_owned", CallID: "call_original", ExecutionID: "owned_execution", Command: "test", Result: toolapi.Result{
		Started: true, Summary: "observed final output", Content: json.RawMessage("{\"Status\":\"exited\",\"ExitCode\":0,\"Stdout\":\"actual result\"}"),
		Process: &toolapi.ProcessOutcome{CommandID: "cmd_owned", Command: "test", Status: "exited", ExitCode: 0},
	}}}, nil
}
func (e *commandFixture) AcknowledgeCommand(string) error {
	e.mu.Lock()
	e.completed = false
	e.mu.Unlock()
	return nil
}

func (e *commandFixture) CommandCapture(context.Context, string, io.Writer) error {
	return nil
}

func (e *commandFixture) CommandUpdates() <-chan struct{} { return e.updates }

func (e *commandFixture) complete() {
	e.mu.Lock()
	e.active, e.completed = false, true
	e.mu.Unlock()
	e.updates <- struct{}{}
}

func TestCommandLifecycleReturnsUnsettledProcessForDecision(t *testing.T) {
	e := &commandFixture{executor: &executor{}}
	g := &generator{replies: []string{"premature", "still premature"}}
	r := fixture(g, e.executor, &journal{})
	r.Tools = e
	result, err := r.Run(t.Context(), "run a service", emit)
	if err == nil || result.Status == runrecord.Answered || !e.stopped || e.HasCommands() || len(g.requests) != 2 {
		t.Fatalf("unresolved command: status=%s, decisions=%d, error=%v", result.Status, len(g.requests), err)
	}
	for _, m := range g.requests[1].Messages {
		if strings.Contains(m.Content, "cmd_owned") && strings.Contains(m.Content, "tools.command(") && strings.Contains(m.Content, "keep") && strings.Contains(m.Content, "stop") && strings.Contains(m.Content, "wait") {
			return
		}
	}
	t.Fatal("no process decision with the owned ID")
}

func TestCommandLifecycleRechecksResultsBeforeFinalAnswer(t *testing.T) {
	j := &journal{}
	e := &commandFixture{executor: &executor{}}
	r := fixture(&generator{}, e.executor, j)
	r.Tools = e
	calls := 0
	r.Generator = modeltest.Generator(func(_ context.Context, request modelapi.Request, send func(modelapi.Event) error) error {
		calls++
		if calls == 1 {
			e.complete()
			return send(modelapi.Event{Delta: "premature response", Done: true})
		}
		found := false
		for _, message := range request.Messages {
			found = found || strings.Contains(message.Content, "actual result")
		}
		if !found {
			t.Error("completion absent from the next model context")
		}
		return send(modelapi.Event{Delta: "verified final response", Done: true})
	})
	result, err := r.Run(context.Background(), "run the command", emit)
	if err != nil || result.Text != "verified final response" || calls != 2 || !e.stopped {
		t.Fatalf("result %+v calls=%d: %v", result, calls, err)
	}
	count := 0
	for _, event := range j.events {
		if event.Kind == "command_finished" {
			count++
			if event.Call == nil || event.Call.ExecutionID != "owned_execution" || !strings.Contains(string(event.Call.Arguments), `"command":"test"`) {
				t.Fatal("completion lost its original command or execution identity", event.Call)
			}
		}
	}
	if count != 1 {
		t.Fatalf("completion recorded %d times", count)
	}
	observations := 0
	for _, message := range j.messages {
		if message.ToolCallID == "call_original" {
			observations++
			if message.ToolName != "execute_command" || !json.Valid([]byte(message.Content)) || !strings.Contains(message.Content, "actual result") {
				t.Fatal("completion lost canonical JSON or native provenance", message)
			}
		}
	}
	if observations != 1 {
		t.Fatal("completion payload recorded more than once", observations)
	}
}

func TestCommandLifecycleCancellationStillCommitsCompletion(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	j := &journal{}
	e := &commandFixture{executor: &executor{}}
	r := fixture(&generator{}, e.executor, j)
	r.Tools = e
	r.Generator = modeltest.Generator(func(ctx context.Context, _ modelapi.Request, _ func(modelapi.Event) error) error {
		cancel()
		return ctx.Err()
	})
	_, err := r.Run(ctx, "run command", func(runrecord.Event) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || errors.Is(err, errRuntimeRecord) {
		t.Fatalf("cancellation misreported: %v", err)
	}
	found := false
	for _, event := range j.events {
		found = found || event.Kind == "command_finished"
	}
	if !found || !e.stopped {
		t.Fatal("owned process completion lost on cancellation")
	}
}

func TestCommandLifecycleIndependentCommandsStartTogether(t *testing.T) {
	var calls []toolapi.Call
	for _, names := range [][2]string{{"a", "b"}, {"b", "a"}} {
		command := "echo ready > " + names[0] + ".started; " + testfs.Shell(
			"while [ ! -f "+names[1]+".started ]; do sleep 0.01; done",
			"while (!(Test-Path "+names[1]+".started)) { Start-Sleep -Milliseconds 10 }",
		)
		body, _ := json.Marshal(map[string]string{"command": command})
		calls = append(calls, toolapi.Call{ID: "call_" + names[0], Name: "execute_command", Arguments: body})
	}
	r := batchRunner(t, calls)
	j := r.log
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Run(ctx, "run both independent commands", emit)
	if err != nil || result.Status != runrecord.Answered {
		t.Fatalf("commands did not overlap: %+v %v", result, err)
	}
	completed := 0
	for _, event := range j.events {
		if event.Kind == "tool_succeeded" && event.Operation != nil && event.Operation.Process != nil && event.Operation.Process.Status == "exited" {
			completed++
		}
	}
	if completed != 2 {
		t.Fatalf("recorded %d terminal results", completed)
	}
}

func TestCommandLifecycleCollectsDuringQuietGeneration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		e := &commandFixture{executor: &executor{}}
		r := fixture(&generator{}, e.executor, j)
		r.Tools = e
		var observed atomic.Bool
		calls := 0
		r.Generator = modeltest.Generator(func(_ context.Context, _ modelapi.Request, send func(modelapi.Event) error) error {
			calls++
			if calls == 1 {
				e.complete()
				time.Sleep(3 * time.Second)
				if !observed.Load() {
					t.Error("completion waited for model output instead of being committed while idle")
				}
			}
			return send(modelapi.Event{Delta: "final response", Done: true})
		})
		result, err := r.Run(context.Background(), "wait for the command", func(event runrecord.Event) error {
			if event.Kind == "command_finished" {
				observed.Store(true)
			}
			return nil
		})
		if err != nil || result.Status != runrecord.Answered || calls != 2 {
			t.Fatalf("result %+v calls=%d: %v", result, calls, err)
		}
	})
}
