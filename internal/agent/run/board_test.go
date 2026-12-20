// Purpose: Exercise board visibility, scoped commands and replies through real Code Mode.
// Pattern: Two independent journals sharing a parent, with no live model.
// Usage: go test ./internal/agent/run -run TestSharedEvidence.
// Related: internal/agent/run/board.go, internal/storage/sqlite/board_read.go.
package run

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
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
	client := board.Client{Store: db, Group: &board.Group{}, Actor: board.Actor{Space: "Swarm"}}
	parent, err := client.Join(ctx, db.Session().ID, "")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	child, lease, _, err := db.OpenSwarmChild(ctx, "", "single")
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	defer child.Close()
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
	execute := func(store *sqlite.Store, c *board.Client, code string) string {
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
	got := execute(child, worker, `
 await tools.shell("printf 'CHECK pass'");
 const posted=await history.post("Contract", "Public value", "parent");
 if(posted.author!==agent.name || posted.title!=="Contract")throw Error("invalid receipt");
 return agent.name;`)
	if !strings.Contains(got, worker.Name) || !parent.Unread() {
		t.Fatal(got)
	}
	got = execute(db, parent, `
 const post=history.search("contract").items[0];
 await post.reply("Reviewed");
 const result=history.search("printf").items[0].read();
 const report=history.search("routes").items[0].read();
 return [post.author,post.read().content,result.stdout,report.content];`)
	if !strings.Contains(got, "Public value") || !strings.Contains(got, worker.Name) || !strings.Contains(got, "CHECK pass") || !strings.Contains(got, `"done"`) || parent.Unread() || !worker.Unread() {
		t.Fatal(got)
	}
	got = execute(child, worker, `
 const posts=history.list({author:agent.name}).items;
 return posts.find(x=>x.title==="Contract")?.replies().items[0].read().content;`)
	if !strings.Contains(got, "Reviewed") || worker.Unread() {
		t.Fatal(got)
	}
	other := worker.Actor
	other.Branch = "another"
	page, err := db.BoardPage(ctx, other, board.Query{}, 0)
	if err != nil || len(page.Items) != 0 {
		t.Fatal("sibling visibility", page, err)
	}
}
