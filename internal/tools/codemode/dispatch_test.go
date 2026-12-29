// Purpose: Verify individual completions resume code while sibling calls remain pending.
// Pattern: Deterministic host delivery scripts.
// Usage: go test ./internal/tools/codemode.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/contract.go.
package codemode

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

type scriptedReplies func(context.Context, []Call) ([]Reply, error)

func nativeScript(reply scriptedReplies) Dispatch {
	return replyScript(func(ctx context.Context, calls []Call) ([]Reply, error) {
		replies, err := reply(ctx, calls)
		if err != nil {
			return nil, err
		}
		for i, c := range calls {
			if len(replies[i].Value) == 0 {
				continue
			}
			replies[i].Value, err = ModelOutput(c.Name, replies[i].Value)
			if err != nil {
				return nil, err
			}
		}
		return replies, nil
	})
}

func replyScript(reply scriptedReplies) Dispatch {
	return func(ctx context.Context, calls []Call, deliver Deliver) error {
		for len(calls) != 0 {
			replies, err := reply(ctx, calls)
			if err != nil {
				return err
			}
			var pending []Call
			for i, call := range calls {
				next, err := deliver(call.ID, replies[i])
				if err != nil {
					return err
				}
				pending = append(pending, next...)
			}
			calls = pending
		}
		return nil
	}
}

func TestFastResultStartsContinuationBeforeSlowSibling(t *testing.T) {
	result, err := (Program{Code: `
		const slow = tools.read({id: 1});
		const fast = tools.read({id: 2});
		const value = await fast;
		await tools.read({id: value});
		return await slow;
	`}).Run(t.Context(), []toolapi.Definition{{Name: "read", Native: true}}, func(_ context.Context, calls []Call, deliver Deliver) error {
		if len(calls) != 2 {
			t.Fatalf("initial calls=%+v", calls)
		}
		next, err := deliver(calls[1].ID, Reply{Value: json.RawMessage(`3`)})
		if err != nil || len(next) != 1 || string(next[0].Arguments) != `{"id":3}` {
			t.Fatalf("fast continuation=%+v err=%v", next, err)
		}
		if _, err := deliver(next[0].ID, Reply{Value: json.RawMessage(`true`)}); err != nil {
			return err
		}
		_, err = deliver(calls[0].ID, Reply{Value: json.RawMessage(`1`)})
		return err
	})
	if err != nil || string(result.Value) != `1` || result.Calls != 3 {
		t.Fatalf("%+v err=%v", result, err)
	}
}

func TestPendingLimitIncludesAlreadyDispatchedCalls(t *testing.T) {
	_, err := (Program{Code: `
		const pending = Array.from({length: 32}, () => tools.read({}));
		await pending[0];
		pending.push(tools.read({}), tools.read({}));
		return await Promise.all(pending);
	`}).Run(t.Context(), []toolapi.Definition{{Name: "read", Native: true}}, func(_ context.Context, calls []Call, deliver Deliver) error {
		_, err := deliver(calls[0].ID, Reply{Value: json.RawMessage(`true`)})
		return err
	})
	if err == nil {
		t.Fatal("dispatched calls escaped the pending limit")
	}
}

func TestAdvertisedCommandRunsWithResolvedFields(t *testing.T) {
	defs := catalogtest.Only("execute_command")
	commandExample := defs[0].Example
	defsRun := nativeScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		if len(calls) != 1 || calls[0].Name != "execute_command" {
			t.Fatal("invalid dispatch", calls)
		}
		return []Reply{{Value: json.RawMessage(`{"status":"exited","exit_code":7,"stdout":"out","stderr":"err"}`)}}, nil
	})
	for _, role := range []Role{0, Child} {
		c := Catalog{Shared: role, Tools: defs}
		index := c.SizedDefinition(c.DefinitionBytes()).Description
		if commandExample == "" || !strings.Contains(index, commandExample) {
			t.Fatalf("role %d missing command example", role)
		}
		got, err := (Program{Role: role, Code: commandExample}).Run(t.Context(), defs, defsRun)
		if err != nil || string(got.Value) != `["ok",7,"out","err"]` {
			t.Fatal(string(got.Value), err)
		}
	}
}

func TestScopedActionHelp(t *testing.T) {
	defs := catalogtest.Only("load_skill")
	defs[0].Detail = "Read the requested runbook."
	c := Catalog{Tools: defs}
	index := c.SizedDefinition(c.DefinitionBytes()).Description
	if !strings.Contains(index, defs[0].Description) || strings.Contains(index, defs[0].Detail) {
		t.Fatal("initial guidance did not come from the selected action")
	}
	result, err := c.Bind().Run(t.Context(), Program{Code: `
 const {value:{entries}}=await tools.catalog({action:"search",query:"runbook"});
 const {value:{text}}=await tools.catalog({action:"describe",path:entries[0]});
 if (!text.includes("runbook") || !text.includes("id:") || text.includes('action:"search"')) throw Error("scope mismatch");
 const {value}=await tools.skill({action:"load",id:"demo"});
 return value.id;`}, nativeScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		if len(calls) != 1 || calls[0].Name != "load_skill" || string(calls[0].Arguments) != `{"skill":"demo"}` {
			t.Fatal("public id did not reach its owner", calls)
		}
		return []Reply{{Value: json.RawMessage(`{"id":"demo","name":"Demo"}`)}}, nil
	}))
	if err != nil || string(result.Value) != `"demo"` {
		t.Fatal(err, string(result.Value))
	}
}

func TestMixedParallelResults(t *testing.T) {
	defs := catalogtest.Only("read_file", "execute_command")
	const program = `const rows = await Promise.all([tools.io({action:"read",path:"a"}), tools.io({action:"read",path:"b"}), tools.command({action:"run",command:"pwd"})]);`
	code := program + `
        const [a, b] = rows;
        const files = [a,b].map(({value:{path, text}}) => path + text);
        const outputs = [];
        for (const {value} of rows) {
            if ("stdout" in value) outputs.push(value.stdout.trim());
        }
        return {files, outputs, statuses: rows.map(({status}) => status)};`
	runs := 0
	result, err := (Program{Code: code}).Run(t.Context(), defs, nativeScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		runs++
		if len(calls) != 3 {
			t.Fatal("expected one parallel batch", calls)
		}
		return []Reply{
			{Value: json.RawMessage(`{"path":"a","status":"ok","content":"1","size":1}`)},
			{Value: json.RawMessage(`{"path":"b","status":"ok","content":"2","size":1}`)},
			{Value: json.RawMessage(`{"status":"exited","exit_code":0,"stdout":"/dir\n"}`)},
		}, nil
	}))
	if err != nil || runs != 1 || string(result.Value) != `{"files":["a1","b2"],"outputs":["/dir"],"statuses":["ok","ok","ok"]}` {
		t.Fatal(runs, string(result.Value), err)
	}
	for _, unsafe := range []string{
		`return rows.map(x=>x.stdout!==undefined ? x.content.trim() : "")`,
		`return rows[0].stdout ?? "missing"`,
	} {
		result, err := (Program{Code: program + unsafe}).Run(t.Context(), defs, nil)
		if err == nil || result.Calls != 0 || result.Problem == nil {
			t.Fatal(unsafe, result, err)
		}
	}
}

func TestActionDispatchAndSingleFileBoundaries(t *testing.T) {
	defs := catalogtest.Only("read_file", "patch_file", "write_file", "execute_command", "list_command_runs", "wait_command", "keep_command", "cancel_command", "browser_action", "browser_inspect")
	for _, code := range []string{
		`await tools.io({action:"read",path:["a","b"]})`,
		`await tools.io({action:"write",path:"a",content:"x",options:{}})`,
		`await tools.io({action:"write",path:["a","b"],content:"x"})`,
		`await tools.io({action:"patch",path:["a","b"],diff:"@@\n-x\n+y"})`,
		`await tools.io({action:"patch",path:"a",content:"x"})`,
		`await tools.command({action:"stop",id:["x","y"]})`,
	} {
		result, err := (Program{Code: code}).Run(t.Context(), defs, nil)
		if err == nil || result.Problem == nil || result.Calls != 0 {
			t.Fatal("invalid batch reached dispatch", code, err)
		}
	}
	result, err := (Program{Code: `
 const [{value:first},{value:second}]=await Promise.all([tools.io({action:"read",path:"a"}),tools.io({action:"read",path:"b"})]);
 await tools.command({action:"run",command:"build",mode:"background"});
 const {value:job}=await tools.command({action:"run",command:"serve",mode:"service"});
 const {value:kept}=await tools.command({action:"keep",id:job.id});
 const {value:commands}=await tools.command({action:"list"});
 const [id]=Object.keys(commands);
 if (id!==kept.id) throw Error("inconsistent process ID");
 await tools.command({action:"status",id});
 await tools.command({action:"stop",id});
 await tools.web({action:"open",path:"a.html"});
 const {value:page}=await tools.web({action:"snapshot"});
 return [first.text,second.text,page.text];`}).Run(t.Context(), defs, nativeScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		replies := make([]Reply, len(calls))
		for i, c := range calls {
			var args map[string]any
			if err := json.Unmarshal(c.Arguments, &args); err != nil {
				t.Fatal(err)
			}
			switch c.Name {
			case "read_file":
				replies[i].Value, _ = json.Marshal(map[string]any{"content": args["path"]})
			case "execute_command":
				if args["wait_seconds"] != float64(0) || (args["service"] == true) != (args["command"] == "serve") {
					t.Fatal("wrong command lifetime", args)
				}
				replies[i].Value = json.RawMessage(`{"command_id":"job","status":"running"}`)
			case "list_command_runs":
				replies[i].Value = json.RawMessage(`{"runs":[{"command_id":"job","command":"run","status":"running"}]}`)
			case "keep_command", "wait_command", "cancel_command":
				if c.Name == "wait_command" && args["wait_seconds"] != float64(0) {
					t.Fatal("status must poll")
				}
				if args["command_id"] != "job" || args["action"] != nil {
					t.Fatal("bad process arguments", c.Name, args)
				}
				replies[i].Value = json.RawMessage(`{"command_id":"job","status":"running","kept":true}`)
			case "browser_action":
				if args["action"] != "open" || args["path"] != "a.html" {
					t.Fatal(args)
				}
			case "browser_inspect":
				if args["view"] != "snapshot" || args["action"] != nil {
					t.Fatal(args)
				}
				replies[i].Value = json.RawMessage(`{"content":"page"}`)
			default:
				t.Fatal(c.Name)
			}
		}
		return replies, nil
	}))
	if err != nil || string(result.Value) != `["a","b","page"]` || result.Calls != 10 {
		t.Fatal(string(result.Value), result.Calls, err)
	}
}
