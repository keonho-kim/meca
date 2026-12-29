// Purpose: Reject a prepared file operation if path aliases changed after workspace admission.
// Pattern: Execution-boundary Lease validation.
// Usage: The cooperative adapter checks the frozen candidate before retaining it for execution.
// Related: internal/tools/team/workspace/workspace.go, internal/tools/team/executor.go.
package workspace

import (
	"context"
	"os"
	"path/filepath"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
)

// ReserveDirectory serializes sibling mkdir calls only when they would
// create the same missing ancestor. The peer still owns just its claim.
func (w *Access) ReserveDirectory(ctx context.Context, path string, obsolete <-chan struct{}, waiting func() error) (*Lease, error) {
	for {
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		if _, err := os.Lstat(parent); !os.IsNotExist(err) {
			break
		}
		path = parent
	}
	return w.ReserveFiles(ctx, []string{path}, obsolete, waiting)
}

// Check permits only the exact file or the chain of missing directories
// ending at the original canonical mkdir target.
func (l *Lease) Check(paths []string, directory string) error {
	if l == nil {
		return nil
	}
	if directory != "" && len(paths) > 0 && paths[len(paths)-1] != directory {
		return changedReservation()
	}
	w := l.workspace
	w.mu.Lock()
	held := w.writes[l]
	w.mu.Unlock()
	for _, key := range held {
		current := canonical(key.path)
		if current.path != key.path || key.info != nil && current.info != nil && !os.SameFile(key.info, current.info) {
			return changedReservation()
		}
	}
	for _, path := range paths {
		actual := canonical(path)
		covered := false
		for _, key := range held {
			if actual.path == key.path || directory != "" && platform.Contains(key.path, actual.path) && platform.Contains(actual.path, directory) {
				covered = true
				break
			}
		}
		if !covered {
			return changedReservation()
		}
	}
	return nil
}
func changedReservation() error {
	return &faults.Failure{Code: diagcatalog.StaleTarget, Detail: diagcatalog.Text(diagcatalog.WorkspaceTheFileTargetChangedWhileSharedAccess), Next: diagcatalog.Text(diagcatalog.WorkspaceInspectTheCurrentTargetAndResubmitThe)}
}
