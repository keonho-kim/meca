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
 const first = async (query:string) => {
   const {value} = await catalog.search(query);
   return value.entries[0];
 };
 const help = async (path:string) => {
   const {value} = await catalog.describe(path);
   return value.text;
 };
 const past = await first("history");
 const {value: toolsPage} = await catalog.search();
 const paths = toolsPage.entries;
 if (past !== "tools.history" || !paths.includes(past)) throw Error("Cannot discover previous outputs");
 const {value: empty}=await catalog.search("noMatchedToolForThisTask");
 if (empty.entries.length) throw Error("expected empty search");
 if (new Set(paths).size!==paths.length) throw Error("repeated function");
 for (const path of paths) {
   if (typeof tools[path] !== "function" || !(await help(path)).includes(path.startsWith("tools[") ? path : path.slice("tools.".length))) {
     throw new Error("Unusable catalog path: " + path);
   }
 }
 const path = await first("list directory");
 if (path !== "tools.io" || typeof tools.io !== "function" || typeof Reflect.get(globalThis,"list") !== "undefined") {
   throw new Error("Directory lookup and execution disagree");
 }
 if (await first("modify file") !== "tools.io") throw Error("Wrong mutation group");
 const work = await first("claim");
 const {value: workHelp} = await catalog.describe("tools.team");
 if (await help(work) !== workHelp.text) throw Error("Tool help disagrees with search");
 const app = await first("9lookup");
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

func TestMCPDiscoveryCanCallSelectedTool(t *testing.T) {
	defs := local.AvailableDefinitions(false, false, "sample")
	program := codemode.Program{Code: `
 const {value: servers}=await tools.mcp({action:"list"});
 const [server]=servers.entries;
 const {value: result}=await tools.mcp({action:"tools/search",server:server.name,params:{query:"read"}});
 const first=result.tools[0];
 const {value: answer}=await tools.mcp({action:"tools/call",server:server.name,params:{name:first.name}});
 return answer.structuredContent;`}
	replies := []string{`[{"name":"sample"}]`, `{"tools":[{"name":"read"}]}`, `{"structuredContent":{"value":7}}`}
	got, err := program.Run(t.Context(), defs, func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
		for _, raw := range replies {
			if len(calls) != 1 || calls[0].Name != "mcp" {
				t.Fatal(calls)
			}
			var err error
			calls, err = deliver(calls[0].ID, codemode.Reply{Value: codemode.ExternalOutput(json.RawMessage(raw))})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || string(got.Value) != `{"value":7}` {
		t.Fatal(string(got.Value), err)
	}
}

func TestSwarmCatalogIncludesRoleAndStatus(t *testing.T) {
	for _, tc := range []struct {
		role       codemode.Role
		own, other string
	}{{codemode.Parent, "instruct", "report"}, {codemode.Child, "report", "instruct"}} {
		catalog := codemode.Catalog{Shared: tc.role}
		program := codemode.Program{Role: tc.role, Code: `
 const [{value: all}, {value: matches}] = await Promise.all([catalog.search(), catalog.search("receivedThrough")]);
 if (!all.entries.includes("tools.swarm")) throw Error("missing Swarm channel");
 const {value: help} = await catalog.describe(matches.entries[0]);
 const roster: SwarmRoster = (await tools.swarm({action:"status"})).value;
 if (roster[1]?.receivedThrough?.Rin !== "b2") throw Error("missing receipt");
 return help.text;`, Channel: func(context.Context, int, codemode.Request) (any, error) {
			return codemode.OK(json.RawMessage(`{"1":{"state":"running","mode":"single","members":["Rin"],"receivedThrough":{"Rin":"b2"}}}`)), nil
		}}
		result, err := program.Run(t.Context(), nil, nil)
		var help string
		if err != nil || json.Unmarshal(result.Value, &help) != nil {
			t.Fatalf("%s: %s %v", tc.own, result.Value, err)
		}
		for _, text := range []string{catalog.SizedDefinition(catalog.DefinitionBytes()).Description, help} {
			if !strings.Contains(text, "members") || !strings.Contains(text, `action:"`+tc.own+`"`) || strings.Contains(text, `action:"`+tc.other+`"`) {
				t.Fatalf("incomplete or wrong Swarm contract for %s", tc.own)
			}
		}
	}
}
