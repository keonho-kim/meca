// Purpose: Verify read-only history, partial restoration, and current credential masking.
// Pattern: Follow-up requests using real Code Mode, the local executor and an isolated session.
// Usage: go test ./internal/agent/run -run TestResultHistory
// Related: internal/agent/run/code_history.go, internal/storage/sqlite/tool_history.go.
package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

func TestResultHistory(t *testing.T) {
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
	defer db.Close()
	runner.Journal, runner.Session, runner.ProjectRoot = db, db.Session().ID, root
	runner.Redact, runner.NewChunkMask, runner.RedactionVersion = registry.Redact, registry.NewChunkMask, registry.RedactionVersion
	path := filepath.Join(root, "data.txt")
	if err = os.WriteFile(path, []byte(strings.Repeat("a", 8190)+"late-key-12345"+strings.Repeat("가", 24000)+"late-key-12345 MARK"), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`await tools.read("data.txt"); return await tools.read("data.txt");`), "done"}}
	runner.Generator = g
	if _, err = runner.Run(ctx, "read", emit); err != nil {
		t.Fatal(err)
	}
	preview := latestCodeOutput(g.requests[1])
	var receipt struct {
		Refs []string `json:"saved_outputs"`
	}
	if json.Unmarshal([]byte(preview), &receipt) != nil || len(receipt.Refs) != 2 || len(preview) > inlineOutputBytes {
		t.Fatal("missing bounded receipt", len(preview))
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = registry.Remember("late-key-12345"); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`
 const [item]=history.list().items;
 if(item.tool!=="read" || item.target!=="data.txt" || item.status) throw Error("Unexpected entry");
 if("ref" in item || JSON.stringify(item).includes('"ref"')) throw Error("internal reference exposed");
 const old=item.read();
 if(old.next_cursor)throw Error("Unexpected continuation");
 return [old.content.slice(8190,8200),old.content.slice(-20)];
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
	g.replies = append(g.replies, codeCall(`return (await tools.read("data.txt")).content.length`), "done")
	if _, err = runner.Run(ctx, "measure", emit); err != nil {
		t.Fatal(err)
	}
	if got := latestCodeOutput(g.requests[5]); !strings.Contains(got, "history.read(") || !strings.Contains(got, `"result":15`) {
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
	linked := false
	var lookups int
	for _, r := range records {
		if strings.Contains(r.Text, "history.read(") && strings.Contains(r.Text, "data.txt") {
			lookups++
		}
		if strings.Contains(r.Text, receipt.Refs[1]) && strings.Contains(r.Text, "data.txt") {
			linked = true
		}
	}
	if !linked || lookups != 2 {
		t.Fatal("compaction should preserve one lookup per distinct file result", lookups)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`
 const {read}=history;
 try {read("0")} catch {}
 const files=history.list().items.filter(entry=>entry.target==="data.txt");
 return [files[0].read().content, files[files.length-1].read().content.slice(-4), (`+receipt.Refs[1]+`).slice(-4)];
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
	if !strings.Contains(latestCodeOutput(g.requests[7]), `["kept in journal","MARK","MARK"]`) || usage.Reads != 4 || usage.Lists != 1 || usage.Failed != 1 || usage.Bytes == 0 {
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
 const page=history.list().items[0].read();
 const more=page.next();
 return [page.content.slice(8190,8200),page.content.slice(-1),more.content.slice(0,1)];
 `), "done")
	if _, err = runner.Run(ctx, "read saved document", emit); err != nil {
		t.Fatal(err)
	}
	if got := latestCodeOutput(g.requests[len(g.requests)-1]); !strings.Contains(got, `["[redacted]","한","한"]`) {
		t.Fatal(got)
	}
	// Reassemble the complete document across separate budgets. A fresh
	// execution must also be able to resume from the public cursor alone.
	index, err := db.ListToolOutputs(ctx, runner.Session, 0)
	if err != nil {
		t.Fatal(err)
	}
	ref := index.Items[0].Ref
	s := execution{runner: runner}
	var combined strings.Builder
	cursor := ""
	for {
		body, e := s.history(ctx, ref, cursor, 1<<20, board.Query{})
		if e != nil {
			t.Fatal(e)
		}
		var reply struct {
			Page struct {
				Content string
				Next    string `json:"next_cursor"`
			} `json:"page"`
		}
		if e = json.Unmarshal([]byte(body), &reply); e != nil {
			t.Fatal(e)
		}
		page := reply.Page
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
	if _, err = db.ListToolOutputs(ctx, "another-session", 0); err == nil {
		t.Fatal("crossed session boundary")
	}
}

func TestHistoryDiagnostics(t *testing.T) {
	ctx := t.Context()
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	db, err := sessions.Create(ctx, root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	registry := new(redaction.Registry)
	if err = registry.Remember("sensitive-key"); err != nil {
		t.Fatal(err)
	}
	runner, _, _, _, _ := realBatchRunner(t, nil)
	runner.Journal, runner.Session, runner.ProjectRoot = db, db.Session().ID, root
	runner.Redact, runner.NewChunkMask = registry.Redact, registry.NewChunkMask
	for _, kind := range []string{"tool_failed", "tool_interrupted"} {
		call := tool.Call{ID: kind, ParentExecutionID: "code", Name: "execute_command", Arguments: json.RawMessage(`{"command":"private command"}`)}
		e := record.Event{Kind: kind, Call: &call, CallID: kind, Text: "Diagnostic sensitive-key", Output: json.RawMessage(`{"executed":false,"input":"private input"}`)}
		if err = db.RecordEvent(ctx, runner.Session, e); err != nil {
			t.Fatal(err)
		}
	}
	g := &generator{replies: []string{codeCall(`
 const items=history.list().items;
 return items.map(i=>[i.tool,i.status,i.target,i.read().content]);
 `), "done"}}
	runner.Generator = g
	if _, err = runner.Run(ctx, "diagnose", emit); err != nil {
		t.Fatal(err)
	}
	out := latestCodeOutput(g.requests[1])
	if !strings.Contains(out, `["shell","interrupted",null,"Diagnostic [redacted]"]`) || !strings.Contains(out, `["shell","rejected",null,"Diagnostic [redacted]"]`) || strings.Contains(out, "private") {
		t.Fatal(out)
	}
}
