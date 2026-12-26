// Purpose: Verify explicit tool routing preserves local ownership, isolated schemas and serial external effects.
// Pattern: Adapter contract tests with real local and external catalogs.
// Usage: go test -race ./internal/tools/routing.
// Related: internal/tools/routing/executor.go, internal/tools/local/executor.go, internal/tools/external/executor.go.
package routing

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func routingFixture(t testing.TB, name string, only bool) (*Executor, error) {
	t.Helper()
	home := t.TempDir()
	base, err := local.NewExecutor(t.TempDir(), home, filepath.Join(home, ".meca"), func(text string) string { return text }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := base.Close(); err != nil {
			t.Error(err)
		}
	})
	r := host.New()
	t.Cleanup(r.Close)
	_, err = r.Register(host.Registration{Protocol: host.Protocol, App: "app", Version: "v1", Tools: []tool.Definition{{
		Name: name, Description: "Read canvas", Parameters: []tool.Parameter{{Name: "name", Kind: tool.Text, MaxBytes: 32, Values: []string{"one"}}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return New(base, r, host.Context{App: "app", ToolVersion: "v1", Revision: "r1", ExternalOnly: only})
}

func TestRoutingCatalogAndSchemaOwnership(t *testing.T) {
	for _, only := range []bool{false, true} {
		t.Run(map[bool]string{false: "mixed", true: "external-only"}[only], func(t *testing.T) {
			e, err := routingFixture(t, "canvas", only)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, d := range e.Definitions() {
				names = append(names, d.Name)
				if d.Name == "canvas" {
					d.Parameters[0].Name = "changed"
					d.Parameters[0].Values[0] = "changed"
				}
			}
			for _, name := range []string{"canvas", "search_skills", "load_skill", "read_skill_file"} {
				if !slices.Contains(names, name) {
					t.Fatal("required routed capability is missing", name, names)
				}
			}
			if slices.Contains(names, "write_file") == only {
				t.Fatal("local effects did not follow the selected routing mode", names)
			}
			for _, d := range e.Definitions() {
				if d.Name == "canvas" && (d.Parameters[0].Name != "name" || d.Parameters[0].Values[0] != "one") {
					t.Fatal("a consumer changed the frozen routing schema", d)
				}
			}
			if only {
				_, err := e.Prepare(t.Context(), policy.System, tool.Call{ID: "local", Name: "write_file", Arguments: json.RawMessage(`{}`)})
				if err == nil {
					t.Fatal("external-only routing implicitly selected a local effect")
				}
			}
		})
	}
}

func TestRoutingRejectsReservedAndCollidingNames(t *testing.T) {
	for _, name := range []string{"write_file", "io", "skill", "command", "set_work", "team", "swarm", "history", "catalog"} {
		t.Run(name, func(t *testing.T) {
			if _, err := routingFixture(t, name, false); err == nil {
				t.Fatal("ambiguous tool ownership was accepted")
			}
		})
	}
}

func TestExternalEffectsWaitForActiveLocalWork(t *testing.T) {
	e, err := routingFixture(t, "canvas", false)
	if err != nil {
		t.Fatal(err)
	}
	calls := []tool.Call{{ID: "external", Name: "canvas"}}
	for _, active := range [][]tool.Call{nil, {{ID: "local", Name: "write_file"}}, {{ID: "other", Name: "canvas"}}} {
		plan, err := e.ParallelBatch(t.Context(), policy.System, active, calls, 8)
		want := 0
		if len(active) == 0 {
			want = 1
		}
		if err != nil || plan.Count != want || plan.PreparationConcurrency != 1 {
			t.Fatal("external effect did not retain exclusive admission", plan, err)
		}
	}
}
