// Purpose: Verify request admission, persistence and reservation recovery.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/serverrequests.
// Related: internal/storage/serverrequests/ledger.go, internal/storage/serverrequests/capacity.go, internal/storage/capacity/reservation.go.
package serverrequests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	"github.com/keonho-kim/meca/internal/storage/capacity"
)

func TestAdmissionCapacityRetainsDuplicateAndCompletion(t *testing.T) {
	directory := t.TempDir()
	l, err := Open(context.Background(), directory, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	const session = "session_AAAAAAAAAAAAAAAAAAAAAAAAAA"
	first, _, err := l.Admit(t.Context(), session, "original", fixtureDigest("text"))
	if err != nil {
		t.Fatal(err)
	}
	if err := statefs.Write(filepath.Join(directory, "capacity"), "allocated", []byte("v1\n"+strconv.Itoa(maxAdmissions)+"\n")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Admit(t.Context(), session, "new", fixtureDigest("text")); !errors.Is(err, capacity.ErrLimit) {
		t.Fatal(err)
	}
	if _, duplicate, err := l.Admit(t.Context(), session, "original", fixtureDigest("text")); err != nil || !duplicate {
		t.Fatal("retry was blocked", err)
	}
	first.Status = "answered"
	if err := l.Finish(t.Context(), first); err != nil {
		t.Fatal("completion was blocked", err)
	}
}

func TestAdmissionInsertFailureReturnsUnusedCapacity(t *testing.T) {
	directory := t.TempDir()
	l, err := Open(t.Context(), directory, receipt.ProjectScope("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.db.Exec("CREATE TRIGGER reject_admission BEFORE INSERT ON requests BEGIN SELECT RAISE(ABORT,'fixture insertion failed'); END"); err != nil {
		t.Fatal(err)
	}
	const session = "session_AAAAAAAAAAAAAAAAAAAAAAAAAA"
	if _, _, err := l.Admit(t.Context(), session, "key", fixtureDigest("input")); err == nil {
		t.Fatal("failed insertion accepted")
	}
	body, err := os.ReadFile(filepath.Join(directory, "capacity", "allocated"))
	if err != nil || string(body) != "v1\n0\n" {
		t.Fatal("unused reservation retained", string(body), err)
	}
	if _, err := l.db.Exec("DROP TRIGGER reject_admission"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Admit(t.Context(), session, "key", fixtureDigest("input")); err != nil {
		t.Fatal(err)
	}
	if _, duplicate, err := l.Admit(t.Context(), session, "key", fixtureDigest("input")); err != nil || !duplicate {
		t.Fatal("deduplication lost", duplicate, err)
	}
	body, err = os.ReadFile(filepath.Join(directory, "capacity", "allocated"))
	if err != nil || string(body) != "v1\n1\n" {
		t.Fatal("successful admission consumed incorrect capacity", string(body), err)
	}
}
