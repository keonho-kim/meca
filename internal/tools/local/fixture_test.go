// Purpose: Share local tool setup, single calls and exact file edit inputs.
// Pattern: Test fixture.
// Usage: Use executeCall for simple calls. Tests of admission and replay run their own steps.
// Related: internal/tools/local/files_test.go, internal/tools/local/version.go, internal/tools/local/textedit/patch.go.
package local

import (
	"encoding/json"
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

func shellCall(command string) toolapi.Call {
	body, _ := json.Marshal(map[string]string{"command": command})
	return call("execute_command", string(body))
}

func executeCall(t *testing.T, executor *Executor, scope policy.Scope, invocation toolapi.Call) toolapi.Result {
	t.Helper()
	op, err := executor.Prepare(t.Context(), scope, invocation)
	if err != nil {
		t.Fatalf("prepare %s: %v", invocation.Name, err)
	}
	defer toolapi.Release(op)
	result, err := op.Execute(t.Context())
	if err != nil {
		t.Fatalf("execute %s: %v", invocation.Name, err)
	}
	return result
}

func observedEdit(t *testing.T, e *Executor, path string, first, last int, replacement string) toolapi.Call {
	t.Helper()
	target, err := e.resolve(policy.Directory, path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := target.root.ReadFile(target.relative)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(body), "\n")
	if first < 1 || last > len(lines) {
		t.Fatal("missing source range")
	}
	old := strings.Join(lines[first-1:last], "")
	args, err := json.Marshal(map[string]any{"path": path, "diff": "@@\n-" + strings.ReplaceAll(strings.TrimSuffix(old, "\n"), "\n", "\n-") + "\n+" + strings.ReplaceAll(strings.TrimSuffix(replacement, "\n"), "\n", "\n+")})
	if err != nil {
		t.Fatal(err)
	}
	return call("patch_file", string(args))
}
