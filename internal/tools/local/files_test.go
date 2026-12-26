// Purpose: Verify scoped file tools, one-shot execution and stale-change rejection.
// Pattern: Filesystem behavior tests.
// Usage: go test ./internal/tools/local.
// Related: internal/tools/local/executor.go, internal/tools/local/textedit/edit.go, internal/policy/policy.go.

package local

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func testExecutor(t *testing.T) (*Executor, string) {
	t.Helper()
	project, home := t.TempDir(), t.TempDir()
	executor, err := NewExecutor(project, home, filepath.Join(home, ".meca"), func(text string) string { return strings.ReplaceAll(text, "provider-secret", "[redacted]") }, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := executor.Close(); err != nil {
			t.Error(err)
		}
	})
	return executor, project
}

func call(name, arguments string) toolapi.Call {
	return toolapi.Call{ID: "call_1", Name: name, Arguments: json.RawMessage(arguments)}
}

func TestExternalWriteExecutesDirectlyAndCannotReplay(t *testing.T) {
	executor, _ := testExecutor(t)
	path := filepath.Join(t.TempDir(), "auth.go")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"path": path, "content": "new"})
	if err != nil {
		t.Fatal(err)
	}
	op, err := executor.Prepare(t.Context(), policy.System, call("write_file", string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer toolapi.Release(op)
	if !strings.Contains(op.Preparation().Preview, "new") {
		t.Fatal("change preview missing")
	}
	if _, err := op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new" {
		t.Fatal(string(got), err)
	}
	if _, err := op.Execute(t.Context()); err == nil {
		t.Fatal("prepared effect replayed")
	}
}
func TestIdenticalWritePreservesFileAndRechecksIt(t *testing.T) {
	e, root := testExecutor(t)
	path := filepath.Join(root, "file")
	if err := os.WriteFile(path, []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	prepare := func() toolapi.Execution {
		op, err := e.Prepare(t.Context(), policy.System, call("write_file", `{"path":"file","content":"same"}`))
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	op := prepare()
	result, err := op.Execute(t.Context())
	toolapi.Release(op)
	current, statErr := os.Stat(path)
	if err != nil || statErr != nil || !os.SameFile(original, current) || len(result.Changes) > 0 || !strings.Contains(string(result.Content), `"changed":false`) {
		t.Fatal(result, err, statErr)
	}
	op = prepare()
	defer toolapi.Release(op)
	if err := os.WriteFile(path, []byte("latest"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := op.Execute(t.Context()); err == nil {
		t.Fatal("acknowledged stale content")
	}
}

func TestAssignedDirectoryLimitsWritesButAllowsReadingSharedFiles(t *testing.T) {
	e, _ := testExecutor(t)
	e.scoped = true
	path := filepath.Join(t.TempDir(), "shared")
	if err := os.WriteFile(path, []byte("contract"), 0600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": path})
	read, err := e.Prepare(t.Context(), policy.System, call("read_file", string(args)))
	if err != nil {
		t.Fatal(err)
	}
	defer toolapi.Release(read)
	if _, err = read.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	args, _ = json.Marshal(map[string]string{"path": path, "content": "overwrite"})
	if op, err := e.Prepare(t.Context(), policy.System, call("write_file", string(args))); err == nil {
		toolapi.Release(op)
		t.Fatal("assigned writer could overwrite another directory")
	}
}

func TestPreparationUsesLineDiff(t *testing.T) {
	executor, project := testExecutor(t)
	path := filepath.Join(project, "file.txt")
	if err := os.WriteFile(path, []byte("unchanged\nold\nend\n"), 0600); err != nil {
		t.Fatal(err)
	}
	settings := policy.Directory
	for _, invocation := range []toolapi.Call{
		call("write_file", `{"path":"file.txt","content":"unchanged\nnew\nend\n"}`),
		observedEdit(t, executor, "file.txt", 2, 2, "new\n"),
	} {
		op, err := executor.Prepare(context.Background(), settings, invocation)
		if err != nil {
			t.Fatal(err)
		}
		preview := op.Preparation().Preview
		if !op.Preparation().Diff || !strings.Contains(preview, "@@ -") || !strings.Contains(preview, "-old\n") {
			t.Fatalf("missing diff for %s: %s", invocation.Name, preview)
		}
		if !strings.Contains(preview, "+new\n") {
			t.Fatal("replacement omitted from preview")
		}
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "unchanged\nold\nend\n" {
		t.Fatal("generating a preview changed the file")
	}
}

func TestPreparedEditRejectsChangedOriginal(t *testing.T) {
	executor, project := testExecutor(t)
	path := filepath.Join(project, "auth.go")
	if err := os.WriteFile(path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	operation, err := executor.Prepare(context.Background(), policy.Directory, observedEdit(t, executor, "auth.go", 1, 1, "fixed"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external change"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := operation.Execute(context.Background()); err == nil {
		t.Fatal("overwrote a stale version")
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "external change" {
		t.Fatalf("lost external change: %q, %v", content, err)
	}
}

func TestPreparedCreationDoesNotOverwriteAnotherWriter(t *testing.T) {
	e, project := testExecutor(t)
	op, err := e.Prepare(t.Context(), policy.Directory, call("write_file", `{"path":"new","content":"ours"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer toolapi.Release(op)
	path := filepath.Join(project, "new")
	if err := os.WriteFile(path, []byte("theirs"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := op.Execute(t.Context()); err == nil {
		t.Fatal("accepted a concurrent creation")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "theirs" {
		t.Fatal("lost concurrent creation", err)
	}
}

func TestFileToolsRejectEscapesSecretsAndInvalidArguments(t *testing.T) {
	executor, project := testExecutor(t)
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(project, "linked")); err != nil {
		t.Fatal(err)
	}
	settings := policy.Directory
	for _, invocation := range []toolapi.Call{
		call("write_file", `{"path":"../outside","content":"unsafe"}`),
		call("write_file", `{"path":"linked","content":"unsafe"}`),
		call("write_file", `{"path":"auth.go","content":"new","unknown_field":true}`),
		call("write_file", `{"path":"auth.go","content":"provider-secret"}`),
		call("write_file", `{"path":"auth.go","content":"provider-secret"}`),
	} {
		if _, err := executor.Prepare(context.Background(), settings, invocation); err == nil {
			t.Errorf("accepted unsafe call: %+v", invocation)
		}
	}

}

func TestShellReadDirectorySearchAndMove(t *testing.T) {
	executor, project := testExecutor(t)
	if err := os.Mkdir(filepath.Join(project, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "src/auth.go"), []byte("func authenticate() {}\nprovider-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	settings := policy.System
	for _, invocation := range []toolapi.Call{
		call("execute_command", `{"command":"cat src/auth.go"}`),
		call("execute_command", `{"command":"ls src"}`),
		call("execute_command", `{"command":"find . -name '*.go'"}`),
		call("execute_command", `{"command":"grep -rn authenticate src"}`),
	} {
		operation, err := executor.Prepare(context.Background(), settings, invocation)
		if err != nil {
			t.Fatal(err)
		}
		result, err := operation.Execute(context.Background())
		if err != nil || !json.Valid(result.Content) || strings.Contains(string(result.Content), "provider-secret") {
			t.Fatalf("tool result: %s, %v", result.Content, err)
		}
	}
	operation, err := executor.Prepare(context.Background(), settings, call("execute_command", `{"command":"mv src/auth.go src/session.go"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operation.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(project, "src/session.go")); err != nil {
		t.Fatal(err)
	}
}

func TestIncrementalFilePublication(t *testing.T) {
	e, root := testExecutor(t)
	p := filepath.Join(root, "notes")
	if err := os.WriteFile(p, []byte("A\r\nB\r\nC\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var execution string
	prepare := func(name, field, value string) (toolapi.Execution, error) {
		args, _ := json.Marshal(map[string]string{"path": "notes", field: value})
		c := call(name, string(args))
		c.ExecutionID = execution
		op, err := e.Prepare(t.Context(), policy.System, c)
		if err == nil {
			t.Cleanup(func() { toolapi.Release(op) })
		}
		return op, err
	}
	if _, err := prepare("patch_file", "diff", "@@\n-A\n+a\n@@\n-missing\n+x"); err == nil {
		t.Fatal("accepted partial patch")
	}
	op, err := prepare("patch_file", "diff", "@@\n-A\n+a\n@@\n-C\n+c")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, execution = range []string{"first", "second"} {
		op, err = prepare("append_file", "content", "D\r\n")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = op.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err = op.Execute(t.Context()); err == nil {
			t.Fatal("replayed effect")
		}
	}
	if _, err = prepare("append_file", "content", "D\r\n"); err == nil {
		t.Fatal("accepted duplicate execution after publication")
	}
	execution = "third"
	got, err := os.ReadFile(p)
	if err != nil || string(got) != "a\r\nB\r\nc\r\nD\r\nD\r\n" {
		t.Fatal(string(got), err)
	}
	if _, err = prepare("patch_file", "diff", "@@\n-D\n+d"); err == nil {
		t.Fatal("ambiguous hunk")
	}
	op, err = prepare("append_file", "content", "E")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = op.Execute(t.Context()); err == nil {
		t.Fatal("lost external edit")
	}
}
