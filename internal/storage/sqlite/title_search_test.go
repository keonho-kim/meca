// Purpose: Verify case-insensitive and multilingual title searches against the same private session list.
// Pattern: SQLite integration.
// Usage: go test ./internal/storage/sqlite -run TestTitleSearch.
// Related: internal/storage/sqlite/title_search.go.
package sqlite

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/storage/content"
	session "github.com/keonho-kim/meca/internal/storage/session"
)

func TestTitleSearch(t *testing.T) {
	chosen := session.Conversation{Session: session.Session{ID: "chosen"}, Summary: `Find "ABC" 무한스크롤`}
	list := TitleSearch{Items: []session.Conversation{{Summary: "unrelated"}, chosen}}
	for _, term := range []string{"한스크", "무한", `"abc"`} {
		hits, err := list.Find(t.Context(), term)
		if err != nil || len(hits) != 1 || hits[0].ID != chosen.ID {
			t.Fatal(term, hits, err)
		}
	}
	chosen.Summary = "Renamed"
	list.Replace(chosen)
	if hits, err := list.Find(t.Context(), "renamed"); err != nil || len(hits) != 1 {
		t.Fatal(hits, err)
	}
}

func savedConversation(t *testing.T, messages ...model.Message) (*Sessions, session.Session) {
	t.Helper()
	ctx := t.Context()
	catalog, err := OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	store, err := catalog.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	current := store.Session()
	for _, message := range messages {
		if err := store.AppendMessage(ctx, current.ID, message); err != nil {
			t.Fatal(err)
		}
	}
	return catalog, current
}

func TestBranchEarlierAnswer(t *testing.T) {
	ctx := t.Context()
	catalog, current := savedConversation(t,
		model.Message{Role: "user", Content: "first"}, model.Message{Role: "assistant", Content: "answer"},
		model.Message{Role: "user", Content: "later"}, model.Message{Role: "assistant", Content: "later answer"},
	)
	row := session.Conversation{Session: current, Summary: "fork me", Pinned: true}
	if err := catalog.SaveTitle(ctx, row); err != nil {
		t.Fatal(err)
	}
	branch, err := catalog.Branch(ctx, row, 1)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := catalog.OpenRead(ctx, current.ProjectRoot, branch.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	list, err := copy.ContextMessages(ctx, branch.ID, 0, 1024*1024, false, nil)
	if err != nil || len(list) != 2 || list[1].Content != "answer" {
		t.Fatal(list, err)
	}
	titles, err := catalog.Conversations(ctx, current.ProjectRoot)
	if err != nil || len(titles) != 2 || titles[0].Summary != "fork me" || !titles[0].Pinned || titles[0].LastRequest != "later" || titles[1].LastRequest != "first" {
		t.Fatal(titles, err)
	}
}

func TestPickerSearchesLastRequestWithoutReplacingTitle(t *testing.T) {
	ctx := t.Context()
	catalog, current := savedConversation(t,
		model.Message{Role: "user", Content: "initial title"},
		model.Message{Role: "user", Content: "마지막\n질문 " + strings.Repeat("x", content.Threshold)},
		model.Message{Role: "assistant", Content: "reply"},
	)
	rows, err := catalog.Conversations(ctx, current.ProjectRoot)
	if err != nil {
		t.Fatal(err)
	}
	filter := TitleSearch{Items: rows}
	hits, err := filter.Find(ctx, "마지막 질문")
	if err != nil || len(hits) != 1 || hits[0].Summary != "initial title" || !hits[0].RequestClipped || len(hits[0].LastRequest) > requestPreviewBytes {
		t.Fatalf("picker results %v, %v", hits, err)
	}
}
