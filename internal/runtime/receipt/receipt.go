// Purpose: Share stable task identities and mutation outcomes between admission and storage.
// Pattern: Persistence-neutral values. Stores validate their encoding and the live owner reconciles status.
// Usage: The task and file ledgers implement the interfaces consumed by commands/server.
// Related: internal/storage/serverrequests/ledger.go, internal/storage/filemutations/ledger.go.
package receipt

import (
	"crypto/sha256"
	"encoding/hex"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

var ErrTaskNotFound = fault.Errorf(diag.ServerRequestWasNotFound)

type Task struct {
	ID, Session, Status, Error, Code, Persistence, Outcome, SessionSummary string
	HistoryThrough                                                         int64
}

const (
	PersistencePending   = "pending"
	PersistenceConfirmed = "confirmed"
	PersistenceUncertain = "uncertain"
)

type Mutation struct {
	Key, State      string
	Source          string
	Path            string
	Paths           []string `json:"-"`
	ReferencesReady bool
	Failure         *fault.Failure
}

func TaskID(session, key string) string {
	digest := sha256.Sum256([]byte(session + "\x00" + key))
	return "task_" + hex.EncodeToString(digest[:])
}

func ProjectScope(project string) string {
	sum := sha256.Sum256([]byte(project))
	return hex.EncodeToString(sum[:])
}
