// Purpose: Define file-read contracts and lend guarded roots to explicit read/edit adapters.
// Pattern: Consumer-owned filesystem I/O boundary.
// Usage: Local tools lend their guarded roots; the TUI consumes Source.
// Related: internal/fileview/directory.go, internal/fileview/preview.go, internal/tools/local/executor.go.
package fileview

import (
	"context"
	"os"

	"golang.org/x/sync/semaphore"

	"github.com/keonho-kim/meca/internal/policy"
)

type Target struct {
	Absolute, Relative string
	Root               *os.Root
}

type Source interface {
	Suggestions(context.Context, string) ([]Entry, error)
	Reference(context.Context, policy.Scope, string) (Reference, error)
	Directory(context.Context, policy.Scope, string, int, int, string) (DirectoryPage, error)
	Preview(context.Context, policy.Scope, string) (Preview, error)
}

type Reader struct {
	watches     directoryWatches
	directories directorySnapshots
	mentions    *mentionIndex
	project     string
	check       func() error
	target      func(policy.Scope, string) (Target, error)
	redact      func(string) string
}

// NewGuarded checks the pinned root once per operation. A directory page
// checks it again before publishing any individually resolved entries.
func NewGuarded(project string, check func() error, target func(policy.Scope, string) (Target, error), redact func(string) string) *Reader {
	return &Reader{mentions: &mentionIndex{gate: semaphore.NewWeighted(1)}, project: project, check: check, target: target, redact: redact}
}

func (r *Reader) resolve(scope policy.Scope, path string) (Target, error) {
	if r.check != nil {
		if err := r.check(); err != nil {
			return Target{}, err
		}
	}
	return r.target(scope, path)
}
