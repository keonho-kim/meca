// Purpose: Verify local tool availability and Team-specific file handoffs.
// Pattern: Executor adapter contract test.
// Usage: go test ./internal/tools/team -run TestTeamToolDelivery.
// Related: internal/tools/team/executor.go, internal/tools/local/catalog/skills.go.
package team

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func TestTeamToolDelivery(t *testing.T) {
	project, home := t.TempDir(), t.TempDir()
	executor, err := local.NewExecutor(project, home, filepath.Join(home, ".meca"), func(s string) string { return s }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := executor.Close(); err != nil {
			t.Error(err)
		}
	})
	expected := map[string]toolapi.Definition{}
	for _, d := range executor.Definitions() {
		expected[d.Name] = d
	}
	team := (&Executor{Local: executor}).Definitions()
	t.Run("peer handoff", func(t *testing.T) {
		program := codemode.Program{Code: `const {status,value}=await tools.io({action:"read",path:"a"}); if(status==="pending") return [value.owner,value.workRef];`}
		dispatch := func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
			_, err := deliver(calls[0].ID, codemode.Reply{Value: []byte(`{"status":"pending","value":{"path":"a","owner":"peer","workRef":7,"text":""}}`)})
			return err
		}
		if _, err := program.Run(t.Context(), executor.Definitions(), dispatch); err == nil {
			t.Fatal("Single accepted a Team-only read")
		}
		result, err := program.Run(t.Context(), team, dispatch)
		if err != nil || string(result.Value) != `["peer",7]` {
			t.Fatal("missing peer handoff", string(result.Value), err)
		}
	})
	for _, definition := range team {
		if definition.Name == toolapi.BrowserAction || definition.Name == toolapi.BrowserInspect {
			t.Fatalf("team advertised an uninstalled browser tool: %s", definition.Name)
		}
	}
	for _, name := range []string{"search_skills", "load_skill", "read_skill_file"} {
		found := 0
		for _, d := range team {
			if d.Name == name {
				found++
				if !reflect.DeepEqual(d, expected[name]) {
					t.Fatalf("team changed %s declaration", name)
				}
			}
		}
		if found != 1 {
			t.Fatalf("team exposed %d copies of %s", found, name)
		}
	}
}
