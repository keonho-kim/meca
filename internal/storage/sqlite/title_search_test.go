// Purpose: Verify case-insensitive and multilingual title searches against the same private session list.
// Pattern: SQLite integration.
// Usage: go test ./internal/storage/sqlite -run TestTitleSearch.
// Related: internal/storage/sqlite/title_search.go.
package sqlite

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	session "github.com/keonho-kim/meca/internal/storage/session"
)

func TestTitleSearch(t *testing.T) {
	list := TitleSearch{Items: make([]session.Conversation, 100)}
	list.Items[45].ID = "chosen"
	list.Items[45].Summary = `Find "ABC" 무한스크롤`
	for _, term := range []string{"한스크", "무한", `"abc"`} {
		hits, err := list.Find(t.Context(), term)
		if err != nil || len(hits) != 1 || hits[0].Summary != list.Items[45].Summary {
			t.Fatal(term, hits, err)
		}
	}
	changed := list.Items[45]
	changed.Summary = "Renamed"
	list.Replace(changed)
	if hits, err := list.Find(t.Context(), "renamed"); err != nil || len(hits) != 1 {
		t.Fatal(hits, err)
	}
}

func TestBranchEarlierAnswer(t *testing.T) {
	ctx := t.Context()
	catalog, err := OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	store, err := catalog.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, m := range []model.Message{{Role: "user", Content: "first"}, {Role: "assistant", Content: "answer"}, {Role: "user", Content: "later"}, {Role: "assistant", Content: "later answer"}} {
		if err := store.AppendMessage(ctx, store.Session().ID, m); err != nil {
			t.Fatal(err)
		}
	}
	row := session.Conversation{Session: store.Session(), Summary: "fork me", Pinned: true}
	if err := catalog.SaveTitle(ctx, row); err != nil {
		t.Fatal(err)
	}
	branch, err := catalog.Branch(ctx, row, 1)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := catalog.OpenRead(ctx, project, branch.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	list, err := copy.ContextMessages(ctx, branch.ID, 0, 1024*1024, false, nil)
	if err != nil || len(list) != 2 || list[1].Content != "answer" {
		t.Fatal(list, err)
	}
	titles, err := catalog.Conversations(ctx, project)
	if err != nil || len(titles) != 2 || titles[0].Summary != "fork me" || !titles[0].Pinned || titles[0].LastRequest != "later" || titles[1].LastRequest != "first" {
		t.Fatal(titles, err)
	}
}

func TestPickerSearchesLastRequestWithoutReplacingTitle(t *testing.T) {
	ctx := t.Context()
	catalog, err := OpenSessions(filepath.Join(t.TempDir(), "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	store, err := catalog.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, message := range []model.Message{
		{Role: "user", Content: "initial title"},
		{Role: "user", Content: "마지막\n질문 " + strings.Repeat("x", 1<<20)},
		{Role: "assistant", Content: "reply"},
	} {
		if err := store.AppendMessage(ctx, store.Session().ID, message); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := catalog.Conversations(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	filter := TitleSearch{Items: rows}
	hits, err := filter.Find(ctx, "마지막 질문")
	if err != nil || len(hits) != 1 || hits[0].Summary != "initial title" || len(hits[0].LastRequest) > 320 {
		t.Fatalf("picker results %v, %v", hits, err)
	}
}
