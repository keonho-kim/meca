// Purpose: Verify lazy iteration through checked native operations.
// Pattern: Script integration with deterministic page replies.
// Usage: go test ./internal/tools/codemode -run TestStream.
// Related: internal/tools/codemode/pages.go, internal/tools/codemode/bridge.go.
package codemode

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

func TestStreamResumesTheSameOperation(t *testing.T) {
	defs := catalogtest.Only("read_file", "list_directory", "web_fetch", "browser_inspect", "read_skill_file", "search_skills")
	out, err := (Program{Code: `
 const first=await Promise.all([
  tools.io({action:"read",path:"file",startLine:2}),
  tools.io({action:"list",path:"src"}),
  tools.web({action:"fetch",url:"https://example.org"}),
  tools.web({action:"text",selector:"main"}),
  tools.skill({action:"read",id:"guide",path:"guide.md"}),
  tools.skill({action:"search",query:"word"})
 ]);
 return Promise.all(first.map(async page => {
  const {value}=page;
  if(!value.truncated) throw Error("expected partial result");
  const rows=[];
  for await (const row of page) rows.push(row);
  return rows;
 }));
 `}).Run(t.Context(), defs, nativeScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		replies := make([]Reply, len(calls))
		for i, c := range calls {
			args := map[string]any{}
			if err := json.Unmarshal(c.Arguments, &args); err != nil {
				t.Fatal(err)
			}
			list := c.Name == "list_directory" || c.Name == "search_skills"
			if args["cursor"] == nil {
				if list {
					replies[i].Value = json.RawMessage(`{"items":[{"name":"A"}],"next_cursor":"resume"}`)
				} else {
					replies[i].Value = json.RawMessage(`{"content":"one\r\n한","next_cursor":"resume"}`)
				}
				continue
			}
			want := map[string]any{"cursor": "resume"}
			switch c.Name {
			case "read_file":
				want["path"] = "file"
			case "list_directory":
				want["path"] = "src"
			case "read_skill_file":
				want["id"], want["path"] = "guide", "guide.md"
			}
			if !maps.Equal(args, want) {
				t.Fatalf("invalid continuation %s %v", c.Name, args)
			}
			if list {
				replies[i].Value = json.RawMessage(`{"items":[{"name":"B"}]}`)
			} else {
				replies[i].Value = json.RawMessage(`{"content":"글\n\nlast"}`)
			}
		}
		return replies, nil
	}))
	if err != nil || out.Calls != 12 || strings.Count(string(out.Value), `["one","한글","","last"]`) != 4 || strings.Count(string(out.Value), `[{"name":"A"},{"name":"B"}]`) != 2 {
		t.Fatal(out.Calls, string(out.Value), err)
	}
}

func TestStreamStopsAtMatchOrRevisionChange(t *testing.T) {
	defs := catalogtest.Only("read_file")
	out, err := (Program{Code: `
 const first = await tools.io({action:"read",path:"a"});
 for await (const line of first) {
   if (line === "match") break;
 }
 const second = await tools.io({action:"read",path:"b"});
 try {
   for await (const line of second) {
     if (line === "stale") return "wrong version";
   }
 } catch { return "changed"; }
 return "incomplete";
`}).Run(t.Context(), defs, nativeScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		var in struct{ Path, Cursor string }
		if err := json.Unmarshal(calls[0].Arguments, &in); err != nil {
			t.Fatal(err)
		}
		value := `{"status":"ok","content":"match\nstale","next_cursor":"more"}`
		if in.Cursor != "" {
			if in.Path == "a" {
				t.Fatal("continued after break")
			}
			value = `{"status":"changed","content":""}`
		}
		return []Reply{{Value: json.RawMessage(value)}}, nil
	}))
	if err != nil || string(out.Value) != `"changed"` || out.Calls != 3 {
		t.Fatal(out.Calls, string(out.Value), err)
	}
}
