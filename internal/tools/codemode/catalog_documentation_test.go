// Purpose: Verify callable native, team and app declarations in the model-facing catalog.
// Pattern: Public catalog projection contract tests.
// Usage: go test ./internal/tools/codemode -run TestCatalog.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/catalog_documentation.go, internal/agent/tool/schema.go.
package codemode_test

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	local "github.com/keonho-kim/meca/internal/tools/local/catalog"
	team "github.com/keonho-kim/meca/internal/tools/team/catalog"
)

func TestCatalogDeclarationsAreUsable(t *testing.T) {
	definitions := team.Extend(local.AvailableDefinitions(local.Capabilities{Desktop: true, Browser: true, WebFetch: true, Servers: "sample"}))
	// A valid app name can begin with a digit. Text supplied by the app must
	// stay inside the comment even when it contains a comment terminator.
	definitions = append(definitions, tool.Definition{
		Name: "9lookup", Description: "First line */\nSecond line",
		Parameters: []tool.Parameter{{Name: "items", Kind: tool.ObjectList, Required: true, Max: 2, Fields: []tool.Parameter{
			{Name: "value", Description: "Choose */ a gemstone", Kind: tool.Text, Required: true, MaxBytes: 32, Values: []string{"a*/b", "other"}},
		}}},
	})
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
 if (await first("sources") !== past || await first("saved output") !== past) throw Error("Cannot resolve evidence");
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
 const app = await first("9lookup");
 if (app !== "tools.app" || await first("gemstone") !== app || !(await help(app)).includes("args.items[].value")) throw Error("Missing app schema");
 return await first("claim");
 `}).Run(t.Context(), definitions, nil)
	if err != nil || string(result.Value) != `"tools.team"` {
		t.Fatalf("catalog lookup failed: %s %v", result.Value, err)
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
		`tools.app({action:"9lookup",args:{action:"list"}})`,
		`tools.app({action:"9lookup",args:{action:"get",rowId:1}})`,
		`tools.app({action:"9lookup",args:{action:"drop",row_id:1}})`,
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
 const {value:{entries}} = await tools.catalog({action:"search",query:"9lookup"});
 const [app] = entries;
 if (app !== "tools.app") throw Error("Missing app action");
 const [lookup] = await Promise.all([
   tools[app]({action:"9lookup",args:{action:"get",row_id:3,"display.name":"A"}}),
   tools.app({action:"preview"}),
   tools.app({action:"ping"})
 ]);
 return lookup.value.row_id;`}
	got, err := program.Run(t.Context(), defs, func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
		want := map[string]map[string]any{
			"9lookup": {"action": "get", "row_id": 3.0, "display.name": "A"},
			"preview": {}, "ping": {},
		}
		for _, call := range calls {
			var args map[string]any
			expected, ok := want[call.Name]
			delete(want, call.Name)
			if !ok || json.Unmarshal(call.Arguments, &args) != nil || !maps.Equal(args, expected) {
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
	defs := local.AvailableDefinitions(local.Capabilities{Browser: false, WebFetch: false, Servers: "sample"})
	program := codemode.Program{Code: `
 const {value: servers}=await tools.mcp({action:"list"});
 const [server]=servers.entries;
 const {value: result}=await tools.mcp({action:"tools/search",server:server.name,params:{query:"read"}});
 const first=result.tools[0];
 const {value: answer}=await tools.mcp({action:"tools/call",server:server.name,params:{name:first.name}});
 const {value: resource}=await tools.mcp({action:"resources/read",server:server.name,params:{uri:"docs://a"}});
 const {value: mixed}=await tools.mcp({action:"tools/call",server:server.name,params:{name:"mixed"}});
 const texts=mixed.content.filter(c=>c.type==="text").map(c=>c.text.trim());
 if (mixed.text!==undefined || Object.keys(answer).includes("text")) throw Error("ambiguous or duplicated text");
 return [answer.structuredContent,answer.text?.trim(),resource.text,resource.contents[0].text,texts];`}
	replies := []string{
		`[{"name":"sample"}]`, `{"tools":[{"name":"read"}]}`,
		`{"content":[{"type":"text","text":" answer "}],"structuredContent":{"value":7}}`,
		`{"contents":[{"uri":"docs://a","text":"docs"}]}`,
		`{"content":[{"type":"image","data":"AA==","mimeType":"image/png"},{"type":"text","text":" label "}]}`,
	}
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
	if err != nil || string(got.Value) != `[{"value":7},"answer","docs","docs",["label"]]` {
		t.Fatal(string(got.Value), err)
	}
}

func TestSwarmCatalogMatchesRole(t *testing.T) {
	for _, tc := range []struct {
		role            codemode.Role
		allowed, hidden string
	}{
		{codemode.Parent, "instruct", "ask"},
		{codemode.Child, "ask", "instruct"},
	} {
		catalog := codemode.Catalog{Shared: tc.role}
		program := codemode.Program{Role: tc.role, Code: `
 const {value: roster} = await tools.swarm({action:"status"});
 if (roster[1]?.receivedThrough?.Rin !== "b2") throw Error("missing receipt");
 const {value:help} = await tools.catalog({action:"describe", path:"tools.swarm"});
 return help.text;`, Channel: func(context.Context, int, codemode.Request) (any, error) {
			return codemode.OK(json.RawMessage(`{"1":{"state":"running","mode":"single","members":["Rin"],"receivedThrough":{"Rin":"b2"}}}`)), nil
		}}
		result, err := program.Run(t.Context(), nil, nil)
		var help string
		if err != nil || json.Unmarshal(result.Value, &help) != nil {
			t.Fatal(string(result.Value), err)
		}
		for _, text := range []string{catalog.SizedDefinition(catalog.DefinitionBytes()).Description, help} {
			if !strings.Contains(text, `action:"`+tc.allowed+`"`) || strings.Contains(text, `action:"`+tc.hidden+`"`) {
				t.Fatalf("expected %s without %s", tc.allowed, tc.hidden)
			}
		}
	}
}

func TestParentCanOnlyCoordinate(t *testing.T) {
	// The runtime must enforce the role even if given the full worker catalog.
	defs := team.Extend(local.AvailableDefinitions(local.Capabilities{Browser: true, WebFetch: true, Servers: "sample"}))
	defs = append(defs, tool.Definition{Name: "registered"})
	bindings := (codemode.Catalog{Tools: defs, Shared: codemode.Parent}).Bind()
	program := codemode.Program{Role: codemode.Parent, Code: `
        const {value:{entries}} = await tools.catalog({action:"search"});
        if (entries.sort().join() !== "tools.catalog,tools.swarm") throw Error("unexpected catalog");
        for (const key of Object.getOwnPropertyNames(tools)) {
            if (!entries.some(path => path === key || path === "tools."+key)) throw Error("unexpected binding");
        }
        try {await tools.catalog({action:"describe",path:"tools.history"})} catch {return true}
        throw Error("private history visible");`, Channel: func(context.Context, int, codemode.Request) (any, error) {
		t.Fatal("unexpected channel call")
		return nil, nil
	}}
	if got, err := bindings.Run(t.Context(), program, nil); err != nil || string(got.Value) != "true" {
		t.Fatal(string(got.Value), err)
	}
	for _, body := range []string{
		`return tools.history({action:"list"})`,
		`return tools.io({action:"list"})`,
		`return (await tools.swarm({action:"status"})).value[1].progress`,
	} {
		program.Code = body
		r, err := bindings.Run(t.Context(), program, nil)
		if err == nil || r.Problem == nil || r.Problem.Phase != "preflight" || r.Calls != 0 {
			t.Fatal("parent could inspect a worker", body, err)
		}
	}
}

// Discovery must describe the same return path as the initial catalog,
// even for a worker that has not looked up the full declarations.
func TestCatalogResultsAgreeAcrossRoles(t *testing.T) {
	defs := team.Extend(local.AvailableDefinitions(local.Capabilities{Browser: true, WebFetch: true, Servers: "sample"}))
	defs = append(defs, tool.Definition{Name: "lookup"})
	for _, c := range []codemode.Catalog{
		{Tools: local.AvailableDefinitions(local.Capabilities{Browser: false, WebFetch: false, Servers: ""})},
		{Tools: defs},
		{Shared: codemode.Child, Tools: local.AvailableDefinitions(local.Capabilities{Browser: false, WebFetch: false, Servers: ""})},
		{Shared: codemode.Parent, Tools: defs},
	} {
		size := c.DefinitionBytes()
		index := c.SizedDefinition(size).Description
		if int64(len(index)) != size {
			t.Fatal("catalog reservation differs from emitted description")
		}
		p := codemode.Program{Code: `
 const {value:{entries}}=await tools.catalog({action:"search"});
 const details=await Promise.all(entries.map(async path=>{
   if(typeof tools[path] !== "function") throw Error("missing runtime binding "+path);
   const {value}=await tools.catalog({action:"describe",path});
   return value.text;
 }));
 return details.join("\n");`}
		result, err := c.Bind().Run(t.Context(), p, nil)
		var detail string
		if err != nil || json.Unmarshal(result.Value, &detail) != nil {
			t.Fatal(c.Shared, err, string(result.Value))
		}
		if strings.Count(index, " → ") != strings.Count(detail, " → ") {
			t.Fatal("discovery and initial catalog expose different actions")
		}
		for line := range strings.SplitSeq(index, "\n") {
			if !strings.HasPrefix(line, "tools.") {
				continue
			}
			_, shape, ok := strings.Cut(line, " → ")
			if !ok || shape != "never" && (!strings.HasPrefix(shape, "{status") || !strings.Contains(shape, ",value:")) || !strings.Contains(detail, line) {
				t.Fatalf("role %d missing or inconsistent return in %s", c.Shared, line)
			}
		}
	}
}
