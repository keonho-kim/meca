// Purpose: Protect claims and file changes while keeping command controls and Team feedback available.
// Pattern: Room and executor regression test with simulated command state.
// Usage: Team tests exercise actual admission without launching an OS process.
// Related: internal/tools/team/admission.go, internal/tools/team/workspace/workspace.go.
package team

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/identity"
	record "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
	room "github.com/keonho-kim/meca/internal/agent/team"
	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/team/workspace"
)

type runningAdmission struct {
	Local
	prepared atomic.Bool
}

func (l *runningAdmission) ActiveCommand() string { return "cmd_active" }
func (l *runningAdmission) Prepare(context.Context, policy.Scope, tool.Call) (tool.Execution, error) {
	l.prepared.Store(true)
	return nil, errors.New("unexpected local preparation")
}

func TestOwnActiveCommandReturnsControlFeedbackBeforeWorkspaceWait(t *testing.T) {
	for _, name := range []string{"write_file", "set_work", "finish_work", "wait", "execute_command", "wait_command", "cancel_command", "keep_command", "list_command_runs"} {
		t.Run(name, func(t *testing.T) { testOwnActiveCommandAdmission(t, name) })
	}
}

func testOwnActiveCommandAdmission(t *testing.T, name string) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := sqlite.OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := catalog.Create(context.Background(), root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := workspace.New()
	held, err := w.ReserveFiles(ctx, []string{filepath.Join(root, "api.py")}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	var chosen, waited atomic.Bool
	other := make(chan string, 1)
	local := &runningAdmission{}
	result := make(chan error, 1)
	var outcome tool.Result
	execute := func(ctx context.Context, _ identity.Member, _ string, p *room.Peer) (run.Result, error) {
		if !chosen.CompareAndSwap(false, true) {
			other <- p.ID
			<-ctx.Done()
			return run.Result{}, ctx.Err()
		}
		p.PollContext(ctx, "")
		p.BeginDecision()
		work, err := p.SetWork("Create api.py", []string{filepath.Join(root, "api.py")}, "", 0)
		if err != nil {
			result <- err
			cancel()
			return run.Result{}, err
		}
		e := &Executor{Peer: p, Local: local, Workspace: w, Project: root}
		args, _ := json.Marshal(map[string]string{"path": "api.py", "content": "x"})
		switch name {
		case "execute_command":
			args, _ = json.Marshal(map[string]string{"command": "cat api.py"})
		case "wait_command", "cancel_command", "keep_command":
			args = []byte(`{"command_id":"cmd_active"}`)
		case "list_command_runs":
			args = []byte(`{}`)
		case "wait":
			args, _ = json.Marshal(map[string]string{"member": <-other})
		case "set_work":
			args = []byte(`{"paths":[],"summary":"Release API"}`)
		case "finish_work":
			args = []byte(`{"status":"ready"}`)
		}
		op, err := e.Prepare(ctx, policy.System, tool.Call{ID: "call", Name: name, Arguments: args})
		if err == nil {
			defer tool.Release(op)
			outcome, err = op.Execute(ctx)
		}
		if p.WorkSequence() != work.Sequence || !p.HasWorkPaths(work.Paths) {
			t.Error("an active command lost its claim")
		}
		result <- err
		cancel()
		return run.Result{}, ctx.Err()
	}
	room.Run(ctx, room.Options{Store: store, Execute: execute, ProjectRoot: root, Emit: func(e record.Event) error {
		if e.Kind == "tool_waiting" {
			waited.Store(true)
			cancel()
		}
		return nil
	}}, "Implement api")
	err = <-result
	switch name {
	case "execute_command", "wait_command", "cancel_command", "keep_command", "list_command_runs":
		if waited.Load() || !local.prepared.Load() {
			t.Fatal("an active command blocked command admission", err)
		}
		return
	case "wait":
		if err != nil || outcome.Failed || outcome.Await != nil {
			t.Fatal("an active command caused a tool failure or suspended the peer", err)
		}
		body, err := codemode.ModelOutput(name, outcome.Content)
		var reply struct {
			Status string
			Value  struct{ Next string }
		}
		if err != nil || json.Unmarshal(body, &reply) != nil || reply.Status != "blocked" || !strings.Contains(reply.Value.Next, local.ActiveCommand()) {
			t.Fatal("missing command recovery", string(body), err)
		}
		return
	case "set_work", "finish_work":
		if !outcome.StartedKnown || outcome.Started || len(outcome.Changes) != 0 {
			t.Fatal("blocked declaration reported a possible mutation", outcome)
		}
	}
	var failure *faults.Failure
	if waited.Load() || local.prepared.Load() || !errors.As(err, &failure) || failure.Code != diag.TeamCommandPending ||
		!diag.IsCoordination(failure.Code) || !strings.Contains(failure.Next, local.ActiveCommand()) {
		t.Fatal("change did not return command feedback before waiting", err)
	}
}

func (l *runningAdmission) PrepareAdmitted(ctx context.Context, scope policy.Scope, call tool.Call, _ func(context.Context) (func(), error)) (tool.Execution, error) {
	return l.Prepare(ctx, scope, call)
}
