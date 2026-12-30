// Purpose: Keep both environment and later runtime credentials out of diagnostics.
// Pattern: Private state with real structured log files and synthetic credentials.
// Usage: Run go test ./cmd/meca -run TestRuntimeCredentialMask.
// Related: cmd/meca/logging.go, internal/config/credentials/vault.go.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func TestRuntimeCredentialMask(t *testing.T) {
	t.Setenv("MECA_LOG_LEVEL", "debug")
	t.Setenv("GITHUB_TOKEN", "github-fixture-token")
	t.Setenv("GH_TOKEN", "alternate-fixture-token")
	t.Setenv("GOOGLE_API_KEY", "google-fixture-token")
	t.Setenv("GEMINI_API_KEY", "gemini-fixture-token")
	state := t.TempDir()
	v, err := runtimeVault(state)
	if err != nil {
		t.Fatal(err)
	}
	ctx, closeLogs, err := loggingContext(t.Context(), v, startup.Mode{})
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Remember("live-fixture-token"); err != nil {
		t.Fatal(err)
	}
	text := "visible github-fixture-token alternate-fixture-token google-fixture-token gemini-fixture-token live-fixture-token"
	diagnostics.Log(ctx, diag.RuntimePhase, "task_id", text)
	if err := closeLogs(); err != nil {
		t.Fatal(err)
	}
	logs, err := filepath.Glob(filepath.Join(state, "logs", "*", "*.jsonl"))
	if err != nil || len(logs) == 0 {
		t.Fatal("no output", err)
	}
	found := false
	for _, file := range logs {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "fixture-token") {
			t.Fatal("credential persisted in diagnostics")
		}
		found = found || strings.Contains(string(body), "visible")
	}
	if !found || strings.Count(v.Redact(text), "[redacted]") != 5 {
		t.Fatal("log lost public context or registry missed an alias")
	}
}
