// Purpose: Verify read-only history, partial restoration, and current credential masking.
// Pattern: Follow-up requests using real Code Mode, the local executor and an isolated session.
// Usage: go test ./internal/agent/run -run TestResultHistory
// Related: internal/agent/run/code_history.go, internal/storage/sqlite/tool_history.go.
package run

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/testfs"
)

func historyRunner(t *testing.T) (Runner, string, *sqlite.Store, *redaction.Registry) {
	t.Helper()
	ctx := t.Context()
	registry := new(redaction.Registry)
	runner, _, root, _, _ := realBatchRunner(t, nil)
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(ctx, root, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	runner.Journal, runner.Session, runner.ProjectRoot = db, db.Session().ID, root
	runner.Redact, runner.NewChunkMask, runner.RedactionVersion = registry.Redact, registry.NewChunkMask, registry.RedactionVersion

	return runner, root, db, registry
}

func TestShellPreviewKeepsOriginal(t *testing.T) {
	testfs.Home(t, t.TempDir())
	runner, root, _, registry := historyRunner(t)
	var files strings.Builder
	for i := range 250 {
		fmt.Fprintf(&files, "src/working-directory/files/sample-%03d.go\n", i)
	}
	if err := os.WriteFile(filepath.Join(root, "paths"), []byte(files.String()), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`await tools.command({action:"run",command:"cat paths; echo once >> runs"});`), "done"}}
	runner.Generator = g
	if _, err := runner.Run(t.Context(), "inspect", emit); err != nil {
		t.Fatal(err)
	}
	preview := latestCodeOutput(g.requests[1])
	var out struct {
		Fallback struct{ Outputs []codeObservation }
	}
	if json.Unmarshal([]byte(preview), &out) != nil || len(out.Fallback.Outputs) != 1 {
		t.Fatalf("missing preview: %.200s", preview)
	}
	result := out.Fallback.Outputs[0]
	if result.Ref == "" || result.Saved != "" || !strings.Contains(string(result.Value), `"lines":250`) || len(preview) >= files.Len() {
		t.Fatalf("expected a shorter recoverable preview: %.200s", preview)
	}
	if err := registry.Remember("sample-122"); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`const response=await tools.history({action:"read",ref:"`+result.Ref+`"}); if ("stdout" in response) throw Error("stream outside value"); return response.value.stdout?.split("\n").slice(121,124).join("\n");`), "done")
	if _, err := runner.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	var restored struct{ Result string }
	if json.Unmarshal([]byte(latestCodeOutput(g.requests[3])), &restored) != nil || restored.Result != "src/working-directory/files/sample-121.go\nsrc/working-directory/files/[redacted].go\nsrc/working-directory/files/sample-123.go" {
		t.Fatal("saved stdout changed or lost its current mask")
	}
	if data, err := os.ReadFile(filepath.Join(root, "runs")); err != nil || string(data) != "once\n" {
		t.Fatal("unexpected repeat", err)
	}
}

func TestResultHistory(t *testing.T) {
	ctx := t.Context()
	runner, root, db, registry := historyRunner(t)
	path := filepath.Join(root, "data.txt")
	var err error
	if err = os.WriteFile(path, []byte(strings.Repeat("a", 8190)+"late-key-12345"+strings.Repeat("가", 24000)+"late-key-12345 MARK"), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`await tools.io({action:"read",path:"data.txt"}); return await tools.io({action:"read",path:"data.txt"});`), "done"}}
	runner.Generator = g
	if _, err = runner.Run(ctx, "read", emit); err != nil {
		t.Fatal(err)
	}
	preview := latestCodeOutput(g.requests[1])
	var receipt struct {
		Refs []string `json:"sources"`
	}
	if json.Unmarshal([]byte(preview), &receipt) != nil || len(receipt.Refs) != 2 || !strings.Contains(preview, "late-key-12345 MARK") {
		t.Fatal("missing full text or provenance", len(preview))
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = registry.Remember("late-key-12345"); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`
 const [item]=(await tools.history({action:"list",query:"IO.read"})).value.entries;
 if(item.tool!=="io" || item.action!=="read" || item.target!=="data.txt" || item.status) throw Error("Unexpected entry");

 const old=await tools.history({action:"read",ref:item.ref});
 if(old.value.truncated)throw Error("Unexpected continuation");
 return [old.value.text!.slice(8190,8200),old.value.text!.slice(-20)];
 `), "done")
	if _, err = runner.Run(ctx, "recover", emit); err != nil {
		t.Fatal(err)
	}
	report := latestCodeOutput(g.requests[3])
	if strings.Count(report, "[redacted]") != 2 || !strings.Contains(report, "[redacted] MARK") || strings.Contains(report, "late-key") {
		t.Fatal(report)
	}
	if err = registry.Remember("secret-key"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("kept in journal"), 0600); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`return (await tools.io({action:"read",path:"data.txt"})).value.text.length`), "done")
	if _, err = runner.Run(ctx, "measure", emit); err != nil {
		t.Fatal(err)
	}
	if got := latestCodeOutput(g.requests[5]); !strings.Contains(got, `"sources":["r`) || strings.Contains(got, "tools.history(") || !strings.Contains(got, `"result":15`) {
		t.Fatal("expected a measurement and its direct recovery expression", got)
	}
	head, err := db.TimelineHead(ctx, runner.Session)
	if err != nil {
		t.Fatal(err)
	}
	records, _, err := db.MemoryRecords(ctx, runner.Session, 0, head)
	if err != nil {
		t.Fatal(err)
	}
	reference := regexp.MustCompile(`\br[1-9][0-9]*\b`)
	var lookups []string
	for _, r := range records {
		if r.Role == "observation" && strings.Contains(r.Text, "data.txt") {
			lookups = append(lookups, reference.FindAllString(r.Text, -1)...)
		}
	}
	if len(lookups) != 2 || lookups[0] == lookups[1] {
		t.Fatal("compaction should preserve one lookup per distinct file result", lookups)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`
 const read=(ref:string)=>tools.history({action:"read",ref});
 try {await read("0")} catch {}
 return [(await read("`+lookups[1]+`")).value.text, (await read("`+lookups[0]+`")).value.text!.slice(-4), (`+tool.RestoreCall(receipt.Refs[1])+`).value.text!.slice(-4)];
 `), "done")
	var usage tool.HistoryUsage
	if _, err = runner.Run(ctx, "retrieve", func(e record.Event) error {
		if e.History != nil {
			usage = *e.History
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[7]), `["kept in journal","MARK","MARK"]`) || usage.Reads != 4 || usage.Lists != 0 || usage.Failed != 1 || usage.Bytes == 0 {
		t.Fatal("direct recovery or lookup accounting failed", usage, latestCodeOutput(g.requests[7]))
	}
	// An oversized original must deliver text pages, including when a nested
	// field precedes the primary body and the first secret spans a chunk.
	call := tool.Call{ID: "doc", ParentExecutionID: "code", Name: "document", Arguments: json.RawMessage(`{}`)}
	raw := json.RawMessage(`{"details":{"content":"other"},"content":"` + strings.Repeat("x", 8190) + "secret-key" + strings.Repeat("한", 400000) + `","extra":true}`)
	event := record.Event{Kind: "tool_succeeded", Call: &call, CallID: call.ID, Output: raw}
	if err = db.Commit(ctx, runner.Session, []record.Entry{{Event: &event}}); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`
 const page=await tools.history({action:"read",ref:(await tools.history({action:"list"})).value.entries[0].ref});
 for await(const line of page) if(typeof line==="string")return [line.slice(8190,8200),line.slice(-1),line.length];
 throw Error("missing original");
 `), "done")
	if _, err = runner.Run(ctx, "read saved document", emit); err != nil {
		t.Fatal(err)
	}
	if got := latestCodeOutput(g.requests[len(g.requests)-1]); !strings.Contains(got, `["[redacted]","한",408200]`) {
		t.Fatal(got)
	}
	// Reassemble the complete document across separate budgets. A fresh
	// execution must also be able to resume from the public cursor alone.
	index, err := db.ListToolOutputs(ctx, runner.Session, board.Query{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	ref := index.Items[0].Ref
	s := execution{runner: runner}
	var combined strings.Builder
	cursor := ""
	for {
		body, e := s.history(tool.WithDecision(ctx, 256<<10, ""), ref, cursor, 1<<20, board.Query{})
		if e != nil {
			t.Fatal(e)
		}
		var reply struct {
			Page struct {
				Content string `json:"text"`
				Next    string `json:"nextCursor"`
			} `json:"value"`
		}
		if e = json.Unmarshal(body, &reply); e != nil {
			t.Fatal(e)
		}
		page := reply.Page
		if len(body) > 256<<10 {
			t.Fatal("history page exceeded the decision room")
		}
		combined.WriteString(page.Content)
		if page.Next == "" {
			break
		}
		if cursor == "" {
			cursor = page.Next
			continue
		}
		cursor = page.Next
		s = execution{runner: runner}
	}
	if combined.String() != strings.Repeat("x", 8190)+"[redacted]"+strings.Repeat("한", 400000) {
		t.Fatal("continuation changed the redacted document", combined.Len())
	}
	if err = registry.Remember("rotated-credential"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.history(ctx, ref, cursor, 1<<20, board.Query{}); err == nil {
		t.Fatal("old mask cursor accepted")
	}
	if _, err = db.ListToolOutputs(ctx, "another-session", board.Query{}, 0); err == nil {
		t.Fatal("crossed session boundary")
	}
}

func TestHistoryDiagnostics(t *testing.T) {
	ctx := t.Context()
	runner, _, db, registry := historyRunner(t)
	if err := registry.Remember("sensitive-key"); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"tool_failed", "tool_interrupted"} {
		call := tool.Call{ID: kind, ParentExecutionID: "code", Name: "execute_command", Arguments: json.RawMessage(`{"command":"private command"}`)}
		e := record.Event{Kind: kind, Call: &call, CallID: kind, Text: "Diagnostic sensitive-key", Output: json.RawMessage(`{"executed":false,"input":"private input"}`)}
		if err := db.RecordEvent(ctx, runner.Session, e); err != nil {
			t.Fatal(err)
		}
	}
	g := &generator{replies: []string{codeCall(`
 const {value: page} = await tools.history({action:"list"});
 return Promise.all(page.entries.map(async i=>{
    const {value}=await tools.history({action:"read",ref:i.ref});
    return [i.tool,i.action,i.status,i.target,value.text];
 }));
 `), "done"}}
	runner.Generator = g
	if _, err := runner.Run(ctx, "diagnose", emit); err != nil {
		t.Fatal(err)
	}
	out := latestCodeOutput(g.requests[1])
	if !strings.Contains(out, `["command","run","interrupted",null,"Diagnostic [redacted]"]`) || !strings.Contains(out, `["command","run","rejected",null,"Diagnostic [redacted]"]`) || strings.Contains(out, "private") {
		t.Fatal(out)
	}
}
