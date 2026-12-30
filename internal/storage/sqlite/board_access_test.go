// Purpose: Check that board visibility and original access agree after child shutdown.
// Pattern: Swarm parent and sibling reads through the agent's History boundary.
// Usage: Run go test ./internal/storage/sqlite -run TestSharedReport.
// Related: internal/storage/sqlite/board_read.go, internal/agent/recall/reader.go.
package sqlite

import (
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/recall"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/redaction"
)

func TestSharedReportScopeAndCurrentMask(t *testing.T) {
	ctx := t.Context()
	root := testStore(t)
	child, _, err := root.OpenSwarmChild(ctx, work.Task{Mode: "single"})
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()
	author := board.Actor{Session: child.Session().ID, Branch: child.Session().ID, Name: "Ren", Space: "Swarm"}
	parent := board.Actor{Session: root.Session().ID, Name: "Ari", Space: "Swarm"}
	peer := board.Actor{Session: "other", Branch: "other", Name: "Kai", Space: "Swarm"}
	var refs []string
	for i, text := range []string{"shared report private-token", strings.Repeat("large ", 200000) + "shared report private-token"} {
		key := fmt.Sprintf("result-%d", i)
		post := board.Post{Actor: author, Key: key, Title: "Final " + key, Tool: "report"}
		if err := child.commit(ctx, author.Session, []record.Entry{{Message: &model.Message{Role: "assistant", Content: text}, Board: &post}}, 0, nil); err != nil {
			t.Fatal(err)
		}
		id, err := root.PublishPost(ctx, post)
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, fmt.Sprintf("b%d", id))
	}
	if err := child.Close(); err != nil {
		t.Fatal(err)
	}
	var mask redaction.Registry
	if err := mask.Remember("private-token"); err != nil {
		t.Fatal(err)
	}
	query := board.Query{Author: author.Name, Text: "final"}
	for _, actor := range []board.Actor{parent, peer} {
		client := &channel.Client{Store: root, Actor: actor}
		reader := recall.Reader{Session: actor.Session, Journal: root, Board: client, Redact: mask.Redact, NewChunkMask: mask.NewChunkMask, RedactionVersion: mask.RedactionVersion}
		page, err := root.BoardPage(ctx, actor, query, 0)
		if err != nil {
			t.Fatal(err)
		}
		if actor == parent {
			if len(page.Items) != 2 || page.Items[0].Ref != refs[1] {
				t.Fatal("missing parent report")
			}
		} else if len(page.Items) != 0 {
			t.Fatal("unshared report reached another assignment")
		}
		for _, ref := range refs {
			v, err := reader.Read(ctx, new(recall.Continuation), ref, "", 2<<20, board.Query{})
			if actor == parent {
				if err != nil || !strings.Contains(string(v.Body), "shared report [redacted]") || strings.Contains(string(v.Body), "private-token") {
					t.Fatal("could not recover a masked report", ref, err, len(v.Body))
				}
			} else if err == nil || len(v.Body) > 0 {
				t.Fatal("a reference alone authorized an unrelated assignment")
			}
		}
	}
}
