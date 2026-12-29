// Purpose: Verify restart-safe admission never repeats a request with uncertain effects.
// Pattern: Private SQLite repository tests.
// Usage: go test ./internal/storage/serverrequests.
// Related: internal/storage/serverrequests/ledger.go.
package serverrequests

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
)

func TestAdmissionSurvivesRestartAndRejectsChangedPayload(t *testing.T) {
	dir := t.TempDir()
	ledger, err := Open(context.Background(), dir, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id := "session_AAAAAAAAAAAAAAAAAAAAAAAAAA"
	digest := fixtureDigest("change file")
	if _, err := ledger.Match(ctx, id, "request-1", digest); !errors.Is(err, receipt.ErrTaskNotFound) {
		t.Fatal(err)
	}
	first, duplicate, err := ledger.Admit(ctx, id, "request-1", digest)
	if err != nil || duplicate {
		t.Fatal(first, duplicate, err)
	}
	if err := ledger.Close(); err != nil {
		t.Fatal(err)
	}
	ledger, err = Open(context.Background(), dir, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	again, err := ledger.Match(ctx, id, "request-1", digest)
	if err != nil || again.ID != first.ID || again.Status != catalog.Interrupted || again.Code != catalog.Interrupted || again.Persistence != receipt.PersistenceUncertain {
		t.Fatal(again, err)
	}
	if _, err := ledger.Match(ctx, id, "request-1", fixtureDigest("different change")); err == nil {
		t.Fatal("retry accepted different payload")
	}
	if _, dup, err := ledger.Admit(ctx, id, "request-1", fixtureDigest("different change")); err == nil || !dup {
		t.Fatal("concurrent admission accepted different payload")
	}
	first.Status = "answered"
	if err := ledger.Finish(ctx, first); err != nil {
		t.Fatal(err)
	}
	stored, err := ledger.Get(ctx, first.ID)
	if err != nil || stored.Status != "answered" || stored.Persistence != receipt.PersistenceConfirmed {
		t.Fatal(stored, err)
	}
	if _, err := ledger.Get(ctx, receipt.TaskID(id, "missing")); !errors.Is(err, receipt.ErrTaskNotFound) {
		t.Fatal(err)
	}
}

func TestCompletionWithEscapedErrorSurvivesRestart(t *testing.T) {
	directory := t.TempDir()
	ledger, err := Open(context.Background(), directory, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if ledger != nil {
			_ = ledger.Close()
		}
	})
	ctx := t.Context()
	session := "session_AAAAAAAAAAAAAAAAAAAAAAAAAA"
	task, _, err := ledger.Admit(ctx, session, "request-error", fixtureDigest("answer"))
	if err != nil {
		t.Fatal(err)
	}
	task.Status = "interrupted"
	// Runtime errors are bounded to 4 KiB before JSON encoding. HTML escaping
	// can expand this valid payload beyond the former 8 KiB read limit.
	task.Error = strings.Repeat("<>&\n", 1024)
	task.Code = "interrupted"
	task.Persistence = receipt.PersistenceConfirmed
	if err := ledger.Finish(ctx, task); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Close(); err != nil {
		t.Fatal(err)
	}
	ledger, err = Open(context.Background(), directory, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := ledger.Get(ctx, task.ID)
	if err != nil || stored != task {
		t.Fatalf("saved completion could not be restored: %v", err)
	}
	again, duplicate, err := ledger.Admit(ctx, session, "request-error", fixtureDigest("answer"))
	if err != nil || !duplicate || again != task {
		t.Fatalf("saved completion was not deduplicated: duplicate=%t, error=%v", duplicate, err)
	}
	oversized := task
	oversized.Error = strings.Repeat("<", 4097)
	if err := ledger.Finish(ctx, oversized); err == nil {
		t.Fatal("oversized completion was accepted")
	}
	stored, err = ledger.Get(ctx, task.ID)
	if err != nil || stored != task {
		t.Fatalf("rejected completion changed the stored record: %v", err)
	}
}

func TestNativeCompletionCannotBeRewritten(t *testing.T) {
	l, err := Open(t.Context(), t.TempDir(), strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, _, err := l.Admit(t.Context(), "session_AAAAAAAAAAAAAAAAAAAAAAAAAA", "key", fixtureDigest("input"))
	if err != nil {
		t.Fatal(err)
	}
	task.Status = "answered"
	if err := l.Finish(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	if err := l.Finish(t.Context(), task); err != nil {
		t.Fatal("identical completion was not idempotent", err)
	}
	task.Status = "interrupted"
	if err := l.Finish(t.Context(), task); err == nil {
		t.Fatal("terminal native task was rewritten")
	}
}

func TestOversizedStoredErrorIsRejectedWithoutChangingOriginal(t *testing.T) {
	l, err := Open(t.Context(), t.TempDir(), strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, _, err := l.Admit(t.Context(), "session_AAAAAAAAAAAAAAAAAAAAAAAAAA", "key", fixtureDigest("input"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec("UPDATE requests SET error=?", strings.Repeat("x", 1<<20)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Get(t.Context(), task.ID); err == nil {
		t.Fatal("oversized corrupt error was accepted")
	}
	var size int
	if err := l.db.QueryRow("SELECT length(error) FROM requests").Scan(&size); err != nil || size != 1<<20 {
		t.Fatal("corrupt original was changed", size, err)
	}
}

// Ledger tests use opaque bytes. The command layer checks the multimodal framing.
func fixtureDigest(text string) [32]byte { return sha256.Sum256([]byte(text)) }
