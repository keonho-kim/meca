// Purpose: Exercise private reads, command sharing and bidirectional delivery through real Code Mode.
// Pattern: Two independent journals sharing a parent, with no live model.
// Usage: go test ./internal/agent/run -run TestSharedEvidence.
// Related: internal/agent/run/board.go, internal/storage/sqlite/board_read.go.
package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

func TestSharedEvidence(t *testing.T) {
	ctx := t.Context()
	r, _, project, _, _ := realBatchRunner(t, nil)
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mask := new(redaction.Registry)
	r.ProjectRoot, r.Redact, r.NewChunkMask, r.RedactionVersion = project, mask.Redact, mask.NewChunkMask, mask.RedactionVersion
	client := channel.Client{Store: db, Group: &channel.Group{}, Actor: channel.Actor{Space: "Swarm"}}
	parent, err := client.Join(ctx, db.Session().ID, "")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if err := os.WriteFile(filepath.Join(project, "note.txt"), []byte("private-read"), 0600); err != nil {
		t.Fatal(err)
	}
	client.Group.Queue(1)
	if v, err := parent.Send(ctx, "queued", []string{"1"}, "check the routes"); err != nil || v.Status != "queued" {
		t.Fatal(v, err)
	}

	child, lease, _, err := db.OpenSwarmChild(ctx, work.Task{Mode: "single"})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	defer child.Close()
	client.Task = 1
	client.Branch = child.Session().ID
	worker, err := client.Join(ctx, client.Branch, "")
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	worker.ReportTitle = "Check routes"
	if worker.Name == parent.Name {
		t.Fatal("duplicate active name")
	}
	execute := func(store *sqlite.Store, c *channel.Client, code string) string {
		t.Helper()
		r.Board, r.Journal, r.Session = c, store, store.Session().ID
		gen := &generator{replies: []string{codeCall(code), "done"}}
		r.Generator = gen
		result, err := r.Run(ctx, "review", emit)
		if err != nil || result.HadToolFailure || len(gen.requests) != 2 {
			t.Fatalf("%v %+v", err, result)
		}
		text := latestCodeOutput(gen.requests[1])
		if strings.Contains(text, `"error":`) {
			t.Fatal(text)
		}
		return text
	}
	observed := execute(child, worker, `await Promise.all([tools.catalog({action:"search"}),tools.history({action:"list"})]);`)
	if !strings.Contains(observed, "tools.history") || !strings.Contains(observed, "entries") {
		t.Fatal(observed)
	}
	worker.Status = func(task int) any { return map[int]any{task: map[string]string{"state": "running"}} }
	execute(child, worker, `
        const {value}=await tools.swarm({action:"status"});
        if (value[1]?.state!=="running") throw Error("missing own assignment");
        try {await tools.swarm({action:"status",task:2});} catch {return true;}
        throw Error("another child was visible");
    `)
	names, seen := parent.Members(1)
	if len(names) != 1 || seen[worker.Name] == "" {
		t.Fatalf("missing queued instruction receipt %v", seen)
	}
	if _, err := worker.Report(ctx, "milestone", "Independent progress", false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-parent.Notifications():
		t.Fatal("routine report interrupted the parent")
	default:
	}
	got := execute(child, worker, `
 await tools.io({action:"read",path:"note.txt"});
 await tools.command({action:"run",command:"printf 'CHECK pass'"});
 const posted=await tools.swarm({action:"report",message:"Public value",decision:true});
 if(posted.status!=="queued")throw Error("invalid receipt");
 return agent.name;`)
	if !strings.Contains(got, worker.Name) || !parent.Unread() || parent.Urgent() || worker.Unread() {
		t.Fatal(got)
	}
	select {
	case <-parent.Notifications():
	default:
		t.Fatal("child report did not wake parent")
	}
	// A second report arrives after the inbox was drained but before sending.
	// The next provider call should already include both reports.
	prepared := false
	r.BeforeDecision = func() {
		if prepared {
			return
		}
		prepared = true
		if _, err := worker.Send(ctx, "ready", []string{"parent"}, "Result is ready"); err != nil {
			t.Fatal(err)
		}
	}
	got = execute(db, parent, `
 if ((await tools.history({action:"list",query:"note.txt"})).value.entries.length) throw Error("private read exposed");
 const read=async(query:string)=>tools.history({action:"read",ref:(await tools.history({action:"list",query})).value.entries[0].ref});
 await tools.swarm({action:"instruct",task:1,message:"Reviewed"});
 return [(await read("Public value")).value.text,(await read("command.run")).value.stdout,(await read("routes")).value.text];`)
	r.BeforeDecision = nil
	seenLatest := false
	for _, msg := range r.Generator.(*generator).requests[0].Messages {
		seenLatest = seenLatest || strings.Contains(msg.Content, "Result is ready")
	}
	if !seenLatest {
		t.Fatal("sent stale decision before collecting the second report")
	}
	if !strings.Contains(got, "Public value") || !strings.Contains(got, "CHECK pass") || !strings.Contains(got, `"done"`) || parent.Unread() || !worker.Unread() {
		t.Fatal(got)
	}
	got = execute(child, worker, `
 return Promise.all(["Reviewed","note.txt","check the routes"].map(async query=>(await tools.history({action:"read",ref:(await tools.history({action:"list",query})).value.entries[0].ref})).value.text));`)
	if !strings.Contains(got, "Reviewed") || !strings.Contains(got, "private-read") || !strings.Contains(got, "check the routes") || worker.Unread() {
		t.Fatal(got)
	}
	// A sibling may deliver evidence but cannot issue instructions.
	client.Group.Queue(2)
	evidence, err := db.BoardPage(ctx, parent.Actor, board.Query{Text: "printf"}, 0)
	if err != nil || len(evidence.Items) != 1 {
		t.Fatal(evidence, err)
	}
	if _, err := worker.Share(ctx, "unowned", "not visible", 2, "b999999"); err == nil {
		t.Fatal("accepted an unavailable reference")
	}
	if out := execute(child, worker, `return await tools.swarm({action:"report",task:2,message:"schema ready",share:["`+evidence.Items[0].Ref+`"]})`); !strings.Contains(out, "queued") {
		t.Fatal(out)
	}
	peerDB, otherLease, _, err := db.OpenSwarmChild(ctx, work.Task{Mode: "single"})
	if err != nil {
		t.Fatal(err)
	}
	defer otherLease.Close()
	defer peerDB.Close()
	sibling := client
	sibling.Task, sibling.Branch = 2, peerDB.Session().ID
	recipient, err := sibling.Join(ctx, sibling.Branch, "")
	if err != nil {
		t.Fatal(err)
	}
	defer recipient.Close()
	if result := execute(peerDB, recipient, `const {value}=await tools.history({action:"read",ref:"`+evidence.Items[0].Ref+`"}); return value.stdout`); !strings.Contains(result, "CHECK pass") {
		t.Fatal(result)
	}
	if _, err := recipient.Share(ctx, "forward", "not my shell", 1, evidence.Items[0].Ref); err == nil {
		t.Fatal("recipient forwarded another branch's grant")
	}
	execute(peerDB, recipient, `return agent.name`)
	if _, err := worker.Share(ctx, "second", "revision two", 2); err != nil || recipient.Urgent() || !recipient.Unread() {
		t.Fatal(err)
	}
	if _, err := worker.Share(ctx, "self", "never", 1); err == nil {
		t.Fatal("accepted a self report")
	}
	execute(peerDB, recipient, `return agent.name`)
	seenReport := false
	for _, m := range r.Generator.(*generator).requests[0].Messages {
		seenReport = seenReport || strings.Contains(m.Content, "Swarm peer evidence") && strings.Contains(m.Content, "revision two")
	}
	if _, through := recipient.Members(2); !seenReport || len(through) > 0 {
		t.Fatal("peer treated as an instruction")
	}
	r.Board, r.Journal, r.Session = worker, child, child.Session().ID
	// A multi-recipient send cannot partially succeed.
	if v, err := parent.Send(ctx, "unknown", []string{worker.Name, "absent"}, "not sent"); err != nil || v.Status != "unavailable" || worker.Unread() {
		t.Fatal(v, err)
	}
	// An urgent update during inference must supersede the next write before it starts.
	gen := &generator{replies: []string{codeCall(`await tools.io({action:"write",path:"note.txt",content:"stale"})`), "done"}}
	r.Generator = gen
	var sent string
	_, err = r.Run(ctx, "continue", func(e record.Event) error {
		if sent == "" && e.Kind == "generation_started" {
			receipt, err := parent.Send(ctx, "priority", []string{worker.Name}, "preserve the note")
			sent = receipt.Ref
			if worker.Seal() {
				t.Fatal("completed with an outstanding instruction")
			}
			return err
		}
		return nil
	})
	data, readErr := os.ReadFile(filepath.Join(project, "note.txt"))
	if err != nil || readErr != nil || sent == "" || string(data) != "private-read" || len(gen.requests) != 2 {
		t.Fatalf("stale write: %s, %v, %v", data, err, readErr)
	}
	found := false
	for _, m := range gen.requests[1].Messages {
		found = found || strings.Contains(m.Content, "preserve the note")
	}
	if !found {
		t.Fatal("missing parent update")
	}
	if !worker.Seal() {
		t.Fatal("read instruction prevented completion")
	}
	if v, err := parent.Send(ctx, "late", []string{"1"}, "too late"); err != nil || v.Status != "unavailable" {
		t.Fatal(v, err)
	}
	if seen := client.Group.Finish(1); seen[worker.Name] != sent {
		t.Fatalf("completion missing receipt %s: %v", sent, seen)
	}
	worker.Close()
	resumed, err := client.Join(ctx, client.Branch, "")
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	if err = resumed.Receive(ctx, child, func([]board.Delivery) error { t.Fatal("replayed a committed message"); return nil }); err != nil {
		t.Fatal(err)
	}
	other := worker.Actor
	other.Branch, other.Session = "another", "another"
	page, err := db.BoardPage(ctx, other, board.Query{}, 0)
	if err != nil || len(page.Items) != 0 {
		t.Fatal("sibling visibility", page, err)
	}
}
