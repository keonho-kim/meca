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
			{Name: "value", Description: "Choose */ a gemstone", Kind: tool.Text, Required: true, MaxBytes: 32, Values: []string{"a*/b", "other"}},
		}}},
	})
	catalog := codemode.Catalog{Tools: definitions}
	description := catalog.SizedDefinition(catalog.DefinitionBytes()).Description
	result, err := (codemode.Program{Code: `
 const first = async (query:string) => {
   const {value} = await tools.catalog({action:"search",query});
   return value.entries[0];
 };
 const help = async (path:string) => {
   const {value} = await tools.catalog({action:"describe",path});
   return value.text;
 };
 const past = await first("history");
 const {value: toolsPage} = await tools.catalog({action:"search"});
 const paths = toolsPage.entries;
 if (!paths.includes("tools.catalog") || Reflect.has(globalThis, "catalog")) throw Error("ambiguous catalog");
 if (past !== "tools.history" || !paths.includes(past)) throw Error("Cannot discover previous outputs");
 const {value: empty}=await tools.catalog({action:"search",query:"noMatchedToolForThisTask"});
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
 const {value: workHelp} = await tools.catalog({action:"describe",path:"tools.team"});
 if (await help(work) !== workHelp.text) throw Error("Tool help disagrees with search");
 const app = await first("9lookup");
 if (app !== "tools.app" || await first("gemstone") !== app || !(await help(app)).includes("args.items[].value")) throw Error("Missing app schema");
 return [work, app];
 `}).Run(t.Context(), definitions, nil)
	var paths []string
	if err != nil || json.Unmarshal(result.Value, &paths) != nil || len(paths) != 2 {
		t.Fatalf("catalog lookup failed: %s %v", result.Value, err)
	}
	// Use the returned paths as a model would, including a numeric app name.
	for i, want := range []string{"set_work", "9lookup"} {
		var name string
		out, err := (codemode.Program{Code: "return await " + paths[i] + []string{`({action:"claim",summary:"Read",paths:[]})`, `({action:"9lookup",args:{items:[]}})`}[i]}).Run(t.Context(), definitions, func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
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

func TestAppActionsPreserveHostArguments(t *testing.T) {
	defs := []tool.Definition{
		{Name: "9lookup", Parameters: []tool.Parameter{
			{Name: "action", Kind: tool.Text, Required: true, Values: []string{"get", "list"}},
			{Name: "row_id", Kind: tool.Integer, Required: true},
			{Name: "display.name", Kind: tool.Text},
		}},
		{Name: "preview", Parameters: []tool.Parameter{{Name: "cursor", Kind: tool.Text}}},
		{Name: "ping"},
	}
	for _, code := range []string{
		`tools["9lookup"]({action:"get",row_id:1})`,
		`tools.app({action:"9lookup"})`,
		`tools.app({action:"9lookup",args:{action:"list"}})`,
		`tools.app({action:"9lookup",args:{action:"get",rowId:1}})`,
		`tools.app({action:"9lookup",args:{action:"drop",row_id:1}})`,
		`tools.app({action:"preview",args:{row_id:1}})`,
		`tools.app({action:"ping",args:{extra:true}})`,
		`tools.app(JSON.parse('{"action":"preview","cursor":"misplaced"}'))`,
		`tools.app(JSON.parse('{"action":"ping","args":null}'))`,
	} {
		got, err := (codemode.Program{Code: "await " + code}).Run(t.Context(), defs, nil)
		if err == nil || got.Calls != 0 || got.Problem == nil {
			t.Fatalf("invalid app call reached dispatch: %s %v", code, err)
		}
	}
	program := codemode.Program{Code: `
 const {value:found} = await tools.catalog({action:"search"});
 if (found.entries.filter(path=>path==="tools.app").length!==1) throw Error("Duplicate app path");
 const [lookup] = await Promise.all([
   tools.app({action:"9lookup",args:{action:"get",row_id:3,"display.name":"A"}}),
   tools.app({action:"preview"}),
   tools.app({action:"ping"})
 ]);
 return lookup.value.row_id;`}
	got, err := program.Run(t.Context(), defs, func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
		if len(calls) != 3 {
			t.Fatal(calls)
		}
		for i, call := range calls {
			if call.Name != []string{"9lookup", "preview", "ping"}[i] ||
				string(call.Arguments) != []string{`{"action":"get","row_id":3,"display.name":"A"}`, "{}", "{}"}[i] {
				t.Fatal("app input changed", call.Name, string(call.Arguments))
			}
			if _, err := deliver(call.ID, codemode.Reply{Value: codemode.ExternalOutput(json.RawMessage(`{"row_id":3}`))}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || got.Calls != 3 || string(got.Value) != "3" {
		t.Fatal(got, err)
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
 const [{value: all}, {value: matches}] = await Promise.all([tools.catalog({action:"search"}), tools.catalog({action:"search",query:"receivedThrough"})]);
 if (!all.entries.includes("tools.swarm")) throw Error("missing Swarm channel");
 const {value: help} = await tools.catalog({action:"describe",path:matches.entries[0]});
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
