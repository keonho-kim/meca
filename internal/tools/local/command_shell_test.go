//go:build linux || darwin

// Purpose: Verify search commands use the host shell consistently, including pipelines and redirects.
// Pattern: Process integration regression test.
// Usage: go test ./internal/tools/local -run TestCommandSearchPipeline.
// Related: internal/tools/local/command.go, internal/tools/local/command.go.
package local

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/policy"
)

func TestCommandSearchPipeline(t *testing.T) {
	executor, root := testExecutor(t)
	if err := os.WriteFile(filepath.Join(root, "app.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	op, err := executor.Prepare(context.Background(), policy.System, call("execute_command", `{"command":"find . -name 'app.json' -type f 2>/dev/null | head -20"}`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := op.Execute(context.Background())
	if err != nil || result.Failed {
		t.Fatalf("%+v %v", result, err)
	}
	var output struct {
		Stdout, Status string
		ExitCode       int
	}
	if err := json.Unmarshal(result.Content, &output); err != nil {
		t.Fatal(err)
	}
	if output.Status != "exited" || output.ExitCode != 0 || strings.TrimSpace(output.Stdout) != "./app.json" {
		t.Fatalf("unexpected shell output: %+v", output)
	}
}

func TestShellDoesNotInheritProviderKeys(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "fixture-key")
	t.Setenv("CLAUDE_API_KEY", "other-fixture")
	t.Setenv("MECA_TEST_ENV", "kept")
	executor, _ := testExecutor(t)
	op, err := executor.Prepare(t.Context(), policy.System, call("execute_command", `{"command":"test -z \"$OPENAI_API_KEY$CLAUDE_API_KEY\" && test \"$MECA_TEST_ENV\" = kept && printf isolated"}`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := op.Execute(t.Context())
	var output struct{ Stdout string }
	if err != nil || result.Failed || json.Unmarshal(result.Content, &output) != nil || output.Stdout != "isolated" {
		t.Fatal("unexpected shell credential inheritance", err)
	}
}
