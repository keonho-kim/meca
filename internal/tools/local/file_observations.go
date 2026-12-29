// Purpose: Protect a file read by this executor from stale replacement without retaining its contents.
// Pattern: Per-executor observations shared across parallel calls, separate from the editor.
// Usage: Successful reads and writes establish the version checked by the next file change.
// Related: internal/tools/local/inspection.go, internal/tools/local/candidate.go, internal/tools/local/mutations.go.
package local

import (
	"sync"

	"github.com/keonho-kim/meca/internal/fileview"
)

type fileObservations struct {
	mu    sync.Mutex
	files map[string]fileObservation
}

type fileObservation struct {
	target    string
	revision  string
	written   string
	execution string
}

func (o *fileObservations) remember(t target, revision, written, execution string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.files == nil {
		o.files = make(map[string]fileObservation)
	}
	// Keep the last publication identity across intervening reads. A new
	// execution may intentionally append exactly the same content.
	if execution == "" {
		execution = o.files[t.absolute].execution
	}
	entry := fileObservation{target: t.absolute, revision: revision, written: written, execution: execution}
	o.files[t.absolute] = entry
	if t.requested != t.absolute {
		o.files[t.requested] = entry
	}
}

func (o *fileObservations) matches(t target, v version, execution string) bool {
	o.mu.Lock()
	path, seen := o.files[t.requested]
	prior, known := o.files[t.absolute]
	o.mu.Unlock()
	if seen && path.target != t.absolute {
		return false
	}
	if !known {
		return true
	}
	// The replacement digest is already calculated for the journal.
	if execution != "" && prior.execution == execution {
		return false
	}
	if prior.written != "" {
		return v.exists && versionValue(v) == prior.written
	}
	if prior.revision == "" {
		return !v.exists
	}
	if !v.exists {
		return false
	}
	revision, err := fileview.MetadataRevision(t.root, t.relative, v.info)
	return err == nil && revision == prior.revision
}
