// Purpose: Account for live MECA runtime executables alongside the parent.
// Pattern: Process registration covering successful Start through Wait.
// Usage: Compiler and search adapters register their short-lived workers.
// Related: internal/processmemory/resident_linux.go, internal/processmemory/resident_darwin.go.
package processmemory

import (
	"os"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

var children sync.Map

func Track(child *os.Process) func() {
	children.Store(child, (func(string) bool)(nil))
	return func() { children.Delete(child) }
}

// TrackSearch accounts only for search processes inside an owned shell group.
func TrackSearch(shell *os.Process, match func(string) bool) func() {
	children.Store(shell, match)
	return func() { children.Delete(shell) }
}

func ResidentBytes() (uint64, error) {
	host, err := residentBytes(os.Getpid())
	if err != nil {
		return 0, err
	}
	children.Range(func(key, value any) bool {
		child := key.(*os.Process)
		var extra uint64
		var cause error
		if match := value.(func(string) bool); match != nil {
			extra = searchBytes(child.Pid, match)
		} else {
			extra, cause = residentBytes(child.Pid)
		}
		if _, alive := children.Load(key); cause != nil || !alive {
			return true
		}
		if extra > ^uint64(0)-host {
			err = fault.Errorf(diag.ProcessmemoryResidentMemorySizeOverflows)
			return false
		}
		host += extra
		return true
	})
	return host, err
}
