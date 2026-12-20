// Purpose: Read current resident memory by PID from Linux procfs.
// Pattern: Native OS adapter.
// Usage: ResidentBytes samples MECA and its active compiler on Linux and WSL.
// Related: internal/processmemory/pressure_linux_test.go, internal/processmemory/resident.go.
package processmemory

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func residentBytes(pid int) (uint64, error) {
	path := "/proc/self/statm"
	if pid != os.Getpid() {
		path = "/proc/" + strconv.Itoa(pid) + "/statm"
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	var snapshot [128]byte
	n, readErr := file.Read(snapshot[:])
	closeErr := file.Close()
	if readErr == io.EOF && n > 0 {
		readErr = nil
	}
	if err := errors.Join(readErr, closeErr); err != nil {
		return 0, err
	}
	return residentPages(snapshot[:n], uint64(os.Getpagesize()))
}

func searchBytes(shell int, match func(string) bool) uint64 {
	id := strconv.Itoa(shell)
	children, _ := os.ReadFile("/proc/" + id + "/task/" + id + "/children")
	var total uint64
	for _, pid := range strings.Fields(id + " " + string(children)) {
		name, _ := os.ReadFile("/proc/" + pid + "/comm")
		if match(strings.TrimSuffix(string(name), "\n")) {
			n, _ := strconv.Atoi(pid)
			size, _ := residentBytes(n)
			total += size
		}
	}
	return total
}

func residentPages(snapshot []byte, pageSize uint64) (uint64, error) {
	if pageSize == 0 {
		return 0, faults.Errorf(diagcatalog.ProcessmemoryInvalidResidentMemoryPageSize)
	}
	column := 0
	for field := range bytes.FieldsSeq(snapshot) {
		if column == 1 {
			pages, err := strconv.ParseUint(string(field), 10, 64)
			if err != nil {
				return 0, faults.Errorf(diagcatalog.ProcessmemoryReadResidentPageCount, err)
			}
			if pages > ^uint64(0)/pageSize {
				return 0, faults.Errorf(diagcatalog.ProcessmemoryResidentMemorySizeOverflows)
			}
			return pages * pageSize, nil
		}
		column++
	}
	return 0, faults.Errorf(diagcatalog.ProcessmemoryResidentPageCountIsMissing)
}
