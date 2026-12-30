// Purpose: Verify claim, command and steering behavior while the workspace is occupied.
// Pattern: One live pair per scenario with a controlled command executor.
// Usage: go test -race ./internal/tools/team
// Related: internal/tools/team/admission.go, internal/agent/team/decision.go.
package team

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/identity"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
	room "github.com/keonho-kim/meca/internal/agent/team"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/storage/sqlite/sqlitetest"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/team/workspace"
)

type admissionLocal struct {
	Local
	command string
}

var errAdmitted = errors.New("reached local command preparation")

func (l admissionLocal) ActiveCommand() string { return l.command }
func (admissionLocal) Prepare(context.Context, policy.Scope, tool.Call) (tool.Execution, error) {
	return nil, errAdmitted
}

func (l admissionLocal) PrepareAdmitted(ctx context.Context, scope policy.Scope, call tool.Call, _ func(context.Context) (func(), error)) (tool.Execution, error) {
	return l.Prepare(ctx, scope, call)
}

// Keep both members alive while the test drives one member through the public executor.
func admissionPair(t *testing.T, opts room.Options, command string) (*Executor, *room.Peer) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store := sqlitetest.NewStore(t, t.TempDir(), root)
	ctx, cancel := context.WithCancel(t.Context())
	peers := make(chan *room.Peer, 2)
	done := make(chan error, 1)
	opts.Store, opts.ProjectRoot = store, root
	opts.Execute = func(ctx context.Context, _ identity.Member, _ string, p *room.Peer) (run.Result, error) {
		peers <- p
		<-ctx.Done()
		return run.Result{}, ctx.Err()
	}
	go func() {
		_, err := room.Run(ctx, opts, "Implement API")
		done <- err
		close(peers)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})
	p, other := <-peers, <-peers
	if p == nil || other == nil {
		t.Fatal("team did not start")
	}
	if _, err := p.PollContext(ctx, ""); err != nil {
		t.Fatal(err)
	}
	p.BeginDecision()
	if _, err := p.SetWork("Create api.py", []string{filepath.Join(root, "api.py")}, "", 0); err != nil {
		t.Fatal(err)
	}
	return &Executor{Peer: p, Local: admissionLocal{command: command}, Workspace: workspace.New(), Project: root}, other
}

func TestOwnActiveCommandReturnsControlFeedbackBeforeWorkspaceWait(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	e, other := admissionPair(t, room.Options{Emit: func(event record.Event) error {
		if event.Kind == "tool_waiting" {
			t.Error("active command blocked its own controls")
			cancel()
		}
		return nil
	}}, "cmd_active")
	claim, paths := e.Peer.WorkSequence(), e.Peer.WorkPaths()
	held, err := e.Workspace.ReserveFiles(ctx, paths, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	try := func(name, args string) (tool.Result, error) {
		op, err := e.Prepare(ctx, policy.System, tool.Call{ID: name, Name: name, Arguments: json.RawMessage(args)})
		if err != nil {
			return tool.Result{}, err
		}
		defer tool.Release(op)
		return op.Execute(ctx)
	}
	for _, call := range []struct{ name, args string }{
		{"write_file", `{"path":"api.py","content":"x"}`},
		{"set_work", `{"paths":[],"summary":"Release API"}`},
		{"finish_work", `{"status":"ready"}`},
	} {
		result, err := try(call.name, call.args)
		var failure *fault.Failure
		if !errors.As(err, &failure) || failure.Code != diag.TeamCommandPending || !strings.Contains(failure.Next, e.Local.ActiveCommand()) {
			t.Fatal(call.name, err)
		}
		if call.name != "write_file" && (!result.StartedKnown || result.Started || len(result.Changes) != 0) {
			t.Fatal(call.name, "reported a possible mutation", result)
		}
	}
	result, err := try("wait", `{"member":"`+other.ID+`"}`)
	if err != nil || result.Failed || result.Await != nil {
		t.Fatal("waiting peer lost control of an active command", err)
	}
	body, err := codemode.ModelOutput("wait", result.Content)
	var reply struct {
		Status string
		Value  struct{ Next string }
	}
	if err != nil || json.Unmarshal(body, &reply) != nil || reply.Status != "blocked" || !strings.Contains(reply.Value.Next, e.Local.ActiveCommand()) {
		t.Fatal("missing command recovery", string(body), err)
	}
	const id = `{"command_id":"cmd_active"}`
	for _, call := range []struct{ name, args string }{
		{"execute_command", `{"command":"cat api.py"}`},
		{"list_command_runs", `{}`},
		{"wait_command", id}, {"cancel_command", id}, {"keep_command", id},
	} {
		if _, err := try(call.name, call.args); !errors.Is(err, errAdmitted) {
			t.Fatal(call.name, err)
		}
	}
	if e.Peer.WorkSequence() != claim || !e.Peer.HasWorkPaths(paths) {
		t.Fatal("an active command lost its claim")
	}
}

func TestSteeringInterruptsWorkspacePreparationBeforeConflictingCommandEnds(t *testing.T) {
	ready, pending := make(chan struct{}, 1), make(chan string, 1)
	e, _ := admissionPair(t, room.Options{
		SteeringReady: ready,
		PollSteering: func() []string {
			select {
			case text := <-pending:
				return []string{text}
			default:
				return nil
			}
		},
		Emit: func(event record.Event) error {
			if event.Kind == "tool_waiting" {
				pending <- "Keep api.py unchanged"
				ready <- struct{}{}
			}
			return nil
		},
	}, "")
	held, err := e.Workspace.ReserveCommand(t.Context(), e.Peer.WorkPaths(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	call := tool.Call{ID: "write", Name: "write_file", Arguments: json.RawMessage(`{"path":"api.py","content":"obsolete"}`)}
	var failure *fault.Failure
	if _, err := e.Prepare(t.Context(), policy.System, call); !errors.As(err, &failure) || failure.Code != diag.InstructionChanged {
		t.Fatal("waiting operation ignored new instructions", err)
	}
}

func TestPeerReadDistinguishesPendingAndMissingFiles(t *testing.T) {
	owner, peer := admissionPair(t, room.Options{Emit: func(record.Event) error { return nil }}, "")
	native, err := local.NewExecutor(owner.Project, t.TempDir(), t.TempDir(), func(v string) string { return v }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	reader := &Executor{Peer: peer, Local: native, Workspace: owner.Workspace, Project: owner.Project}
	if _, err := peer.PollContext(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	peer.BeginDecision()
	read := func(path string) string {
		t.Helper()
		args, _ := json.Marshal(map[string]string{"path": path})
		op, err := reader.Prepare(t.Context(), policy.Directory, tool.Call{ID: path, Name: "read_file", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		defer tool.Release(op)
		result, err := op.Execute(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return string(result.Content)
	}
	if got := read("api.py"); !strings.Contains(got, `"status":"pending"`) || !strings.Contains(got, owner.Peer.ID) {
		t.Fatal("missing work owner", got)
	}
	if got := read("other.py"); !strings.Contains(got, `"status":"missing"`) || strings.Contains(got, owner.Peer.ID) {
		t.Fatal("unrelated path marked pending", got)
	}
}
