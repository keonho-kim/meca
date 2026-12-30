// Purpose: Supply project-bound tools and the required journal for execution tests.
// Pattern: Typed fixtures for in-memory batches and persisted history.
// Usage: Batch tests inspect the executor and calls. Recovery tests use a private SQLite store.
// Related: internal/agent/run/runtime_fixture_test.go, internal/agent/run/journal_fixture_test.go.
package run

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/storage/sqlite/sqlitetest"
	"github.com/keonho-kim/meca/internal/testfs"
	"github.com/keonho-kim/meca/internal/tools/local"
)

// Quote the native command once when embedding it in a TypeScript call.
func shellLiteral(posix, powershell string) string {
	value, _ := json.Marshal(testfs.Shell(posix, powershell))
	return string(value)
}

func localTools(t *testing.T) (*local.Executor, string) {
	t.Helper()
	project, home := t.TempDir(), t.TempDir()
	tools, err := local.NewExecutor(project, home, filepath.Join(home, ".meca"), func(s string) string { return s }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tools.Close(); err != nil {
			t.Error(err)
		}
	})
	return tools, project
}

type batchFixture struct {
	Runner
	native  *local.Executor
	project string
	log     *journal
	script  *parallelModel
}

func batchRunner(t *testing.T, calls []toolapi.Call) batchFixture {
	t.Helper()
	tools, project := localTools(t)
	log := &journal{}
	script := &parallelModel{calls: calls}
	r := fixture(script, tools, log)
	r.Scope = policy.System
	return batchFixture{Runner: r, native: tools, project: project, log: log, script: script}
}

type historyFixture struct {
	Runner
	script   generator
	store    *sqlite.Store
	registry *redaction.Registry
}

func historyRunner(t *testing.T) historyFixture {
	t.Helper()
	tools, project := localTools(t)
	db := sqlitetest.NewStore(t, t.TempDir(), project)
	registry := new(redaction.Registry)
	r := fixture(nil, tools, db)
	r.Session, r.ProjectRoot, r.Scope = db.Session().ID, project, policy.System
	r.Redact, r.NewChunkMask, r.RedactionVersion = registry.Redact, registry.NewChunkMask, registry.RedactionVersion
	return historyFixture{Runner: r, store: db, registry: registry}
}

// Keep call IDs increasing across turns and inspect the result sent to the model.
func (r *historyFixture) codeResult(t *testing.T, input, script string) string {
	t.Helper()
	g := &r.script
	g.replies = append(g.replies, codeCall(script), "done")
	r.Generator = g
	result, err := r.Run(t.Context(), input, emit)
	if err != nil || result.HadToolFailure || len(g.requests) != len(g.replies) {
		t.Fatalf("%s: %d/%d decisions, tool failure=%v, err=%v", input, len(g.requests), len(g.replies), result.HadToolFailure, err)
	}
	return latestCodeOutput(g.requests[len(g.requests)-1])
}

type parallelModel struct {
	calls    []toolapi.Call
	requests []modelapi.Request
}

func (g *parallelModel) Generate(_ context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
	g.requests = append(g.requests, r)
	if len(g.requests) == 1 {
		return emit(modelapi.Event{Calls: modeltest.Calls(g.calls), Done: true})
	}
	return emit(modelapi.Event{Delta: "Completed requested operations", Done: true})
}
func batchCall(id, name string, args map[string]any) toolapi.Call {
	body, err := json.Marshal(args)
	if err != nil {
		panic(err)
	}
	return toolapi.Call{ID: id, Name: name, Arguments: body}
}

func latestCodeOutput(request modelapi.Request) string {
	for i := len(request.Messages) - 1; i >= 0; i-- {
		if m := request.Messages[i]; m.Role == "tool" && m.ToolName == "codemode" {
			return m.Content
		}
	}
	return ""
}
