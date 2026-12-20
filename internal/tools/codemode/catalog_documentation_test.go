// Purpose: Verify callable native, team and app declarations in the model-facing catalog.
// Pattern: Public catalog projection contract tests.
// Usage: go test ./internal/tools/codemode -run TestCatalogDeclarations.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/catalog_documentation.go, internal/agent/tool/schema.go.
package codemode_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	local "github.com/keonho-kim/meca/internal/tools/local/catalog"
	team "github.com/keonho-kim/meca/internal/tools/team/catalog"
)

func TestCatalogDeclarationsAreUsable(t *testing.T) {
	definitions := append(local.AvailableDefinitions(true, true, "sample"), team.Definitions()...)
	// A valid app name can begin with a digit. Text supplied by the app must
	// stay inside the comment even when it contains a comment terminator.
	definitions = append(definitions, tool.Definition{
		Name: "9lookup", Description: "First line */\nSecond line",
		Parameters: []tool.Parameter{{Name: "items", Kind: tool.ObjectList, Required: true, Max: 2, Fields: []tool.Parameter{
			{Name: "value", Description: "Choose */ an item", Kind: tool.Text, Required: true, MaxBytes: 32, Values: []string{"a*/b", "other"}},
		}}},
	})
	catalog := codemode.Catalog{Tools: definitions}
	description := catalog.SizedDefinition(catalog.DefinitionBytes()).Description
	result, err := (codemode.Program{Code: `
 const [past] = catalog.search("history");
 if (past !== "history" || !(await catalog.browse()).includes(past) ||
     catalog.describe(past) !== await catalog.browse(past) || typeof history.read !== "function") {
   throw Error("Cannot discover previous outputs");
 }
 const paths = await catalog.browse("tools");
 if (new Set(paths).size!==paths.length) throw Error("repeated function");
 for (const path of paths) {
   if (typeof tools[path] !== "function" || !catalog.describe(path).includes(path + "(")) {
     throw new Error("Unusable catalog path: " + path);
   }
 }
 const [path] = catalog.search("list");
 if (path !== "tools.list" || typeof tools.list !== "function" || typeof Reflect.get(globalThis,"list") !== "undefined") {
   throw new Error("Directory lookup and execution disagree");
 }
 const [work] = catalog.search("work");
 if (catalog.describe(work) !== await catalog.browse("tools/work")) {
   throw new Error("Tool help disagrees with search");
 }
 const [app] = catalog.search("9lookup");
 return [work, app];
 `}).Run(t.Context(), definitions, nil)
	var paths []string
	if err != nil || json.Unmarshal(result.Value, &paths) != nil || len(paths) != 2 {
		t.Fatalf("catalog lookup failed: %s %v", result.Value, err)
	}
	// Use the returned paths as a model would, including a numeric app name.
	for i, want := range []string{"set_work", "9lookup"} {
		var name string
		out, err := (codemode.Program{Code: "return await " + paths[i] + []string{`({action:"claim",summary:"Read",paths:[]})`, `({items:[]})`}[i]}).Run(t.Context(), definitions, func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
			name = calls[0].Name
			_, err := deliver(calls[0].ID, codemode.Reply{})
			return err
		})
		if err != nil || out.Calls != 1 || name != want {
			t.Fatalf("cannot invoke %s: %q %v", paths[i], name, err)
		}
	}

	if !strings.Contains(description, "items[].value") || !strings.Contains(description, `"a*/b"`) {
		t.Fatal("nested input or literal alternatives lost")
	}
}
