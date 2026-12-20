// Purpose: Verify shared-text identity reuse, bounded retention and last-reader cleanup.
// Pattern: Pure cache and temporary SQLite lifecycle tests.
// Usage: Team context tests cover concurrent readers and immutable identity invalidation.
// Related: internal/storage/sqlite/team_content_cache.go, internal/storage/sqlite/team_sessions.go.
package sqlite

import (
	"context"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestTeamTextCacheReleasesAfterLastPrivateReader(t *testing.T) {
	root, child := teamStorage(t)
	ctx := t.Context()
	member, err := root.CreateTeamAgent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := root.OpenTeamAgent(ctx, member.Session)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { second.Close() })
	value, err := root.AppendTeamMessage(ctx, channel.Message{From: "Hana", Text: strings.Repeat("shared result ", 32)})
	if err != nil {
		t.Fatal(err)
	}
	message := value.Context()
	for _, reader := range []*Store{child, second} {
		if err := reader.CommitContext(ctx, reader.session.ID, []runrecord.Entry{{Message: &message}}, value.Sequence); err != nil {
			t.Fatal(err)
		}
	}
	if len(root.teamContent.values) != 1 {
		t.Fatal("private readers did not share one identity")
	}
	page := teamPage{parent: root}
	if _, err := page.source(ctx, child.session.ID); err != nil {
		t.Fatal(err)
	}
	if err := page.close(); err != nil {
		t.Fatal(err)
	}
	if err := child.Close(); err != nil {
		t.Fatal(err)
	}
	if root.teamContent.bytes == 0 {
		t.Fatal("closing history and one reader released the active reader's cache")
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if root.teamContent.bytes != 0 || len(root.teamContent.values) != 0 {
		t.Fatal("last reader retained shared context")
	}
}

func TestTeamTextCacheBoundsAndContentReplacement(t *testing.T) {
	var cache teamContentCache
	cache.acquire()
	defer cache.release()
	encode := func(sequence int64, text string) string {
		t.Helper()
		value, err := cache.encoding(sequence, text)
		if err != nil {
			t.Fatal(err)
		}
		return value.id
	}
	first := encode(1, "old")
	if encode(1, "new") == first {
		t.Fatal("replaced content reused the earlier digest")
	}
	for i := range teamContentEntries {
		encode(int64(i+2), "small")
	}
	if len(cache.values) > teamContentEntries {
		t.Fatal("too many shared messages retained")
	}
	large := strings.Repeat("x", teamContentBytes+1)
	encode(1, large[:teamContentBytes])
	encode(2, large)
	if cache.bytes > teamContentBytes {
		t.Fatal("shared text exceeded its retention budget")
	}
}

func TestSanitizedLocalPeerContentDoesNotDependOnPublicOriginal(t *testing.T) {
	root, child := teamStorage(t)
	ctx := context.Background()
	value, err := root.AppendTeamMessage(ctx, channel.Message{From: "Hana", Text: strings.Repeat("private-original ", 1000)})
	if err != nil {
		t.Fatal(err)
	}
	message := value.Context()
	message.Content = strings.ReplaceAll(message.Content, "private-original", "[redacted]")
	message.ID += "#local"
	local := *message.Source
	local.Sequence = 0
	message.Source = &local
	if err := child.CommitContext(ctx, child.session.ID, []runrecord.Entry{{Message: &message}}, value.Sequence); err != nil {
		t.Fatal(err)
	}
	if _, err := root.db.Exec("DELETE FROM tool_events WHERE kind='team_message'"); err != nil {
		t.Fatal(err)
	}
	got, err := child.ContextMessages(ctx, child.session.ID, 0, 16<<20, false, nil)
	if err != nil || len(got) != 1 || got[0].Content != message.Content {
		t.Fatal("local sanitized text attempted to restore different shared bytes", got, err)
	}
}
